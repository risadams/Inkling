package accounts

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendar"
	"github.com/risadams/inkling/internal/calendartest"
)

func TestTheAgenda(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		account := accounttest.New(1, accounttest.Small)
		// One calendar the user doesn't show: listed, and none of its events.
		unshown := account.Calendars[1]
		r.google.calendar.Unshow(unshown.ID)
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

		from, to := accounttest.Now.AddDate(0, 0, -7), accounttest.Now.AddDate(0, 0, 30)
		agenda, err := s.Agenda(t.Context(), a.Name, from.Format(time.RFC3339), to.Format(time.RFC3339))
		if err != nil {
			t.Fatal(err)
		}
		if len(agenda.Calendars) != len(account.Calendars) || agenda.Calendars[0].ID != account.Calendars[0].ID {
			t.Fatalf("calendars %+v", agenda.Calendars)
		}
		// Every time an event of any calendar happens in the window, once, by when they start.
		want := 0
		if agenda.Calendars[1].ID != unshown.ID || agenda.Calendars[1].Shown || !agenda.Calendars[0].Shown {
			t.Errorf("calendars %+v: the second unshown", agenda.Calendars)
		}
		for _, req := range r.google.calendar.Requests() {
			if strings.Contains(req, url.PathEscape(unshown.ID)) {
				t.Errorf("asked for the events of a calendar the user doesn't show: %s", req)
			}
		}
		for _, c := range account.Calendars {
			if c.ID == unshown.ID {
				continue
			}
			loc, _ := time.LoadLocation(c.TimeZone)
			for _, e := range c.Events {
				if e.Status == "cancelled" {
					continue
				}
				for _, start := range calendartest.Starts(e, loc, to) {
					end := start.Add(e.End.Sub(e.Start))
					if e.AllDay {
						y, m, d := start.Date()
						start = time.Date(y, m, d, 0, 0, 0, 0, loc)
						end = start.AddDate(0, 0, int(e.End.Sub(e.Start).Hours()/24+0.5))
					}
					if end.After(from) && start.Before(to) {
						want++
					}
				}
			}
		}
		if len(agenda.Events) != want || want == 0 {
			t.Errorf("%d events, want %d", len(agenda.Events), want)
		}
		calendars := map[string]bool{}
		for i, e := range agenda.Events {
			calendars[e.CalendarID] = true
			if i > 0 && begins(e).Before(begins(agenda.Events[i-1])) {
				t.Errorf("%s starts at %s, before %s at %s", e.ID, e.Start, agenda.Events[i-1].ID, agenda.Events[i-1].Start)
			}
		}
		if calendars[unshown.ID] || len(calendars) < 2 {
			t.Errorf("events from %d calendars: each calendar is read", len(calendars))
		}

		// Windows it won't read, without asking Google.
		asked := len(r.google.calendar.Requests())
		for _, w := range [][2]string{
			{to.Format(time.RFC3339), from.Format(time.RFC3339)},
			{"yesterday", to.Format(time.RFC3339)},
			{from.Format(time.RFC3339), from.AddDate(0, 0, 101).Format(time.RFC3339)},
		} {
			if _, err := s.Agenda(t.Context(), a.Name, w[0], w[1]); err == nil {
				t.Errorf("an agenda from %s to %s", w[0], w[1])
			}
		}
		if _, err := s.Agenda(t.Context(), "nobody", from.Format(time.RFC3339), to.Format(time.RFC3339)); err == nil {
			t.Error("an agenda of an account that isn't there")
		}
		if n := len(r.google.calendar.Requests()); n != asked {
			t.Errorf("%d requests for agendas that can't be", n-asked)
		}

		// Kept: read from the store, without asking Google, and said when it was read.
		if agenda.Read != accounttest.Now.UTC().Format(time.RFC3339) || agenda.Problem != "" {
			t.Errorf("read %q, problem %q", agenda.Read, agenda.Problem)
		}
		lists := func() int {
			n := 0
			for _, req := range r.google.calendar.Requests() {
				if strings.HasPrefix(req, "/users/me/calendarList") {
					n++
				}
			}
			return n
		}
		asked = len(r.google.calendar.Requests())
		if _, err := s.Agenda(t.Context(), a.Name, from.Format(time.RFC3339), to.Format(time.RFC3339)); err != nil || len(r.google.calendar.Requests()) != asked {
			t.Errorf("a kept window asked Google (%v)", err)
		}

		// Read again every ten minutes, and at once when the user asks.
		read := lists()
		time.Sleep(10*time.Minute + time.Second)
		settle(t, s)
		synctest.Wait()
		if lists() != read+1 {
			t.Errorf("%d reads in ten minutes, want 1", lists()-read)
		}
		if err := s.Refresh(a.Name); err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		synctest.Wait()
		if lists() != read+2 {
			t.Errorf("%d reads after asking, want 2", lists()-read)
		}

		// A read that fails: what was kept is still shown, saying why it's not new; tried again
		// sooner, and once one works, nothing more is said.
		r.google.calendar.Refuse(http.StatusInternalServerError)
		if err := s.Refresh(a.Name); err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		synctest.Wait()
		agenda, err = s.Agenda(t.Context(), a.Name, from.Format(time.RFC3339), to.Format(time.RFC3339))
		if err != nil || len(agenda.Events) != want || !strings.Contains(agenda.Problem, "500") {
			t.Errorf("after a failed read: %d events, problem %q (%v)", len(agenda.Events), agenda.Problem, err)
		}
		time.Sleep(30*time.Second + time.Second)
		settle(t, s)
		synctest.Wait()
		if agenda, _ = s.Agenda(t.Context(), a.Name, from.Format(time.RFC3339), to.Format(time.RFC3339)); agenda.Problem != "" {
			t.Errorf("after reading again: problem %q", agenda.Problem)
		}

		// A window that isn't kept is asked of Google; refusing, the agenda says so.
		later := accounttest.Now.AddDate(0, 0, 200)
		r.google.calendar.Refuse(0, http.StatusInternalServerError)
		_, err = s.Agenda(t.Context(), a.Name, later.Format(time.RFC3339), later.AddDate(0, 0, 7).Format(time.RFC3339))
		if err == nil || !strings.Contains(err.Error(), "500") {
			t.Errorf("Google refusing: %v", err)
		}
		agenda, err = s.Agenda(t.Context(), a.Name, later.Format(time.RFC3339), later.AddDate(0, 0, 7).Format(time.RFC3339))
		if err != nil || agenda.Read != "" {
			t.Errorf("a window not kept: read %q (%v)", agenda.Read, err)
		}
	})
}

// begins is when an event starts, read here as the user reads it: an event of whole days at
// midnight here.
func begins(e calendar.Event) time.Time {
	if e.AllDay {
		y, _ := strconv.Atoi(e.Start[:4])
		m, _ := strconv.Atoi(e.Start[5:7])
		d, _ := strconv.Atoi(e.Start[8:10])
		return time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.Local)
	}
	t, _ := time.Parse(time.RFC3339, e.Start)
	return t
}
