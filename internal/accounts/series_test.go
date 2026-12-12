package accounts

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendar"
)

func TestChangingARepeatingEvent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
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
		mine, zone := "", ""
		k, _ := s.Agenda(t.Context(), a.Name, accounttest.Now.Format(time.RFC3339), accounttest.Now.AddDate(0, 0, 1).Format(time.RFC3339))
		for _, c := range k.Calendars {
			if c.Primary {
				mine, zone = c.ID, c.TimeZone
			}
		}
		day := accounttest.Now.UTC().Truncate(24*time.Hour).AddDate(0, 0, 1)
		at := func(d, h int) string {
			return day.AddDate(0, 0, d).Add(time.Duration(h) * time.Hour).Format(time.RFC3339)
		}
		times := func(summary string) []calendar.Event {
			t.Helper()
			k, err := s.Agenda(t.Context(), a.Name, day.Add(-time.Hour).Format(time.RFC3339), day.AddDate(0, 0, 20).Format(time.RFC3339))
			if err != nil {
				t.Fatal(err)
			}
			var out []calendar.Event
			for _, e := range k.Events {
				if e.Summary == summary {
					out = append(out, e)
				}
			}
			return out
		}
		hours := func(events []calendar.Event) []int {
			var h []int
			for _, e := range events {
				s, _ := time.Parse(time.RFC3339, e.Start)
				h = append(h, s.UTC().Hour())
			}
			return h
		}

		// Every day at nine, ten times.
		d := calendar.Draft{Summary: "Qx standup", Start: at(0, 9), End: day.Add(9*time.Hour + 15*time.Minute).Format(time.RFC3339), TimeZone: "UTC", Repeat: "RRULE:FREQ=DAILY;COUNT=10"}
		if _, err := s.CreateEvent(t.Context(), a.Name, mine, d); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		series := times("Qx standup")
		if len(series) != 10 {
			t.Fatalf("%d times", len(series))
		}

		// Every time, from the third: at ten, and called something else.
		third := series[2]
		change := calendar.Draft{Summary: "Qx stand-up", Start: at(2, 10), End: day.AddDate(0, 0, 2).Add(10*time.Hour + 30*time.Minute).Format(time.RFC3339), TimeZone: "UTC"}
		if _, err := s.UpdateEvents(t.Context(), a.Name, mine, third.ID, change, false); err != nil {
			t.Fatal(err)
		}
		all := times("Qx stand-up")
		if len(all) != 10 || len(times("Qx standup")) != 0 || slices.ContainsFunc(hours(all), func(h int) bool { return h != 10 }) {
			t.Fatalf("every time changed: %d times, at %v", len(all), hours(all))
		}
		if e, _ := time.Parse(time.RFC3339, all[0].End); e.Sub(day.Add(10*time.Hour)) != 30*time.Minute {
			t.Errorf("the first time ends at %s, not half an hour on", all[0].End)
		}

		// This and following, from the fifth: at eleven, a series of its own of the six left.
		fifth := all[4]
		change = calendar.Draft{Summary: "Qx late", Start: at(4, 11), End: day.AddDate(0, 0, 4).Add(11*time.Hour + 30*time.Minute).Format(time.RFC3339), TimeZone: "UTC"}
		made, err := s.UpdateEvents(t.Context(), a.Name, mine, fifth.ID, change, true)
		if err != nil {
			t.Fatal(err)
		}
		before, after := times("Qx stand-up"), times("Qx late")
		if len(before) != 4 || len(after) != 6 || after[0].Series != made.ID || slices.ContainsFunc(hours(after), func(h int) bool { return h != 11 }) {
			t.Fatalf("split into %d at %v and %d at %v", len(before), hours(before), len(after), hours(after))
		}

		// Deleted from the third of the new series on: two of it left.
		if err := s.DeleteFollowing(t.Context(), a.Name, mine, after[2].ID); err != nil {
			t.Fatal(err)
		}
		if n := len(times("Qx late")); n != 2 {
			t.Errorf("%d left after deleting the following", n)
		}
		// From the first time on: the whole series.
		if err := s.DeleteFollowing(t.Context(), a.Name, mine, before[0].ID); err != nil {
			t.Fatal(err)
		}
		if n := len(times("Qx stand-up")); n != 0 {
			t.Errorf("%d left after deleting from the first", n)
		}

		// A series on set days moves to another only with a way to repeat it. Its days are by
		// its own clock, here its calendar's.
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		y, m, dd := day.Date()
		local := func(d, h int) string { return time.Date(y, m, dd+d, h, 0, 0, 0, loc).Format(time.RFC3339) }
		code := func(d int) string {
			return strings.ToUpper(time.Date(y, m, dd+d, 12, 0, 0, 0, loc).Weekday().String()[:2])
		}
		weekly := calendar.Draft{Summary: "Qx review", Start: local(0, 14), End: local(0, 15), TimeZone: zone, Repeat: "RRULE:FREQ=WEEKLY;BYDAY=" + code(0)}
		if _, err := s.CreateEvent(t.Context(), a.Name, mine, weekly); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		reviews := times("Qx review")
		moved := calendar.Draft{Summary: "Qx review", Start: local(1, 14), End: local(1, 15), TimeZone: zone}
		if _, err := s.UpdateEvents(t.Context(), a.Name, mine, reviews[0].ID, moved, false); err == nil || !strings.Contains(err.Error(), "set days") {
			t.Errorf("moved off its days: %v", err)
		}
		moved.Repeat = "RRULE:FREQ=WEEKLY;BYDAY=" + code(1)
		if _, err := s.UpdateEvents(t.Context(), a.Name, mine, reviews[0].ID, moved, false); err != nil {
			t.Fatal(err)
		}
		got := times("Qx review")
		if len(got) != len(reviews) || got[0].Start != local(1, 14) {
			t.Errorf("moved a day on: %d times of %d, the first %s, want %s", len(got), len(reviews), got[0].Start, local(1, 14))
		}

		// Only a repeating event.
		once, err := s.CreateEvent(t.Context(), a.Name, mine, calendar.Draft{Summary: "Qx once", Start: at(3, 8), End: at(3, 9), TimeZone: "UTC"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.UpdateEvents(t.Context(), a.Name, mine, once.ID, change, false); err == nil {
			t.Error("changed every time of an event that happens once")
		}
		if err := s.DeleteFollowing(t.Context(), a.Name, mine, once.ID); err == nil {
			t.Error("deleted the following of an event that happens once")
		}
	})
}
