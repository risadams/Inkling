package smtp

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
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/risadams/inkling/internal/xoauth2"
)

// Plainly made up.
const (
	user     = "someone@example.org"
	password = "fake-app-password"
	host     = "smtp.example.org"
)

// sent is what the test server was given.
type sent struct {
	mu   sync.Mutex
	from string
	to   []string
	data []byte
	auth bool
}

type session struct{ s *sent }

func (x session) AuthMechanisms() []string { return []string{sasl.Plain, xoauth2.Mechanism} }
func (x session) Auth(mech string) (sasl.Server, error) {
	if mech == xoauth2.Mechanism {
		return xoauth2.Server(func(name, token string) error {
			if name != user || token != "fake-token" {
				return smtp.ErrAuthFailed
			}
			x.s.mu.Lock()
			x.s.auth = true
			x.s.mu.Unlock()
			return nil
		}), nil
	}
	return sasl.NewPlainServer(func(_, name, pass string) error {
		if name != user || pass != password {
			return smtp.ErrAuthFailed
		}
		x.s.mu.Lock()
		x.s.auth = true
		x.s.mu.Unlock()
		return nil
	}), nil
}
func (x session) Mail(from string, _ *smtp.MailOptions) error {
	x.s.mu.Lock()
	defer x.s.mu.Unlock()
	if !x.s.auth {
		return smtp.ErrAuthRequired
	}
	x.s.from = from
	return nil
}
func (x session) Rcpt(to string, _ *smtp.RcptOptions) error {
	x.s.mu.Lock()
	x.s.to = append(x.s.to, to)
	x.s.mu.Unlock()
	return nil
}
func (x session) Data(r io.Reader) error {
	b, err := io.ReadAll(r)
	x.s.mu.Lock()
	x.s.data = b
	x.s.mu.Unlock()
	return err
}
func (session) Reset()        {}
func (session) Logout() error { return nil }

// server is an SMTP server on this machine, with a certificate for host, and the TLS a
// client trusts it with. startTLS says whether it starts TLS when asked (587), rather than
// speaking it from the first byte (465).
func server(t *testing.T, startTLS bool) (*sent, Config) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: host}, DNSNames: []string{host},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	trusted := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: host}

	s := &sent{}
	srv := smtp.NewServer(smtp.BackendFunc(func(*smtp.Conn) (smtp.Session, error) { return session{s}, nil }))
	srv.Domain = host
	srv.TLSConfig = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	var l net.Listener
	if startTLS {
		l, err = net.Listen("tcp", "127.0.0.1:0")
	} else {
		l, err = tls.Listen("tcp", "127.0.0.1:0", srv.TLSConfig)
	}
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(l) }()
	t.Cleanup(func() { _ = srv.Close() })

	cfg := Config{User: user, Password: password}
	if startTLS {
		cfg.StartTLS = trusted
		cfg.Dial = func(ctx context.Context) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", l.Addr().String())
		}
	} else {
		cfg.Dial = func(ctx context.Context) (net.Conn, error) {
			return (&tls.Dialer{Config: trusted}).DialContext(ctx, "tcp", l.Addr().String())
		}
	}
	return s, cfg
}

const message = "From: Someone <someone@example.org>\r\n" +
	"To: Ann <ann@example.net>, bob@example.net\r\n" +
	"Cc: \"Cy, the third\" <cy@example.net>\r\n" +
	"Bcc: dee@example.net,\r\n eve@example.net\r\n" +
	"Subject: Hello\r\n" +
	"\r\n" +
	"Bcc: this line is the body's, and stays.\r\n"

func TestSendingOverTLSFromTheStart(t *testing.T) {
	s, cfg := server(t, false)
	if err := Send(t.Context(), cfg, user, []byte(message)); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.from != user || !slices.Equal(s.to, []string{"ann@example.net", "bob@example.net", "cy@example.net", "dee@example.net", "eve@example.net"}) {
		t.Errorf("from %q to %v", s.from, s.to)
	}
	if bytes.Contains(s.data, []byte("dee@")) || bytes.Contains(s.data, []byte("eve@")) || !bytes.Contains(s.data, []byte("Bcc: this line is the body's")) || !bytes.Contains(s.data, []byte("Subject: Hello")) {
		t.Errorf("sent %q", s.data)
	}
}

func TestSendingAfterStartingTLS(t *testing.T) {
	s, cfg := server(t, true)
	if err := Check(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	if err := Send(t.Context(), cfg, user, []byte(message)); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.to) != 5 {
		t.Errorf("to %v", s.to)
	}
}

func TestAWrongPasswordIsSaid(t *testing.T) {
	_, cfg := server(t, true)
	cfg.Password = "wrong"
	if err := Check(t.Context(), cfg); !errors.Is(err, ErrSignIn) {
		t.Errorf("a wrong password: %v", err)
	}
}

func TestNothingIsSaidWithoutTLS(t *testing.T) {
	// A server on 587 that is asked to start TLS, and can't: the password isn't given to it.
	s, cfg := server(t, true)
	cfg.StartTLS = nil
	if err := Check(t.Context(), cfg); !errors.Is(err, ErrNoTLS) {
		t.Errorf("without TLS: %v", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.auth {
		t.Error("signed in without TLS")
	}

	// And one that offers no STARTTLS.
	plain := smtp.NewServer(smtp.BackendFunc(func(*smtp.Conn) (smtp.Session, error) { return session{&sent{}}, nil }))
	plain.AllowInsecureAuth = true
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = plain.Serve(l) }()
	defer func() { _ = plain.Close() }()
	cfg.Dial = func(ctx context.Context) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "tcp", l.Addr().String())
	}
	cfg.StartTLS = &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	if err := Check(t.Context(), cfg); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Errorf("a server without STARTTLS: %v", err)
	}
}

func TestTheServersCertificateIsChecked(t *testing.T) {
	_, cfg := server(t, true)
	cfg.StartTLS = &tls.Config{ServerName: "impostor.example", RootCAs: cfg.StartTLS.RootCAs, MinVersion: tls.VersionTLS12}
	var wrong x509.HostnameError
	if err := Check(t.Context(), cfg); !errors.As(err, &wrong) {
		t.Errorf("a certificate for another name: %v", err)
	}
}

func TestTheEnvelope(t *testing.T) {
	if _, _, err := Envelope([]byte("Subject: to no one\r\n\r\nWords.\r\n")); !errors.Is(err, ErrNoRecipients) {
		t.Errorf("no one: %v", err)
	}
	to, data, err := Envelope([]byte("To: a@example.net\nBCC: b@example.net\nSubject: s\n\nbody\n"))
	if err != nil || !slices.Equal(to, []string{"a@example.net", "b@example.net"}) || string(data) != "To: a@example.net\nSubject: s\n\nbody\n" {
		t.Errorf("%v %q %v", to, data, err)
	}
}

func TestAnEndedContextStopsIt(t *testing.T) {
	_, cfg := server(t, false)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := Send(ctx, cfg, user, []byte(message)); !errors.Is(err, context.Canceled) {
		t.Errorf("sent with the context ended: %v", err)
	}
}

func TestSigningInWithAToken(t *testing.T) {
	s, cfg := server(t, true)
	cfg.Password = ""
	cfg.Token = func(context.Context) (string, error) { return "fake-token", nil }
	if err := Send(t.Context(), cfg, user, []byte(message)); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	if len(s.to) != 5 {
		t.Errorf("to %v", s.to)
	}
	s.mu.Unlock()
	cfg.Token = func(context.Context) (string, error) { return "stale-token", nil }
	if err := Check(t.Context(), cfg); !errors.Is(err, ErrSignIn) {
		t.Errorf("a token turned down: %v", err)
	}
	cfg.Token = func(context.Context) (string, error) { return "", errors.New("no grant") }
	if err := Check(t.Context(), cfg); err == nil || !strings.Contains(err.Error(), "no grant") {
		t.Errorf("no token: %v", err)
	}
}
