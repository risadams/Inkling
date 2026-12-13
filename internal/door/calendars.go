package door

import (
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// The CalDAV servers of the accounts whose calendars the user added (ADR 0016) are reached
// here: over HTTPS on the usual port, as the hosts on the list are, and only those servers.

// CalendarServers sets the CalDAV servers that Calendars may reach: the hosts of the calendars
// the user has added, and no others. It replaces what was set before, so an account that is
// removed takes its servers with it. A name is matched exactly, without regard to case.
func (d *Door) CalendarServers(hosts ...string) {
	set := make([]string, 0, len(hosts))
	for _, h := range hosts {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" && !slices.Contains(set, h) {
			set = append(set, h)
		}
	}
	d.mu.Lock()
	d.calendarHosts = set
	d.mu.Unlock()
}

// Calendars returns a client for the CalDAV servers CalendarServers named, and nothing else.
// It is a Client in all but its list, and it follows no redirect: a CalDAV client follows
// them itself, as Go's client turns a PROPFIND into a GET on the way, and asks whether it may
// (SameDomain) before it follows one to another host.
func (d *Door) Calendars() *http.Client {
	return &http.Client{
		Transport:     gate{door: d, calendars: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// SameDomain reports whether two hosts are under the same domain that someone registered: a
// CalDAV server may send its client on to another host under its own, as iCloud does to one
// for each account, and to no host of anyone else's. A domain under which anyone can have a
// name, such as a hosting service's, is no one's: two hosts under it aren't counted the same.
func SameDomain(a, b string) bool {
	a, b = strings.ToLower(strings.TrimSuffix(a, ".")), strings.ToLower(strings.TrimSuffix(b, "."))
	if a == "" || b == "" || !plain(a) || !plain(b) {
		return false
	}
	if a == b {
		return true
	}
	da, err1 := publicsuffix.EffectiveTLDPlusOne(a)
	db, err2 := publicsuffix.EffectiveTLDPlusOne(b)
	return err1 == nil && err2 == nil && da == db
}

// CalDAVServer looks up where a domain's CalDAV server is, by its SRV record for CalDAV over
// TLS and the path its TXT record gives (RFC 6764), as an https address; "" when the domain
// has none.
func (d *Door) CalDAVServer(ctx context.Context, domain string) (string, error) {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" || !plain(domain) {
		return "", &Refused{domain, "its host is not written in plain ASCII, which is how a name in another script has to be given"}
	}
	lookup := d.lookup
	if lookup == nil {
		lookup = net.DefaultResolver
	}
	_, records, err := lookup.LookupSRV(ctx, "caldavs", "tcp", domain)
	var missing *net.DNSError
	if errors.As(err, &missing) && missing.IsNotFound || err == nil && len(records) == 0 {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	// The best record first; a target of "." says there is no service.
	best := records[0]
	target := strings.TrimSuffix(best.Target, ".")
	if target == "" {
		return "", nil
	}
	host := target
	if best.Port != 443 {
		host = net.JoinHostPort(target, strconv.Itoa(int(best.Port)))
	}
	path := "/"
	if texts, err := lookup.LookupTXT(ctx, "_caldavs._tcp."+domain); err == nil {
		for _, t := range texts {
			if p, ok := strings.CutPrefix(t, "path="); ok && strings.HasPrefix(p, "/") {
				path = p
				break
			}
		}
	}
	return "https://" + host + path, nil
}

// resolver looks names up, as net.Resolver does. The tests give a Door one of their own.
type resolver interface {
	LookupSRV(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
	LookupTXT(ctx context.Context, name string) ([]string, error)
}
