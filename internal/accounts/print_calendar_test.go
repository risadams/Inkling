package accounts

import (
	"html"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
)

// The days printed are each day's events, from the calendars shown only, by when they start,
// their titles escaped.
func TestPrintingTheCalendar(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		frames := &framer{}
		r.frames = frames
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		synctest.Wait()

		loc, _ := time.LoadLocation("Europe/London")
		now := accounttest.Now.In(loc)
		from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		to := from.AddDate(0, 0, 7)
		agenda, err := s.Agenda(t.Context(), a.Name, from.Format(time.RFC3339), to.Format(time.RFC3339))
		if err != nil {
			t.Fatal(err)
		}
		if len(agenda.Calendars) < 2 {
			t.Fatal("the generated account has fewer than two calendars")
		}
		shown, unshown := agenda.Calendars[0], agenda.Calendars[1]
		var in, out []string
		for _, e := range agenda.Events {
			switch e.CalendarID {
			case shown.ID:
				in = append(in, e.Summary)
			case unshown.ID:
				out = append(out, e.Summary)
			}
		}
		if len(in) == 0 {
			t.Fatal("nothing in the shown calendar this week")
		}

		address, err := PrintableCalendar(t.Context(), s, "This week", from.Format(time.RFC3339), to.Format(time.RFC3339), "Europe/London", []Shown{{a.Name, shown.ID}})
		if err != nil {
			t.Fatal(err)
		}
		doc := frames.docs[address]
		if n := strings.Count(doc, "<h2"); n != 7 {
			t.Errorf("%d days printed, want 7", n)
		}
		for _, summary := range in {
			if !strings.Contains(doc, html.EscapeString(summary)) {
				t.Errorf("%q isn't printed", summary)
			}
		}
		for _, summary := range out {
			if !strings.Contains(strings.Join(in, "\n"), summary) && strings.Contains(doc, html.EscapeString(summary)) {
				t.Errorf("%q, of a calendar not shown, is printed", summary)
			}
		}
		if !strings.Contains(doc, "This week") || !strings.Contains(doc, from.Format("Monday 2 January 2006")) {
			t.Error("no title, or no first day")
		}

		// Too long a time, no zone, or no calendar: nothing printed.
		for _, bad := range []struct {
			from, to, zone string
			shown          []Shown
		}{
			{from.Format(time.RFC3339), from.AddDate(0, 3, 0).Format(time.RFC3339), "Europe/London", []Shown{{a.Name, shown.ID}}},
			{from.Format(time.RFC3339), to.Format(time.RFC3339), "", []Shown{{a.Name, shown.ID}}},
			{from.Format(time.RFC3339), to.Format(time.RFC3339), "Europe/London", nil},
		} {
			if _, err := PrintableCalendar(t.Context(), s, "x", bad.from, bad.to, bad.zone, bad.shown); err == nil {
				t.Errorf("printed %+v", bad)
			}
		}
	})
}
