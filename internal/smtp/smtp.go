// Package smtp sends an IMAP account's mail through its provider's SMTP server (ADR 0015),
// over a connection the door opens: over TLS from the first byte on 465, or on 587 once the
// server has started TLS, with the door's settings. Nothing is sent before TLS is on.
package smtp

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/mail"
	"net/textproto"
	"slices"
	"strings"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/xoauth2"
)

// Config is how to reach an account's server for sending.
type Config struct {
	// Dial opens a connection to the server: a Door's Mail, on 465 or 587.
	Dial func(ctx context.Context) (door.Conn, error)
	// StartTLS is the TLS to start on the connection before anything else, for 587: a
	// Door's MailTLS. Nil when the connection is over TLS already, on 465.
	StartTLS *door.TLSConfig
	// User and Password sign in: the account's address, or the name its provider gives, and
	// an app password.
	User, Password string
	// Token, when set, signs User in with an OAuth access token instead of Password, over
	// XOAUTH2, as Microsoft's servers ask: it gives a token good for a while yet.
	Token func(ctx context.Context) (string, error)
}

// ErrSignIn is the error for a server that refused the account's name and password, or token.
var ErrSignIn = errors.New("smtp: the server refused the name and app password")

// ErrNoTLS is the error for a connection that isn't over TLS once opened.
var ErrNoTLS = errors.New("smtp: the connection to the server isn't encrypted")

// ErrNoRecipients is the error for a message with no one to send it to.
var ErrNoRecipients = errors.New("smtp: the message is to no one")

// Check signs in to the server and goes, sending nothing: to try an account's settings.
func Check(ctx context.Context, cfg Config) error {
	c, done, err := open(ctx, cfg)
	if err != nil {
		return err
	}
	defer done()
	return c.Quit()
}

// Send sends a whole message, as written for Gmail, from an address: to everyone it is To,
// Cc and Bcc, with its Bcc line taken out, so no one is shown who was sent it unseen.
func Send(ctx context.Context, cfg Config, from string, raw []byte) error {
	to, data, err := Envelope(raw)
	if err != nil {
		return err
	}
	c, done, err := open(ctx, cfg)
	if err != nil {
		return err
	}
	defer done()
	if err := c.SendMail(from, to, bytes.NewReader(data)); err != nil {
		return fmt.Errorf("smtp: sending: %w", err)
	}
	return c.Quit()
}

// open connects and signs in. done closes the connection.
func open(ctx context.Context, cfg Config) (*smtp.Client, func(), error) {
	conn, err := cfg.Dial(ctx)
	if err != nil {
		return nil, nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	fail := func(err error) (*smtp.Client, func(), error) {
		stop()
		_ = conn.Close()
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		return nil, nil, err
	}
	var c *smtp.Client
	if cfg.StartTLS != nil {
		if c, err = smtp.NewClientStartTLS(conn, cfg.StartTLS); err != nil {
			return fail(fmt.Errorf("smtp: starting TLS: %w", err))
		}
	} else {
		c = smtp.NewClient(conn)
	}
	if _, ok := c.TLSConnectionState(); !ok {
		return fail(ErrNoTLS)
	}
	how := sasl.NewPlainClient("", cfg.User, cfg.Password)
	if cfg.Token != nil {
		token, err := cfg.Token(ctx)
		if err != nil {
			return fail(fmt.Errorf("smtp: no token to sign in with: %w", err))
		}
		how = xoauth2.Client(cfg.User, token)
	}
	if err := c.Auth(how); err != nil {
		var refused *smtp.SMTPError
		if errors.Is(err, xoauth2.ErrRefused) || errors.As(err, &refused) && (refused.Code == 535 || refused.Code == 534) {
			return fail(ErrSignIn)
		}
		return fail(fmt.Errorf("smtp: signing in: %w", err))
	}
	return c, func() { stop(); _ = c.Close() }, nil
}

// Envelope reads who a message goes to, from its To, Cc and Bcc, and gives it without its Bcc
// lines, as it is sent.
func Envelope(raw []byte) ([]string, []byte, error) {
	r := textproto.NewReader(bufio.NewReader(bytes.NewReader(raw)))
	header, err := r.ReadMIMEHeader()
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, nil, fmt.Errorf("smtp: the message's header can't be read: %w", err)
	}
	var to []string
	for _, key := range []string{"To", "Cc", "Bcc"} {
		for _, value := range header.Values(key) {
			list, err := (&mail.AddressParser{}).ParseList(value)
			if err != nil {
				return nil, nil, fmt.Errorf("smtp: the %s line can't be read: %w", key, err)
			}
			for _, a := range list {
				if !slices.Contains(to, a.Address) {
					to = append(to, a.Address)
				}
			}
		}
	}
	if len(to) == 0 {
		return nil, nil, ErrNoRecipients
	}
	return to, withoutBcc(raw), nil
}

// withoutBcc is a message with the Bcc lines of its header, and their continuations, taken out.
func withoutBcc(raw []byte) []byte {
	out := make([]byte, 0, len(raw))
	rest := raw
	dropping := false
	for len(rest) > 0 {
		end := bytes.IndexByte(rest, '\n') + 1
		if end == 0 {
			end = len(rest)
		}
		line := rest[:end]
		rest = rest[end:]
		if len(bytes.TrimRight(line, "\r\n")) == 0 { // the header ends
			out = append(out, line...)
			return append(out, rest...)
		}
		if line[0] == ' ' || line[0] == '\t' {
			if !dropping {
				out = append(out, line...)
			}
			continue
		}
		name, _, _ := strings.Cut(string(line), ":")
		dropping = strings.EqualFold(strings.TrimSpace(name), "Bcc")
		if !dropping {
			out = append(out, line...)
		}
	}
	return out
}
