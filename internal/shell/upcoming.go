package shell

import (
	"slices"
	"time"
	"unicode/utf8"
)

// Event is a calendar event as the tray menu shows it.
type Event struct {
	Summary      string
	Starts, Ends time.Time
	AllDay       bool
}

// upcomingShown is how many events the tray menu shows at most.
const upcomingShown = 3

// Upcoming words the events coming up, for the tray menu: those on now, then those starting
// in the next day, soonest first, three at most. An event of a whole day is left out: it is no
// time to be somewhere.
func Upcoming(events []Event, now time.Time) []string {
	coming := slices.DeleteFunc(slices.Clone(events), func(e Event) bool {
		return e.AllDay || !e.Ends.After(now) || e.Starts.After(now.Add(24*time.Hour))
	})
	slices.SortStableFunc(coming, func(a, b Event) int { return a.Starts.Compare(b.Starts) })
	lines := []string{}
	for _, e := range coming[:min(len(coming), upcomingShown)] {
		lines = append(lines, when(e.Starts, now)+" · "+title(e.Summary))
	}
	return lines
}

func when(starts, now time.Time) string {
	switch {
	case !starts.After(now):
		return "Now"
	case sameDay(starts, now):
		return starts.Format("3:04 PM")
	default:
		return "Tomorrow " + starts.Format("3:04 PM")
	}
}

func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// title is an event's title as a menu line holds it: not too long.
func title(summary string) string {
	if summary == "" {
		return "(No title)"
	}
	if utf8.RuneCountInString(summary) <= 40 {
		return summary
	}
	return string([]rune(summary)[:39]) + "…"
}
