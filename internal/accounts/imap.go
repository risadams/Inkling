package accounts

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/imap"
	"github.com/risadams/inkling/internal/mailsync"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/store"
)

// How long an IMAP account's server may take to answer while it is being added.
const addingTime = 30 * time.Second

// ErrNoIMAP is the error for adding an IMAP account when Inkling can't reach mail servers.
var ErrNoIMAP = errors.New("accounts: Inkling can't reach mail servers here")

// status is what the page is told of an account before its sync says more.
func (a account) status() Status {
	st := Status{Name: a.Name, Email: a.Email, People: a.People, Tasks: a.Tasks, Labels: a.Labels, Filters: a.Filters, Kind: "google"}
	if a.Kind == KindIMAP {
		st.Kind = KindIMAP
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
		if a.Kind == KindIMAP {
			hosts = append(hosts, a.Server)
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
// for Inkling, and the IMAP server, reached over TLS on 993 (ADR 0015). The server is asked
// to sign the account in before anything is kept, so a wrong password or server is said at
// once. The password is kept in the keychain, and the account's mail is synced as Google's
// is. Adding an address that is there already replaces its password and server.
func (s *Service) AddIMAP(ctx context.Context, address, password, server string) (Status, error) {
	if s.o.Mail == nil || s.o.Servers == nil {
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
	if password == "" {
		return Status{}, errors.New("the app password is empty")
	}

	s.mu.Lock()
	known, isKnown := s.book.byEmail(address)
	if isKnown && known.Kind != KindIMAP {
		s.mu.Unlock()
		return Status{}, errors.New("that address is a Google account in Inkling already")
	}
	// The door is told of the server first, to try it; if the account isn't added, it is
	// told of the accounts' servers again.
	hosts := []string{server}
	for _, a := range s.book.Accounts {
		if a.Kind == KindIMAP {
			hosts = append(hosts, a.Server)
		}
	}
	s.o.Servers(hosts...)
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
	probe := s.imapProvider(account{Email: address, Server: server}, password)
	_, err = probe.Labels(trying)
	_ = probe.Close()
	switch {
	case errors.Is(err, imap.ErrSignIn):
		return Status{}, errors.New("the server didn't accept that address and app password")
	case err != nil:
		return Status{}, fmt.Errorf("the server couldn't be reached: %w", err)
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
	a.Server = server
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

// imapProvider is the IMAP provider for an account, signing in with a password.
func (s *Service) imapProvider(a account, password string) *imap.Provider {
	server := a.Server
	return imap.New(imap.Config{
		Dial:     func(ctx context.Context) (door.Conn, error) { return s.o.Mail(ctx, server, door.IMAPS) },
		User:     a.Email,
		Password: password,
		Window:   mailsync.DefaultWindow.Headers,
		Address:  a.Email,
	})
}

// syncIMAP is an IMAP account's sync: its mail alone, as there are no calendars with it.
func (s *Service) syncIMAP(ctx context.Context, a account, y *syncing) error {
	if s.o.Mail == nil {
		return ErrNoIMAP
	}
	password, err := s.vault.Password(a.Name)
	if err != nil {
		return fmt.Errorf("the account's app password can't be read from the keychain: %w", err)
	}
	db, err := store.Open(s.o.Folder, a.Name, s.o.Keys, store.Options{})
	if err != nil {
		return err
	}
	y.opened(db)
	provider := s.imapProvider(a, password)
	defer func() { _ = provider.Close() }()
	y.connected(nil, provider, nil, nil, nil, nil)
	return s.keep(ctx, a, y, db, provider, s.o.IMAPEvery)
}
