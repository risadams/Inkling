package store

import (
	"strings"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/calendar"
	"github.com/risadams/inkling/internal/keychain"
)

func TestKeepingTheCalendars(t *testing.T) {
	s := openFor(t, t.TempDir(), "1", keychain.NewMemory(), Adiantum)
	ctx := t.Context()
	here := time.FixedZone("here", -8*3600) // well west of UTC, so whole days are read here
	if _, held, err := s.CalendarsBetween(ctx, time.Now(), time.Now().Add(time.Hour), here); err != nil || held {
		t.Fatalf("an empty store holds a window (%v)", err)
	}
	day := func(d int, h int) time.Time { return time.Date(2027, 1, d, h, 0, 0, 0, here) }
	at := func(t time.Time) string { return t.Format(time.RFC3339) }
	cals := []calendar.Calendar{{ID: "main", Name: "Mine", Primary: true, Shown: true}, {ID: "team", Name: "Team", Shown: true}}
	k := Calendars{
		Calendars: cals,
		Events: []calendar.Event{
			{ID: "late", CalendarID: "main", Summary: "Late", Start: at(day(5, 22)), End: at(day(6, 1))},
			{ID: "holiday", CalendarID: "team", Summary: "Holiday", AllDay: true, Start: "2027-01-05", End: "2027-01-06"},
			{ID: "both", CalendarID: "team", Summary: "Same time, team", Start: at(day(5, 9)), End: at(day(5, 10))},
			{ID: "both", CalendarID: "main", Summary: "Same time, mine", Start: at(day(5, 9)), End: at(day(5, 10))},
			{ID: "before", CalendarID: "main", Summary: "Before", Start: at(day(4, 9)), End: at(day(4, 10))},
			{ID: "next", CalendarID: "main", Summary: "Next day", AllDay: true, Start: "2027-01-06", End: "2027-01-07"},
		},
		From: day(1, 0), To: day(31, 0), Read: time.Date(2027, 1, 5, 12, 0, 0, 0, time.UTC),
	}
	if err := s.KeepCalendars(ctx, k); err != nil {
		t.Fatal(err)
	}
	got, held, err := s.CalendarsBetween(ctx, day(5, 0), day(6, 0), here)
	if err != nil || !held {
		t.Fatalf("held %v, %v", held, err)
	}
	var names []string
	for _, e := range got.Events {
		names = append(names, e.Summary)
	}
	// The 5th here: the holiday at midnight, the two at nine in the order of their calendars,
	// and the one going on past midnight. Not the 4th's, nor the next day's, though the next
	// day's starts before the 5th ends in UTC.
	if want := "Holiday|Same time, mine|Same time, team|Late"; strings.Join(names, "|") != want {
		t.Errorf("events %s, want %s", strings.Join(names, "|"), want)
	}
	if len(got.Calendars) != 2 || got.Calendars[0].ID != "main" || !got.Read.Equal(k.Read) || !got.From.Equal(k.From) || !got.To.Equal(k.To) {
		t.Errorf("kept %+v", got)
	}
	// An evening of the holiday, here, is after it ends in UTC: it is still on.
	if got, _, _ := s.CalendarsBetween(ctx, day(5, 20), day(5, 21), here); len(got.Events) != 1 || got.Events[0].ID != "holiday" {
		t.Errorf("the holiday's evening: %+v", got.Events)
	}
	if _, held, _ := s.CalendarsBetween(ctx, day(30, 0), day(31, 1), here); held {
		t.Error("a window past what is held is held")
	}

	// One event, by its calendar and ID.
	if e, ok, err := s.Event(ctx, "team", "both"); err != nil || !ok || e.Summary != "Same time, team" {
		t.Errorf("an event kept: %+v %v (%v)", e, ok, err)
	}
	if _, ok, err := s.Event(ctx, "main", "holiday"); err != nil || ok {
		t.Errorf("an event of another calendar: %v (%v)", ok, err)
	}

	// An answer kept: the event's, and the account's among its guests; no other event changed.
	k.Events[2].Guests = []calendar.Guest{{Person: calendar.Person{Email: "a@example.com"}, Response: "accepted"}, {Person: calendar.Person{Email: "me@example.com", Self: true}, Response: "needsAction"}}
	k.Events[2].Response = "needsAction"
	if err := s.KeepCalendars(ctx, k); err != nil {
		t.Fatal(err)
	}
	if err := s.SetResponse(ctx, "team", "both", "declined", false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetResponse(ctx, "team", "nothing", "declined", false); err != nil {
		t.Errorf("an event not kept: %v", err)
	}
	e, _, _ := s.Event(ctx, "team", "both")
	if e.Response != "declined" || e.Guests[1].Response != "declined" || e.Guests[0].Response != "accepted" {
		t.Errorf("answered: %+v", e)
	}
	if mine, _, _ := s.Event(ctx, "main", "both"); mine.Response != "" {
		t.Errorf("the same ID in another calendar was answered too: %+v", mine)
	}

	// Every time of a repeating event, and nothing else.
	weekly := func(id string, d int) calendar.Event {
		return calendar.Event{ID: id, CalendarID: "main", Series: "w", Repeats: true, Start: at(day(d, 8)), End: at(day(d, 9)), Response: "needsAction"}
	}
	k.Events = append(k.Events, weekly("w_1", 5), weekly("w_2", 12), calendar.Event{ID: "w", CalendarID: "team", Series: "", Start: at(day(6, 8)), End: at(day(6, 9)), Response: "needsAction"})
	if err := s.KeepCalendars(ctx, k); err != nil {
		t.Fatal(err)
	}
	if err := s.SetResponse(ctx, "main", "w", "tentative", true); err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct{ cal, id, response string }{{"main", "w_1", "tentative"}, {"main", "w_2", "tentative"}, {"team", "w", "needsAction"}, {"main", "late", ""}} {
		if e, _, _ := s.Event(ctx, want.cal, want.id); e.Response != want.response {
			t.Errorf("%s %s answered %q, want %q", want.cal, want.id, e.Response, want.response)
		}
	}

	// One event put: kept, and found by its time; again, changed; in a calendar not kept, not.
	put := calendar.Event{ID: "new", CalendarID: "team", Summary: "New", Start: at(day(7, 9)), End: at(day(7, 10))}
	if err := s.PutEvent(ctx, put); err != nil {
		t.Fatal(err)
	}
	put.Summary = "Renamed"
	if err := s.PutEvent(ctx, put); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := s.CalendarsBetween(ctx, day(7, 0), day(8, 0), here); len(got.Events) != 1 || got.Events[0].Summary != "Renamed" {
		t.Errorf("put: %+v", got.Events)
	}
	if err := s.PutEvent(ctx, calendar.Event{ID: "x", CalendarID: "elsewhere", Start: at(day(7, 9)), End: at(day(7, 10))}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.Event(ctx, "elsewhere", "x"); ok {
		t.Error("an event of a calendar that isn't kept was kept")
	}

	// Forgotten: one; then every time of the series, and only it.
	if err := s.DeleteEvent(ctx, "team", "new", false); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteEvent(ctx, "main", "w_1", false); err != nil {
		t.Fatal(err)
	}
	kept := func(cal, id string) bool { _, ok, _ := s.Event(ctx, cal, id); return ok }
	if kept("team", "new") || kept("main", "w_1") || !kept("main", "w_2") {
		t.Error("forgetting one event")
	}
	if err := s.DeleteEvent(ctx, "main", "w", true); err != nil {
		t.Fatal(err)
	}
	if kept("main", "w_2") || !kept("team", "w") || !kept("main", "late") {
		t.Error("forgetting a series: its times, and nothing else")
	}

	// Kept again, it is all replaced: a calendar gone, and its events with it.
	k.Calendars, k.Events = cals[:1], k.Events[:1]
	if err := s.KeepCalendars(ctx, k); err != nil {
		t.Fatal(err)
	}
	got, _, _ = s.CalendarsBetween(ctx, day(1, 0), day(31, 0), here)
	if len(got.Calendars) != 1 || len(got.Events) != 1 || got.Events[0].ID != "late" {
		t.Errorf("kept again: %+v", got)
	}
}

func TestSearchingTheKeptEvents(t *testing.T) {
	s := openFor(t, t.TempDir(), "1", keychain.NewMemory(), Adiantum)
	ctx := t.Context()
	day := func(d int, h int) time.Time { return time.Date(2027, 1, d, h, 0, 0, 0, time.UTC) }
	at := func(t time.Time) string { return t.Format(time.RFC3339) }
	weekly := func(id string, d int) calendar.Event {
		return calendar.Event{ID: id, CalendarID: "main", Summary: "Team standup", Repeats: true, Series: "standup", Start: at(day(d, 9)), End: at(day(d, 10))}
	}
	k := Calendars{
		Calendars: []calendar.Calendar{{ID: "main", Name: "Mine", Primary: true, Shown: true}},
		Events: []calendar.Event{
			{ID: "dentist", CalendarID: "main", Summary: "Dentist", Location: "Harbour Street", Start: at(day(20, 9)), End: at(day(20, 10))},
			{ID: "lunch", CalendarID: "main", Summary: "Lunch", Guests: []calendar.Guest{{Person: calendar.Person{Name: "Robin Example", Email: "robin@example.org"}}}, Start: at(day(12, 12)), End: at(day(12, 13))},
			{ID: "review", CalendarID: "main", Summary: "Plan review", Notes: "Bring the harbour drawings", Start: at(day(3, 15)), End: at(day(3, 16))},
			{ID: "retro", CalendarID: "main", Summary: "Retro", Organiser: calendar.Person{Email: "robin@example.org"}, Start: at(day(2, 15)), End: at(day(2, 16))},
			weekly("standup_1", 4), weekly("standup_2", 11), weekly("standup_3", 18),
			// Going on now: still to end, so it comes before those to come.
			{ID: "trip", CalendarID: "main", Summary: "Trip", Location: "The harbour", AllDay: true, Start: "2027-01-09", End: "2027-01-11"},
		},
		From: day(1, 0), To: day(31, 0), Read: day(1, 0),
	}
	if err := s.KeepCalendars(ctx, k); err != nil {
		t.Fatal(err)
	}
	now := day(10, 8)
	ids := func(words string, limit int) string {
		t.Helper()
		found, err := s.SearchEvents(ctx, words, now, limit)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range found {
			got = append(got, e.ID)
		}
		return strings.Join(got, " ")
	}
	for _, c := range []struct {
		words string
		limit int
		want  string
	}{
		// Place, notes and title, case ignored: still to end soonest first, then past latest first.
		{"HARBOUR", 50, "trip dentist review"},
		{"robin", 50, "lunch retro"},                 // a guest and an organiser, by name or address
		{"example.org lunch", 50, "lunch"},           // every word
		{"standup", 50, "standup_2"},                 // once, at its next time
		{"harbour", 2, "trip dentist"},               // at most the limit
		{"   ", 50, ""}, {"nothing like it", 50, ""}, // none
	} {
		if got := ids(c.words, c.limit); got != c.want {
			t.Errorf("SearchEvents(%q) = %q, want %q", c.words, got, c.want)
		}
	}
	// A series all past is found at its last time.
	if found, err := s.SearchEvents(ctx, "standup", day(25, 0), 50); err != nil || len(found) != 1 || found[0].ID != "standup_3" {
		t.Errorf("a past series: %v, %v", found, err)
	}
}
