package accounts

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/caldav"
	"github.com/risadams/inkling/internal/calendar"
	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/imap"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/store"
)

// An IMAP account's calendars, over CalDAV (ADR 0016): found on its provider's server with the
// app password its mail signs in with, kept as Google's are, and changed there.

// ErrNoCalDAV is the error for adding calendars when Inkling can't reach CalDAV servers.
var ErrNoCalDAV = errors.New("accounts: Inkling can't reach calendar servers here")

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
	home, hosts, err := s.findCalendars(ctx, a.Email, password, start)
	if err != nil {
		return Status{}, err
	}

	s.mu.Lock()
	b := s.book
	a.CalDAV, a.CalDAVHosts = home, hosts
	b.Accounts = replaced(b.Accounts, a)
	err = b.write(s.o.Folder)
	if err == nil {
		s.book = b
	}
	s.tellCalendarServers()
	s.mu.Unlock()
	if err != nil {
		return Status{}, err
	}
	return s.restart(ctx, a), nil
}

// AddCalDAV adds an account of calendars alone, over CalDAV (ADR 0016), as for a Nextcloud
// server or a provider whose mail isn't read here: the name it signs in with (usually its
// address), an app password, and where its server is ("" for where Inkling would look for an
// address). Its calendars are found and kept from then on; the password is kept in the
// keychain. Added again, it takes the new password and server.
func (s *Service) AddCalDAV(ctx context.Context, user, password, start string) (Status, error) {
	if s.o.Calendars == nil || s.o.CalendarServers == nil {
		return Status{}, ErrNoCalDAV
	}
	user, start = strings.TrimSpace(user), strings.TrimSpace(start)
	switch {
	case user == "" || strings.ContainsAny(user, " \t\r\n"):
		return Status{}, errors.New("give the name the server signs you in with, usually your address")
	case password == "":
		return Status{}, errors.New("the app password is empty")
	case start == "" && !strings.Contains(user, "@"):
		return Status{}, errors.New("give the calendar server's address, such as https://cloud.example.com/remote.php/dav")
	}
	if start == "" {
		start = s.CalDAVStart(user)
	}
	s.mu.Lock()
	known, isKnown := s.book.byEmail(user)
	s.mu.Unlock()
	if isKnown && known.Kind != KindCalDAV {
		if known.Kind == KindIMAP {
			return Status{}, errors.New("that address is in Inkling already: add its calendars from its account in Settings")
		}
		return Status{}, errors.New("that address is in Inkling already, signed in another way")
	}
	home, hosts, err := s.findCalendars(ctx, user, password, start)
	if err != nil {
		return Status{}, err
	}

	s.mu.Lock()
	b := s.book
	a := known
	if !isKnown {
		if a.Name, err = newName(); err != nil {
			s.tellCalendarServers()
			s.mu.Unlock()
			return Status{}, err
		}
		a.Email, a.Added, a.Kind = user, time.Now().UTC(), KindCalDAV
	}
	a.CalDAV, a.CalDAVHosts = home, hosts
	if err = s.vault.PutPassword(a.Name, password); err == nil {
		b.Accounts = replaced(b.Accounts, a)
		if err = b.write(s.o.Folder); err == nil {
			s.book = b
		}
	}
	s.tellCalendarServers()
	s.mu.Unlock()
	if err != nil {
		return Status{}, err
	}
	return s.restart(ctx, a), nil
}

// syncCalDAV keeps an account of calendars alone: its store, its calendars read and kept as
// an IMAP account's are, and no mail.
func (s *Service) syncCalDAV(ctx context.Context, a account, y *syncing) error {
	password, err := s.vault.Password(a.Name)
	if err != nil {
		return fmt.Errorf("the account's app password can't be read from the keychain: %w", err)
	}
	db, err := store.Open(s.o.Folder, a.Name, s.o.Keys, store.Options{})
	if err != nil {
		return err
	}
	y.opened(db)
	dav, err := s.calDAVProvider(a, password)
	if err != nil {
		return err
	}
	y.reads(calDAVReader(dav))
	y.mu.Lock()
	y.dav, y.stage = dav, "done"
	y.mu.Unlock()
	y.reachedInbox() // it has none to wait for
	s.followCalendars(ctx, y, db, s.calDAVEvery)
	return nil
}

// findCalendars finds the calendars of whoever signs in as user with password, from start: a
// server's address, or its host, or a bare domain whose records name its server. The door is
// let through to each host as it is tried; it is told again of the accounts' own servers if
// none are found, and the caller tells it once what is found is kept. It gives where they are
// and the hosts they are reached on.
func (s *Service) findCalendars(ctx context.Context, user, password, start string) (home string, hosts []string, err error) {
	first, err := hostOf(start)
	if err != nil {
		return "", nil, err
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
	// Until they are kept, the door goes back to the accounts' own servers if they aren't.
	defer func() {
		if err != nil {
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
		User:     user,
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
	home, err = caldav.Find(finding, f)
	switch {
	case errors.Is(err, caldav.ErrSignIn):
		return "", nil, errors.New("the calendar server didn't accept that name and app password")
	case err != nil:
		return "", nil, fmt.Errorf("the account's calendars couldn't be found: %w", err)
	}
	var homeHost string
	homeHost, err = hostOf(home)
	if err != nil {
		return "", nil, err
	}
	if !ours(homeHost) {
		return "", nil, fmt.Errorf("the server keeps the calendars on %s, which isn't its own", homeHost)
	}
	let(homeHost)
	var p *caldav.Provider
	p, err = caldav.New(caldav.Config{Client: s.o.Calendars(), User: user, Password: password, Home: home, Address: user})
	if err != nil {
		return "", nil, err
	}
	if _, err = p.Calendars(finding); err != nil {
		return "", nil, fmt.Errorf("the account's calendars couldn't be read: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return home, slices.Clone(trying), nil

}

// ForgetCalendars stops keeping an account's calendars, and forgets those kept.
func (s *Service) ForgetCalendars(ctx context.Context, name string) (Status, error) {
	s.mu.Lock()
	a, ok := s.book.byName(name)
	if !ok {
		s.mu.Unlock()
		return Status{}, fmt.Errorf("there is no account %q", name)
	}
	if a.Kind == KindCalDAV {
		s.mu.Unlock()
		return Status{}, errors.New("an account of calendars alone has nothing without them: remove the account instead")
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

// CalendarShown tells the accounts the calendar view is open, or closed again. While it is,
// calendars over CalDAV are read every minute, and on opening at once (ADR 0016).
func (s *Service) CalendarShown(shown bool) {
	if s.calendarShown.Swap(shown) == shown || !shown {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, y := range s.syncs {
		y.mu.Lock()
		dav := y.dav != nil
		y.mu.Unlock()
		if dav {
			kick(y)
		}
	}
}

// calDAVEvery is how long until calendars over CalDAV are read again.
func (s *Service) calDAVEvery() time.Duration {
	if s.calendarShown.Load() {
		return min(s.o.CalDAVShownEvery, s.o.CalDAVEvery)
	}
	return s.o.CalDAVEvery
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

// calendarWriter is what an account's calendars are changed through: Google's provider, or
// davWriter for a server's over CalDAV.
type calendarWriter interface {
	Create(ctx context.Context, calendarID string, d calendar.Draft) (calendar.Event, error)
	Update(ctx context.Context, calendarID, eventID string, d calendar.Draft) (calendar.Event, error)
	Delete(ctx context.Context, calendarID, eventID string) error
	Respond(ctx context.Context, calendarID, eventID, response string) error
	QuickAdd(ctx context.Context, calendarID, text string) (calendar.Event, error)
	Busy(ctx context.Context, from, to time.Time, who []string) ([]calendar.Availability, error)
	Export(ctx context.Context, calendarID string, stamp time.Time) (string, int, error)
	UpdateSeries(ctx context.Context, calendarID, seriesID string, was calendar.Event, d calendar.Draft) (calendar.Event, error)
	Following(ctx context.Context, calendarID, seriesID string, at calendar.Event) (string, bool, error)
	EndBefore(ctx context.Context, calendarID, seriesID string, at calendar.Event) error
}

var (
	_ calendarWriter = (*calendar.Provider)(nil)
	_ calendarWriter = davWriter{}
)

// davWriter changes calendars over CalDAV as Google's are changed, an event named by its ID:
// the name of the object it is in, and for one time of a repeating event, that time's key.
type davWriter struct {
	p       *caldav.Provider
	changed func() // has the calendars read again
}

// said puts what went wrong writing to a calendar server as the user is told it, after having
// the calendars read again when the event was changed elsewhere, so it shows as it is now.
func said[T any](w davWriter, v T, err error) (T, error) { return v, w.said(err) }

func (w davWriter) said(err error) error {
	switch {
	case errors.Is(err, caldav.ErrChanged):
		if w.changed != nil {
			w.changed()
		}
		return errors.New("the event was changed somewhere else since Inkling read it: it is read again, so look at it again, and change it again if you still want to")
	case errors.Is(err, caldav.ErrNoScheduling):
		return errors.New("this calendar server doesn't send invitations, so guests can't be invited from Inkling: invite them from your provider's own calendar")
	case errors.Is(err, caldav.ErrRefused):
		return errors.New("the calendar server doesn't let this account change that calendar")
	case errors.Is(err, caldav.ErrGone):
		return errors.New("the event is no longer on the calendar server")
	case errors.Is(err, caldav.ErrGoogleOnly):
		return errors.New("video calls, time out of office or for focus, and working locations are made only in a Google calendar")
	}
	return err
}

// calDAVTime is a key of one time of a repeating event, after the object's name and "_".
var calDAVTime = regexp.MustCompile(`_(\d{8}|\d{8}T\d{6}Z)$`)

// splitID is an event ID's object name, and the time of it it names, if it names one.
func splitID(id string) (name, key string) {
	if m := calDAVTime.FindStringSubmatchIndex(id); m != nil {
		return id[:m[0]], id[m[2]:m[3]]
	}
	return id, ""
}

func (w davWriter) Create(ctx context.Context, calendarID string, d calendar.Draft) (calendar.Event, error) {
	e, err := w.p.Create(ctx, calendarID, d)
	return said(w, e, err)
}

func (w davWriter) Update(ctx context.Context, calendarID, eventID string, d calendar.Draft) (calendar.Event, error) {
	name, key := splitID(eventID)
	e, err := w.p.Update(ctx, calendarID, name, key, d)
	return said(w, e, err)
}

func (w davWriter) Delete(ctx context.Context, calendarID, eventID string) error {
	name, key := splitID(eventID)
	return w.said(w.p.Delete(ctx, calendarID, name, key))
}

// Respond answers for the time an ID names, or for every time when it names the series.
func (w davWriter) Respond(ctx context.Context, calendarID, eventID, response string) error {
	name, key := splitID(eventID)
	return w.said(w.p.Respond(ctx, calendarID, name, key, response, key == ""))
}

func (davWriter) QuickAdd(context.Context, string, string) (calendar.Event, error) {
	return calendar.Event{}, errors.New("a line is read into an event only by Google: write the event out instead")
}

func (davWriter) Busy(context.Context, time.Time, time.Time, []string) ([]calendar.Availability, error) {
	return nil, errors.New("when people are busy is asked only of Google")
}

func (w davWriter) Export(ctx context.Context, calendarID string, stamp time.Time) (string, int, error) {
	file, n, err := w.p.Export(ctx, calendarID, stamp)
	return file, n, w.said(err)
}

func (w davWriter) UpdateSeries(ctx context.Context, calendarID, seriesID string, was calendar.Event, d calendar.Draft) (calendar.Event, error) {
	e, err := w.p.UpdateEvery(ctx, calendarID, seriesID, was, d)
	return said(w, e, err)
}

func (w davWriter) Following(ctx context.Context, calendarID, seriesID string, at calendar.Event) (string, bool, error) {
	rest, first, err := w.p.Following(ctx, calendarID, seriesID, at)
	return rest, first, w.said(err)
}

func (w davWriter) EndBefore(ctx context.Context, calendarID, seriesID string, at calendar.Event) error {
	return w.said(w.p.EndBefore(ctx, calendarID, seriesID, at))
}
