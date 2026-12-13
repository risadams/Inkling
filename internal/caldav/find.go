package caldav

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Finding a server's calendars (RFC 6764 and RFC 4791 §6.2): from where the server starts, to
// the principal that is the account, to the home its calendars are in. go-webdav keeps only the
// path of what it finds, and iCloud's home is on another host, so this asks itself.

// Finding is what Find starts from.
type Finding struct {
	Client   Client
	User     string
	Password string
	// Start is where to begin: the address a provider's users are given (https://caldav.icloud.com),
	// a server's (https://cloud.example.com/remote.php/dav), or just its host. A bare host is
	// asked at /.well-known/caldav, after Lookup if there is one.
	Start string
	// Lookup gives where a domain's CalDAV server is, by its SRV record, if it has one: "" for
	// none. Leave it nil not to look.
	Lookup func(ctx context.Context, domain string) (string, error)
	// May says whether a redirect may be followed to a host; nil follows none. The address and
	// password go to every host followed to.
	May func(host string) bool
}

// The most redirects followed from one address.
const mostRedirects = 5

// Find follows from where a server starts to the home of the account's calendars, and gives it
// as a whole https address, for Config.Home.
func Find(ctx context.Context, f Finding) (string, error) {
	if f.Client == nil {
		return "", errNoClient
	}
	start := strings.TrimSpace(f.Start)
	if start == "" {
		return "", errors.New("caldav: there is nowhere to start from")
	}
	if !strings.Contains(start, "://") {
		start = "https://" + start
	}
	u, err := url.Parse(start)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", fmt.Errorf("caldav: %q is not an https address", f.Start)
	}
	var tries []*url.URL
	bare := u.Path == "" || u.Path == "/"
	if bare && f.Lookup != nil && u.Port() == "" {
		if found, err := f.Lookup(ctx, u.Hostname()); err == nil && found != "" {
			if v, err := url.Parse(found); err == nil && v.Scheme == "https" {
				tries = append(tries, v)
			}
		}
	}
	tries = append(tries, u)
	if bare {
		tries = append(tries, u.ResolveReference(&url.URL{Path: "/.well-known/caldav"}))
	}
	signed := signedIn{client: f.Client, user: f.User, password: f.Password}
	var last error
	for _, at := range tries {
		home, err := homeFrom(ctx, signed, at, f.May)
		if err == nil {
			return home.String(), nil
		}
		if errors.Is(err, ErrSignIn) || ctx.Err() != nil {
			return "", err
		}
		last = err
	}
	return "", last
}

// homeFrom asks one address for the home of the account's calendars: there, if it is the
// principal, or at the principal it names.
func homeFrom(ctx context.Context, c signedIn, at *url.URL, may func(string) bool) (*url.URL, error) {
	for range 3 {
		found, where, err := ask(ctx, c, at, may)
		if err != nil {
			return nil, err
		}
		if found.home != nil {
			return found.home, nil
		}
		if found.principal == nil || found.principal.String() == where.String() {
			return nil, fmt.Errorf("caldav: %s names no calendars", where.Host)
		}
		at = found.principal
	}
	return nil, errors.New("caldav: the server's principals lead round in a circle")
}

// answer is what a server said of one address: the principal that is the account, and the
// home of its calendars, as whole addresses, either of them nil when it didn't say.
type answer struct {
	principal, home *url.URL
}

// The properties asked for, at every step.
const finding = `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">
  <d:prop><d:current-user-principal/><c:calendar-home-set/></d:prop>
</d:propfind>`

// ask asks one address for the principal and the home, following its redirects where may
// allows, and says where it was answered.
func ask(ctx context.Context, c signedIn, at *url.URL, may func(string) bool) (answer, *url.URL, error) {
	for range mostRedirects + 1 {
		req, err := http.NewRequestWithContext(ctx, "PROPFIND", at.String(), strings.NewReader(finding))
		if err != nil {
			return answer{}, nil, err
		}
		req.Header.Set("Content-Type", "application/xml; charset=utf-8")
		req.Header.Set("Depth", "0")
		resp, err := c.Do(req)
		if err != nil {
			return answer{}, nil, err
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if err != nil {
			return answer{}, nil, err
		}
		switch {
		case resp.StatusCode >= 300 && resp.StatusCode < 400:
			next, err := at.Parse(resp.Header.Get("Location"))
			if err != nil || next.Scheme != "https" || next.User != nil {
				return answer{}, nil, fmt.Errorf("caldav: %s sends Inkling to an address it won't follow", at.Host)
			}
			if !strings.EqualFold(next.Host, at.Host) && (may == nil || !may(next.Hostname())) {
				return answer{}, nil, fmt.Errorf("caldav: %s sends Inkling on to %s, which isn't its own", at.Host, next.Host)
			}
			at = next
			continue
		case resp.StatusCode != http.StatusMultiStatus:
			return answer{}, nil, fmt.Errorf("caldav: %s answered %s", at.Host, resp.Status)
		}
		found, err := read(body, at)
		return found, at, err
	}
	return answer{}, nil, fmt.Errorf("caldav: %s sends Inkling on too many times", at.Host)
}

// multistatus is a server's answer to PROPFIND, as far as finding needs it.
type multistatus struct {
	Responses []struct {
		Propstats []struct {
			Status string `xml:"status"`
			Prop   struct {
				Principal hrefs `xml:"current-user-principal"`
				Home      hrefs `xml:"calendar-home-set"`
			} `xml:"prop"`
		} `xml:"propstat"`
	} `xml:"response"`
}

type hrefs struct {
	Href []string `xml:"href"`
}

// read reads an answer, its addresses taken as relative to where it was asked.
func read(body []byte, at *url.URL) (answer, error) {
	var ms multistatus
	if err := xml.Unmarshal(body, &ms); err != nil {
		return answer{}, fmt.Errorf("caldav: %s's answer can't be read: %w", at.Host, err)
	}
	var found answer
	for _, r := range ms.Responses {
		for _, ps := range r.Propstats {
			if ps.Status != "" && !strings.Contains(ps.Status, " 200") {
				continue
			}
			if p := first(ps.Prop.Principal, at); p != nil && found.principal == nil {
				found.principal = p
			}
			if h := first(ps.Prop.Home, at); h != nil && found.home == nil {
				found.home = h
			}
		}
	}
	return found, nil
}

// first is the first address of a property, made whole, if it is an https one.
func first(h hrefs, at *url.URL) *url.URL {
	for _, s := range h.Href {
		if u, err := at.Parse(strings.TrimSpace(s)); err == nil && u.Scheme == "https" && u.Host != "" {
			return u
		}
	}
	return nil
}
