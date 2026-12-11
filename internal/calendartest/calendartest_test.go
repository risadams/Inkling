package calendartest

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
)

func london(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func dates(ts []time.Time, layout string, loc *time.Location) []string {
	var out []string
	for _, t := range ts {
		out = append(out, t.In(loc).Format(layout))
	}
	return out
}

func TestARepeatKeepsItsClockOverSummerTime(t *testing.T) {
	loc := london(t)
	start := time.Date(2027, 3, 22, 9, 0, 0, 0, loc) // a Monday, a week before the clocks go forward
	e := accounttest.Event{Start: start, End: start.Add(time.Hour), Recurrence: []string{"RRULE:FREQ=WEEKLY;BYDAY=MO;COUNT=3"}}
	got := Starts(e, loc, start.AddDate(1, 0, 0))
	if want := []string{"2027-03-22 09:00 GMT", "2027-03-29 09:00 BST", "2027-04-05 09:00 BST"}; !slices.Equal(dates(got, "2006-01-02 15:04 MST", loc), want) {
		t.Errorf("got %v, want %v", dates(got, "2006-01-02 15:04 MST", loc), want)
	}
	if got[1].Sub(got[0]) != 7*24*time.Hour-time.Hour {
		t.Errorf("a week of the clock is %v of time across the change, not one hour less than a week", got[1].Sub(got[0]))
	}
}

func TestTheRulesAccounttestWrites(t *testing.T) {
	loc := london(t)
	day := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
	for _, c := range []struct {
		name  string
		start time.Time
		lines []string
		want  []string
	}{
		{"every other week", day(2027, 1, 6), []string{"RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=WE;COUNT=3"}, []string{"2027-01-06", "2027-01-20", "2027-02-03"}},
		{"weekdays, counted in order", day(2027, 1, 7), []string{"RRULE:FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR;COUNT=4"}, []string{"2027-01-07", "2027-01-08", "2027-01-11", "2027-01-12"}},
		{"a day of each month, until a date", day(2027, 1, 15), []string{"RRULE:FREQ=MONTHLY;UNTIL=20270415"}, []string{"2027-01-15", "2027-02-15", "2027-03-15", "2027-04-15"}},
		{"the second Tuesday", day(2027, 1, 12), []string{"RRULE:FREQ=MONTHLY;BYDAY=2TU;COUNT=3"}, []string{"2027-01-12", "2027-02-09", "2027-03-09"}},
		{"the last Friday", day(2027, 1, 29), []string{"RRULE:FREQ=MONTHLY;BYDAY=-1FR;COUNT=3"}, []string{"2027-01-29", "2027-02-26", "2027-03-26"}},
		{"leap days only in leap years", day(2028, 2, 29), []string{"RRULE:FREQ=YEARLY;COUNT=2"}, []string{"2028-02-29", "2032-02-29"}},
		{"a date left out still counts", day(2027, 1, 4), []string{"RRULE:FREQ=WEEKLY;BYDAY=MO;COUNT=3", "EXDATE;VALUE=DATE:20270111"}, []string{"2027-01-04", "2027-01-18"}},
		{"until a time, inclusive", day(2027, 1, 4).Add(10 * time.Hour), []string{"RRULE:FREQ=WEEKLY;BYDAY=MO;UNTIL=20270118T100000Z"}, []string{"2027-01-04", "2027-01-11", "2027-01-18"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := accounttest.Event{Start: c.start, End: c.start.Add(time.Hour), Recurrence: c.lines, AllDay: c.start.Hour() == 0}
			got := dates(Starts(e, loc, day(2040, 1, 1)), time.DateOnly, time.UTC)
			if !slices.Equal(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
	// With no end, it stops at before.
	e := accounttest.Event{Start: day(2027, 1, 4), AllDay: true, Recurrence: []string{"RRULE:FREQ=WEEKLY;BYDAY=MO"}}
	if n := len(Starts(e, loc, day(2028, 1, 3))); n != 52 {
		t.Errorf("%d Mondays in the year to a Monday, want 52", n)
	}
}

// get asks the stand-in for a path under the API, and reads the answer.
func get(t *testing.T, c *Calendar, path string, into any) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "https://"+Host+base+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Body.Close() }()
	body, _ := io.ReadAll(r.Body)
	if r.StatusCode == http.StatusOK {
		if err := json.Unmarshal(body, into); err != nil {
			t.Fatal(err)
		}
	}
	return r.StatusCode
}

type listed struct {
	Items []struct {
		ID        string            `json:"id"`
		Summary   string            `json:"summary"`
		Start     map[string]string `json:"start"`
		End       map[string]string `json:"end"`
		Recurring string            `json:"recurringEventId"`
	} `json:"items"`
	NextPageToken string `json:"nextPageToken"`
}

func TestItServesTheAccountsCalendars(t *testing.T) {
	a := accounttest.New(1, accounttest.Small)
	c := New(a)
	var cals struct {
		Items []struct {
			ID, Summary, BackgroundColor string
			Primary                      bool
		} `json:"items"`
	}
	if get(t, c, "/users/me/calendarList", &cals) != http.StatusOK || len(cals.Items) != len(a.Calendars) {
		t.Fatalf("listed %d calendars, want %d", len(cals.Items), len(a.Calendars))
	}
	if !cals.Items[0].Primary || cals.Items[0].ID != a.Calendars[0].ID || !strings.HasPrefix(cals.Items[0].BackgroundColor, "#") {
		t.Errorf("first calendar %+v, want the main one, with a colour", cals.Items[0])
	}

	// A year of every calendar: in order, each time once, and each within the window. Paged
	// small, it is the same as in one go.
	from, to := time.Now().AddDate(0, -6, 0).UTC(), time.Now().AddDate(0, 6, 0).UTC()
	window := url.Values{"singleEvents": {"true"}, "orderBy": {"startTime"}, "timeMin": {from.Format(time.RFC3339)}, "timeMax": {to.Format(time.RFC3339)}}
	total, repeated := 0, 0
	for _, cal := range a.Calendars {
		path := "/calendars/" + url.PathEscape(cal.ID) + "/events?"
		var all listed
		if status := get(t, c, path+window.Encode(), &all); status != http.StatusOK {
			t.Fatalf("%s: %d", cal.ID, status)
		}
		var paged []string
		page := ""
		for {
			q := url.Values{"maxResults": {"7"}, "pageToken": {page}}
			maps.Copy(q, window)
			var some listed
			get(t, c, path+q.Encode(), &some)
			for _, e := range some.Items {
				paged = append(paged, e.ID)
			}
			if page = some.NextPageToken; page == "" {
				break
			}
		}
		loc, _ := time.LoadLocation(cal.TimeZone)
		var ids []string
		var last time.Time
		for _, e := range all.Items {
			ids = append(ids, e.ID)
			start := e.Start["dateTime"] + e.Start["date"]
			end := e.End["dateTime"] + e.End["date"]
			if e.Start["date"] != "" {
				if e.End["date"] <= from.Format(time.DateOnly) || e.Start["date"] > to.Format(time.DateOnly) {
					t.Errorf("%s (%s to %s) is outside the window", e.ID, start, end)
				}
			} else {
				s, _ := time.Parse(time.RFC3339, start)
				f, _ := time.Parse(time.RFC3339, end)
				if !f.After(from) || !s.Before(to) {
					t.Errorf("%s (%s to %s) is outside the window", e.ID, start, end)
				}
			}
			at, err := time.Parse(time.RFC3339, e.Start["dateTime"])
			if e.Start["date"] != "" {
				at, err = time.ParseInLocation(time.DateOnly, e.Start["date"], loc)
			}
			if err != nil || at.Before(last) {
				t.Errorf("%s starts at %s, before the one listed ahead of it (%v)", e.ID, start, err)
			}
			last = at
			if e.Recurring != "" {
				repeated++
			}
		}
		if len(slices.Compact(slices.Sorted(slices.Values(ids)))) != len(ids) {
			t.Errorf("%s: an event is listed twice", cal.ID)
		}
		if !slices.Equal(ids, paged) {
			t.Errorf("%s: paged, %d events; in one go, %d", cal.ID, len(paged), len(ids))
		}
		total += len(ids)
	}
	if total == 0 || repeated == 0 {
		t.Errorf("%d events, %d of them repeating, in a year: the generator makes both", total, repeated)
	}

	if s := get(t, c, "/calendars/"+url.PathEscape(a.Calendars[0].ID)+"/events?timeMin=x", &listed{}); s != http.StatusBadRequest {
		t.Errorf("a window it can't read: %d", s)
	}
	if s := get(t, c, "/calendars/nobody/events?"+window.Encode(), &listed{}); s != http.StatusNotFound {
		t.Errorf("a calendar it hasn't: %d", s)
	}
	c.Refuse(http.StatusTooManyRequests)
	if s := get(t, c, "/users/me/calendarList", &cals); s != http.StatusTooManyRequests {
		t.Errorf("refused: %d", s)
	}
	if s := get(t, c, "/users/me/calendarList", &cals); s != http.StatusOK {
		t.Errorf("after the refusal: %d", s)
	}
}
