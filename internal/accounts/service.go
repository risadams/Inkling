// Package accounts is what the page asks about the user's accounts: the OAuth client they
// brought (ADR 0003), signing an account in through the browser, each account's first sync
// (ADR 0004), and its inbox. It joins internal/signin, internal/credentials, internal/store,
// internal/gmail and internal/mailsync; the shell registers it, and nothing here knows about
// the shell.
package accounts

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/risadams/inkling/internal/caldav"
	"github.com/risadams/inkling/internal/calendar"
	"github.com/risadams/inkling/internal/credentials"
	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/keychain"
	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/mailsync"
	"github.com/risadams/inkling/internal/people"
	"github.com/risadams/inkling/internal/pgp"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/smime"
	"github.com/risadams/inkling/internal/store"
	"github.com/risadams/inkling/internal/tasks"
)

// Options are what a Service is made from.
type Options struct {
	// Folder is the data folder: the list of accounts and their databases. It must exist.
	Folder string
	// Keys is the keychain: keychain.System() in the app.
	Keys keychain.Keychain
	// HTTP reaches Google: a client from internal/door.
	HTTP signin.Client
	// Listen waits for the browser to come back from signing in: internal/door's Loopback.
	Listen func() (signin.Answer, error)
	// Open opens a page in the user's browser.
	Open func(address string) error
	// Now is the clock, for the sync window. time.Now when nil.
	Now func() time.Time
	// Retry is how long a sync that failed waits before it tries again. 30 seconds when zero.
	Retry time.Duration
	// CalendarEvery is how often an account's calendars are read again. 10 minutes when zero.
	CalendarEvery time.Duration
	// CalDAVEvery is how often calendars over CalDAV are read again: 5 minutes when zero. Their
	// servers have no history of changes for Inkling to ask for yet, so each time the window
	// kept is read whole (ADR 0016).
	CalDAVEvery time.Duration
	// CalDAVShownEvery is how often they are read while the calendar view is open: a minute
	// when zero. Only what changed is read, so it costs little.
	CalDAVShownEvery time.Duration
	// Frames shows message bodies (internal/frame). Required for Open.
	Frames Framer
	// Every is how often a synced account's changes are asked for. 30 seconds when zero:
	// two quota units each time, against 6,000 a minute.
	Every time.Duration
	// IMAPEvery is how often an IMAP account's changes are asked for. 2 minutes when zero:
	// IMAP has no history of changes, so each time every folder is looked at.
	IMAPEvery time.Duration
	// Mail opens a connection to an IMAP account's server: internal/door's Mail. Servers
	// says which servers it may reach: internal/door's Servers. Both are needed for IMAP.
	Mail    func(ctx context.Context, host string, port int) (door.Conn, error)
	Servers func(hosts ...string)
	// MailTLS is the TLS to start on a connection Mail opened on 587: internal/door's MailTLS.
	MailTLS func(host string) *door.TLSConfig
	// Calendars gives a client for CalDAV servers, and CalendarServers says which it may reach:
	// internal/door's Calendars and CalendarServers. Both are needed for calendars over CalDAV.
	// CalDAVServer looks a domain's server up: internal/door's CalDAVServer.
	Calendars       func() caldav.Client
	CalendarServers func(hosts ...string)
	CalDAVServer    func(ctx context.Context, domain string) (string, error)
	// KeyServer looks up the OpenPGP key of one address, armored, when the user asks:
	// internal/keyserver's Find, through the door (ADR 0017).
	KeyServer func(ctx context.Context, address string) ([]byte, error)
	// SaveAs asks the user where to save a file, suggesting a name: the app's save dialog.
	// It gives "" when the user decides not to. Required for SaveAttachment.
	SaveAs func(suggested string) (string, error)
	// PickSettingsFile asks the user for a settings file to read: the app's open dialog.
	PickSettingsFile func() (string, error)
	// PickFolder asks the user for a folder to save files in: the app's folder dialog. It
	// gives "" when the user decided not to.
	PickFolder func() (string, error)
	// OpenFile opens a file in the app the system gives its kind. Required for
	// OpenAttachment.
	OpenFile func(path string) error
	// PickFiles asks the user for files to attach: the app's open dialog. It gives none when
	// the user decides not to. Required for PickFiles.
	PickFiles func() ([]string, error)
	// PickCalendarFile asks the user for an iCalendar file to add events from: "" when they
	// chose none.
	PickCalendarFile func() (string, error)
	// SMIMERoots are the certificate authorities S/MIME signatures are checked against: nil
	// for the system's.
	SMIMERoots *x509.CertPool
	// PickCertificate asks the user for a .p12 file to import an S/MIME certificate from: ""
	// when they chose none.
	PickCertificate func() (string, error)
	// Images gives a client for fetching a message's remote images once the user says to show
	// them, from the hosts allowed says: internal/door's Images (ADR 0007). Required for
	// ShowImages.
	Images func(allowed func(host string) bool) *http.Client
	// OneClick asks a sender's page to unsubscribe in one click (RFC 8058), through the door's
	// one exception for it (ADR 0011): internal/door's OneClick.
	OneClick func(ctx context.Context, address string) error
	// Notify, when set, is told of mail that came into an account's inbox unread while
	// Inkling followed it (not mail its first sync found), by the account's address.
	Notify func(email string, arrived []store.Header)
}

// Service is what the page asks. Make one with New.
type Service struct {
	o     Options
	vault credentials.Vault

	mu      sync.Mutex
	book    book
	syncs   map[string]*syncing
	ctx     context.Context // the app's life: syncs end with it
	cancel  context.CancelFunc
	started bool
	shown   map[string][]string // the frames of the conversation open now in each view (OpenIn)
	held    map[string]heldFile // files picked to attach, by the ID the page knows them by
	// unlocked holds the OpenPGP keys unlocked in this session, by account and fingerprint
	// (ADR 0017): in memory only.
	unlocked map[string]*pgp.Key
	// unlockedCerts holds the S/MIME certificates opened in this session with their .p12
	// password, likewise.
	unlockedCerts map[string]smime.Identity
	// calendarShown says the calendar view is open: calendars over CalDAV are read more often.
	calendarShown atomic.Bool
	// pictures are the remote images the user had shown in this session (ShowImages).
	pictures pictureCache
}

// New makes a Service. Nothing starts until Start.
func New(o Options) *Service {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.CalendarEvery == 0 {
		o.CalendarEvery = 10 * time.Minute
	}
	if o.CalDAVEvery == 0 {
		o.CalDAVEvery = 5 * time.Minute
	}
	if o.CalDAVShownEvery == 0 {
		o.CalDAVShownEvery = time.Minute
	}
	if o.Retry == 0 {
		o.Retry = 30 * time.Second
	}
	if o.Every == 0 {
		o.Every = 30 * time.Second
	}
	if o.IMAPEvery == 0 {
		o.IMAPEvery = 2 * time.Minute
	}
	return &Service{o: o, vault: credentials.New(o.Keys), syncs: map[string]*syncing{}, unlocked: map[string]*pgp.Key{}, unlockedCerts: map[string]smime.Identity{}}
}

// Start reads the list of accounts and resumes each one's sync. It is a function, not a
// method, because Wails offers every exported method of a service to the page.
func Start(ctx context.Context, s *Service) error { return s.start(ctx) }

// Stop ends every sync, keeping what each had, and closes the databases.
func Stop(s *Service) { s.stop() }

func (s *Service) start(ctx context.Context) error {
	b, err := readBook(s.o.Folder)
	if err != nil {
		return fmt.Errorf("accounts: the list of accounts can't be read: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.book = b
	// Attachments opened last time have been read by the apps that had them.
	_ = os.RemoveAll(filepath.Join(s.o.Folder, openedFolder))
	s.ctx, s.cancel = context.WithCancel(context.WithoutCancel(ctx))
	s.started = true
	s.tellServers()
	s.tellCalendarServers()
	for _, a := range b.Accounts {
		s.startSync(a, signin.Token{}, time.Time{})
	}
	return nil
}

func (s *Service) stop() {
	s.mu.Lock()
	if s.cancel != nil {
		s.cancel()
	}
	syncs := s.syncs
	s.syncs = map[string]*syncing{}
	s.mu.Unlock()
	for _, y := range syncs {
		y.end()
	}
}

// State is what the page shows about the accounts.
type State struct {
	// Client is the ID of the OAuth client sign-ins use, or "" when the user has given none.
	Client string `json:"client"`
	// Microsoft is the application ID of the user's Entra registration, or "" for none.
	Microsoft string   `json:"microsoft"`
	Accounts  []Status `json:"accounts"`
}

// Status is one account, as the page shows it.
type Status struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	// Stage is how far its first sync has got: "starting", "labels", "inbox", "listed",
	// "headers", "bodies" or "done".
	Stage       string `json:"stage"`
	Headers     int    `json:"headers"`
	HeadersKept int    `json:"headersKept"`
	Bodies      int    `json:"bodies"`
	BodiesKept  int    `json:"bodiesKept"`
	// Problem is why the sync stopped, if it did. It tries again by itself unless
	// NeedsSignIn.
	Problem     string `json:"problem,omitempty"`
	NeedsSignIn bool   `json:"needsSignIn"`
	// InboxMs is how long the inbox took to be ready after the account last signed in, in
	// milliseconds (#34).
	InboxMs int64 `json:"inboxMs,omitempty"`
	// Quota is what the account is spending, of what it may.
	Quota Quota `json:"quota"`
	// Checked is when the account's changes were last asked for, once its first sync is
	// done, and Changed when some were last applied: RFC 3339, or "" for not yet. The page
	// reads the inbox again when Changed moves.
	Checked string `json:"checked,omitempty"`
	Changed string `json:"changed,omitempty"`
	// People says whether whom to write to is also suggested from Google (ADR 0012).
	People bool `json:"people"`
	// ChangesContacts says Google lets Inkling change the account's contacts, not only read
	// them (ADR 0018).
	ChangesContacts bool `json:"changesContacts"`
	// Tasks says whether the account's Google Tasks are shown.
	Tasks bool `json:"tasks"`
	// Labels says whether events show their calendars' custom colour labels.
	Labels bool `json:"labels"`
	// Filters says whether the account's Gmail filters can be seen and changed here.
	Filters bool `json:"filters"`
	// Kind is how the account is reached: "google", "imap" or "microsoft" (ADR 0015), or
	// "caldav" for calendars alone, with no mail (ADR 0016). What only Google offers isn't
	// offered for the others.
	Kind string `json:"kind"`
	// CalDAV is the host an IMAP account's calendars are read from over CalDAV (ADR 0016), or
	// "" when they aren't.
	CalDAV string `json:"caldav,omitempty"`
}

// Quota is an account's spending, in Gmail's units.
type Quota struct {
	// Background and Foreground are what sync and the user spent in the last minute, of
	// Limit a minute.
	Background int `json:"background"`
	Foreground int `json:"foreground"`
	Limit      int `json:"limit"`
	// Average is the share of the quota the sync has spent since it began this launch, until
	// it finished, as a whole percentage of what the quota allows over that time: 0 before
	// its first minute is out.
	Average int `json:"average"`
	// Peak is the most spent in any one minute this launch, and BackgroundPeak the most the
	// sync spent: both as whole percentages of the quota. The reserve was kept while
	// BackgroundPeak stayed at or under Ceiling, the share background work may spend (#34).
	Peak           int `json:"peak"`
	BackgroundPeak int `json:"backgroundPeak"`
	Ceiling        int `json:"ceiling"`
}

// State says where everything is.
func (s *Service) State() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := State{Client: s.book.Client, Microsoft: s.book.Microsoft, Accounts: []Status{}}
	for _, a := range s.book.Accounts {
		status := a.status()
		status.Stage, status.InboxMs = "starting", a.InboxMs
		if y := s.syncs[a.Name]; y != nil {
			y.fill(&status)
		}
		st.Accounts = append(st.Accounts, status)
	}
	return st
}

// SaveClient keeps the OAuth client the user made, for sign-ins from now on. The secret
// goes to the keychain.
func (s *Service) SaveClient(id, secret string) error {
	id, secret = strings.TrimSpace(id), strings.TrimSpace(secret)
	if secret == "" {
		return errors.New("the client secret is missing")
	}
	if err := s.vault.PutClient(credentials.Client{ID: id, Secret: secret}); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.book
	b.Client = id
	if err := b.write(s.o.Folder); err != nil {
		return err
	}
	s.book = b
	return nil
}

// ErrNoClient is returned by SignIn before the user has given an OAuth client.
var ErrNoClient = errors.New("no OAuth client has been given yet")

// ErrNoMail is returned when the user signed in but didn't let Inkling read mail.
var ErrNoMail = errors.New("permission to read and change mail wasn't given: sign in again and leave that box ticked")

// SignIn signs an account in through the browser, then begins its first sync and returns
// once the first screen of its inbox can be shown. hint is the address to offer, or "". An
// account that signs in again keeps its name and its database. Cancelling the call stops
// waiting for the browser.
func (s *Service) SignIn(ctx context.Context, hint string) (Status, error) {
	return s.signIn(ctx, hint, "")
}

// signIn signs in. Beside the usual permissions it asks for those of the extra named adding,
// if any, and of every extra the account signing in again has turned on.
func (s *Service) signIn(ctx context.Context, hint string, adding string) (Status, error) {
	s.mu.Lock()
	clientID := s.book.Client
	hinted, _ := s.book.byEmail(hint)
	s.mu.Unlock()
	if clientID == "" {
		return Status{}, ErrNoClient
	}
	oauth, err := s.vault.Client(clientID)
	if err != nil {
		return Status{}, fmt.Errorf("the OAuth client can't be read from the keychain: %w", err)
	}
	asking := func(name string, x extra) bool { return name == adding || hint != "" && *x.on(&hinted) }
	var extra []string
	for _, name := range extraNames {
		if x := extras[name]; asking(name, x) {
			extra = append(extra, x.scopes...)
		}
	}
	r, err := signin.Flow{OAuth: oauth, HTTP: s.o.HTTP, Listen: s.o.Listen, Open: s.o.Open, Hint: hint, Extra: extra}.Run(ctx)
	if err != nil {
		return Status{}, err
	}
	signedIn := time.Now()
	if !r.Grant.Has(signin.GmailModify) {
		_ = signin.Revoke(context.WithoutCancel(ctx), s.o.HTTP, r.Grant.Refresh)
		return Status{}, ErrNoMail
	}

	s.mu.Lock()
	b := s.book
	a, known := b.byEmail(r.Email)
	if !known {
		if a.Name, err = newName(); err != nil {
			s.mu.Unlock()
			return Status{}, err
		}
		a.Email, a.Added = r.Email, time.Now().UTC()
	}
	a.Client = oauth.ID
	for _, name := range extraNames {
		x := extras[name]
		*x.on(&a) = asking(name, x) && slices.ContainsFunc(x.scopes, r.Grant.Has)
	}
	if err := s.vault.PutGrant(a.Name, r.Grant); err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	b.Accounts = slices.Clone(b.Accounts)
	if i := slices.IndexFunc(b.Accounts, func(x account) bool { return x.Name == a.Name }); i >= 0 {
		b.Accounts[i] = a
	} else {
		b.Accounts = append(b.Accounts, a)
	}
	if err := b.write(s.o.Folder); err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	s.book = b
	old := s.syncs[a.Name]
	delete(s.syncs, a.Name)
	s.mu.Unlock()
	if old != nil {
		old.end()
	}

	s.mu.Lock()
	y := s.startSync(a, signin.Token{Access: r.Access, Expiry: r.Expiry}, signedIn)
	s.mu.Unlock()
	if y == nil {
		return Status{}, errors.New("accounts: not started")
	}
	select {
	case <-y.inbox:
	case <-ctx.Done():
	}
	status := a.status()
	y.fill(&status)
	if x, ok := extras[adding]; ok && !*x.on(&a) {
		return status, x.refused
	}
	return status, nil
}

// Inbox returns the newest conversations in an account's inbox, at most limit of them.
func (s *Service) Inbox(ctx context.Context, name string, limit int) ([]store.Conversation, error) {
	listing, err := s.List(ctx, name, "INBOX", "", min(limit, 200))
	return listing.Conversations, err
}

// Remove takes an account out of Inkling: its sync stops, its access is revoked with Google,
// and its database and keychain entries are deleted (ADR 0003). If Google can't be reached
// the rest is still done, and the error says so.
func (s *Service) Remove(ctx context.Context, name string) error {
	s.mu.Lock()
	a, ok := s.book.byName(name)
	y := s.syncs[name]
	delete(s.syncs, name)
	for k := range s.unlocked {
		if strings.HasPrefix(k, name+"\x00") {
			delete(s.unlocked, k)
		}
	}
	for k := range s.unlockedCerts {
		if strings.HasPrefix(k, name+"\x00") {
			delete(s.unlockedCerts, k)
		}
	}
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("there is no account %q", name)
	}
	s.pictures.forget(name)
	if y != nil {
		y.end()
	}
	// Google is told to revoke a Google account's access. Microsoft offers a desktop app no
	// way to: its access ends when the user removes it in their Microsoft account.
	var revoking error
	if g, err := s.vault.Grant(name); err == nil && a.Kind == "" {
		revoking = signin.Revoke(ctx, s.o.HTTP, g.Refresh)
	}
	if err := s.vault.DeleteGrant(name); err != nil && !errors.Is(err, credentials.ErrNotFound) {
		return err
	}
	if err := s.vault.DeletePassword(name); err != nil && !errors.Is(err, credentials.ErrNotFound) {
		return err
	}
	if err := store.Remove(s.o.Folder, name, s.o.Keys); err != nil {
		return err
	}
	s.mu.Lock()
	b := s.book
	b.Accounts = slices.DeleteFunc(slices.Clone(b.Accounts), func(x account) bool { return x.Name == a.Name })
	err := b.write(s.o.Folder)
	if err == nil {
		s.book = b
		s.tellServers()
		s.tellCalendarServers()
	}
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if revoking != nil {
		return fmt.Errorf("the account is removed, but Google couldn't be told to revoke its access: %w", revoking)
	}
	return nil
}

// startSync begins an account's sync. s.mu is held.
func (s *Service) startSync(a account, token signin.Token, signedIn time.Time) *syncing {
	if !s.started {
		return nil
	}
	ctx, cancel := context.WithCancel(s.ctx)
	y := &syncing{name: a.Name, cancel: cancel, done: make(chan struct{}), inbox: make(chan struct{}), kick: make(chan struct{}, 1), calendarKick: make(chan struct{}, 1), stage: "starting", signedIn: signedIn}
	y.onInbox = func(after time.Duration) { s.recordInbox(a.Name, after) }
	s.syncs[a.Name] = y
	go s.run(ctx, a, token, y)
	return y
}

// recordInbox keeps how long an account's inbox took after it signed in, for the next launch
// to show too.
func (s *Service) recordInbox(name string, after time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.book
	b.Accounts = slices.Clone(b.Accounts)
	i := slices.IndexFunc(b.Accounts, func(x account) bool { return x.Name == name })
	if i < 0 {
		return
	}
	b.Accounts[i].InboxMs = after.Milliseconds()
	if b.write(s.o.Folder) == nil {
		s.book = b
	}
}

// run is one account's sync, until it is done or its context ends. A sync that fails tries
// again after a while, carrying on from where it was, unless the account has to sign in again.
func (s *Service) run(ctx context.Context, a account, token signin.Token, y *syncing) {
	defer close(y.done)
	defer y.reachedInbox() // no one waits for an inbox that will never come
	if a.Kind == KindCalDAV {
		if err := s.syncCalDAV(ctx, a, y); err != nil && ctx.Err() == nil {
			y.failed(err, true)
		}
		return
	}
	if a.overIMAP() {
		if err := s.syncIMAP(ctx, a, token, y); err != nil && ctx.Err() == nil {
			y.failed(err, true)
		}
		return
	}
	grant, err := s.vault.Grant(a.Name)
	if err == nil {
		var oauth credentials.Client
		if oauth, err = s.vault.Client(grant.Client); err == nil {
			err = s.syncWith(ctx, a, &authorized{http: s.o.HTTP, oauth: oauth, grant: grant, now: time.Now, token: token}, y)
		}
	}
	if err != nil && ctx.Err() == nil {
		y.failed(err, true)
	}
}

func (s *Service) syncWith(ctx context.Context, a account, client *authorized, y *syncing) error {
	db, err := store.Open(s.o.Folder, a.Name, s.o.Keys, store.Options{})
	if err != nil {
		return err
	}
	y.opened(db)
	limiter := quota.Gmail()
	provider := gmail.New(client, limiter)
	calendars := calendar.New(client)
	y.connected(limiter, provider, calendars, people.New(client), tasks.New(client), client.grant.Scopes)
	y.reads(func(ctx context.Context, from, to time.Time) ([]calendar.Calendar, []calendar.Event, error) {
		return readCalendars(ctx, calendars, from, to, s.colours(ctx, y, calendars))
	})
	// The calendars are kept alongside, from the start: they are small, and quick to read.
	calendarCtx, stopCalendars := context.WithCancel(ctx)
	var following sync.WaitGroup
	following.Go(func() { s.followCalendars(calendarCtx, y, db, func() time.Duration { return s.o.CalendarEvery }) })
	defer func() {
		stopCalendars()
		following.Wait()
	}()
	return s.keep(ctx, a, y, db, provider, s.o.Every)
}

// keep is an account's mail sync, once its store is open and its provider connected: a first
// sync, and then its changes asked for every so often, until the context ends.
func (s *Service) keep(ctx context.Context, a account, y *syncing, db *store.Store, provider mail.Account, every time.Duration) error {
	first := mailsync.First{
		Provider: provider,
		Store:    db,
		Now:      s.o.Now,
		Progress: y.progress,
	}
	for {
		err := first.Run(ctx)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, signin.ErrRevoked) {
			return err
		}
		y.failed(err, false)
		select {
		case <-time.After(s.o.Retry):
		case <-ctx.Done():
			return nil
		}
	}

	// Then the account is followed: what changed is asked for every so often, and at once
	// when the user asks. Nothing is pushed (that needs a paid Google Cloud service).
	follow := mailsync.Follow{Provider: provider, Store: db, Now: s.o.Now}
	if s.o.Notify != nil {
		follow.Arrived = func(arrived []store.Header) { s.o.Notify(a.Email, arrived) }
	}
	priority := quota.Background
	for {
		n, err := follow.Once(quota.WithPriority(ctx, priority))
		// Then snoozed conversations whose time has come go back, missed ones included: after
		// the changes, so one moved elsewhere meanwhile stays where it went.
		if err == nil {
			n += s.wake(ctx, db, provider)
			n += s.sendDue(ctx, db, provider)
		}
		if errors.Is(err, mail.ErrTooOld) {
			// Gmail no longer keeps changes from that far back: the store is checked against
			// the account again, from a new position.
			if err = db.SetSyncedTo(ctx, ""); err == nil {
				err = first.Run(ctx)
			}
		}
		switch {
		case ctx.Err() != nil:
			return nil
		case errors.Is(err, signin.ErrRevoked):
			return err
		case err != nil:
			y.failed(err, false)
		default:
			y.checked(n)
		}
		priority = quota.Background
		select {
		case <-time.After(every):
		case <-y.kick:
			priority = quota.Foreground
		case <-ctx.Done():
			return nil
		}
	}
}

// Refresh asks for an account's changes at once, as the user's own work, instead of at the
// next check. It doesn't wait for them.
func (s *Service) Refresh(name string) error {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return fmt.Errorf("there is no account %q", name)
	}
	for _, kick := range []chan struct{}{y.kick, y.calendarKick} {
		select {
		case kick <- struct{}{}:
		default: // one is asked for already
		}
	}
	return nil
}

// syncing is one account's sync as it runs.
type syncing struct {
	cancel   context.CancelFunc
	done     chan struct{}
	inbox    chan struct{} // closed once the first screen of the inbox is kept
	once     sync.Once
	signedIn time.Time // when this launch signed the account in; zero if it didn't
	onInbox  func(after time.Duration)
	kick     chan struct{} // the user asked for the account's changes

	calendarKick    chan struct{} // the user asked for the calendars to be read again
	calendarProblem string        // why the calendars couldn't be read last time, if they couldn't
	// calendarMu is held while the calendars kept change: by a write the user made, or by a
	// read being kept. calendarWrites counts the writes, so that a read begun before one is
	// read again rather than kept over it.
	calendarMu     sync.Mutex
	calendarWrites int

	mu sync.Mutex
	// told is closed once Gmail has heard the newest change the user made, or given up on
	// it; nil before the first. Each change waits for the one before, so that Gmail hears
	// them in the order they were made (#320).
	told     chan struct{}
	db       *store.Store
	quota    *quota.Limiter
	mailbox  mail.Account
	calendar *calendar.Provider
	// readCalendars reads what the account's calendars hold between two times, from Google or
	// over CalDAV; nil when it has none, or isn't connected yet.
	readCalendars func(ctx context.Context, from, to time.Time) ([]calendar.Calendar, []calendar.Event, error)
	// dav is the account's calendars over CalDAV, to change them through; nil for none.
	dav         *caldav.Provider
	people      *people.Provider  // whom to write to, from Google, when the user turned it on
	tasks       *tasks.Provider   // the account's Google Tasks, when the user turned them on
	palette     map[string]string // Google's fixed colours for events, once read
	name        string            // the account's name in Inkling
	granted     []string          // the permissions the account's grant holds
	identities  []mail.Identity   // the addresses it sends as, once asked for
	began, over time.Time         // when the sync began and finished, this launch
	stage       string
	at          mailsync.Progress
	problem     string
	needsSignIn bool
	inboxAfter  time.Duration
	inboxSeen   bool
	lastCheck   time.Time // when the account's changes were last asked for
	lastChange  time.Time // when some were last applied
}

var stages = map[mailsync.Stage]string{
	mailsync.Labels: "labels", mailsync.Inbox: "inbox", mailsync.Listed: "listed",
	mailsync.Headers: "headers", mailsync.Bodies: "bodies", mailsync.Done: "done",
}

func (y *syncing) progress(p mailsync.Progress) {
	y.mu.Lock()
	y.at, y.stage, y.problem = p, stages[p.Stage], ""
	tell := false
	if p.Stage >= mailsync.Inbox && !y.inboxSeen && !y.signedIn.IsZero() {
		y.inboxAfter, y.inboxSeen, tell = time.Since(y.signedIn), true, true
	}
	if p.Stage == mailsync.Done && y.over.IsZero() {
		y.over = time.Now()
	}
	y.mu.Unlock()
	if tell && y.onInbox != nil {
		y.onInbox(y.inboxAfter)
	}
	if p.Stage >= mailsync.Inbox {
		y.reachedInbox()
	}
}

func (y *syncing) reachedInbox() {
	y.once.Do(func() { close(y.inbox) })
}

func (y *syncing) failed(err error, final bool) {
	y.mu.Lock()
	defer y.mu.Unlock()
	y.problem = err.Error()
	if errors.Is(err, signin.ErrRevoked) {
		y.needsSignIn = true
		y.problem = "The account's sign-in is no longer accepted. Sign in again."
	} else if !final {
		y.problem += " (trying again shortly)"
	}
}

// checked notes that the account's changes were asked for, and n of them applied.
func (y *syncing) checked(n int) {
	y.mu.Lock()
	defer y.mu.Unlock()
	y.problem = ""
	y.lastCheck = time.Now()
	if n > 0 {
		y.lastChange = y.lastCheck
	}
}

func (y *syncing) opened(db *store.Store) { y.mu.Lock(); y.db = db; y.mu.Unlock() }

func (y *syncing) connected(l *quota.Limiter, p mail.Account, c *calendar.Provider, who *people.Provider, todo *tasks.Provider, granted []string) {
	y.mu.Lock()
	y.quota, y.mailbox, y.calendar, y.people, y.tasks, y.granted, y.began = l, p, c, who, todo, granted, time.Now()
	y.mu.Unlock()
}

// reads sets how the account's calendars are read.
func (y *syncing) reads(read func(ctx context.Context, from, to time.Time) ([]calendar.Calendar, []calendar.Event, error)) {
	y.mu.Lock()
	y.readCalendars = read
	y.mu.Unlock()
}

func (y *syncing) database() *store.Store { y.mu.Lock(); defer y.mu.Unlock(); return y.db }

func (y *syncing) fill(s *Status) {
	y.mu.Lock()
	defer y.mu.Unlock()
	s.Stage = y.stage
	s.Headers, s.HeadersKept, s.Bodies, s.BodiesKept = y.at.Headers, y.at.HeadersKept, y.at.Bodies, y.at.BodiesKept
	s.Problem, s.NeedsSignIn = y.problem, y.needsSignIn
	s.ChangesContacts = s.People && slices.Contains(y.granted, signin.Contacts)
	if y.inboxSeen {
		s.InboxMs = y.inboxAfter.Milliseconds()
	}
	if !y.lastCheck.IsZero() {
		s.Checked = y.lastCheck.UTC().Format(time.RFC3339)
	}
	if !y.lastChange.IsZero() {
		s.Changed = y.lastChange.UTC().Format(time.RFC3339Nano)
	}
	if y.quota != nil {
		s.Quota.Background, s.Quota.Foreground = y.quota.InWindow()
		limit, reserve := y.quota.Limits()
		all, background := y.quota.Peaks()
		s.Quota.Peak, s.Quota.BackgroundPeak = all*100/limit, background*100/limit
		s.Quota.Ceiling = (limit - reserve) * 100 / limit
		end := y.over
		if end.IsZero() {
			end = time.Now()
		}
		// The quota is counted over a sliding minute, so work that runs for a span spends at
		// most the span and one more minute's worth: a minute's worth goes at once, at the
		// start. Counted over the span and that minute, steady work reads at its true rate and
		// nothing reads above 100%.
		if took := end.Sub(y.began); took >= time.Minute {
			background, foreground := y.quota.Spent()
			s.Quota.Average = int(float64(background+foreground) / (took + time.Minute).Minutes() * 100 / float64(s.Quota.Limit))
		}
	}
}

// end stops the sync, waits for it, and closes its database.
func (y *syncing) end() {
	y.cancel()
	<-y.done
	y.mu.Lock()
	defer y.mu.Unlock()
	if y.db != nil {
		_ = y.db.Close()
		y.db = nil
	}
}
