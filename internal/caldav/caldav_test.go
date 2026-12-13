package caldav_test

import (
	"context"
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
)

const (
	user     = "user@example.com"
	password = "app-password-for-tests"
)

// hosts sends each request to the server of its host.
type hosts map[string]*caldavtest.Server

func (h hosts) Do(req *http.Request) (*http.Response, error) {
	if s, ok := h[req.URL.Hostname()]; ok {
		return s.Do(req)
	}
	return nil, fmt.Errorf("no host %s", req.URL.Host)
}

func TestFindFollowsTheServerToTheAccountsCalendars(t *testing.T) {
	s := caldavtest.New("dav.example.com", user, password)
	for _, start := range []string{"dav.example.com", "https://dav.example.com/", "https://dav.example.com/user/"} {
		home, err := caldav.Find(context.Background(), caldav.Finding{Client: s, User: user, Password: password, Start: start})
		if err != nil || home != "https://dav.example.com/user/calendars/" {
			t.Errorf("from %s: %q, %v", start, home, err)
		}
	}
}

func TestFindAsksTheWellKnownAddressWhenTheServerDoesntSayAtItsRoot(t *testing.T) {
	s := caldavtest.New("dav.example.com", user, password)
	s.Handle("/", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "nothing here", http.StatusNotFound) })
	home, err := caldav.Find(context.Background(), caldav.Finding{Client: s, User: user, Password: password, Start: "dav.example.com"})
	if err != nil || home != "https://dav.example.com/user/calendars/" {
		t.Fatalf("%q, %v", home, err)
	}
	if !slices.Contains(s.Requests(), "PROPFIND /.well-known/caldav") {
		t.Errorf("asked %v", s.Requests())
	}
}

func TestFindLooksUpTheServerOfABareDomainFirst(t *testing.T) {
	s := caldavtest.New("caldav.example.net", user, password)
	lookup := func(_ context.Context, domain string) (string, error) {
		if domain != "example.net" {
			return "", nil
		}
		return "https://caldav.example.net/", nil
	}
	home, err := caldav.Find(context.Background(), caldav.Finding{Client: s, User: user, Password: password, Start: "example.net", Lookup: lookup})
	if err != nil || home != "https://caldav.example.net/user/calendars/" {
		t.Fatalf("%q, %v", home, err)
	}
}

// iCloud names a home on a host of its own for each account.
func TestFindKeepsAHomeOnAnotherHost(t *testing.T) {
	s := caldavtest.New("caldav.example.com", user, password)
	s.Handle("/user/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = w.Write([]byte(`<?xml version="1.0"?><multistatus xmlns="DAV:"><response><href>/user/</href><propstat>
			<prop><calendar-home-set xmlns="urn:ietf:params:xml:ns:caldav"><href xmlns="DAV:">https://p07-caldav.example.com:443/1234/calendars/</href></calendar-home-set></prop>
			<status>HTTP/1.1 200 OK</status></propstat></response></multistatus>`))
	})
	home, err := caldav.Find(context.Background(), caldav.Finding{Client: s, User: user, Password: password, Start: "https://caldav.example.com/"})
	if err != nil || home != "https://p07-caldav.example.com:443/1234/calendars/" {
		t.Fatalf("%q, %v", home, err)
	}
}

func TestFindFollowsARedirectOnlyWhereItMay(t *testing.T) {
	a := caldavtest.New("example.com", user, password)
	b := caldavtest.New("dav.example.com", user, password)
	a.Handle("/.well-known/caldav", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://dav.example.com/user/", http.StatusMovedPermanently)
	})
	a.Handle("/", func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "nothing here", http.StatusNotFound) })
	client := hosts{"example.com": a, "dav.example.com": b}

	_, err := caldav.Find(context.Background(), caldav.Finding{Client: client, User: user, Password: password, Start: "example.com"})
	if err == nil || !strings.Contains(err.Error(), "dav.example.com") {
		t.Fatalf("followed without leave: %v", err)
	}
	if len(b.Requests()) != 0 {
		t.Fatalf("the other host was asked: %v", b.Requests())
	}

	may := func(host string) bool { return host == "dav.example.com" }
	home, err := caldav.Find(context.Background(), caldav.Finding{Client: client, User: user, Password: password, Start: "example.com", May: may})
	if err != nil || home != "https://dav.example.com/user/calendars/" {
		t.Fatalf("%q, %v", home, err)
	}
}

func TestFindSaysAWrongPasswordIsOne(t *testing.T) {
	s := caldavtest.New("dav.example.com", user, password)
	_, err := caldav.Find(context.Background(), caldav.Finding{Client: s, User: user, Password: "wrong", Start: "dav.example.com"})
	if !errors.Is(err, caldav.ErrSignIn) {
		t.Fatalf("%v", err)
	}
}

func TestFindRefusesAnAddressThatIsntHTTPS(t *testing.T) {
	s := caldavtest.New("dav.example.com", user, password)
	for _, start := range []string{"http://dav.example.com/", "https://name:pw@dav.example.com/", ""} {
		if _, err := caldav.Find(context.Background(), caldav.Finding{Client: s, User: user, Password: password, Start: start}); err == nil {
			t.Errorf("%q was asked", start)
		}
	}
	if len(s.Requests()) != 0 {
		t.Errorf("asked %v", s.Requests())
	}
}

func TestReadGivesTheCalendarsThatHoldEventsAndTheirEvents(t *testing.T) {
	s := caldavtest.New("dav.example.com", user, password)
	s.AddCalendar("work", "Work", "#FF7F50FF", "VEVENT", "VTODO")
	s.AddCalendar("todo", "Reminders", "", "VTODO")
	s.AddCalendar("home", "", "")
	s.Put("work", "standup.ics", `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//EN
BEGIN:VEVENT
UID:standup@example.com
DTSTAMP:20261201T000000Z
DTSTART;TZID=Europe/London:20261207T093000
DTEND;TZID=Europe/London:20261207T094500
RRULE:FREQ=DAILY;BYDAY=MO,TU,WE,TH,FR
EXDATE;TZID=Europe/London:20261209T093000
SUMMARY:Stand-up
END:VEVENT
BEGIN:VEVENT
UID:standup@example.com
DTSTAMP:20261201T000000Z
RECURRENCE-ID;TZID=Europe/London:20261210T093000
DTSTART;TZID=Europe/London:20261210T110000
DTEND;TZID=Europe/London:20261210T111500
SUMMARY:Stand-up\, later
END:VEVENT
END:VCALENDAR`)
	s.Put("work", "lunch.ics", `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//EN
BEGIN:VEVENT
UID:lunch@example.com
DTSTAMP:20261201T000000Z
DTSTART:20261208T120000Z
DTEND:20261208T130000Z
SUMMARY:Lunch with Maya
LOCATION:Cafe
END:VEVENT
END:VCALENDAR`)
	s.Put("work", "long-ago.ics", `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//EN
BEGIN:VEVENT
UID:old@example.com
DTSTAMP:20261201T000000Z
DTSTART:20250101T120000Z
DTEND:20250101T130000Z
SUMMARY:Long ago
END:VEVENT
END:VCALENDAR`)
	s.Put("home", "holiday.ics", `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Test//EN
BEGIN:VEVENT
UID:holiday@example.com
DTSTAMP:20261201T000000Z
DTSTART;VALUE=DATE:20261211
DTEND;VALUE=DATE:20261213
SUMMARY:Away
END:VEVENT
END:VCALENDAR`)

	p, err := caldav.New(caldav.Config{Client: s, User: user, Password: password, Home: "https://dav.example.com/user/calendars/", Address: user})
	if err != nil {
		t.Fatal(err)
	}
	london, _ := time.LoadLocation("Europe/London")
	from := time.Date(2026, 12, 7, 0, 0, 0, 0, london)
	cals, events, err := p.Read(context.Background(), from, from.AddDate(0, 0, 7), london)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, c := range cals {
		names = append(names, fmt.Sprintf("%s %s %s %v", c.ID, c.Name, c.Colour, c.Primary))
	}
	want := []string{"/user/calendars/work/ Work #ff7f50 true", "/user/calendars/home/ home  false"}
	if !slices.Equal(names, want) {
		t.Errorf("calendars %q, want %q", names, want)
	}

	var got []string
	for _, e := range events {
		got = append(got, e.Start+" "+e.Summary+" "+e.ID)
	}
	want = []string{
		"2026-12-07T09:30:00Z Stand-up standup.ics_20261207T093000Z",
		"2026-12-08T09:30:00Z Stand-up standup.ics_20261208T093000Z",
		"2026-12-08T12:00:00Z Lunch with Maya lunch.ics",
		"2026-12-10T11:00:00Z Stand-up, later standup.ics_20261210T093000Z",
		"2026-12-11 Away holiday.ics",
		"2026-12-11T09:30:00Z Stand-up standup.ics_20261211T093000Z",
	}
	if !slices.Equal(got, want) {
		t.Errorf("events\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, e := range events {
		if strings.HasPrefix(e.ID, "standup") && (!e.Repeats || e.Series != "standup.ics") {
			t.Errorf("%s isn't a time of its series: %+v", e.ID, e)
		}
		if e.CalendarID == "" || !e.Organiser.Self {
			t.Errorf("%s: %+v", e.ID, e)
		}
	}
	if e := find(events, "holiday.ics"); e.End != "2026-12-13" || !e.AllDay {
		t.Errorf("a whole-day event: %+v", e)
	}
}

func find(events []calendar.Event, id string) calendar.Event {
	for _, e := range events {
		if e.ID == id {
			return e
		}
	}
	return calendar.Event{}
}

func TestReadSaysAWrongPasswordIsOne(t *testing.T) {
	s := caldavtest.New("dav.example.com", user, password)
	p, err := caldav.New(caldav.Config{Client: s, User: user, Password: "wrong", Home: "https://dav.example.com/user/calendars/"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.Read(context.Background(), time.Now(), time.Now().Add(time.Hour), time.UTC); !errors.Is(err, caldav.ErrSignIn) {
		t.Fatalf("%v", err)
	}
}

func TestNothingIsAskedWithoutAClient(t *testing.T) {
	if _, err := caldav.New(caldav.Config{Home: "https://dav.example.com/user/calendars/"}); err == nil {
		t.Error("a provider without a client")
	}
	if _, err := caldav.Find(context.Background(), caldav.Finding{Start: "dav.example.com"}); err == nil {
		t.Error("found without a client")
	}
}

func TestNewRefusesAHomeThatIsntHTTPS(t *testing.T) {
	for _, home := range []string{"http://dav.example.com/user/calendars/", "/user/calendars/", ""} {
		if _, err := caldav.New(caldav.Config{Client: caldavtest.New("dav.example.com", user, password), Home: home}); err == nil {
			t.Errorf("%q was taken", home)
		}
	}
}
