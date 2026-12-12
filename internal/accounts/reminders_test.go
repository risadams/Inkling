package accounts

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendar"
)

func TestRemindersComeFromTheKeptCalendars(t *testing.T) {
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

		// A week of reminders, worked out from the agenda the page is given.
		after, upTo := accounttest.Now, accounttest.Now.AddDate(0, 0, 7)
		agenda, err := s.Agenda(t.Context(), a.Name, after.Format(time.RFC3339), upTo.AddDate(0, 0, 28).Format(time.RFC3339))
		if err != nil {
			t.Fatal(err)
		}
		calendars := map[string]calendar.Calendar{}
		for _, c := range agenda.Calendars {
			calendars[c.ID] = c
		}
		type reminder struct {
			event string
			at    time.Time
		}
		var want []reminder
		own, theirs := 0, 0
		for _, e := range agenda.Events {
			starts, _ := calendar.Span(e, time.Local)
			if e.Response == "declined" {
				continue
			}
			for _, m := range calendar.RemindersOf(e, calendars[e.CalendarID]) {
				if at := starts.Add(-time.Duration(m) * time.Minute); at.After(after) && !at.After(upTo) {
					want = append(want, reminder{e.CalendarID + "/" + e.ID, at})
					if e.OwnReminders {
						own++
					} else {
						theirs++
					}
				}
			}
		}
		if own == 0 || theirs == 0 {
			t.Fatalf("in the week, %d reminders of events' own and %d of their calendars': the generator makes both", own, theirs)
		}

		due := Reminders(t.Context(), s, after, upTo)
		var got []reminder
		for _, d := range due {
			got = append(got, reminder{d.CalendarID + "/" + d.EventID, d.At})
			if d.Account != a.Name || d.Email != a.Email || d.Starts.Before(d.At) {
				t.Errorf("%+v", d)
			}
		}
		order := func(x, y reminder) int {
			if c := x.at.Compare(y.at); c != 0 {
				return c
			}
			if x.event < y.event {
				return -1
			}
			if x.event > y.event {
				return 1
			}
			return 0
		}
		slices.SortFunc(want, order)
		slices.SortFunc(got, order)
		if !slices.Equal(got, want) {
			t.Errorf("%d reminders, want %d", len(got), len(want))
		}
		// Nothing before after, and nothing asked of Google.
		asked := len(r.google.calendar.Requests())
		if none := Reminders(t.Context(), s, upTo, upTo); len(none) != 0 {
			t.Errorf("%d reminders in no time at all", len(none))
		}
		if len(r.google.calendar.Requests()) != asked {
			t.Error("Google was asked")
		}
	})
}

func TestUpcomingEventsComeFromTheKeptCalendars(t *testing.T) {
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

		// Three days on, worked out from the agenda the page is given.
		from, upTo := accounttest.Now, accounttest.Now.AddDate(0, 0, 3)
		agenda, err := s.Agenda(t.Context(), a.Name, from.Format(time.RFC3339), upTo.Format(time.RFC3339))
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		declined := 0
		for _, e := range agenda.Events {
			starts, ends := calendar.Span(e, time.Local)
			if !ends.After(from) || starts.After(upTo) {
				continue
			}
			if e.Response == "declined" || e.Status == "cancelled" {
				declined++
				continue
			}
			want = append(want, e.CalendarID+"/"+e.ID)
		}
		var got []string
		for _, d := range Upcoming(t.Context(), s, from, upTo) {
			if d.Account != a.Name || d.Email != a.Email || !d.At.Equal(d.Starts) {
				t.Errorf("%+v: not as an event of the account, at its start", d)
			}
			got = append(got, d.CalendarID+"/"+d.EventID)
		}
		slices.Sort(got)
		slices.Sort(want)
		if len(want) == 0 || !slices.Equal(got, want) {
			t.Errorf("upcoming %v, want %v (%d declined left out)", got, want, declined)
		}
	})
}
