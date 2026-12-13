package door

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
)

func TestCalendarsReachOnlyTheServersOfCalendarsAdded(t *testing.T) {
	w := newWorld(t)
	address := "https://" + calendarServer + "/user/"
	var refused *Refused
	if _, err := get(w.door.Calendars(), address); !errors.As(err, &refused) {
		t.Fatalf("a server no calendar was added for gave %v", err)
	}
	w.door.CalendarServers(" CalDAV.Calendars.Example ")
	if body, err := get(w.door.Calendars(), address); err != nil || body != "hello from "+calendarServer {
		t.Fatalf("%q, %v", body, err)
	}
	for _, other := range []string{"https://" + calendarElsewhere + "/", "https://www.googleapis.com/", "https://" + calendarServer + ":8443/", "http://" + calendarServer + "/"} {
		if _, err := get(w.door.Calendars(), other); !errors.As(err, &refused) {
			t.Errorf("%s gave %v", other, err)
		}
	}
	// The other way out doesn't reach calendars either.
	if _, err := get(w.door.Client(), address); !errors.As(err, &refused) {
		t.Errorf("Client reached a calendar server: %v", err)
	}
	if dialed := w.contacted(); len(dialed) != 1 || !strings.EqualFold(dialed[0], calendarServer+":443") {
		t.Errorf("opened connections to %q", dialed)
	}
	w.door.CalendarServers()
	if _, err := get(w.door.Calendars(), address); !errors.As(err, &refused) {
		t.Errorf("a server of a calendar taken away gave %v", err)
	}
}

func TestCalendarsFollowNoRedirectThemselves(t *testing.T) {
	w := newWorld(t)
	w.door.CalendarServers(calendarServer, calendarElsewhere)
	req, err := http.NewRequest("PROPFIND", "https://"+calendarServer+"/hop?to=https://"+calendarElsewhere+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := w.door.Calendars().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "https://"+calendarElsewhere+"/" {
		t.Errorf("%s %q", resp.Status, resp.Header.Get("Location"))
	}
	if asked := w.arrived(); len(asked) != 1 {
		t.Errorf("%d requests arrived", len(asked))
	}
}

func TestSameDomainIsTheDomainSomeoneRegistered(t *testing.T) {
	for _, c := range []struct {
		a, b string
		same bool
	}{
		{"caldav.icloud.com", "p52-caldav.icloud.com", true},
		{"caldav.icloud.com", "ICLOUD.com.", true},
		{"cloud.example.co.uk", "dav.example.co.uk", true},
		{"cloud.example.co.uk", "other.co.uk", false},
		{"caldav.icloud.com", "icloud.com.evil.example", false},
		{"alice.github.io", "bob.github.io", false},
		{"caldav.fastmail.com", "caldav.fastmail.com", true},
		{"caldav.icloud.com", "", false},
		{"caldav.ícloud.com", "p52.ícloud.com", false},
	} {
		if got := SameDomain(c.a, c.b); got != c.same {
			t.Errorf("SameDomain(%q, %q) = %v, want %v", c.a, c.b, got, c.same)
		}
	}
}

type fakeResolver struct {
	srv  map[string][]*net.SRV
	txt  map[string][]string
	asks []string
}

func (f *fakeResolver) LookupSRV(_ context.Context, service, proto, name string) (string, []*net.SRV, error) {
	f.asks = append(f.asks, "SRV _"+service+"._"+proto+"."+name)
	if r, ok := f.srv[name]; ok {
		return "", r, nil
	}
	return "", nil, &net.DNSError{Err: "no such host", Name: name, IsNotFound: true}
}

func (f *fakeResolver) LookupTXT(_ context.Context, name string) ([]string, error) {
	f.asks = append(f.asks, "TXT "+name)
	return f.txt[name], nil
}

func TestCalDAVServerIsLookedUpByItsRecords(t *testing.T) {
	d := New()
	r := &fakeResolver{
		srv: map[string][]*net.SRV{
			"example.org":  {{Target: "dav.example.org.", Port: 443}},
			"example.net":  {{Target: "dav.example.net.", Port: 8443}},
			"none.example": {{Target: ".", Port: 0}},
		},
		txt: map[string][]string{"_caldavs._tcp.example.org": {"path=/remote.php/dav"}},
	}
	d.lookup = r
	for domain, want := range map[string]string{
		"example.org":     "https://dav.example.org/remote.php/dav",
		"example.net":     "https://dav.example.net:8443/",
		"none.example":    "",
		"missing.example": "",
	} {
		if got, err := d.CalDAVServer(context.Background(), domain); err != nil || got != want {
			t.Errorf("%s: %q, %v, want %q", domain, got, err, want)
		}
	}
	if _, err := d.CalDAVServer(context.Background(), "ëxample.org"); err == nil {
		t.Error("a name not in plain ASCII was looked up")
	}
}
