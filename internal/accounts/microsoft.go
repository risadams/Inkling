package accounts

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/smtp"
)

// Microsoft's servers, for work, school and personal accounts alike (ADR 0015). Personal
// accounts send through their own SMTP server.
const (
	microsoftIMAP         = "outlook.office365.com"
	microsoftSMTP         = "smtp.office365.com"
	microsoftPersonalSMTP = "smtp-mail.outlook.com"
)

// microsoftPersonal is the domains of Microsoft's personal accounts.
var microsoftPersonal = []string{"outlook.com", "hotmail.com", "live.com", "msn.com"}

// ErrNoMicrosoft is the error for signing in to Microsoft before the user gave the application
// ID of their Entra registration.
var ErrNoMicrosoft = errors.New("there is no Microsoft registration to sign in through: add its application ID first")

// anApplicationID is what an Entra application (client) ID looks like: a GUID.
var anApplicationID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// SaveMicrosoft keeps the application ID of the app the user registered in Microsoft Entra,
// for Microsoft sign-ins from now on. It has no secret: a desktop app's registration is a
// public client. Accounts that signed in through another keep working until they sign in again.
func (s *Service) SaveMicrosoft(id string) error {
	id = strings.ToLower(strings.TrimSpace(id))
	if !anApplicationID.MatchString(id) {
		return errors.New("that isn't an application ID: it looks like 00000000-0000-0000-0000-000000000000")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.book
	b.Microsoft = id
	if err := b.write(s.o.Folder); err != nil {
		return err
	}
	s.book = b
	return nil
}

// SignInMicrosoft adds a Microsoft account, or signs one in again: work, school or personal,
// in the user's browser, through their Entra registration. Its mail comes over IMAP and goes
// over SMTP, with tokens (ADR 0015). Both servers are tried before anything is kept, as an
// organisation can turn either off for its people.
func (s *Service) SignInMicrosoft(ctx context.Context, hint string) (Status, error) {
	if s.o.Mail == nil || s.o.Servers == nil || s.o.MailTLS == nil {
		return Status{}, ErrNoIMAP
	}
	s.mu.Lock()
	id := s.book.Microsoft
	s.mu.Unlock()
	if id == "" {
		return Status{}, ErrNoMicrosoft
	}
	r, err := signin.MicrosoftFlow{ClientID: id, HTTP: s.o.HTTP, Listen: s.o.Listen, Open: s.o.Open, Hint: hint}.Run(ctx)
	if err != nil {
		return Status{}, err
	}
	signedIn := time.Now()
	if len(r.Missing) > 0 {
		return Status{}, fmt.Errorf("not everything Inkling asked Microsoft for was granted: %s", strings.Join(r.Missing, ", "))
	}

	a := account{Email: r.Email, Kind: KindMicrosoft, Server: microsoftIMAP, SMTP: microsoftSMTP, SMTPPort: door.StartTLS, Client: id}
	if at := strings.LastIndexByte(r.Email, '@'); at >= 0 && containsFold(microsoftPersonal, r.Email[at+1:]) {
		a.SMTP = microsoftPersonalSMTP
	}
	s.mu.Lock()
	known, isKnown := s.book.byEmail(r.Email)
	if isKnown && known.Kind != KindMicrosoft {
		s.mu.Unlock()
		return Status{}, errors.New("that address is in Inkling already, signed in another way")
	}
	s.tryServers(a.Server, a.SMTP)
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
	token := func(context.Context) (string, error) { return r.Access, nil }
	probe := s.imapProvider(a, "", token)
	_, err = probe.Labels(trying)
	_ = probe.Close()
	if err != nil {
		return Status{}, fmt.Errorf("the IMAP server didn't let the account in; its organisation may have turned IMAP off: %w", err)
	}
	if err := smtp.Check(trying, s.smtpConfig(a, "", token)); err != nil {
		return Status{}, fmt.Errorf("the SMTP server didn't let the account send; its organisation may have turned SMTP sign-in off: %w", err)
	}

	s.mu.Lock()
	b := s.book
	if isKnown {
		a.Name, a.Added, a.InboxMs = known.Name, known.Added, known.InboxMs
	} else {
		if a.Name, err = newName(); err != nil {
			s.mu.Unlock()
			return Status{}, err
		}
		a.Added = time.Now().UTC()
	}
	if err := s.vault.PutGrant(a.Name, r.Grant); err != nil {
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
	return status, nil
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

// microsoftTokens gives a Microsoft account's access tokens, renewing them with its grant a
// minute before they run out, and keeping the refresh token Microsoft hands back each time.
type microsoftTokens struct {
	s    *Service
	name string

	mu    sync.Mutex
	token signin.Token
}

func (t *microsoftTokens) get(ctx context.Context) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.token.Access != "" && time.Now().Add(time.Minute).Before(t.token.Expiry) {
		return t.token.Access, nil
	}
	g, err := t.s.vault.Grant(t.name)
	if err != nil {
		return "", fmt.Errorf("the account's sign-in can't be read from the keychain: %w", err)
	}
	fresh, refresh, err := signin.MicrosoftRefresh(ctx, t.s.o.HTTP, g.Client, g)
	if err != nil {
		return "", err
	}
	if refresh != "" && refresh != g.Refresh {
		g.Refresh = refresh
		if err := t.s.vault.PutGrant(t.name, g); err != nil {
			return "", fmt.Errorf("the account's renewed sign-in can't be kept in the keychain: %w", err)
		}
	}
	t.token = fresh
	return fresh.Access, nil
}
