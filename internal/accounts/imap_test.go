package accounts

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/risadams/inkling/internal/credentials"
	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/keychain"
)

// The IMAP account the tests add, and its app password: plainly made up.
const (
	imapUser     = "someone@example.org"
	imapPassword = "fake-app-password"
	imapServer   = "imap.example.org"
)

// mailServer is an IMAP server on this machine for the tests, with one account, and what the
// service asked of the door.
type mailServer struct {
	address string
	mu      sync.Mutex
	dialed  []string   // the host:port each connection was opened to
	allowed [][]string // each set of servers the door was told of
}

func newMailServer(t *testing.T) *mailServer {
	t.Helper()
	memory := imapmemserver.New()
	memory.AddUser(imapmemserver.NewUser(imapUser, imapPassword))
	server := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return memory.NewSession(), nil, nil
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
	m := &mailServer{address: l.Addr().String()}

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
		Folder: folder, Keys: keys, HTTP: newGoogle(),
		Now:       time.Now,
		IMAPEvery: 50 * time.Millisecond,
		Retry:     50 * time.Millisecond,
		Mail: func(ctx context.Context, host string, port int) (door.Conn, error) {
			m.mu.Lock()
			m.dialed = append(m.dialed, net.JoinHostPort(host, "993"))
			ok := slices.Contains(allowed, host) && port == door.IMAPS
			m.mu.Unlock()
			if !ok {
				return nil, &door.Refused{Host: host, Why: "not allowed"}
			}
			return (&net.Dialer{}).DialContext(ctx, "tcp", m.address)
		},
		Servers: func(hosts ...string) {
			m.mu.Lock()
			allowed = slices.Clone(hosts)
			m.allowed = append(m.allowed, allowed)
			m.mu.Unlock()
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

	a, err := s.AddIMAP(ctx, " "+imapUser+" ", imapPassword, " IMAP.example.org ")
	if err != nil {
		t.Fatal(err)
	}
	if a.Email != imapUser || a.Kind != KindIMAP || a.Quota.Limit != 0 || a.Problem != "" {
		t.Errorf("added %+v", a)
	}
	if got := m.lastAllowed(); !slices.Equal(got, []string{imapServer}) {
		t.Errorf("the door may reach %v", got)
	}
	done(t, s, a.Name)
	inbox, err := s.Inbox(ctx, a.Name, 10)
	if err != nil || len(inbox) != 2 || inbox[0].Subject != "A second word" {
		t.Errorf("the inbox: %+v %v", inbox, err)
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
	if got := m.lastAllowed(); !slices.Equal(got, []string{imapServer}) {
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
	_, err := s.AddIMAP(t.Context(), imapUser, "wrong", imapServer)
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
	for _, c := range []struct{ address, password, server, says string }{
		{"not an address", imapPassword, imapServer, "isn't an email address"},
		{imapUser, imapPassword, "imap example org", "isn't the name of a server"},
		{imapUser, imapPassword, "imap.exämple.org", "isn't the name of a server"},
		{imapUser, "", imapServer, "app password is empty"},
	} {
		if _, err := s.AddIMAP(ctx, c.address, c.password, c.server); err == nil || !strings.Contains(err.Error(), c.says) {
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
