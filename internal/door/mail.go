package door

import (
	"context"
	"crypto/tls"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The ports a mail server is reached on (ADR 0015): the first two over TLS from the first
// byte, and the last for sending where the server starts TLS when asked to.
const (
	IMAPS      = 993 // IMAP
	Submission = 465 // SMTP, for sending
	StartTLS   = 587 // SMTP, for sending, after STARTTLS
)

// Conn is a connection Mail opened, as the packages that speak a mail protocol over it take
// one. Naming it here spares them importing net, which only the door may.
type Conn = net.Conn

// TLSConfig is the TLS that MailTLS gives, for a package that starts TLS on a connection
// itself. Naming it here spares it importing crypto/tls, which only the door may.
type TLSConfig = tls.Config

// Servers sets the mail servers that Mail may reach: the IMAP and SMTP hosts of the accounts
// the user has added, and no others. It replaces what was set before, so an account that is
// removed takes its servers with it. A name is matched exactly, without regard to case.
func (d *Door) Servers(hosts ...string) {
	set := make([]string, 0, len(hosts))
	for _, h := range hosts {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" && !slices.Contains(set, h) {
			set = append(set, h)
		}
	}
	d.mu.Lock()
	d.servers = set
	d.mu.Unlock()
}

// Mail opens a connection to a mail server that Servers named, on one of the ports above. On
// 993 and 465 it is over TLS, and the server's certificate has to be good for its name, by the
// system's authorities. On 587 it isn't yet: the caller asks the server to start TLS, and
// starts it with MailTLS, before sending anything else. The connection has a time limit for
// opening and agreeing on its encryption, and none after.
func (d *Door) Mail(ctx context.Context, host string, port int) (Conn, error) {
	address := net.JoinHostPort(host, strconv.Itoa(port))
	name := strings.ToLower(host)
	d.mu.Lock()
	listed := slices.Contains(d.servers, name)
	d.mu.Unlock()
	switch {
	case host == "":
		return nil, &Refused{address, "the address names no host"}
	case !plain(host):
		return nil, &Refused{address, "its host is not written in plain ASCII, which is how a name in another script has to be given"}
	case !mailPorts[port]:
		return nil, &Refused{address, "a mail server is reached on 993 for IMAP, or 465 or 587 for sending, each over TLS"}
	case !listed:
		return nil, &Refused{address, "it is not the server of any account the user added"}
	}
	ctx, cancel := context.WithTimeout(ctx, connectTime)
	defer cancel()
	raw, err := d.mailDial(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	if port == StartTLS {
		return raw, nil
	}
	conn := tls.Client(raw, d.MailTLS(host))
	if err := conn.HandshakeContext(ctx); err != nil {
		_ = raw.Close()
		return nil, err
	}
	return conn, nil
}

// MailTLS is the TLS for a mail server: the server's certificate has to be good for its
// name, by the system's authorities, and nothing older than TLS 1.2 is spoken.
func (d *Door) MailTLS(host string) *TLSConfig {
	return &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: d.roots, ServerName: strings.ToLower(host)}
}

var mailPorts = map[int]bool{IMAPS: true, Submission: true, StartTLS: true}

// mailPort is asked about every connection opened to a mail server: it has to be to one of
// the ports a mail server is reached on.
func mailPort(_, address string, _ syscall.RawConn) error {
	to, err := netip.ParseAddrPort(address)
	if err != nil {
		return &Refused{address, "its address can't be read"}
	}
	if !mailPorts[int(to.Port())] {
		return &Refused{address, "the connection is to a port a mail server isn't reached on"}
	}
	return nil
}

func mailDialer() dialer {
	return (&net.Dialer{Timeout: connectTime, KeepAlive: 30 * time.Second, Control: mailPort}).DialContext
}
