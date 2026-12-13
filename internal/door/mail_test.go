package door

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"sync"
	"testing"
)

// mailWorld stands in for the mail servers: one TLS listener answers as every host, with a
// certificate for imap.mail.example and smtp.mail.example only, and greets whoever connects.
type mailWorld struct {
	door   *Door
	mu     sync.Mutex
	dialed []string
}

func newMailWorld(t *testing.T) *mailWorld {
	t.Helper()
	authority, authorityKey := certificate(t, nil, nil, "the tests' authority")
	leaf, leafKey := certificate(t, authority, authorityKey, "imap.mail.example", "smtp.mail.example")
	roots := x509.NewCertPool()
	roots.AddCert(authority)
	l, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{leaf.Raw}, PrivateKey: leafKey}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				_, _ = c.Write([]byte("* OK ready\r\n"))
				_, _ = bufio.NewReader(c).ReadString('\n')
			}()
		}
	}()
	w := &mailWorld{}
	w.door = open(roots, func(ctx context.Context, network, address string) (net.Conn, error) {
		w.mu.Lock()
		w.dialed = append(w.dialed, address)
		w.mu.Unlock()
		return (&net.Dialer{}).DialContext(ctx, network, l.Addr().String())
	})
	return w
}

func TestMailReachesOnlyTheServersOfAccounts(t *testing.T) {
	w := newMailWorld(t)
	refused := func(host string, port int) {
		t.Helper()
		var r *Refused
		if _, err := w.door.Mail(t.Context(), host, port); !errors.As(err, &r) {
			t.Errorf("%s:%d: %v, want it refused", host, port, err)
		}
	}
	refused("imap.mail.example", IMAPS) // no account has it yet

	w.door.Servers("IMAP.mail.example ", "smtp.mail.example", "")
	c, err := w.door.Mail(t.Context(), "imap.MAIL.example", IMAPS)
	if err != nil {
		t.Fatal(err)
	}
	greeting, err := bufio.NewReader(c).ReadString('\n')
	if err != nil || greeting != "* OK ready\r\n" {
		t.Errorf("greeted %q, %v", greeting, err)
	}
	_ = c.Close()
	if c, err := w.door.Mail(t.Context(), "smtp.mail.example", Submission); err != nil {
		t.Error(err)
	} else {
		_ = c.Close()
	}

	// On 587 the connection is plain until TLS is started, with the door's settings.
	if c, err := w.door.Mail(t.Context(), "smtp.mail.example", StartTLS); err != nil {
		t.Error(err)
	} else {
		secured := tls.Client(c, w.door.MailTLS("SMTP.mail.example"))
		if greeting, err := bufio.NewReader(secured).ReadString('\n'); err != nil || greeting != "* OK ready\r\n" {
			t.Errorf("greeted over TLS started later: %q, %v", greeting, err)
		}
		_ = secured.Close()
	}

	refused("imap.mail.example", 143)   // IMAP without TLS
	refused("imap.mail.example", 443)   // not a mail port
	refused("pop.mail.example", IMAPS)  // not an account's server
	refused("mail.example", IMAPS)      // nothing over a listed name
	refused("", IMAPS)                  // no host
	refused("imap.mаil.example", IMAPS) // a Cyrillic а
	w.door.Servers("smtp.mail.example") // the IMAP account is removed
	refused("imap.mail.example", IMAPS)

	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.dialed) != 3 {
		t.Errorf("dialed %v, want only the three allowed", w.dialed)
	}
}

func TestMailChecksTheServersCertificate(t *testing.T) {
	w := newMailWorld(t)
	w.door.Servers("impostor.example")
	_, err := w.door.Mail(t.Context(), "impostor.example", IMAPS)
	var wrong x509.HostnameError
	if !errors.As(err, &wrong) {
		t.Errorf("a certificate for other names: %v", err)
	}
}

func TestTLSStartedLaterChecksTheServersCertificate(t *testing.T) {
	w := newMailWorld(t)
	w.door.Servers("impostor.example")
	c, err := w.door.Mail(t.Context(), "impostor.example", StartTLS)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	var wrong x509.HostnameError
	if err := tls.Client(c, w.door.MailTLS("impostor.example")).HandshakeContext(t.Context()); !errors.As(err, &wrong) {
		t.Errorf("a certificate for other names: %v", err)
	}
}

func TestMailPortIsAskedOfEveryConnection(t *testing.T) {
	for address, ok := range map[string]bool{"192.0.2.1:993": true, "192.0.2.1:465": true, "192.0.2.1:587": true, "192.0.2.1:143": false, "192.0.2.1:443": false, "nonsense": false} {
		if err := mailPort("tcp", address, nil); (err == nil) != ok {
			t.Errorf("%s: %v", address, err)
		}
	}
}
