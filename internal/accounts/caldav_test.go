package accounts

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/caldav"
	"github.com/risadams/inkling/internal/caldavtest"
	"github.com/risadams/inkling/internal/calendar"
	"github.com/risadams/inkling/internal/credentials"
	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/keychain"
)

// The CalDAV servers the tests' IMAP account has: the one its provider names, which sends
// Inkling on to the account's own, as iCloud does.
const (
	davFront = "caldav.example.org"
	davBack  = "p07-caldav.example.org"
)

// davDoor is the door's way to calendar servers, in the tests: it reaches the test's servers,
// only those the service said it may.
type davDoor struct{ m *mailServer }

func (d davDoor) Do(req *http.Request) (*http.Response, error) {
	d.m.mu.Lock()
	var allowed []string
	if n := len(d.m.davAllowed); n > 0 {
		allowed = d.m.davAllowed[n-1]
	}
	server := d.m.dav[req.URL.Hostname()]
	d.m.mu.Unlock()
	if !slices.Contains(allowed, req.URL.Hostname()) {
		return nil, &door.Refused{Host: req.URL.Hostname(), Why: "not allowed"}
	}
	if server == nil {
		return nil, fmt.Errorf("no host %s", req.URL.Host)
	}
	return server.Do(req)
}

func (m *mailServer) lastCalendarServers() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.davAllowed) == 0 {
		return nil
	}
	return m.davAllowed[len(m.davAllowed)-1]
}

// calendarServers starts the account's two servers, with one calendar holding an event today.
func (m *mailServer) calendarServers(today time.Time) {
	front := caldavtest.New(davFront, imapUser, imapPassword)
	front.Handle("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://"+davBack+caldavtest.Principal, http.StatusMovedPermanently)
	})
	back := caldavtest.New(davBack, imapUser, imapPassword)
	back.AddCalendar("home", "Home", "#1E90FFFF", "VEVENT")
	back.Put("home", "lunch.ics", `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Example//Test//EN
BEGIN:VEVENT
UID:lunch@example.org
DTSTAMP:20261201T000000Z
DTSTART:`+today.UTC().Add(12*time.Hour).Format("20060102T150405Z")+`
DTEND:`+today.UTC().Add(13*time.Hour).Format("20060102T150405Z")+`
SUMMARY:Lunch
END:VEVENT
END:VCALENDAR`)
	m.mu.Lock()
	m.dav = map[string]*caldavtest.Server{davFront: front, davBack: back}
	m.davLookedFor = map[string]string{"example.org": "https://" + davFront + "/"}
	m.mu.Unlock()
}

// kept waits, on real time, until an account keeps an agenda for today that says so.
func kept(t *testing.T, s *Service, name string, today time.Time, holds func(Agenda) bool) Agenda {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		got, err := s.Agenda(t.Context(), name, today.Format(time.RFC3339), today.AddDate(0, 0, 1).Format(time.RFC3339))
		if err == nil && got.Read != "" && holds(got) {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("the agenda: %+v %v", got, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestAddingAnIMAPAccountsCalendars(t *testing.T) {
	m := newMailServer(t)
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	m.calendarServers(today)
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := m.imapService(t, folder, keys)
	ctx := t.Context()
	a, err := s.AddIMAP(ctx, imapUser, imapPassword, imapServer, smtpServer, door.StartTLS)
	if err != nil {
		t.Fatal(err)
	}
	done(t, s, a.Name)

	// Without calendars added, it has none, and that is no failure.
	if got, err := s.Agenda(ctx, a.Name, today.Format(time.RFC3339), today.AddDate(0, 0, 1).Format(time.RFC3339)); err != nil || len(got.Calendars) != 0 || len(got.Events) != 0 {
		t.Errorf("before calendars are added: %+v %v", got, err)
	}
	if got := s.CalDAVStart(imapUser); got != "example.org" {
		t.Errorf("an address Inkling knows no provider of starts at %q", got)
	}
	if got := s.CalDAVStart("someone@icloud.com"); got != "https://caldav.icloud.com/" {
		t.Errorf("an iCloud address starts at %q", got)
	}

	// From its domain's records, through the server they name, to the account's own server.
	added, err := s.AddCalendars(ctx, a.Name, "")
	if err != nil {
		t.Fatal(err)
	}
	if added.CalDAV != davBack {
		t.Errorf("added %+v", added)
	}
	if got := m.lastCalendarServers(); !slices.Equal(got, []string{davBack, "example.org", davFront}) {
		t.Errorf("the door may reach the calendar servers %v", got)
	}
	got := kept(t, s, a.Name, today, func(g Agenda) bool { return len(g.Events) == 1 })
	if got.Calendars[0].Name != "Home" || got.Calendars[0].Colour != "#1e90ff" || got.Events[0].Summary != "Lunch" {
		t.Errorf("the agenda: %+v", got)
	}

	// They are changed there: a new event is written to the server, and kept at once.
	if got.Calendars[0].Access != "owner" {
		t.Errorf("a calendar the account may write to: %+v", got.Calendars[0])
	}
	made, err := s.CreateEvent(ctx, a.Name, got.Calendars[0].ID, calendar.Draft{Summary: "Tea", Start: today.Add(15 * time.Hour).Format(time.RFC3339), End: today.Add(16 * time.Hour).Format(time.RFC3339), TimeZone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	if names := m.dav[davBack].Objects("home"); len(names) != 2 || !slices.Contains(names, made.ID) {
		t.Errorf("the server holds %v, and Inkling made %q", names, made.ID)
	}
	if _, err := s.QuickAdd(ctx, a.Name, got.Calendars[0].ID, "Lunch on Friday"); err == nil || !strings.Contains(err.Error(), "only by Google") {
		t.Errorf("quick add over CalDAV: %v", err)
	}
	if err := s.DeleteEvent(ctx, a.Name, made.CalendarID, made.ID, false); err != nil {
		t.Fatal(err)
	}
	if names := m.dav[davBack].Objects("home"); len(names) != 1 {
		t.Errorf("after deleting, the server holds %v", names)
	}

	// At the next launch the door is told of its calendar servers too, and they are read.
	s.stop()
	again := m.imapService(t, folder, keys)
	if got := m.lastCalendarServers(); !slices.Equal(got, []string{davBack, "example.org", davFront}) {
		t.Errorf("at the next launch the door may reach %v", got)
	}
	m.dav[davBack].Put("home", "tea.ics", `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Example//Test//EN
BEGIN:VEVENT
UID:tea@example.org
DTSTAMP:20261201T000000Z
DTSTART:`+today.UTC().Add(15*time.Hour).Format("20060102T150405Z")+`
DTEND:`+today.UTC().Add(16*time.Hour).Format("20060102T150405Z")+`
SUMMARY:Tea
END:VEVENT
END:VCALENDAR`)
	kept(t, again, a.Name, today, func(g Agenda) bool { return len(g.Events) == 2 })

	// Forgotten, the calendars go, and the door is closed to their servers.
	forgot, err := again.ForgetCalendars(ctx, a.Name)
	if err != nil || forgot.CalDAV != "" {
		t.Fatalf("forgetting: %+v %v", forgot, err)
	}
	if got := m.lastCalendarServers(); len(got) != 0 {
		t.Errorf("after forgetting, the door may reach %v", got)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		got, err := again.Agenda(ctx, a.Name, today.Format(time.RFC3339), today.AddDate(0, 0, 1).Format(time.RFC3339))
		if err == nil && len(got.Events) == 0 && len(got.Calendars) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("after forgetting: %+v %v", got, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestCalendarsThatCantBeReachedArentAdded(t *testing.T) {
	m := newMailServer(t)
	now := time.Now()
	m.calendarServers(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local))
	s := m.imapService(t, t.TempDir(), keychain.NewMemory())
	ctx := t.Context()
	a, err := s.AddIMAP(ctx, imapUser, imapPassword, imapServer, smtpServer, door.StartTLS)
	if err != nil {
		t.Fatal(err)
	}
	done(t, s, a.Name)

	// A server that sends Inkling to someone else's.
	elsewhere := func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://caldav.example.net/user/", http.StatusFound)
	}
	m.mu.Lock()
	m.dav[davFront].Handle("/", elsewhere)
	m.dav[davFront].Handle("/.well-known/caldav", elsewhere)
	m.mu.Unlock()
	for start, says := range map[string]string{
		"https://" + davFront + "/": "couldn't be found",
		"http://" + davFront + "/":  "isn't the address of a calendar server",
		"caldav.exa mple.org":       "isn't the address of a calendar server",
	} {
		if _, err := s.AddCalendars(ctx, a.Name, start); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("from %s: %v, want it to say %q", start, err, says)
		}
		if got := m.lastCalendarServers(); len(got) != 0 {
			t.Errorf("after failing from %s, the door may reach %v", start, got)
		}
	}

	// A server that doesn't take the app password.
	m.mu.Lock()
	m.dav[davBack].Password = "another-fake-password"
	m.mu.Unlock()
	if _, err := s.AddCalendars(ctx, a.Name, "https://"+davBack+"/"); err == nil || !strings.Contains(err.Error(), "didn't accept") {
		t.Errorf("with a password the server doesn't take: %v", err)
	}
	if got := s.State().Accounts[0]; got.CalDAV != "" {
		t.Errorf("after failing, %+v", got)
	}
}

func TestCalendarsOverCalDAVAreReadOftenerWhileShown(t *testing.T) {
	s := New(Options{Folder: t.TempDir(), Keys: keychain.NewMemory()})
	if got := s.calDAVEvery(); got != 5*time.Minute {
		t.Errorf("with the calendar closed, every %v", got)
	}
	s.CalendarShown(true)
	if got := s.calDAVEvery(); got != time.Minute {
		t.Errorf("with the calendar open, every %v", got)
	}
	s.CalendarShown(false)
	if got := s.calDAVEvery(); got != 5*time.Minute {
		t.Errorf("with the calendar closed again, every %v", got)
	}
}

func TestAChangeMadeElsewhereHasTheCalendarsReadAgain(t *testing.T) {
	read := 0
	w := davWriter{changed: func() { read++ }}
	if err := w.said(fmt.Errorf("writing: %w", caldav.ErrChanged)); err == nil || !strings.Contains(err.Error(), "changed somewhere else") || read != 1 {
		t.Errorf("%v, read again %d times", err, read)
	}
	if err := w.said(caldav.ErrNoScheduling); err == nil || !strings.Contains(err.Error(), "doesn't send invitations") || read != 1 {
		t.Errorf("%v, read again %d times", err, read)
	}
}

func TestAnAccountOfCalendarsAlone(t *testing.T) {
	m := newMailServer(t)
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	m.calendarServers(today)
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := m.imapService(t, folder, keys)
	ctx := t.Context()

	for _, c := range []struct{ user, password, start, says string }{
		{"", imapPassword, "", "give the name"},
		{imapUser, "", "", "app password is empty"},
		{"someone", imapPassword, "", "give the calendar server's address"},
		{imapUser, "wrong-fake-password", "", "didn't accept"},
	} {
		if _, err := s.AddCalDAV(ctx, c.user, c.password, c.start); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	if got := m.lastCalendarServers(); len(got) != 0 {
		t.Errorf("after failing, the door may reach %v", got)
	}

	a, err := s.AddCalDAV(ctx, " "+imapUser+" ", imapPassword, "")
	if err != nil {
		t.Fatal(err)
	}
	if a.Kind != KindCalDAV || a.CalDAV != davBack || a.Email != imapUser || a.Stage != "done" {
		t.Errorf("added %+v", a)
	}
	if got := m.lastAllowed(); len(got) != 0 {
		t.Errorf("an account without mail lets the door reach the mail servers %v", got)
	}
	got := kept(t, s, a.Name, today, func(g Agenda) bool { return len(g.Events) == 1 })
	if got.Events[0].Summary != "Lunch" {
		t.Errorf("the agenda: %+v", got)
	}
	if _, err := s.CreateEvent(ctx, a.Name, got.Calendars[0].ID, calendar.Draft{Summary: "Tea", Start: today.Add(15 * time.Hour).Format(time.RFC3339), End: today.Add(16 * time.Hour).Format(time.RFC3339), TimeZone: "UTC"}); err != nil {
		t.Errorf("making an event: %v", err)
	}
	if _, err := s.ForgetCalendars(ctx, a.Name); err == nil {
		t.Error("an account of calendars alone forgot its calendars")
	}
	// Its address can't be added again as mail; its calendars can't come twice.
	if _, err := s.AddIMAP(ctx, imapUser, imapPassword, imapServer, smtpServer, door.StartTLS); err == nil {
		t.Error("its address was added again as mail")
	}

	// At the next launch it comes back, and the door is told of its servers.
	s.stop()
	again := m.imapService(t, folder, keys)
	if got := m.lastCalendarServers(); !slices.Equal(got, []string{davBack, "example.org", davFront}) {
		t.Errorf("at the next launch the door may reach %v", got)
	}
	kept(t, again, a.Name, today, func(g Agenda) bool { return len(g.Events) == 2 })

	// Removed, its password goes and the door is closed to its servers.
	if err := again.Remove(ctx, a.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := credentials.New(keys).Password(a.Name); !errors.Is(err, credentials.ErrNotFound) {
		t.Errorf("the password after removing: %v", err)
	}
	if got := m.lastCalendarServers(); len(got) != 0 {
		t.Errorf("after removing, the door may reach %v", got)
	}
}
