package accounts

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/risadams/inkling/internal/caldav"
	"github.com/risadams/inkling/internal/caldavtest"
	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/credentials"
	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/keychain"
	"github.com/risadams/inkling/internal/signin"
	"github.com/risadams/inkling/internal/store"
	"github.com/risadams/inkling/internal/xoauth2"
)

// The IMAP account the tests add, and its app password: plainly made up.
const (
	imapUser     = "someone@example.org"
	imapPassword = "fake-app-password"
	imapServer   = "imap.example.org"
	smtpServer   = "smtp.example.org"
)

// mailServer is an IMAP server and an SMTP server on this machine for the tests, with one
// account, and what the service asked of the door.
type mailServer struct {
	address string // the IMAP server's
	smtp    string // the SMTP server's, which starts TLS when asked
	trusted *x509.CertPool
	mu      sync.Mutex
	dialed  []string   // the host:port each connection was opened to
	allowed [][]string // each set of servers the door was told of
	sent    []string   // what the SMTP server was given, as "from to,to: data"

	// For Microsoft accounts: what the service reaches over HTTP, and its browser.
	http   Doer
	listen func() (signin.Answer, error)
	open   func(string) error
	tokens map[string]bool // the access tokens the servers take

	// For calendars over CalDAV: the servers, by host, what the door was told of each time,
	// and the CalDAV server a domain's records name.
	dav          map[string]*caldavtest.Server
	davAllowed   [][]string
	davLookedFor map[string]string
}

// Doer sends a request, as the service's HTTP client does.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

func (m *mailServer) tokenGood(token string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tokens[token]
}

// tokenSession lets the account sign in to IMAP with a token too, over XOAUTH2.
type tokenSession struct {
	movingSession
	m *mailServer
}

// movingSession is what the in-memory server's sessions do, of what the tests' server offers.
type movingSession interface {
	imapserver.Session
	imapserver.SessionMove
}

func (x tokenSession) AuthenticateMechanisms() []string { return []string{xoauth2.Mechanism} }
func (x tokenSession) Authenticate(string) (sasl.Server, error) {
	return xoauth2.Server(func(name, token string) error {
		if name != imapUser || !x.m.tokenGood(token) {
			return imapserver.ErrAuthFailed
		}
		return x.Login(imapUser, imapPassword)
	}), nil
}

// smtpSession is the test SMTP server's side of one connection.
type smtpSession struct {
	m          *mailServer
	signedIn   bool
	from       string
	recipients []string
}

func (x *smtpSession) AuthMechanisms() []string { return []string{sasl.Plain, xoauth2.Mechanism} }
func (x *smtpSession) Auth(mech string) (sasl.Server, error) {
	if mech == xoauth2.Mechanism {
		return xoauth2.Server(func(name, token string) error {
			if name != imapUser || !x.m.tokenGood(token) {
				return smtp.ErrAuthFailed
			}
			x.signedIn = true
			return nil
		}), nil
	}
	return sasl.NewPlainServer(func(_, name, pass string) error {
		if name != imapUser || pass != imapPassword {
			return smtp.ErrAuthFailed
		}
		x.signedIn = true
		return nil
	}), nil
}
func (x *smtpSession) Mail(from string, _ *smtp.MailOptions) error {
	if !x.signedIn {
		return smtp.ErrAuthRequired
	}
	x.from = from
	return nil
}
func (x *smtpSession) Rcpt(to string, _ *smtp.RcptOptions) error {
	x.recipients = append(x.recipients, to)
	return nil
}
func (x *smtpSession) Data(r io.Reader) error {
	data, err := io.ReadAll(r)
	x.m.mu.Lock()
	x.m.sent = append(x.m.sent, x.from+" "+strings.Join(x.recipients, ",")+": "+string(data))
	x.m.mu.Unlock()
	return err
}
func (x *smtpSession) Reset()        { x.from, x.recipients = "", nil }
func (x *smtpSession) Logout() error { return nil }

// smtpServerFor starts the SMTP server, with a certificate for smtpServer.
func (m *mailServer) startSMTP(t *testing.T) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: smtpServer}, DNSNames: []string{smtpServer, microsoftSMTP, microsoftPersonalSMTP},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	m.trusted = x509.NewCertPool()
	m.trusted.AddCert(leaf)
	server := smtp.NewServer(smtp.BackendFunc(func(*smtp.Conn) (smtp.Session, error) { return &smtpSession{m: m}, nil }))
	server.Domain = smtpServer
	server.TLSConfig = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(l) }()
	t.Cleanup(func() { _ = server.Close() })
	m.smtp = l.Addr().String()
}

func (m *mailServer) sentMail() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.sent)
}

func newMailServer(t *testing.T) *mailServer {
	t.Helper()
	memory := imapmemserver.New()
	memory.AddUser(imapmemserver.NewUser(imapUser, imapPassword))
	m := &mailServer{http: newGoogle()}
	server := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return tokenSession{memory.NewSession().(movingSession), m}, nil, nil
		},
		InsecureAuth: true,
		Caps:         imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapSpecialUse: {}, imap.CapMove: {}},
	})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = server.Serve(l) }()
	t.Cleanup(func() { _ = server.Close() })
	m.address = l.Addr().String()
	m.startSMTP(t)

	conn, err := net.Dial("tcp", m.address)
	if err != nil {
		t.Fatal(err)
	}
	admin := imapclient.New(conn, nil)
	defer func() { _ = admin.Close() }()
	if err := admin.Login(imapUser, imapPassword).Wait(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"INBOX", "Sent"} {
		if err := admin.Create(name, nil).Wait(); err != nil {
			t.Fatal(err)
		}
	}
	for i, subject := range []string{"Hello there", "A second word"} {
		raw := "From: Ann <ann@example.net>\r\nTo: " + imapUser + "\r\nSubject: " + subject + "\r\nMessage-ID: <m" + string(rune('a'+i)) + "@example.net>\r\n\r\nWords.\r\n"
		cmd := admin.Append("INBOX", int64(len(raw)), &imap.AppendOptions{Time: time.Now().Add(-time.Duration(2-i) * time.Hour)})
		if _, err := cmd.Write([]byte(raw)); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

// imapService makes a Service whose door reaches the test's mail server, whatever host it is
// asked for, as long as the service said it may.
func (m *mailServer) imapService(t *testing.T, folder string, keys keychain.Keychain) *Service {
	t.Helper()
	var allowed []string
	s := New(Options{
		Folder: folder, Keys: keys, HTTP: m.http, Listen: m.listen, Open: m.open,
		Now:       time.Now,
		IMAPEvery: 50 * time.Millisecond,
		Retry:     50 * time.Millisecond,
		Mail: func(ctx context.Context, host string, port int) (door.Conn, error) {
			m.mu.Lock()
			m.dialed = append(m.dialed, net.JoinHostPort(host, strconv.Itoa(port)))
			ok := slices.Contains(allowed, host)
			m.mu.Unlock()
			to := map[int]string{door.IMAPS: m.address, door.StartTLS: m.smtp}[port]
			if !ok || to == "" {
				return nil, &door.Refused{Host: host, Why: "not allowed"}
			}
			return (&net.Dialer{}).DialContext(ctx, "tcp", to)
		},
		MailTLS: func(host string) *door.TLSConfig {
			return &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: m.trusted, ServerName: host}
		},
		Servers: func(hosts ...string) {
			m.mu.Lock()
			allowed = slices.Clone(hosts)
			m.allowed = append(m.allowed, allowed)
			m.mu.Unlock()
		},
		CalDAVEvery: 50 * time.Millisecond,
		Calendars:   func() caldav.Client { return davDoor{m} },
		CalendarServers: func(hosts ...string) {
			m.mu.Lock()
			m.davAllowed = append(m.davAllowed, slices.Clone(hosts))
			m.mu.Unlock()
		},
		CalDAVServer: func(_ context.Context, domain string) (string, error) {
			m.mu.Lock()
			defer m.mu.Unlock()
			return m.davLookedFor[domain], nil
		},
	})
	if err := s.start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.stop)
	return s
}

func (m *mailServer) lastAllowed() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.allowed) == 0 {
		return nil
	}
	return m.allowed[len(m.allowed)-1]
}

// done waits, on real time, until an account's first sync is done.
func done(t *testing.T, s *Service, name string) Status {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, a := range s.State().Accounts {
			if a.Name == name && a.Stage == "done" {
				return a
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("not done: %+v", s.State())
	return Status{}
}

func TestAddingAnIMAPAccount(t *testing.T) {
	m := newMailServer(t)
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := m.imapService(t, folder, keys)
	ctx := t.Context()

	a, err := s.AddIMAP(ctx, " "+imapUser+" ", imapPassword, " IMAP.example.org ", "SMTP.example.org", door.StartTLS)
	if err != nil {
		t.Fatal(err)
	}
	if a.Email != imapUser || a.Kind != KindIMAP || a.Quota.Limit != 0 || a.Problem != "" {
		t.Errorf("added %+v", a)
	}
	if got := m.lastAllowed(); !slices.Equal(got, []string{imapServer, smtpServer}) {
		t.Errorf("the door may reach %v", got)
	}
	done(t, s, a.Name)
	inbox, err := s.Inbox(ctx, a.Name, 10)
	if err != nil || len(inbox) != 2 || inbox[0].Subject != "A second word" {
		t.Errorf("the inbox: %+v %v", inbox, err)
	}

	// It sends through its SMTP server, and keeps a copy in Sent.
	if err := s.Send(ctx, a.Name, compose.Draft{From: store.Address{Email: imapUser}, To: []store.Address{{Email: "ann@example.net"}}, Bcc: []store.Address{{Email: "bob@example.net"}}, Subject: "Hello back", Text: "Hi."}); err != nil {
		t.Fatal(err)
	}
	if sent := m.sentMail(); len(sent) != 1 || !strings.HasPrefix(sent[0], imapUser+" ann@example.net,bob@example.net: ") || strings.Contains(sent[0], "Bcc") || !strings.Contains(sent[0], "Subject: Hello back") {
		t.Errorf("sent %q", sent)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		found, err := s.List(ctx, a.Name, "SENT", "", 10)
		if err == nil && len(found.Conversations) == 1 && found.Conversations[0].Subject == "Hello back" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the copy in Sent: %+v %v", found, err)
		}
		time.Sleep(50 * time.Millisecond)
	}

	// The password is in the keychain, and the list of accounts names the server but holds
	// no secret.
	if got, err := credentials.New(keys).Password(a.Name); err != nil || got != imapPassword {
		t.Errorf("the keychain holds %q %v", got, err)
	}
	data, err := os.ReadFile(filepath.Join(folder, bookFile))
	if err != nil || bytes.Contains(data, []byte(imapPassword)) || !bytes.Contains(data, []byte(`"server": "imap.example.org"`)) && !bytes.Contains(data, []byte(`"server":"imap.example.org"`)) {
		t.Errorf("the list of accounts holds %s (%v)", data, err)
	}

	// At the next launch the account comes back, and the door is told of its server first.
	s.stop()
	again := m.imapService(t, folder, keys)
	if got := m.lastAllowed(); !slices.Equal(got, []string{imapServer, smtpServer}) {
		t.Errorf("at the next launch the door may reach %v", got)
	}
	done(t, again, a.Name)

	// Removed, its password goes, and the door is closed to its server.
	if err := again.Remove(ctx, a.Name); err != nil {
		t.Fatal(err)
	}
	if _, err := credentials.New(keys).Password(a.Name); !errors.Is(err, credentials.ErrNotFound) {
		t.Errorf("the password after removing: %v", err)
	}
	if got := m.lastAllowed(); len(got) != 0 {
		t.Errorf("after removing, the door may reach %v", got)
	}
}

func TestAnIMAPAccountThatCantSignInIsntAdded(t *testing.T) {
	m := newMailServer(t)
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := m.imapService(t, folder, keys)
	_, err := s.AddIMAP(t.Context(), imapUser, "wrong", imapServer, smtpServer, door.StartTLS)
	if err == nil || !strings.Contains(err.Error(), "didn't accept") {
		t.Errorf("a wrong password: %v", err)
	}
	if st := s.State(); len(st.Accounts) != 0 {
		t.Errorf("kept %+v", st.Accounts)
	}
	if got := m.lastAllowed(); len(got) != 0 {
		t.Errorf("the door may still reach %v", got)
	}
	if _, err := os.Stat(filepath.Join(folder, bookFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the list of accounts was written: %v", err)
	}
}

func TestWhatAddingOverIMAPRefuses(t *testing.T) {
	m := newMailServer(t)
	s := m.imapService(t, t.TempDir(), keychain.NewMemory())
	ctx := t.Context()
	for _, c := range []struct {
		address, password, server, smtp string
		port                            int
		says                            string
	}{
		{"not an address", imapPassword, imapServer, smtpServer, door.StartTLS, "isn't an email address"},
		{imapUser, imapPassword, "imap example org", smtpServer, door.StartTLS, "isn't the name of a server"},
		{imapUser, imapPassword, "imap.exämple.org", smtpServer, door.StartTLS, "isn't the name of a server"},
		{imapUser, imapPassword, imapServer, "", door.StartTLS, "isn't the name of a sending server"},
		{imapUser, imapPassword, imapServer, smtpServer, 25, "465 or 587"},
		{imapUser, "", imapServer, smtpServer, door.StartTLS, "app password is empty"},
	} {
		if _, err := s.AddIMAP(ctx, c.address, c.password, c.server, c.smtp, c.port); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s at %s: %v, want it to say %q", c.address, c.server, err, c.says)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.dialed) != 0 {
		t.Errorf("connected for nothing: %v", m.dialed)
	}
}

func TestServerForAnAddress(t *testing.T) {
	s := New(Options{Folder: t.TempDir(), Keys: keychain.NewMemory()})
	if k := s.ServerFor("someone@example.org"); k != (Server{}) {
		t.Errorf("a provider Inkling doesn't know: %+v", k)
	}
}

func TestOpeningWhereAppPasswordsAreMade(t *testing.T) {
	var opened []string
	s := New(Options{Folder: t.TempDir(), Keys: keychain.NewMemory(), Open: func(address string) error { opened = append(opened, address); return nil }})
	if err := s.OpenServerHelp("someone@example.org"); err == nil {
		t.Error("a provider Inkling doesn't know")
	}
	if len(opened) != 0 {
		t.Errorf("opened %v", opened)
	}
	if err := s.openHelp(Server{Provider: "Example", Help: "https://help.example/app-passwords"}); err != nil || !slices.Equal(opened, []string{"https://help.example/app-passwords"}) {
		t.Errorf("opened %v %v", opened, err)
	}
}
