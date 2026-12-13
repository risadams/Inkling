package caldav_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-ical"

	"github.com/risadams/inkling/internal/caldav"
	"github.com/risadams/inkling/internal/caldavtest"
	"github.com/risadams/inkling/internal/calendar"
)

const home = "/user/calendars/work/"

// written is an object the server keeps, as iCalendar text with its lines unfolded.
func written(t *testing.T, s *caldavtest.Server, name string) string {
	t.Helper()
	cal := s.Object("work", name)
	if cal == nil {
		t.Fatalf("%s isn't on the server: %v", name, s.Objects("work"))
	}
	var b bytes.Buffer
	if err := ical.NewEncoder(&b).Encode(cal); err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(strings.ReplaceAll(b.String(), "\r\n ", ""), "\r\n", "\n")
}

func writer(t *testing.T, client caldav.Client) *caldav.Provider {
	t.Helper()
	p, err := caldav.New(caldav.Config{Client: client, User: user, Password: password, Home: "https://dav.example.com/user/calendars/", Address: user})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func workServer() *caldavtest.Server {
	s := caldavtest.New("dav.example.com", user, password)
	s.AddCalendar("work", "Work", "", "VEVENT")
	s.Put("work", "standup.ics", `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//EN
BEGIN:VTIMEZONE
TZID:Europe/London
BEGIN:STANDARD
DTSTART:19701025T020000
TZOFFSETFROM:+0100
TZOFFSETTO:+0000
RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU
END:STANDARD
BEGIN:DAYLIGHT
DTSTART:19700329T010000
TZOFFSETFROM:+0000
TZOFFSETTO:+0100
RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU
END:DAYLIGHT
END:VTIMEZONE
BEGIN:VEVENT
UID:standup@example.com
DTSTAMP:20261201T000000Z
SEQUENCE:2
DTSTART;TZID=Europe/London:20261207T093000
DTEND;TZID=Europe/London:20261207T094500
RRULE:FREQ=DAILY;BYDAY=MO,TU,WE,TH,FR
SUMMARY:Stand-up
ORGANIZER:mailto:boss@example.com
ATTENDEE;PARTSTAT=NEEDS-ACTION;RSVP=TRUE:mailto:user@example.com
ATTENDEE;PARTSTAT=ACCEPTED:mailto:boss@example.com
END:VEVENT
END:VCALENDAR`)
	return s
}

func read(t *testing.T, p *caldav.Provider) []calendar.Event {
	t.Helper()
	london, _ := time.LoadLocation("Europe/London")
	from := time.Date(2026, 12, 7, 0, 0, 0, 0, london)
	events, err := p.Events(context.Background(), home, from, from.AddDate(0, 0, 7), london)
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func TestCreateWritesAWholeEventInItsZone(t *testing.T) {
	s := workServer()
	p := writer(t, s)
	made, err := p.Create(context.Background(), home, calendar.Draft{
		Summary: "Planning", Location: "Room 2", Notes: "Bring the numbers",
		Start: "2026-12-08T14:00:00Z", End: "2026-12-08T15:00:00Z", TimeZone: "Europe/London",
		Guests: []string{"ann@example.com"}, Reminders: []int{10}, OwnReminders: true,
		Repeat: "RRULE:FREQ=WEEKLY;COUNT=3",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !made.Repeats || made.Series == "" || made.Series != made.ID || !strings.HasSuffix(made.ID, ".ics") || made.Summary != "Planning" || !made.Organiser.Self {
		t.Errorf("made %+v", made)
	}
	text := written(t, s, made.ID)
	for _, want := range []string{
		"PRODID:-//Inkling//Inkling//EN",
		"BEGIN:VTIMEZONE\nTZID:Europe/London",
		"DTSTART;TZID=Europe/London:20261208T140000",
		"DTEND;TZID=Europe/London:20261208T150000",
		"RRULE:FREQ=WEEKLY;COUNT=3",
		"ORGANIZER:mailto:user@example.com",
		"mailto:ann@example.com",
		"PARTSTAT=NEEDS-ACTION",
		"TRIGGER:-PT10M",
		"SEQUENCE:0",
		"LOCATION:Room 2",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the event written has no %q:\n%s", want, text)
		}
	}
	if strings.Index(text, "BEGIN:VTIMEZONE") > strings.Index(text, "BEGIN:VEVENT") {
		t.Errorf("the zone comes after the event:\n%s", text)
	}
	got := 0
	for _, e := range read(t, p) {
		if e.Series == made.ID {
			got++
		}
	}
	if got != 1 {
		t.Errorf("%d times of it in the week read, want 1", got)
	}

	// An event of whole days ends, always.
	day, err := p.Create(context.Background(), home, calendar.Draft{Summary: "Away", AllDay: true, Start: "2026-12-11", End: "2026-12-12"})
	if err != nil {
		t.Fatal(err)
	}
	if text := written(t, s, day.ID); !strings.Contains(text, "DTSTART;VALUE=DATE:20261211") || !strings.Contains(text, "DTEND;VALUE=DATE:20261212") {
		t.Errorf("a whole day written:\n%s", text)
	}
	if day.Repeats || !day.AllDay || day.Start != "2026-12-11" {
		t.Errorf("a whole day made: %+v", day)
	}
}

func TestCreateRefusesWhatOnlyGoogleHasAndACalendarOnlyRead(t *testing.T) {
	s := workServer()
	p := writer(t, s)
	for _, d := range []calendar.Draft{
		{Summary: "Call", Start: "2026-12-08T14:00:00Z", End: "2026-12-08T15:00:00Z", TimeZone: "UTC", Meeting: true},
		{Start: "2026-12-08T14:00:00Z", End: "2026-12-08T15:00:00Z", TimeZone: "UTC", Kind: calendar.FocusTime},
	} {
		if _, err := p.Create(context.Background(), home, d); !errors.Is(err, caldav.ErrGoogleOnly) {
			t.Errorf("%+v: %v", d, err)
		}
	}
	s.ReadOnly("work")
	cals, err := p.Calendars(context.Background())
	if err != nil || len(cals) != 1 || cals[0].Access != "reader" {
		t.Fatalf("%+v %v", cals, err)
	}
	if _, err := p.Create(context.Background(), home, calendar.Draft{Summary: "Tea", Start: "2026-12-08T14:00:00Z", End: "2026-12-08T15:00:00Z", TimeZone: "UTC"}); !errors.Is(err, caldav.ErrRefused) {
		t.Errorf("writing to a calendar only read: %v", err)
	}
	if got := s.Objects("work"); !slices.Equal(got, []string{"standup.ics"}) {
		t.Errorf("the calendar holds %v", got)
	}
}

func TestUpdateChangesOneTimeOrEveryTime(t *testing.T) {
	s := workServer()
	p := writer(t, s)
	ctx := context.Background()
	cals, _ := p.Calendars(ctx)
	if cals[0].Access != "owner" {
		t.Errorf("a calendar the account may write to: %+v", cals[0])
	}

	// One time, moved later, alone.
	one, err := p.Update(ctx, home, "standup.ics", "20261208T093000Z", calendar.Draft{Summary: "Stand-up, moved", Start: "2026-12-08T11:00:00Z", End: "2026-12-08T11:15:00Z", TimeZone: "Europe/London"})
	if err != nil {
		t.Fatal(err)
	}
	if one.ID != "standup.ics_20261208T093000Z" || one.Series != "standup.ics" || !one.Repeats || one.Start != "2026-12-08T11:00:00Z" {
		t.Errorf("changed %+v", one)
	}
	text := written(t, s, "standup.ics")
	if !strings.Contains(text, "RECURRENCE-ID;TZID=Europe/London:20261208T093000") || strings.Count(text, "RRULE:FREQ=DAILY") != 1 || !strings.Contains(text, "SEQUENCE:3") {
		t.Errorf("one time changed:\n%s", text)
	}
	var got []string
	for _, e := range read(t, p) {
		got = append(got, e.Start+" "+e.Summary)
	}
	if !slices.Contains(got, "2026-12-08T11:00:00Z Stand-up, moved") || slices.Contains(got, "2026-12-08T09:30:00Z Stand-up") || !slices.Contains(got, "2026-12-09T09:30:00Z Stand-up") {
		t.Errorf("read after one time changed: %q", got)
	}

	// Every time: renamed, going on repeating as it did, and the time changed alone kept.
	if _, err := p.Update(ctx, home, "standup.ics", "", calendar.Draft{Summary: "Daily", Start: "2026-12-07T09:30:00Z", End: "2026-12-07T09:45:00Z", TimeZone: "Europe/London"}); err != nil {
		t.Fatal(err)
	}
	got = nil
	for _, e := range read(t, p) {
		got = append(got, e.Start+" "+e.Summary)
	}
	if !slices.Contains(got, "2026-12-09T09:30:00Z Daily") || !slices.Contains(got, "2026-12-08T11:00:00Z Stand-up, moved") || len(got) != 5 {
		t.Errorf("read after every time changed: %q", got)
	}
}

// meddler changes an object on the server as it is about to be written, as someone else
// would.
type meddler struct{ s *caldavtest.Server }

func (m meddler) Do(req *http.Request) (*http.Response, error) {
	if req.Method == http.MethodPut || req.Method == http.MethodDelete {
		m.s.Put("work", "standup.ics", `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//EN
BEGIN:VEVENT
UID:standup@example.com
DTSTAMP:20261202T000000Z
DTSTART:20261207T093000Z
DTEND:20261207T094500Z
SUMMARY:Changed elsewhere
END:VEVENT
END:VCALENDAR`)
	}
	return m.s.Do(req)
}

func TestAWriteNeverGoesOverAChangeMadeElsewhere(t *testing.T) {
	s := workServer()
	p := writer(t, meddler{s})
	ctx := context.Background()
	// Answered first, while the account is still invited.
	if err := p.Respond(ctx, home, "standup.ics", "", "accepted", true); !errors.Is(err, caldav.ErrChanged) {
		t.Errorf("answering: %v", err)
	}
	if _, err := p.Update(ctx, home, "standup.ics", "", calendar.Draft{Summary: "Mine", Start: "2026-12-07T09:30:00Z", End: "2026-12-07T09:45:00Z", TimeZone: "UTC"}); !errors.Is(err, caldav.ErrChanged) {
		t.Errorf("changing: %v", err)
	}
	if err := p.Delete(ctx, home, "standup.ics", ""); !errors.Is(err, caldav.ErrChanged) {
		t.Errorf("deleting: %v", err)
	}
	if text := written(t, s, "standup.ics"); !strings.Contains(text, "Changed elsewhere") {
		t.Errorf("the change made elsewhere was written over:\n%s", text)
	}
}

func TestDeleteTakesOutOneTimeOrTheWhole(t *testing.T) {
	s := workServer()
	p := writer(t, s)
	ctx := context.Background()
	if _, err := p.Update(ctx, home, "standup.ics", "20261208T093000Z", calendar.Draft{Summary: "Moved", Start: "2026-12-08T11:00:00Z", End: "2026-12-08T11:15:00Z", TimeZone: "Europe/London"}); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"20261208T093000Z", "20261210T093000Z"} {
		if err := p.Delete(ctx, home, "standup.ics", key); err != nil {
			t.Fatal(err)
		}
	}
	text := written(t, s, "standup.ics")
	if strings.Contains(text, "RECURRENCE-ID") || !strings.Contains(text, "EXDATE;TZID=Europe/London:20261208T093000") || !strings.Contains(text, "EXDATE;TZID=Europe/London:20261210T093000") {
		t.Errorf("after taking two times out:\n%s", text)
	}
	var got []string
	for _, e := range read(t, p) {
		got = append(got, e.Start)
	}
	if !slices.Equal(got, []string{"2026-12-07T09:30:00Z", "2026-12-09T09:30:00Z", "2026-12-11T09:30:00Z"}) {
		t.Errorf("read after taking two times out: %q", got)
	}

	if err := p.Delete(ctx, home, "standup.ics", ""); err != nil {
		t.Fatal(err)
	}
	if got := s.Objects("work"); len(got) != 0 {
		t.Errorf("after deleting the whole: %v", got)
	}
	if err := p.Delete(ctx, home, "standup.ics", ""); !errors.Is(err, caldav.ErrGone) {
		t.Errorf("deleting it again: %v", err)
	}
}

func TestRespondAnswersAsTheAccount(t *testing.T) {
	s := workServer()
	p := writer(t, s)
	ctx := context.Background()

	// One time of it, declined: that time alone says so.
	if err := p.Respond(ctx, home, "standup.ics", "20261209T093000Z", "declined", false); err != nil {
		t.Fatal(err)
	}
	answers := map[string]string{}
	for _, e := range read(t, p) {
		answers[e.ID] = e.Response
	}
	if answers["standup.ics_20261209T093000Z"] != "declined" || answers["standup.ics_20261210T093000Z"] != "needsAction" {
		t.Errorf("after declining one time: %v", answers)
	}

	// Every time, accepted, the time declined too.
	if err := p.Respond(ctx, home, "standup.ics", "20261210T093000Z", "accepted", true); err != nil {
		t.Fatal(err)
	}
	for _, e := range read(t, p) {
		if e.Response != "accepted" {
			t.Errorf("after accepting every time, %s says %q", e.ID, e.Response)
		}
	}
	text := written(t, s, "standup.ics")
	if strings.Contains(text, "mailto:user@example.com") && strings.Contains(text, "RSVP=TRUE") || !strings.Contains(text, "SEQUENCE:2") {
		t.Errorf("the answer written:\n%s", text)
	}

	// An event the account isn't invited to has nothing to answer.
	made, err := p.Create(ctx, home, calendar.Draft{Summary: "Mine", Start: "2026-12-08T14:00:00Z", End: "2026-12-08T15:00:00Z", TimeZone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Respond(ctx, home, made.ID, "", "accepted", false); !errors.Is(err, calendar.ErrNotInvited) {
		t.Errorf("answering one's own event: %v", err)
	}
	if err := p.Respond(ctx, home, made.ID, "", "maybe", false); err == nil {
		t.Error("an answer that isn't one was taken")
	}
}

func TestEveryTimeMovesAsOneTimeDoes(t *testing.T) {
	s := workServer()
	p := writer(t, s)
	ctx := context.Background()
	if _, err := p.Update(ctx, home, "standup.ics", "20261210T093000Z", calendar.Draft{Summary: "Moved", Start: "2026-12-10T11:00:00Z", End: "2026-12-10T11:15:00Z", TimeZone: "Europe/London"}); err != nil {
		t.Fatal(err)
	}
	was := calendar.Event{ID: "standup.ics_20261208T093000Z", Start: "2026-12-08T09:30:00Z", End: "2026-12-08T09:45:00Z"}
	changed, err := p.UpdateEvery(ctx, home, "standup.ics", was, calendar.Draft{Summary: "Stand-up", Start: "2026-12-08T10:00:00Z", End: "2026-12-08T10:20:00Z", TimeZone: "Europe/London"})
	if err != nil {
		t.Fatal(err)
	}
	if changed.ID != "standup.ics" || changed.Start != "2026-12-07T10:00:00Z" || !changed.Repeats {
		t.Errorf("changed %+v", changed)
	}
	var got []string
	for _, e := range read(t, p) {
		got = append(got, e.Start+" "+e.End)
	}
	want := []string{"2026-12-07T10:00:00Z 2026-12-07T10:20:00Z", "2026-12-08T10:00:00Z 2026-12-08T10:20:00Z", "2026-12-09T10:00:00Z 2026-12-09T10:20:00Z", "2026-12-10T10:00:00Z 2026-12-10T10:20:00Z", "2026-12-11T10:00:00Z 2026-12-11T10:20:00Z"}
	if !slices.Equal(got, want) {
		t.Errorf("after moving every time:\n%q\nwant\n%q", got, want)
	}
	// A series on set days doesn't move to other days without a new way to repeat.
	if _, err := p.UpdateEvery(ctx, home, "standup.ics", calendar.Event{Start: "2026-12-08T10:00:00Z"}, calendar.Draft{Start: "2026-12-09T10:00:00Z", End: "2026-12-09T10:20:00Z", TimeZone: "Europe/London"}); err == nil || !strings.Contains(err.Error(), "set days") {
		t.Errorf("moving a series on set days by a day: %v", err)
	}
}

func TestASeriesEndsBeforeOneTimeOfIt(t *testing.T) {
	s := workServer()
	s.Put("work", "count.ics", `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//EN
BEGIN:VEVENT
UID:count@example.com
DTSTAMP:20261201T000000Z
DTSTART:20261207T150000Z
DTEND:20261207T160000Z
RRULE:FREQ=DAILY;COUNT=5
SUMMARY:Five times
END:VEVENT
END:VCALENDAR`)
	p := writer(t, s)
	ctx := context.Background()
	wed := calendar.Event{ID: "count.ics_20261209T150000Z", Start: "2026-12-09T15:00:00Z", End: "2026-12-09T16:00:00Z"}
	rest, first, err := p.Following(ctx, home, "count.ics", wed)
	if err != nil || first || rest != "RRULE:FREQ=DAILY;COUNT=3" {
		t.Errorf("from Wednesday: %q %v %v", rest, first, err)
	}
	if _, first, err := p.Following(ctx, home, "count.ics", calendar.Event{Start: "2026-12-07T15:00:00Z"}); err != nil || !first {
		t.Errorf("from the first: %v %v", first, err)
	}
	if err := p.EndBefore(ctx, home, "count.ics", wed); err != nil {
		t.Fatal(err)
	}
	if text := written(t, s, "count.ics"); !strings.Contains(text, "RRULE:FREQ=DAILY;UNTIL=20261209T145959Z") {
		t.Errorf("ended:\n%s", text)
	}
	n := 0
	for _, e := range read(t, p) {
		if e.Series == "count.ics" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d times left, want 2", n)
	}
}

func TestExportWritesTheCalendarWhole(t *testing.T) {
	s := workServer()
	p := writer(t, s)
	if _, err := p.Create(context.Background(), home, calendar.Draft{Summary: "Away", AllDay: true, Start: "2026-12-11", End: "2026-12-12"}); err != nil {
		t.Fatal(err)
	}
	file, n, err := p.Export(context.Background(), home, time.Now())
	if err != nil || n != 2 {
		t.Fatalf("%d events, %v", n, err)
	}
	if strings.Count(file, "BEGIN:VTIMEZONE") != 1 || !strings.Contains(file, "SUMMARY:Stand-up") || !strings.Contains(file, "SUMMARY:Away") {
		t.Errorf("exported:\n%s", file)
	}
}

func TestNoOneNewIsInvitedWhereTheServerDoesntSchedule(t *testing.T) {
	s := workServer()
	s.NoScheduling()
	p := writer(t, s)
	ctx := context.Background()
	d := calendar.Draft{Summary: "Tea", Start: "2026-12-08T14:00:00Z", End: "2026-12-08T15:00:00Z", TimeZone: "UTC"}
	if _, err := p.Create(ctx, home, calendar.Draft{Summary: d.Summary, Start: d.Start, End: d.End, TimeZone: d.TimeZone, Guests: []string{"ann@example.com"}}); !errors.Is(err, caldav.ErrNoScheduling) {
		t.Errorf("inviting someone: %v", err)
	}
	if _, err := p.Create(ctx, home, d); err != nil {
		t.Errorf("an event of one's own: %v", err)
	}
	// Those already invited stay; someone new isn't.
	keep := calendar.Draft{Summary: "Stand-up", Start: "2026-12-08T09:30:00Z", End: "2026-12-08T09:45:00Z", TimeZone: "Europe/London", Guests: []string{"boss@example.com", "USER@example.com"}}
	if _, err := p.Update(ctx, home, "standup.ics", "20261208T093000Z", keep); err != nil {
		t.Errorf("keeping the guests: %v", err)
	}
	keep.Guests = append(keep.Guests, "ann@example.com")
	if _, err := p.Update(ctx, home, "standup.ics", "20261209T093000Z", keep); !errors.Is(err, caldav.ErrNoScheduling) {
		t.Errorf("inviting someone new: %v", err)
	}
}
