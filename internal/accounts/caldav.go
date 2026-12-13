package accounts

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/caldav"
	"github.com/risadams/inkling/internal/calendar"
	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/imap"
	"github.com/risadams/inkling/internal/signin"
)

// An IMAP account's calendars, over CalDAV (ADR 0016): found on its provider's server with the
// app password its mail signs in with, kept as Google's are, and read-only for now.

// ErrNoCalDAV is the error for adding calendars when Inkling can't reach CalDAV servers.
var ErrNoCalDAV = errors.New("accounts: Inkling can't reach calendar servers here")

// ErrCalendarsReadOnly is the error for changing a calendar Inkling only reads.
var ErrCalendarsReadOnly = errors.New("this account's calendars are only read here for now: change them in your provider's own calendar")

// How long a calendar server may take to answer while the calendars are being added.
const findingTime = 30 * time.Second

// calDAVHosts are the hosts an account's calendars are reached on: where its home is, and
// those its server sent Inkling to on the way.
func (a account) calDAVHosts() []string {
	var hosts []string
	if u, err := url.Parse(a.CalDAV); err == nil && u.Hostname() != "" {
		hosts = append(hosts, strings.ToLower(u.Hostname()))
	}
	for _, h := range a.CalDAVHosts {
		if h = strings.ToLower(h); !slices.Contains(hosts, h) {
			hosts = append(hosts, h)
		}
	}
	return hosts
}

// tellCalendarServers tells the door which CalDAV servers the accounts have, and others to try
// beside them. s.mu is held.
func (s *Service) tellCalendarServers(trying ...string) {
	if s.o.CalendarServers == nil {
		return
	}
	hosts := slices.Clone(trying)
	for _, a := range s.book.Accounts {
		hosts = append(hosts, a.calDAVHosts()...)
	}
	s.o.CalendarServers(hosts...)
}

// CalDAVStart is where Inkling would start looking for an address's calendars: its provider's
// server, for a provider Inkling knows, or else its domain, whose records may say. The user
// can give another, such as their own server's.
func (s *Service) CalDAVStart(address string) string {
	if k, ok := imap.Lookup(address); ok && k.CalDAV != "" {
		return k.CalDAV
	}
	if at := strings.LastIndexByte(address, '@'); at >= 0 {
		return address[at+1:]
	}
	return ""
}

// AddCalendars finds an IMAP account's calendars, from start (a server's address, or just its
// host; "" for CalDAVStart's), signing in with the account's address and app password, and
// keeps them from then on. Its server may send Inkling on to other hosts under its own domain,
// and those are reached from then on too.
func (s *Service) AddCalendars(ctx context.Context, name, start string) (Status, error) {
	if s.o.Calendars == nil || s.o.CalendarServers == nil {
		return Status{}, ErrNoCalDAV
	}
	s.mu.Lock()
	a, ok := s.book.byName(name)
	s.mu.Unlock()
	switch {
	case !ok:
		return Status{}, fmt.Errorf("there is no account %q", name)
	case a.Kind != KindIMAP:
		return Status{}, errors.New("only an account added with an app password can add calendars over CalDAV")
	}
	password, err := s.vault.Password(a.Name)
	if err != nil {
		return Status{}, fmt.Errorf("the account's app password can't be read from the keychain: %w", err)
	}
	if strings.TrimSpace(start) == "" {
		start = s.CalDAVStart(a.Email)
	}
	first, err := hostOf(start)
	if err != nil {
		return Status{}, err
	}

	// The hosts tried are let through as they come: the first, one its domain's records name,
	// and those under its own domain it sends Inkling on to.
	trying := []string{first}
	let := func(host string) {
		host = strings.ToLower(host)
		s.mu.Lock()
		if !slices.Contains(trying, host) {
			trying = append(trying, host)
		}
		s.tellCalendarServers(trying...)
		s.mu.Unlock()
	}
	let(first)
	added := false
	defer func() {
		if !added {
			s.mu.Lock()
			s.tellCalendarServers()
			s.mu.Unlock()
		}
	}()
	ours := func(host string) bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return slices.ContainsFunc(trying, func(t string) bool { return door.SameDomain(t, host) })
	}

	finding, cancel := context.WithTimeout(ctx, findingTime)
	defer cancel()
	f := caldav.Finding{
		Client:   s.o.Calendars(),
		User:     a.Email,
		Password: password,
		Start:    start,
		May: func(host string) bool {
			if !ours(host) {
				return false
			}
			let(host)
			return true
		},
	}
	if s.o.CalDAVServer != nil {
		f.Lookup = func(ctx context.Context, domain string) (string, error) {
			found, err := s.o.CalDAVServer(ctx, domain)
			if found != "" {
				if host, err := hostOf(found); err == nil {
					let(host)
				}
			}
			return found, err
		}
	}
	home, err := caldav.Find(finding, f)
	switch {
	case errors.Is(err, caldav.ErrSignIn):
		return Status{}, errors.New("the calendar server didn't accept the account's address and app password")
	case err != nil:
		return Status{}, fmt.Errorf("the account's calendars couldn't be found: %w", err)
	}
	homeHost, err := hostOf(home)
	if err != nil {
		return Status{}, err
	}
	if !ours(homeHost) {
		return Status{}, fmt.Errorf("the server keeps the calendars on %s, which isn't its own", homeHost)
	}
	let(homeHost)
	p, err := caldav.New(caldav.Config{Client: s.o.Calendars(), User: a.Email, Password: password, Home: home, Address: a.Email})
	if err != nil {
		return Status{}, err
	}
	if _, err := p.Calendars(finding); err != nil {
		return Status{}, fmt.Errorf("the account's calendars couldn't be read: %w", err)
	}

	s.mu.Lock()
	b := s.book
	a.CalDAV = home
	a.CalDAVHosts = slices.Clone(trying)
	b.Accounts = replaced(b.Accounts, a)
	if err := b.write(s.o.Folder); err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	s.book = b
	added = true
	s.tellCalendarServers()
	s.mu.Unlock()
	return s.restart(ctx, a), nil
}

// ForgetCalendars stops keeping an account's calendars, and forgets those kept.
func (s *Service) ForgetCalendars(ctx context.Context, name string) (Status, error) {
	s.mu.Lock()
	a, ok := s.book.byName(name)
	if !ok {
		s.mu.Unlock()
		return Status{}, fmt.Errorf("there is no account %q", name)
	}
	b := s.book
	a.CalDAV, a.CalDAVHosts = "", nil
	b.Accounts = replaced(b.Accounts, a)
	if err := b.write(s.o.Folder); err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	s.book = b
	s.tellCalendarServers()
	s.mu.Unlock()
	// Its sync, started again, forgets the calendars it kept.
	return s.restart(ctx, a), nil
}

// restart starts an account's sync again, as it now is, and says how it stands.
func (s *Service) restart(ctx context.Context, a account) Status {
	s.mu.Lock()
	old := s.syncs[a.Name]
	delete(s.syncs, a.Name)
	s.mu.Unlock()
	if old != nil {
		old.end()
	}
	s.mu.Lock()
	y := s.startSync(a, signin.Token{}, time.Now())
	s.mu.Unlock()
	status := a.status()
	if y != nil {
		select {
		case <-y.inbox:
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
		}
		y.fill(&status)
	}
	return status
}

// hostOf is the host of a server's address, or of a bare host.
func hostOf(address string) (string, error) {
	address = strings.TrimSpace(address)
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || !aHost(strings.ToLower(u.Hostname())) {
		return "", errors.New("that isn't the address of a calendar server, such as https://caldav.example.com")
	}
	return strings.ToLower(u.Hostname()), nil
}

// calDAVProvider is the CalDAV provider of an account's calendars.
func (s *Service) calDAVProvider(a account, password string) (*caldav.Provider, error) {
	if s.o.Calendars == nil {
		return nil, ErrNoCalDAV
	}
	return caldav.New(caldav.Config{Client: s.o.Calendars(), User: a.Email, Password: password, Home: a.CalDAV, Address: a.Email})
}

// calDAVReader reads what a CalDAV account's calendars hold between two times.
func calDAVReader(p *caldav.Provider) func(ctx context.Context, from, to time.Time) ([]calendar.Calendar, []calendar.Event, error) {
	return func(ctx context.Context, from, to time.Time) ([]calendar.Calendar, []calendar.Event, error) {
		return p.Read(ctx, from, to, time.Local)
	}
}
