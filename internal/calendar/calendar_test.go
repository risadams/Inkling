package calendar

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendartest"
)

// small asks for small pages, so that a few calendars and events take several: three
// calendars, and fifty events.
type small struct{ *calendartest.Calendar }

func (s small) Do(req *http.Request) (*http.Response, error) {
	q := req.URL.Query()
	if q.Has("maxResults") {
		size := "50"
		if strings.HasSuffix(req.URL.Path, "/calendarList") {
			size = "3"
		}
		q.Set("maxResults", size)
		req.URL.RawQuery = q.Encode()
	}
	return s.Calendar.Do(req)
}

func TestItReadsTheCalendars(t *testing.T) {
	a := accounttest.New(1, accounttest.Small)
	google := calendartest.New(a)
	p := New(small{google})
	ctx := context.Background()

	cals, err := p.Calendars(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cals) != len(a.Calendars) {
		t.Fatalf("%d calendars, want %d", len(cals), len(a.Calendars))
	}
	for i, c := range cals {
		want := a.Calendars[i]
		if c.ID != want.ID || c.Name != want.Name || c.Primary != want.Primary || c.Access != want.Access || c.TimeZone != want.TimeZone || !c.Shown || len(c.Colour) != 7 {
			t.Errorf("calendar %d: %+v, want %s %q", i, c, want.ID, want.Name)
		}
	}
	if !cals[0].Primary {
		t.Error("the main calendar isn't first")
	}

	// Two years of every calendar, in small pages, the holidays' ID and all.
	from, to := time.Now().AddDate(-1, 0, 0), time.Now().AddDate(1, 0, 0)
	whole := New(google) // in pages as big as Google gives
	seen, allDay, repeats, guests, answered := 0, 0, 0, 0, 0
	for _, c := range cals {
		events, err := p.Events(ctx, c.ID, from, to)
		if err != nil {
			t.Fatalf("%s: %v", c.ID, err)
		}
		if inOne, _ := whole.Events(ctx, c.ID, from, to); len(inOne) != len(events) {
			t.Errorf("%s: %d events in small pages, %d in one", c.ID, len(events), len(inOne))
		}
		for _, e := range events {
			seen++
			if e.CalendarID != c.ID || e.ID == "" || e.Summary == "" || e.Status == "cancelled" {
				t.Errorf("%+v", e)
			}
			if e.AllDay {
				allDay++
				if len(e.Start) != 10 || len(e.End) != 10 || e.End <= e.Start {
					t.Errorf("a day's event from %q to %q", e.Start, e.End)
				}
			} else {
				s, err1 := time.Parse(time.RFC3339, e.Start)
				f, err2 := time.Parse(time.RFC3339, e.End)
				if err1 != nil || err2 != nil || !f.After(s) {
					t.Errorf("an event from %q to %q", e.Start, e.End)
				}
			}
			if e.Repeats {
				repeats++
			}
			if len(e.Guests) > 0 {
				guests++
				me := slices.IndexFunc(e.Guests, func(g Guest) bool { return g.Self })
				if me < 0 || e.Response != e.Guests[me].Response || !strings.EqualFold(e.Guests[me].Email, a.Email) {
					t.Errorf("%s: the account among its guests %+v answered %q", e.ID, e.Guests, e.Response)
				}
				answered++
			}
			if e.Organiser.Self != strings.EqualFold(e.Organiser.Email, a.Email) {
				t.Errorf("%s: organiser %+v", e.ID, e.Organiser)
			}
		}
	}
	if seen == 0 || allDay == 0 || repeats == 0 || guests == 0 || answered == 0 {
		t.Errorf("%d events, %d of whole days, %d repeating, %d with guests: the generator makes each", seen, allDay, repeats, guests)
	}
	paged := 0
	for _, r := range google.Requests() {
		if strings.Contains(r, "pageToken=") {
			paged++
		}
	}
	if paged == 0 {
		t.Error("no page after the first was asked for")
	}
}

func TestItWaitsWhenGoogleSaysToSlowDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		google := calendartest.New(accounttest.New(1, accounttest.Small))
		p := New(google)
		ctx := context.Background()

		google.Refuse(http.StatusTooManyRequests, http.StatusForbidden)
		began := time.Now()
		if _, err := p.Calendars(ctx); err != nil {
			t.Fatal(err)
		}
		if waited := time.Since(began); waited != 3*time.Second {
			t.Errorf("waited %v, want 1s then 2s", waited)
		}

		google.Refuse(http.StatusTooManyRequests, http.StatusTooManyRequests, http.StatusTooManyRequests, http.StatusTooManyRequests)
		_, err := p.Calendars(ctx)
		var e *Error
		if !errors.As(err, &e) || e.Status != http.StatusTooManyRequests || e.Reason != "rateLimitExceeded" {
			t.Errorf("asked four times and refused each: %v", err)
		}

		// Other refusals aren't asked again.
		google.Refuse(http.StatusInternalServerError)
		n := len(google.Requests())
		if _, err := p.Calendars(ctx); err == nil || len(google.Requests()) != n+1 {
			t.Errorf("a refusal that isn't about slowing down: %v, after %d requests", err, len(google.Requests())-n)
		}
		if _, err := p.Events(ctx, "nobody", time.Now(), time.Now().Add(time.Hour)); !errors.As(err, &e) || e.Status != http.StatusNotFound {
			t.Errorf("a calendar that isn't there: %v", err)
		}
	})
}

// canned answers each path with what it is given.
type canned map[string]string

func (c canned) Do(req *http.Request) (*http.Response, error) {
	for prefix, body := range c {
		if strings.HasPrefix(strings.TrimPrefix(req.URL.String(), API), prefix) {
			status, body, _ := strings.Cut(body, " ")
			code, _ := strconv.Atoi(status)
			return &http.Response{StatusCode: code, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
		}
	}
	return nil, errors.New("no such address " + req.URL.String())
}

func TestWhatGoogleSaysLessOften(t *testing.T) {
	p := New(canned{
		"/users/me/calendarList": `200 {"items": [
			{"id": "team@example.com", "summary": "Team", "summaryOverride": "Our team", "selected": true},
			{"id": "gone@example.com", "summary": "Hidden", "hidden": true},
			{"id": "user@example.com", "summary": "user@example.com", "primary": true, "selected": true}]}`,
		"/calendars/user@example.com/events": `200 {"items": [
			{"id": "a", "status": "cancelled"},
			{"id": "b", "status": "confirmed", "summary": "Kept", "start": {"dateTime": "2027-01-04T09:00:00Z"}, "end": {"dateTime": "2027-01-04T10:00:00Z"}}]}`,
		"/calendars/locked@example.com/events": `403 {"error": {"code": 403, "message": "Forbidden", "errors": [{"reason": "forbidden"}]}}`,
	})
	ctx := context.Background()
	cals, err := p.Calendars(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cals) != 2 || cals[0].ID != "user@example.com" || cals[1].Name != "Our team" {
		t.Errorf("calendars %+v: hidden ones left out, the main one first, and the user's own names", cals)
	}
	events, err := p.Events(ctx, "user@example.com", time.Now(), time.Now().Add(time.Hour))
	if err != nil || len(events) != 1 || events[0].ID != "b" {
		t.Errorf("events %+v (%v): the cancelled left out", events, err)
	}
	// Refused for a reason other than how often it is asked: at once, without waiting.
	began := time.Now()
	_, err = p.Events(ctx, "locked@example.com", time.Now(), time.Now().Add(time.Hour))
	var e *Error
	if !errors.As(err, &e) || e.Status != http.StatusForbidden || e.Reason != "forbidden" || time.Since(began) > 500*time.Millisecond {
		t.Errorf("refused: %v, after %v", err, time.Since(began))
	}
}

func TestSpan(t *testing.T) {
	loc := time.FixedZone("here", -5*3600)
	s, e := Span(Event{AllDay: true, Start: "2027-01-04", End: "2027-01-06"}, loc)
	if !s.Equal(time.Date(2027, 1, 4, 0, 0, 0, 0, loc)) || !e.Equal(time.Date(2027, 1, 6, 0, 0, 0, 0, loc)) {
		t.Errorf("whole days %v to %v, want midnights here", s, e)
	}
	s, e = Span(Event{Start: "2027-01-04T09:00:00+01:00", End: "2027-01-04T10:30:00+01:00"}, loc)
	if !s.Equal(time.Date(2027, 1, 4, 8, 0, 0, 0, time.UTC)) || e.Sub(s) != 90*time.Minute {
		t.Errorf("timed %v to %v", s, e)
	}
}

func TestAnsweringAnInvitation(t *testing.T) {
	a := accounttest.New(1, accounttest.Small)
	google := calendartest.New(a)
	p := New(google)
	ctx := context.Background()
	from, to := time.Now().AddDate(0, -1, 0), time.Now().AddDate(0, 6, 0)

	// An invitation the account hasn't answered, one that repeats if there is one, and an event
	// of its own with nobody invited.
	var invited, alone Event
	for _, c := range a.Calendars {
		events, err := p.Events(ctx, c.ID, from, to)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range events {
			if e.Response == "needsAction" && len(e.Guests) > 1 && (invited.ID == "" || e.Repeats && !invited.Repeats) {
				invited = e
			}
			if len(e.Guests) == 0 && alone.ID == "" {
				alone = e
			}
		}
	}
	if invited.ID == "" || alone.ID == "" {
		t.Fatal("the generated account has no unanswered invitation, or no event of its own")
	}

	if err := p.Respond(ctx, invited.CalendarID, invited.ID, "tentative"); err != nil {
		t.Fatal(err)
	}
	if got := google.Answers(); got[invited.ID] != "tentative" || len(got) != 1 {
		t.Errorf("answers %v", got)
	}
	reqs := google.Requests()
	if last := reqs[len(reqs)-1]; !strings.Contains(last, "sendUpdates=all") {
		t.Errorf("the organiser isn't told: %s", last)
	}
	// Read again: the account's answer, and every other guest's as it was.
	events, _ := p.Events(ctx, invited.CalendarID, from, to)
	i := slices.IndexFunc(events, func(e Event) bool { return e.ID == invited.ID })
	if i < 0 || events[i].Response != "tentative" || len(events[i].Guests) != len(invited.Guests) {
		t.Fatalf("after answering: %+v", events[i])
	}
	for j, g := range events[i].Guests {
		if !g.Self && g != invited.Guests[j] {
			t.Errorf("guest %d was %+v, now %+v", j, invited.Guests[j], g)
		}
	}

	n := len(google.Requests())
	if err := p.Respond(ctx, invited.CalendarID, invited.ID, "maybe"); err == nil || len(google.Requests()) != n {
		t.Errorf("an answer that isn't one: %v, after %d requests", err, len(google.Requests())-n)
	}
	if err := p.Respond(ctx, alone.CalendarID, alone.ID, "accepted"); !errors.Is(err, ErrNotInvited) {
		t.Errorf("an event nobody is invited to: %v", err)
	}
	var e *Error
	if err := p.Respond(ctx, invited.CalendarID, "nothing", "accepted"); !errors.As(err, &e) || e.Status != http.StatusNotFound {
		t.Errorf("an event that isn't there: %v", err)
	}
}

// sent keeps what is sent, and answers each request with an event.
type sent struct {
	event  string
	bodies []string
}

func (s *sent) Do(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		b, _ := io.ReadAll(req.Body)
		s.bodies = append(s.bodies, req.Method+" "+string(b))
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(s.event))}, nil
}

func TestOnlyTheAccountsAnswerChanges(t *testing.T) {
	s := &sent{event: `{"id": "e", "attendees": [
		{"email": "boss@example.com", "organizer": true, "responseStatus": "accepted"},
		{"email": "user@example.com", "self": true, "responseStatus": "needsAction", "comment": "kept as it was"},
		{"email": "room@example.com", "resource": true, "responseStatus": "accepted"}]}`}
	if err := New(s).Respond(context.Background(), "c", "e", "declined"); err != nil {
		t.Fatal(err)
	}
	want := `PATCH {"attendees":[{"email":"boss@example.com","organizer":true,"responseStatus":"accepted"},` +
		`{"comment":"kept as it was","email":"user@example.com","responseStatus":"declined","self":true},` +
		`{"email":"room@example.com","resource":true,"responseStatus":"accepted"}]}`
	if len(s.bodies) != 2 || s.bodies[1] != want {
		t.Errorf("sent %q,\nwant %q", s.bodies, want)
	}
}

func TestMakingAnEvent(t *testing.T) {
	a := accounttest.New(1, accounttest.Small)
	google := calendartest.New(a)
	p := New(google)
	ctx := context.Background()
	main := a.Calendars[0].ID
	var readOnly string
	for _, c := range a.Calendars {
		if c.Access == "reader" {
			readOnly = c.ID
		}
	}

	e, err := p.Create(ctx, main, Draft{
		Summary: "Planning", Location: "Room 1", Notes: "Bring the figures",
		Start: "2027-03-01T10:00:00+01:00", End: "2027-03-01T11:30:00+01:00", TimeZone: "Europe/Paris",
		Guests: []string{"sam@example.com"}, Meeting: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	s, f := Span(e, time.UTC)
	if e.Summary != "Planning" || e.Location != "Room 1" || e.Notes != "Bring the figures" || !s.Equal(time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)) || f.Sub(s) != 90*time.Minute {
		t.Errorf("made %+v", e)
	}
	if !e.Organiser.Self || e.Response != "accepted" || len(e.Guests) != 2 || e.Guests[1].Email != "sam@example.com" || e.Guests[1].Response != "needsAction" {
		t.Errorf("guests %+v, organiser %+v", e.Guests, e.Organiser)
	}
	if !strings.HasPrefix(e.Meeting, "https://") {
		t.Errorf("no call made: %q", e.Meeting)
	}
	reqs := google.Requests()
	if last := reqs[len(reqs)-1]; !strings.Contains(last, "sendUpdates=all") {
		t.Errorf("the guests aren't told: %s", last)
	}

	// Whole days, nobody invited, no call.
	day, err := p.Create(ctx, main, Draft{Summary: "Away", AllDay: true, Start: "2027-03-02", End: "2027-03-04"})
	if err != nil || !day.AllDay || day.Start != "2027-03-02" || day.End != "2027-03-04" || len(day.Guests) != 0 || day.Meeting != "" {
		t.Errorf("made %+v (%v)", day, err)
	}
	if made := google.Made(main); len(made) != 2 {
		t.Errorf("Google holds %d made, want 2", len(made))
	}

	// What isn't sent: drafts that can't be events, and calendars the account can only read.
	n := len(google.Requests())
	for _, bad := range []Draft{
		{Summary: "x", Start: "2027-03-01T10:00:00Z", End: "2027-03-01T09:00:00Z", TimeZone: "UTC"},
		{Summary: "x", Start: "tomorrow", End: "2027-03-01T09:00:00Z", TimeZone: "UTC"},
		{Summary: "x", Start: "2027-03-01T10:00:00Z", End: "2027-03-01T11:00:00Z", TimeZone: "Nowhere/Else"},
		{Summary: "x", Start: "2027-03-01T10:00:00Z", End: "2027-03-01T11:00:00Z"},
		{Summary: "x", AllDay: true, Start: "2027-03-02", End: "2027-03-02"},
		{Summary: "x", Start: "2027-03-01T10:00:00Z", End: "2027-03-01T11:00:00Z", TimeZone: "UTC", Guests: []string{"sam"}},
		{Summary: "x", Start: "2027-03-01T10:00:00Z", End: "2027-03-01T11:00:00Z", TimeZone: "UTC", Guests: []string{"a@example.com, b@example.com"}},
	} {
		if _, err := p.Create(ctx, main, bad); err == nil {
			t.Errorf("made %+v", bad)
		}
	}
	if len(google.Requests()) != n {
		t.Errorf("%d requests for drafts that can't be events", len(google.Requests())-n)
	}
	if readOnly == "" {
		t.Fatal("no calendar the account can only read")
	}
	var refused *Error
	if _, err := p.Create(ctx, readOnly, Draft{Summary: "x", AllDay: true, Start: "2027-03-02", End: "2027-03-03"}); !errors.As(err, &refused) || refused.Status != http.StatusForbidden {
		t.Errorf("a calendar it can only read: %v", err)
	}
}
