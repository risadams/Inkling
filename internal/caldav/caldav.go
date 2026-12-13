// Package caldav reads and changes calendars over CalDAV (RFC 4791), from iCloud, Fastmail,
// Nextcloud and any other server that speaks it (ADR 0016).
//
// It finds an account's calendars from where their server starts (Find), reads them, and reads
// the events they hold between two times, expanding repeating events itself. It makes, changes,
// deletes and answers events by writing their objects back whole, only if they are as read
// (If-Match). It asks over the client it is given, which internal/door makes, signing in with
// the account's address and an app password on every request.
package caldav

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav/caldav"

	"github.com/risadams/inkling/internal/calendar"
)

// Client sends a request. A client that internal/door made is one. It must not follow
// redirects itself: Find follows them, where it may.
type Client interface {
	Do(*http.Request) (*http.Response, error)
}

// ErrSignIn is the error for a server that didn't accept the address and password.
var ErrSignIn = errors.New("caldav: the server didn't accept the address and password")

var (
	errNoTime   = errors.New("caldav: no time given")
	errNoClient = errors.New("caldav: there is no client to ask with")
)

// Config is how one account's calendars are reached.
type Config struct {
	Client   Client
	User     string // the name it signs in with, usually its address
	Password string // the app password its provider made for Inkling
	// Home is where the account's calendars are, as Find gave it: a whole https address.
	Home string
	// Address is the account's own address, to know which of the people an event names is
	// the account.
	Address string
}

// Provider is one account's calendars.
type Provider struct {
	cfg    Config
	home   *url.URL
	c      *caldav.Client
	signed signedIn

	mu   sync.Mutex
	held map[string]*held // what is kept of each calendar, by its ID, to read only what changed
	// Whether the server sends invitations itself, once it was asked.
	scheduleKnown, scheduling bool
}

// New makes the provider for one account's calendars.
func New(cfg Config) (*Provider, error) {
	if cfg.Client == nil {
		return nil, errNoClient
	}
	home, err := url.Parse(cfg.Home)
	if err != nil || home.Scheme != "https" || home.Host == "" {
		return nil, fmt.Errorf("caldav: %q is not where calendars are", cfg.Home)
	}
	signed := signedIn{client: cfg.Client, user: cfg.User, password: cfg.Password}
	c, err := caldav.NewClient(signed, home.Scheme+"://"+home.Host+"/")
	if err != nil {
		return nil, err
	}
	return &Provider{cfg: cfg, home: home, c: c, signed: signed, held: map[string]*held{}}, nil
}

// signedIn signs every request in, with the account's address and app password.
type signedIn struct {
	client         Client
	user, password string
}

func (s signedIn) Do(req *http.Request) (*http.Response, error) {
	req.SetBasicAuth(s.user, s.password)
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	writing := req.Method == http.MethodPut || req.Method == http.MethodDelete
	var why error
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		why = ErrSignIn
	case resp.StatusCode == http.StatusPreconditionFailed && writing:
		why = ErrChanged
	case resp.StatusCode == http.StatusForbidden && writing:
		why = ErrRefused
	case resp.StatusCode == http.StatusNotFound && (writing || req.Method == http.MethodGet):
		why = ErrGone
	}
	if why != nil {
		_ = resp.Body.Close()
		return nil, why
	}
	return resp, nil
}

// Calendars reads the account's calendars that hold events, the first being its main one.
// Each has its own name and colour, if the server keeps them, and may be written to unless
// the server says the account may only read it.
func (p *Provider) Calendars(ctx context.Context) ([]calendar.Calendar, error) {
	found, err := p.c.FindCalendars(ctx, p.home.Path)
	if err != nil {
		return nil, fmt.Errorf("caldav: reading the calendars: %w", err)
	}
	var out []calendar.Calendar
	for _, c := range found {
		if len(c.SupportedComponentSet) > 0 && !slices.Contains(c.SupportedComponentSet, ical.CompEvent) {
			continue // a list of tasks, or of something else
		}
		name := c.Name
		if name == "" {
			name = path.Base(strings.TrimSuffix(c.Path, "/"))
		}
		out = append(out, calendar.Calendar{
			ID:        c.Path,
			Name:      name,
			Colour:    colour(c.Color),
			Access:    access(c.ReadOnly),
			Shown:     true,
			Reminders: []int{},
		})
	}
	if len(out) > 0 {
		out[0].Primary = true
	}
	return out, nil
}

// Events reads the events of one calendar that are on between from and to, each time a
// repeating event happens as an event of its own, on loc's clock where an event gives none.
//
// Only what changed since it was last read is asked for: by the calendar's sync-token
// (RFC 6578) where the server gives one, or else by the ETags of the events between from and
// to.
func (p *Provider) Events(ctx context.Context, calendarID string, from, to time.Time, loc *time.Location) ([]calendar.Event, error) {
	objects, err := p.objects(ctx, calendarID, from, to)
	if err != nil {
		return nil, fmt.Errorf("caldav: reading %s: %w", calendarID, err)
	}
	return eventsOf(calendarID, objects, from, to, p.cfg.Address, loc), nil
}

// Read reads the calendars and the events of all of them between from and to, every calendar
// at once, by when they start.
func (p *Provider) Read(ctx context.Context, from, to time.Time, loc *time.Location) ([]calendar.Calendar, []calendar.Event, error) {
	cals, err := p.Calendars(ctx)
	if err != nil {
		return nil, nil, err
	}
	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		events []calendar.Event
		failed error
	)
	for _, c := range cals {
		wg.Go(func() {
			got, err := p.Events(ctx, c.ID, from, to, loc)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if failed == nil {
					failed = fmt.Errorf("%s: %w", c.Name, err)
				}
				return
			}
			events = append(events, got...)
		})
	}
	wg.Wait()
	if failed != nil {
		return nil, nil, failed
	}
	calendar.Sort(events, cals, loc)
	return cals, events, nil
}

// access is how far the account may go with a calendar, in the words Google uses.
func access(readOnly bool) string {
	if readOnly {
		return "reader"
	}
	return "owner"
}
