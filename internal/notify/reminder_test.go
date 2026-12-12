package notify

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRemindersShowOnceAndJoin(t *testing.T) {
	desktop := &fakeDesktop{allowed: true}
	var joined []string
	opened := 0
	r := NewReminders(desktop, func(account, calendarID, eventID string) error {
		joined = append(joined, account+"/"+calendarID+"/"+eventID)
		return nil
	}, func() { opened++ })

	now := time.Date(2026, time.December, 14, 8, 50, 0, 0, time.Local)
	call := Due{
		Account: "a1", Email: "user@example.com", CalendarID: "user@example.com", EventID: "e1", Summary: "Stand-up",
		Location: "Room 4", Meeting: "https://meet.example/abc", Starts: now.Add(10 * time.Minute), Ends: now.Add(25 * time.Minute), At: now,
	}
	plain := Due{Account: "a1", Email: "user@example.com", CalendarID: "user@example.com", EventID: "e2", Starts: now.Add(time.Hour), Ends: now.Add(2 * time.Hour), At: now}

	if err := r.Show([]Due{call, plain}, now); err != nil {
		t.Fatal(err)
	}
	if len(desktop.shown) != 2 {
		t.Fatalf("shown %v", desktop.shown)
	}
	first, second := desktop.shown[0], desktop.shown[1]
	if first.Kind != KindMeeting || first.Title != "Stand-up" || first.Body != "In 10 minutes · 09:00–09:15\nRoom 4\nuser@example.com" {
		t.Errorf("the call's reminder: %+v", first)
	}
	if second.Kind != KindEvent || second.Title != "(No title)" || !strings.HasPrefix(second.Body, "In 1 hour · 09:50–10:50") || first.ID == second.ID {
		t.Errorf("the other's: %+v", second)
	}
	if len(desktop.defined) != 1 || desktop.defined[0].ID != KindMeeting || desktop.defined[0].Buttons[0] != (Button{ButtonJoin, "Join"}) {
		t.Errorf("defined %+v", desktop.defined)
	}

	// Asked again, as the next look at the calendar will, nothing new shows.
	if err := r.Show([]Due{call, plain}, now.Add(20*time.Second)); err != nil || len(desktop.shown) != 2 {
		t.Errorf("shown again: %v, %v", desktop.shown, err)
	}
	// The same event's next reminder does.
	later := call
	later.At = call.Starts
	if err := r.Show([]Due{later}, later.At); err != nil || len(desktop.shown) != 3 || !strings.HasPrefix(desktop.shown[2].Body, "Now · ") {
		t.Errorf("the second reminder: %v, %v", desktop.shown, err)
	}

	// Join joins the call of the event it is for; the notification itself opens Inkling.
	if handled, err := r.Pressed(Press{ID: first.ID, Kind: KindMeeting, Button: ButtonJoin}); !handled || err != nil {
		t.Errorf("join: %v %v", handled, err)
	}
	if !slices.Equal(joined, []string{"a1/user@example.com/e1"}) {
		t.Errorf("joined %v", joined)
	}
	if handled, _ := r.Pressed(Press{ID: second.ID, Kind: KindEvent}); !handled || opened != 1 {
		t.Errorf("clicked: %v, opened %d", handled, opened)
	}
	// A press on some other notification isn't a reminder's.
	if handled, _ := r.Pressed(Press{ID: "mail-user@example.com"}); handled {
		t.Error("another notification's press was taken")
	}
}

func TestRemindersWaitWhenNotificationsAreOff(t *testing.T) {
	desktop := &fakeDesktop{allowed: false}
	r := NewReminders(desktop, nil, nil)
	now := time.Date(2026, time.December, 14, 8, 50, 0, 0, time.Local)
	d := Due{Account: "a1", EventID: "e1", Starts: now.Add(10 * time.Minute), Ends: now.Add(time.Hour), At: now}
	if err := r.Show([]Due{d}, now); err != nil || len(desktop.shown) != 0 {
		t.Errorf("shown while off: %v, %v", desktop.shown, err)
	}
	// Switched on again, one still due shows.
	desktop.allowed = true
	if err := r.Show([]Due{d}, now.Add(time.Minute)); err != nil || len(desktop.shown) != 1 {
		t.Errorf("after switching on: %v, %v", desktop.shown, err)
	}
}

func TestWhenAnEventIs(t *testing.T) {
	now := time.Date(2026, time.December, 14, 8, 50, 0, 0, time.Local)
	day := func(n int) time.Time { return time.Date(2026, time.December, 14+n, 0, 0, 0, 0, time.Local) }
	for _, c := range []struct {
		d    Due
		want string
	}{
		{Due{Starts: now.Add(time.Minute), Ends: now.Add(time.Hour)}, "In 1 minute · 08:51–09:50"},
		{Due{Starts: now.Add(-2 * time.Minute), Ends: now.Add(time.Hour)}, "Now · 08:48–09:50"},
		{Due{Starts: now.Add(3 * time.Hour), Ends: now.Add(4 * time.Hour)}, "In 3 hours · 11:50–12:50"},
		{Due{Starts: now.Add(90 * time.Minute), Ends: now.Add(2 * time.Hour)}, "Today · 10:20–10:50"},
		{Due{Starts: now.Add(26 * time.Hour), Ends: now.Add(27 * time.Hour)}, "Tomorrow · 10:50–11:50"},
		{Due{Starts: now.Add(74 * time.Hour), Ends: now.Add(75 * time.Hour)}, "Thursday 17 December · 10:50–11:50"},
		{Due{Starts: day(0), Ends: day(1), AllDay: true}, "Today, all day"},
		{Due{Starts: day(1), Ends: day(2), AllDay: true}, "Tomorrow, all day"},
		{Due{Starts: day(3), Ends: day(4), AllDay: true}, "Thursday 17 December, all day"},
	} {
		if got := soon(c.d, now); got != c.want {
			t.Errorf("%v: %q, want %q", c.d.Starts, got, c.want)
		}
	}
}
