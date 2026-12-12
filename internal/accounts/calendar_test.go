package accounts

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/calendar"
	"github.com/risadams/inkling/internal/calendartest"
	"github.com/risadams/inkling/internal/store"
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

func TestJoiningACall(t *testing.T) {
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

		// An event of the account's with a call, and one without, both kept.
		from, to := accounttest.Now.AddDate(0, 0, -30), accounttest.Now.AddDate(0, 0, 90)
		agenda, err := s.Agenda(t.Context(), a.Name, from.Format(time.RFC3339), from.AddDate(0, 0, 100).Format(time.RFC3339))
		if err != nil {
			t.Fatal(err)
		}
		var call, none calendar.Event
		for _, e := range agenda.Events {
			if e.Meeting != "" && call.ID == "" {
				call = e
			}
			if e.Meeting == "" && none.ID == "" {
				none = e
			}
		}
		if call.ID == "" || none.ID == "" {
			t.Fatalf("the generated account has no event with a call, or none without, of %d", len(agenda.Events))
		}
		if err := s.Join(t.Context(), a.Name, call.CalendarID, call.ID); err != nil {
			t.Fatal(err)
		}
		if len(r.opened) != 1 || r.opened[0] != call.Meeting {
			t.Errorf("opened %v, want %s", r.opened, call.Meeting)
		}
		if err := s.Join(t.Context(), a.Name, call.CalendarID, "nothing"); err == nil || !strings.Contains(err.Error(), "isn't kept") {
			t.Errorf("an event not kept: %v", err)
		}
		for _, bad := range [][3]string{{a.Name, none.CalendarID, none.ID}, {a.Name, call.CalendarID, "nothing"}, {a.Name, "elsewhere", call.ID}, {"nobody", call.CalendarID, call.ID}} {
			if err := s.Join(t.Context(), bad[0], bad[1], bad[2]); err == nil {
				t.Errorf("joined %v", bad)
			}
		}

		// Calls that aren't plain https aren't opened, whatever Google said.
		db := s.syncs[a.Name].database()
		odd := store.Calendars{Calendars: agenda.Calendars[:1], From: from, To: to, Read: accounttest.Now}
		for i, m := range []string{"http://meet.example/abc", "javascript:alert(1)", "file:///C:/Windows/notepad.exe", "https://user:pass@meet.example/x", "ms-settings:"} {
			odd.Events = append(odd.Events, calendar.Event{ID: strconv.Itoa(i), CalendarID: agenda.Calendars[0].ID, Meeting: m, Start: call.Start, End: call.End})
		}
		if err := db.KeepCalendars(t.Context(), odd); err != nil {
			t.Fatal(err)
		}
		for _, e := range odd.Events {
			if err := s.Join(t.Context(), a.Name, e.CalendarID, e.ID); err == nil {
				t.Errorf("opened %s", e.Meeting)
			}
		}
		if len(r.opened) != 1 {
			t.Errorf("opened %v", r.opened)
		}
	})
}

func TestAnsweringFromTheCalendar(t *testing.T) {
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

		from := accounttest.Now.AddDate(0, 0, -30)
		window := [2]string{from.Format(time.RFC3339), from.AddDate(0, 0, 100).Format(time.RFC3339)}
		agenda, err := s.Agenda(t.Context(), a.Name, window[0], window[1])
		if err != nil {
			t.Fatal(err)
		}
		var invited, alone calendar.Event
		for _, e := range agenda.Events {
			if e.Response == "needsAction" && invited.ID == "" {
				invited = e
			}
			if len(e.Guests) == 0 && alone.ID == "" {
				alone = e
			}
		}
		if invited.ID == "" || alone.ID == "" {
			t.Fatal("no unanswered invitation, or no event of the account's own")
		}
		reads := len(r.google.calendar.Requests())
		if err := s.Respond(t.Context(), a.Name, invited.CalendarID, invited.ID, "accepted", false); err != nil {
			t.Fatal(err)
		}
		// Shown at once, before the calendars are read again.
		agenda, _ = s.Agenda(t.Context(), a.Name, window[0], window[1])
		i := slices.IndexFunc(agenda.Events, func(e calendar.Event) bool { return e.ID == invited.ID && e.CalendarID == invited.CalendarID })
		if i < 0 || agenda.Events[i].Response != "accepted" {
			t.Errorf("after answering, the event shows %+v", agenda.Events[i])
		}
		if r.google.calendar.Answers()[invited.ID] != "accepted" {
			t.Errorf("Google holds %v", r.google.calendar.Answers())
		}
		// And then read again, Google's answer kept.
		synctest.Wait()
		if lists := slices.ContainsFunc(r.google.calendar.Requests()[reads:], func(req string) bool { return strings.HasPrefix(req, "/users/me/calendarList") }); !lists {
			t.Error("the calendars weren't read again after answering")
		}
		agenda, _ = s.Agenda(t.Context(), a.Name, window[0], window[1])
		i = slices.IndexFunc(agenda.Events, func(e calendar.Event) bool { return e.ID == invited.ID && e.CalendarID == invited.CalendarID })
		if agenda.Events[i].Response != "accepted" {
			t.Errorf("read again, the event shows %+v", agenda.Events[i])
		}

		if err := s.Respond(t.Context(), a.Name, alone.CalendarID, alone.ID, "accepted", false); err == nil || !strings.Contains(err.Error(), "aren't invited") {
			t.Errorf("an event nobody is invited to: %v", err)
		}
		// Google refusing: nothing kept changes.
		r.google.calendar.Refuse(http.StatusInternalServerError)
		if err := s.Respond(t.Context(), a.Name, invited.CalendarID, invited.ID, "declined", false); err == nil {
			t.Error("Google refused, and the answer was taken")
		}
		agenda, _ = s.Agenda(t.Context(), a.Name, window[0], window[1])
		if agenda.Events[i].Response != "accepted" {
			t.Errorf("after Google refused: %+v", agenda.Events[i])
		}
	})
}

func TestAnsweringEveryTime(t *testing.T) {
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

		from := accounttest.Now.AddDate(0, 0, -30)
		window := [2]string{from.Format(time.RFC3339), from.AddDate(0, 0, 100).Format(time.RFC3339)}
		agenda, _ := s.Agenda(t.Context(), a.Name, window[0], window[1])
		// A repeating invitation kept more than once, and an event that doesn't repeat.
		times := map[string][]calendar.Event{}
		var single calendar.Event
		for _, e := range agenda.Events {
			if e.Series != "" && e.Response != "" {
				times[e.Series] = append(times[e.Series], e)
			}
			if e.Series == "" && single.ID == "" {
				single = e
			}
		}
		var series []calendar.Event
		for _, ts := range times {
			if len(ts) > len(series) {
				series = ts
			}
		}
		if len(series) < 3 || single.ID == "" {
			t.Fatalf("no invitation that repeats three times or more in the window (%d), or none that doesn't repeat", len(series))
		}
		answers := func() map[string]string {
			agenda, err := s.Agenda(t.Context(), a.Name, window[0], window[1])
			if err != nil {
				t.Fatal(err)
			}
			out := map[string]string{}
			for _, e := range agenda.Events {
				if e.Series == series[0].Series && e.CalendarID == series[0].CalendarID {
					out[e.ID] = e.Response
				}
			}
			return out
		}
		check := func(when string, want func(id string) string) {
			t.Helper()
			for id, got := range answers() {
				if got != want(id) {
					t.Errorf("%s: %s answered %q, want %q", when, id, got, want(id))
				}
			}
		}

		if err := s.Respond(t.Context(), a.Name, series[1].CalendarID, series[1].ID, "declined", true); err != nil {
			t.Fatal(err)
		}
		if got := r.google.calendar.Answers(); got[series[0].Series] != "declined" || len(got) != 1 {
			t.Errorf("Google holds %v, want the series declined", got)
		}
		every := func(string) string { return "declined" }
		check("at once", every)
		synctest.Wait()
		check("read again", every)

		// Then one time, differently: that time alone.
		if err := s.Respond(t.Context(), a.Name, series[2].CalendarID, series[2].ID, "accepted", false); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		check("one time answered", func(id string) string {
			if id == series[2].ID {
				return "accepted"
			}
			return "declined"
		})

		if err := s.Respond(t.Context(), a.Name, single.CalendarID, single.ID, "accepted", true); err == nil || !strings.Contains(err.Error(), "doesn't repeat") {
			t.Errorf("every time of an event that doesn't repeat: %v", err)
		}
	})
}

func TestMakingAnEventFromTheCalendar(t *testing.T) {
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
		agenda, _ := s.Agenda(t.Context(), a.Name, accounttest.Now.Format(time.RFC3339), accounttest.Now.AddDate(0, 0, 7).Format(time.RFC3339))
		var mine, theirs string
		for _, c := range agenda.Calendars {
			if c.Primary {
				mine = c.ID
			}
			if c.Access == "reader" {
				theirs = c.ID
			}
		}

		start := accounttest.Now.Add(48 * time.Hour).Truncate(time.Hour)
		d := calendar.Draft{Summary: "Dentist", Start: start.Format(time.RFC3339), End: start.Add(time.Hour).Format(time.RFC3339), TimeZone: "UTC"}
		made, err := s.CreateEvent(t.Context(), a.Name, mine, d)
		if err != nil {
			t.Fatal(err)
		}
		// Kept at once, before the calendars are read again; and still there after.
		shows := func() bool {
			agenda, _ := s.Agenda(t.Context(), a.Name, accounttest.Now.Format(time.RFC3339), accounttest.Now.AddDate(0, 0, 7).Format(time.RFC3339))
			return slices.ContainsFunc(agenda.Events, func(e calendar.Event) bool { return e.ID == made.ID && e.Summary == "Dentist" })
		}
		if !shows() {
			t.Error("the event made isn't shown at once")
		}
		synctest.Wait()
		if !shows() {
			t.Error("the event made isn't shown after reading the calendars again")
		}

		asked := len(r.google.calendar.Requests())
		for _, bad := range []struct{ cal string }{{theirs}, {"elsewhere"}} {
			if _, err := s.CreateEvent(t.Context(), a.Name, bad.cal, d); err == nil {
				t.Errorf("made in %q", bad.cal)
			}
		}
		d.End = start.Add(-time.Hour).Format(time.RFC3339)
		if _, err := s.CreateEvent(t.Context(), a.Name, mine, d); err == nil {
			t.Error("made an event that ends before it starts")
		}
		if n := len(r.google.calendar.Requests()); n != asked {
			t.Errorf("%d requests for events that can't be made", n-asked)
		}

		// From a line of plain language, as Google reads it, kept at once; never in a calendar
		// the user may only read.
		quick, err := s.QuickAdd(t.Context(), a.Name, mine, "Coffee with Sam")
		if err != nil || quick.Summary != "Coffee with Sam" {
			t.Fatalf("QuickAdd = %+v, %v", quick, err)
		}
		agenda, _ = s.Agenda(t.Context(), a.Name, accounttest.Now.Format(time.RFC3339), accounttest.Now.AddDate(0, 0, 7).Format(time.RFC3339))
		if !slices.ContainsFunc(agenda.Events, func(e calendar.Event) bool { return e.ID == quick.ID }) {
			t.Error("the event added in plain language isn't shown at once")
		}
		// Once the calendars read again after it, nothing more is asked of Google.
		synctest.Wait()
		asked = len(r.google.calendar.Requests())
		if _, err := s.QuickAdd(t.Context(), a.Name, theirs, "Coffee"); err == nil || len(r.google.calendar.Requests()) != asked {
			t.Errorf("added to a calendar that can only be read: %v", err)
		}
	})
}

func TestChangingAndDeletingFromTheCalendar(t *testing.T) {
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
		from, to := accounttest.Now.AddDate(0, 0, -20).Format(time.RFC3339), accounttest.Now.AddDate(0, 0, 60).Format(time.RFC3339)
		agenda, _ := s.Agenda(t.Context(), a.Name, from, to)
		var mine string
		for _, c := range agenda.Calendars {
			if c.Primary {
				mine = c.ID
			}
		}
		find := func(id string) (calendar.Event, bool) {
			agenda, _ := s.Agenda(t.Context(), a.Name, from, to)
			i := slices.IndexFunc(agenda.Events, func(e calendar.Event) bool { return e.ID == id })
			if i < 0 {
				return calendar.Event{}, false
			}
			return agenda.Events[i], true
		}

		start := accounttest.Now.Add(48 * time.Hour).Truncate(time.Hour)
		d := calendar.Draft{Summary: "Dentist", Start: start.Format(time.RFC3339), End: start.Add(time.Hour).Format(time.RFC3339), TimeZone: "UTC"}
		made, err := s.CreateEvent(t.Context(), a.Name, mine, d)
		if err != nil {
			t.Fatal(err)
		}
		d.Summary = "Dentist, later"
		d.Start, d.End = start.Add(3*time.Hour).Format(time.RFC3339), start.Add(4*time.Hour).Format(time.RFC3339)
		if _, err := s.UpdateEvent(t.Context(), a.Name, mine, made.ID, d); err != nil {
			t.Fatal(err)
		}
		for _, when := range []string{"at once", "after reading again"} {
			if e, ok := find(made.ID); !ok || e.Summary != "Dentist, later" || e.Start != d.Start {
				t.Errorf("%s: changed to %+v", when, e)
			}
			synctest.Wait()
		}
		before := len(r.google.calendar.Requests())
		if err := s.DeleteEvent(t.Context(), a.Name, mine, made.ID, true); err == nil || len(r.google.calendar.Requests()) != before {
			t.Errorf("deleted every time of an event that doesn't repeat: %v", err)
		}
		if err := s.DeleteEvent(t.Context(), a.Name, mine, made.ID, false); err != nil {
			t.Fatal(err)
		}
		if _, ok := find(made.ID); ok {
			t.Error("the event deleted is still shown")
		}

		// A series of the account's own: one time, then every time.
		agenda, _ = s.Agenda(t.Context(), a.Name, from, to)
		times := map[string][]calendar.Event{}
		var theirs calendar.Event
		for _, e := range agenda.Events {
			if e.Series != "" && e.Organiser.Self && e.CalendarID == mine {
				times[e.Series] = append(times[e.Series], e)
			}
			if !e.Organiser.Self && theirs.ID == "" {
				theirs = e
			}
		}
		var series []calendar.Event
		for _, ts := range times {
			if len(ts) > len(series) {
				series = ts
			}
		}
		if len(series) < 3 || theirs.ID == "" {
			t.Fatalf("no series of the account's own (%d), or no event of someone else's", len(series))
		}
		if err := s.DeleteEvent(t.Context(), a.Name, mine, series[0].ID, false); err != nil {
			t.Fatal(err)
		}
		if _, ok := find(series[0].ID); ok {
			t.Error("one time deleted is still shown")
		}
		if _, ok := find(series[1].ID); !ok {
			t.Error("deleting one time deleted another")
		}
		if err := s.DeleteEvent(t.Context(), a.Name, mine, series[1].ID, true); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		for _, e := range series {
			if _, ok := find(e.ID); ok {
				t.Errorf("%s still shown after deleting every time", e.ID)
			}
		}

		// Someone else's, which isn't the user's to change: Google isn't asked.
		asked := len(r.google.calendar.Requests())
		if _, err := s.UpdateEvent(t.Context(), a.Name, theirs.CalendarID, theirs.ID, d); err == nil {
			t.Error("changed someone else's event")
		}
		if err := s.DeleteEvent(t.Context(), a.Name, theirs.CalendarID, theirs.ID, false); err == nil {
			t.Error("deleted someone else's event")
		}
		if err := s.DeleteEvent(t.Context(), a.Name, mine, "nothing", false); err == nil || !strings.Contains(err.Error(), "isn't kept") {
			t.Errorf("deleted an event that isn't kept: %v", err)
		}
		if n := len(r.google.calendar.Requests()); n != asked {
			t.Errorf("%d requests for what isn't the user's", n-asked)
		}
	})
}

func TestRemindersAndRepeatsOfEventsMade(t *testing.T) {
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
		week := func() Agenda {
			k, err := s.Agenda(t.Context(), a.Name, accounttest.Now.Format(time.RFC3339), accounttest.Now.AddDate(0, 0, 7).Format(time.RFC3339))
			if err != nil {
				t.Fatal(err)
			}
			return k
		}
		mine := week().Calendars[0]
		if !mine.Primary || !slices.Equal(mine.Reminders, []int{10}) {
			t.Fatalf("the main calendar %+v reminds ten minutes before", mine)
		}
		start := accounttest.Now.Add(24 * time.Hour).Truncate(time.Hour)
		at := func(h int) string { return start.Add(time.Duration(h) * time.Hour).Format(time.RFC3339) }

		// Every day, three times, with its own reminders.
		d := calendar.Draft{Summary: "Stretch", Start: at(0), End: at(1), TimeZone: "UTC", Repeat: "RRULE:FREQ=DAILY;COUNT=3", OwnReminders: true, Reminders: []int{30, 5}}
		if _, err := s.CreateEvent(t.Context(), a.Name, mine.ID, d); err != nil {
			t.Fatal(err)
		}
		// Once, with none at all.
		quiet := calendar.Draft{Summary: "Quiet", Start: at(3), End: at(4), TimeZone: "UTC", OwnReminders: true}
		if _, err := s.CreateEvent(t.Context(), a.Name, mine.ID, quiet); err != nil {
			t.Fatal(err)
		}
		// Once, as the calendar reminds; then made to repeat weekly.
		plain := calendar.Draft{Summary: "Plain", Start: at(5), End: at(6), TimeZone: "UTC"}
		once, err := s.CreateEvent(t.Context(), a.Name, mine.ID, plain)
		if err != nil {
			t.Fatal(err)
		}
		synctest.Wait()

		reminds := func(summary string) (times int, each [][]int) {
			k := week()
			for _, e := range k.Events {
				if e.Summary == summary {
					times++
					each = append(each, calendar.RemindersOf(e, k.Calendars[0]))
				}
			}
			return times, each
		}
		if n, each := reminds("Stretch"); n != 3 || !slices.Equal(each[0], []int{30, 5}) || !slices.Equal(each[2], []int{30, 5}) {
			t.Errorf("Stretch happens %d times, reminding %v", n, each)
		}
		if n, each := reminds("Quiet"); n != 1 || len(each[0]) != 0 {
			t.Errorf("Quiet happens %d times, reminding %v", n, each)
		}
		if n, each := reminds("Plain"); n != 1 || !slices.Equal(each[0], []int{10}) {
			t.Errorf("Plain happens %d times, reminding %v", n, each)
		}

		plain.Repeat, plain.OwnReminders, plain.Reminders = "RRULE:FREQ=DAILY", true, []int{60}
		if _, err := s.UpdateEvent(t.Context(), a.Name, mine.ID, once.ID, plain); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if n, each := reminds("Plain"); n < 6 || !slices.Equal(each[n-1], []int{60}) {
			t.Errorf("made to repeat, Plain happens %d times in the week, reminding %v", n, each)
		}

		// One time of a series changes alone: a repeat given with it is ignored, not sent.
		k := week()
		i := slices.IndexFunc(k.Events, func(e calendar.Event) bool { return e.Summary == "Stretch" })
		one := k.Events[i]
		d.Repeat = "RRULE:FREQ=YEARLY"
		d.Summary = "Long stretch"
		if _, err := s.UpdateEvent(t.Context(), a.Name, mine.ID, one.ID, d); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if n, _ := reminds("Long stretch"); n != 1 {
			t.Errorf("%d times changed", n)
		}

		for _, bad := range []calendar.Draft{
			{Summary: "x", Start: at(0), End: at(1), TimeZone: "UTC", Repeat: "FREQ=DAILY"},
			{Summary: "x", Start: at(0), End: at(1), TimeZone: "UTC", Repeat: "RRULE:FREQ=HOURLY"},
			{Summary: "x", Start: at(0), End: at(1), TimeZone: "UTC", OwnReminders: true, Reminders: []int{1, 2, 3, 4, 5, 6}},
			{Summary: "x", Start: at(0), End: at(1), TimeZone: "UTC", OwnReminders: true, Reminders: []int{-1}},
		} {
			if _, err := s.CreateEvent(t.Context(), a.Name, mine.ID, bad); err == nil {
				t.Errorf("made %+v", bad)
			}
		}
	})
}
