package accounts

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/imap"
	"github.com/risadams/inkling/internal/mailsync"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/smtp"
	"github.com/risadams/inkling/internal/store"
)

// How long an IMAP account's server may take to answer while it is being added.
const addingTime = 30 * time.Second

// ErrNoIMAP is the error for adding an IMAP account when Inkling can't reach mail servers.
var ErrNoIMAP = errors.New("accounts: Inkling can't reach mail servers here")

// status is what the page is told of an account before its sync says more.
func (a account) status() Status {
	st := Status{Name: a.Name, Email: a.Email, People: a.People, Tasks: a.Tasks, Labels: a.Labels, Filters: a.Filters, Kind: "google"}
	if a.overIMAP() {
		st.Kind = a.Kind
		if hosts := a.calDAVHosts(); a.CalDAV != "" && len(hosts) > 0 {
			st.CalDAV = hosts[0]
		}
	} else {
		st.Quota = Quota{Limit: quota.GmailPerMinute}
	}
	return st
}

// tellServers tells the door which mail servers the accounts have. s.mu is held.
func (s *Service) tellServers() {
	if s.o.Servers == nil {
		return
	}
	var hosts []string
	for _, a := range s.book.Accounts {
		if a.overIMAP() {
			hosts = append(hosts, a.Server, a.SMTP)
		}
	}
	s.o.Servers(hosts...)
}

// Server is what Inkling suggests for adding an address over IMAP.
type Server = imap.Known

// ServerFor says what Inkling knows of an address's provider, for adding it over IMAP: its
// server, where its users make an app password, or why it is added another way. It is empty
// for a provider Inkling doesn't know: the user gives the server.
func (s *Service) ServerFor(address string) Server {
	k, _ := imap.Lookup(address)
	return k
}

// OpenServerHelp opens, in the user's browser, the page where users of an address's provider
// make an app password: only that page, from Inkling's own list, and nothing the page gives.
func (s *Service) OpenServerHelp(address string) error {
	k, _ := imap.Lookup(address)
	return s.openHelp(k)
}

func (s *Service) openHelp(k imap.Known) error {
	if k.Help == "" {
		return errors.New("there is no page Inkling knows of for this provider's app passwords")
	}
	if s.o.Open == nil {
		return errors.New("accounts: there is no browser to open")
	}
	return s.o.Open(k.Help)
}

// AddIMAP adds an account reached over IMAP: the address, an app password the provider made
// for Inkling, the IMAP server, reached over TLS on 993, and the SMTP server it sends through,
// on 465 or 587 (ADR 0015). Both servers are asked to sign the account in before anything is
// kept, so a wrong password or server is said at once. The password is kept in the keychain,
// and the account's mail is synced as Google's is. Adding an address that is there already
// replaces its password and servers.
func (s *Service) AddIMAP(ctx context.Context, address, password, server, smtpServer string, smtpPort int) (Status, error) {
	if s.o.Mail == nil || s.o.Servers == nil || s.o.MailTLS == nil {
		return Status{}, ErrNoIMAP
	}
	parsed, err := mail.ParseAddress(strings.TrimSpace(address))
	if err != nil || parsed.Address != strings.TrimSpace(address) {
		return Status{}, errors.New("that isn't an email address")
	}
	address = parsed.Address
	if k, ok := imap.Lookup(address); ok && k.Elsewhere != "" {
		return Status{}, errors.New(k.Elsewhere)
	}
	server = strings.ToLower(strings.TrimSpace(server))
	if !aHost(server) {
		return Status{}, errors.New("that isn't the name of a server, such as imap.example.com")
	}
	smtpServer = strings.ToLower(strings.TrimSpace(smtpServer))
	if !aHost(smtpServer) {
		return Status{}, errors.New("that isn't the name of a sending server, such as smtp.example.com")
	}
	if smtpPort != door.Submission && smtpPort != door.StartTLS {
		return Status{}, errors.New("a sending server is reached on 465 or 587")
	}
	if password == "" {
		return Status{}, errors.New("the app password is empty")
	}

	s.mu.Lock()
	known, isKnown := s.book.byEmail(address)
	if isKnown && known.Kind != KindIMAP {
		s.mu.Unlock()
		return Status{}, errors.New("that address is in Inkling already, signed in another way")
	}
	// The door is told of the server first, to try it; if the account isn't added, it is
	// told of the accounts' servers again.
	s.tryServers(server, smtpServer)
	s.mu.Unlock()
	added := false
	defer func() {
		if !added {
			s.mu.Lock()
			s.tellServers()
			s.mu.Unlock()
		}
	}()

	trying, cancel := context.WithTimeout(ctx, addingTime)
	defer cancel()
	trial := account{Email: address, Server: server, SMTP: smtpServer, SMTPPort: smtpPort}
	probe := s.imapProvider(trial, password, nil)
	_, err = probe.Labels(trying)
	_ = probe.Close()
	switch {
	case errors.Is(err, imap.ErrSignIn):
		return Status{}, errors.New("the server didn't accept that address and app password")
	case err != nil:
		return Status{}, fmt.Errorf("the server couldn't be reached: %w", err)
	}
	err = smtp.Check(trying, s.smtpConfig(trial, password, nil))
	switch {
	case errors.Is(err, smtp.ErrSignIn):
		return Status{}, errors.New("the sending server didn't accept that address and app password")
	case err != nil:
		return Status{}, fmt.Errorf("the sending server couldn't be reached: %w", err)
	}

	s.mu.Lock()
	b := s.book
	a := known
	if !isKnown {
		if a.Name, err = newName(); err != nil {
			s.mu.Unlock()
			return Status{}, err
		}
		a.Email, a.Added, a.Kind = address, time.Now().UTC(), KindIMAP
	}
	a.Server, a.SMTP, a.SMTPPort = server, smtpServer, smtpPort
	if err := s.vault.PutPassword(a.Name, password); err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	b.Accounts = replaced(b.Accounts, a)
	if err := b.write(s.o.Folder); err != nil {
		s.mu.Unlock()
		return Status{}, err
	}
	s.book = b
	added = true
	s.tellServers()
	old := s.syncs[a.Name]
	delete(s.syncs, a.Name)
	s.mu.Unlock()
	if old != nil {
		old.end()
	}

	s.mu.Lock()
	y := s.startSync(a, signin.Token{}, time.Now())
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
	return status, nil
}

// replaced is a list of accounts with one put in, in place of the one of its name if there is
// one, or at the end.
func replaced(list []account, a account) []account {
	out := make([]account, 0, len(list)+1)
	put := false
	for _, x := range list {
		if x.Name == a.Name {
			x, put = a, true
		}
		out = append(out, x)
	}
	if !put {
		out = append(out, a)
	}
	return out
}

// aHost reports whether s is a host's name: letters, digits, dots and dashes, in plain ASCII,
// with a dot in it.
func aHost(s string) bool {
	if s == "" || len(s) > 253 || !strings.Contains(s, ".") || strings.HasPrefix(s, ".") || strings.HasSuffix(s, ".") {
		return false
	}
	for _, r := range s {
		letter, digit := r >= 'a' && r <= 'z', r >= '0' && r <= '9'
		if r > unicode.MaxASCII || !letter && !digit && r != '.' && r != '-' {
			return false
		}
	}
	return true
}

// tryServers lets the door reach some servers beside the accounts', to try them before an
// account is added. s.mu is held.
func (s *Service) tryServers(hosts ...string) {
	for _, a := range s.book.Accounts {
		if a.overIMAP() {
			hosts = append(hosts, a.Server, a.SMTP)
		}
	}
	s.o.Servers(hosts...)
}

// imapProvider is the IMAP provider for an account, signing in with a password, or with a
// token when token is given.
func (s *Service) imapProvider(a account, password string, token func(context.Context) (string, error)) *imap.Provider {
	server := a.Server
	return imap.New(imap.Config{
		Dial:     func(ctx context.Context) (door.Conn, error) { return s.o.Mail(ctx, server, door.IMAPS) },
		User:     a.Email,
		Password: password,
		Token:    token,
		Window:   mailsync.DefaultWindow.Headers,
		Address:  a.Email,
		Send: func(ctx context.Context, from string, raw []byte) error {
			return smtp.Send(ctx, s.smtpConfig(a, password, token), from, raw)
		},
	})
}

// smtpConfig is how an account reaches its sending server.
func (s *Service) smtpConfig(a account, password string, token func(context.Context) (string, error)) smtp.Config {
	cfg := smtp.Config{
		Dial:     func(ctx context.Context) (door.Conn, error) { return s.o.Mail(ctx, a.SMTP, a.SMTPPort) },
		User:     a.Email,
		Password: password,
		Token:    token,
	}
	if a.SMTPPort == door.StartTLS {
		cfg.StartTLS = s.o.MailTLS(a.SMTP)
	}
	return cfg
}

// syncIMAP is an IMAP account's sync: its mail alone, as there are no calendars with it. A
// Microsoft account signs in with tokens, starting from the one its sign-in gave, if any.
func (s *Service) syncIMAP(ctx context.Context, a account, token signin.Token, y *syncing) error {
	if s.o.Mail == nil || s.o.MailTLS == nil {
		return ErrNoIMAP
	}
	var password string
	var tokens func(context.Context) (string, error)
	if a.Kind == KindMicrosoft {
		tokens = (&microsoftTokens{s: s, name: a.Name, token: token}).get
	} else {
		var err error
		if password, err = s.vault.Password(a.Name); err != nil {
			return fmt.Errorf("the account's app password can't be read from the keychain: %w", err)
		}
	}
	db, err := store.Open(s.o.Folder, a.Name, s.o.Keys, store.Options{})
	if err != nil {
		return err
	}
	y.opened(db)
	provider := s.imapProvider(a, password, tokens)
	defer func() { _ = provider.Close() }()
	y.connected(nil, provider, nil, nil, nil, nil)
	if a.CalDAV != "" && password != "" {
		// Its calendars over CalDAV, kept alongside its mail as Google's are (ADR 0016).
		dav, err := s.calDAVProvider(a, password)
		if err != nil {
			return err
		}
		y.reads(calDAVReader(dav))
		y.mu.Lock()
		y.dav = dav
		y.mu.Unlock()
		calendarCtx, stopCalendars := context.WithCancel(ctx)
		var following sync.WaitGroup
		following.Go(func() { s.followCalendars(calendarCtx, y, db, s.o.CalDAVEvery) })
		defer func() {
			stopCalendars()
			following.Wait()
		}()
	} else if kept, err := db.KeptCalendars(ctx); err == nil && len(kept) > 0 {
		// Calendars it no longer has here, forgotten.
		if err := db.KeepCalendars(ctx, store.Calendars{}); err != nil {
			return err
		}
	}
	return s.keep(ctx, a, y, db, provider, s.o.IMAPEvery)
}
