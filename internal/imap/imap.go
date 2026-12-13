// Package imap is a mail account reached over IMAP (RFC 9051, RFC 3501), for providers other
// than Gmail (ADR 0015). It reads folders as labels, and messages as the bytes they came as,
// through internal/message.
//
// IMAP keeps no history of changes the way Gmail does, so a Provider keeps its own: a
// position names, for every folder, its UIDVALIDITY and the UIDs and flags of the messages
// that arrived since the window began. Changes compares the folders with it.
package imap

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/xoauth2"
)

// Config is how to reach one account.
type Config struct {
	// Dial opens a connection to the account's IMAP server, over TLS: a Door's Mail.
	Dial func(ctx context.Context) (door.Conn, error)
	// User and Password sign in: the account's address, or the name its provider gives, and
	// an app password.
	User, Password string
	// Token, when set, signs User in with an OAuth access token instead of Password, over
	// XOAUTH2, as Microsoft's servers ask: it gives a token good for a while yet.
	Token func(ctx context.Context) (string, error)
	// Window is how far back the position follows messages: the window the store keeps
	// headers for (ADR 0004).
	Window time.Duration
	// Trusted is the server whose Authentication-Results header is believed, or "" for none.
	Trusted string
	// Address and Name are who the account sends as.
	Address, Name string
	// Send sends a whole message from Address, over the account's SMTP server: internal/smtp's
	// Send. Nil for an account that can't send.
	Send func(ctx context.Context, from string, raw []byte) error
}

// Provider is one account over IMAP. It holds one connection, opened when first needed and
// again after it fails, and does one thing on it at a time.
type Provider struct {
	cfg Config
	now func() time.Time

	mu      sync.Mutex
	client  *imapclient.Client
	folders map[string]*folder // by name, once listed
}

// New makes a Provider. Nothing is opened until it is used.
func New(cfg Config) *Provider {
	return &Provider{cfg: cfg, now: time.Now}
}

// ErrSignIn is the error for a server that refused the account's name and password, or token.
var ErrSignIn = errors.New("imap: the server refused the name and app password")

// with runs work on the connection, opening it first if it isn't open. The connection is
// closed if the context ends while the work runs, and dropped after any failure, so the next
// call opens a new one.
func (p *Provider) with(ctx context.Context, work func(c *imapclient.Client) error) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.client == nil {
		if err := p.open(ctx); err != nil {
			return err
		}
	}
	c := p.client
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = c.Close()
		case <-done:
		}
	}()
	err := work(c)
	close(done)
	if err != nil {
		p.drop()
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return err
}

// open connects and signs in.
func (p *Provider) open(ctx context.Context) error {
	conn, err := p.cfg.Dial(ctx)
	if err != nil {
		return fmt.Errorf("imap: connecting: %w", err)
	}
	c := imapclient.New(conn, nil)
	if err := c.WaitGreeting(); err != nil {
		_ = c.Close()
		return fmt.Errorf("imap: the server's greeting: %w", err)
	}
	if err := p.signIn(ctx, c); err != nil {
		_ = c.Close()
		var refused *imap.Error
		if errors.Is(err, xoauth2.ErrRefused) || errors.As(err, &refused) && refused.Type == imap.StatusResponseTypeNo {
			return ErrSignIn
		}
		return fmt.Errorf("imap: signing in: %w", err)
	}
	p.client = c
	return nil
}

// signIn signs in with the password, or with a token over XOAUTH2.
func (p *Provider) signIn(ctx context.Context, c *imapclient.Client) error {
	if p.cfg.Token == nil {
		return c.Login(p.cfg.User, p.cfg.Password).Wait()
	}
	token, err := p.cfg.Token(ctx)
	if err != nil {
		return fmt.Errorf("imap: no token to sign in with: %w", err)
	}
	return c.Authenticate(xoauth2.Client(p.cfg.User, token))
}

// drop closes the connection, if one is open.
func (p *Provider) drop() {
	if p.client != nil {
		_ = p.client.Close()
	}
	p.client = nil
}

// Close signs out and closes the connection.
func (p *Provider) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.client == nil {
		return nil
	}
	_ = p.client.Logout().Wait()
	p.drop()
	return nil
}

// examine selects a folder to read, without changing it, and says what it holds.
func (p *Provider) examine(c *imapclient.Client, name string) (*imap.SelectData, error) {
	data, err := c.Select(name, &imap.SelectOptions{ReadOnly: true}).Wait()
	if err != nil {
		return nil, fmt.Errorf("imap: opening %s: %w", name, err)
	}
	return data, nil
}
