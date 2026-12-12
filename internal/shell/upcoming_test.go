package shell

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTheTrayMenuShowsWhatIsComingUp(t *testing.T) {
	now := time.Date(2026, 12, 12, 13, 30, 0, 0, time.Local)
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, time.Local) }
	events := []Event{
		{Summary: "Review", Starts: at(13, 9, 0), Ends: at(13, 10, 0)},
		{Summary: "Lunch", Starts: at(12, 12, 0), Ends: at(12, 13, 0)}, // over
		{Summary: "Standup", Starts: at(12, 13, 0), Ends: at(12, 14, 0)},
		{Summary: "Holiday", Starts: at(12, 0, 0), Ends: at(13, 0, 0), AllDay: true},
		{Summary: "", Starts: at(12, 15, 45), Ends: at(12, 16, 0)},
		{Summary: "Next week", Starts: at(19, 9, 0), Ends: at(19, 10, 0)},
		{Summary: strings.Repeat("Long ", 12), Starts: at(13, 13, 0), Ends: at(13, 14, 0)}, // a day on, less a half hour
	}
	got := Upcoming(events, now)
	want := []string{"Now · Standup", "3:45 PM · (No title)", "Tomorrow 9:00 AM · Review"}
	if !slices.Equal(got, want) {
		t.Errorf("Upcoming = %q, want %q", got, want)
	}
	if got := Upcoming(events[6:], now); len(got) != 1 || !strings.HasSuffix(got[0], "…") || len([]rune(got[0])) > 60 {
		t.Errorf("a long title: %q", got)
	}
	if got := Upcoming(nil, now); got == nil || len(got) != 0 {
		t.Errorf("nothing coming: %#v", got)
	}

	s, window, _ := started()
	menu := s.TrayMenu(want)
	var labels []string
	for _, item := range menu {
		labels = append(labels, item.Label)
	}
	if w := []string{"Open Inkling", "", "Coming up", "Now · Standup", "3:45 PM · (No title)", "Tomorrow 9:00 AM · Review", "", "Quit Inkling"}; !slices.Equal(labels, w) {
		t.Fatalf("the tray menu reads %q, want %q", labels, w)
	}
	if !menu[2].Heading() || menu[2].Divider() || menu[1].Heading() {
		t.Error("Coming up isn't a heading, or a divider is")
	}
	menu[4].Do()
	if !slices.Equal(window.did, []string{"show"}) {
		t.Errorf("an event's line did %v, want Inkling shown", window.did)
	}
}
