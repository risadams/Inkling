package accounts

import (
	"context"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/compose"
	inkmail "github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/store"
)

// Unsubscribing is how a message's sender can be asked to stop their mail, as the page offers
// it: in one click, a request Inkling makes to the sender's page (RFC 8058, ADR 0011); by an
// email to an address, written in To; or at a page on a host, opened in the browser.
//
// One click comes first, when the sender offers it, its page is over HTTPS, and Gmail
// confirmed the message came from them: it tells the sender nothing but that, as Gmail's own
// button does. Then an email, which goes through Gmail, and the browser tells the sender's
// page nothing.
type Unsubscribing struct {
	By string `json:"by"` // "oneclick", "mail" or "web"
	To string `json:"to"` // the address written to, or the page's host
}

// unsubscribing is how the page may offer to unsubscribe from a message, knowing what Gmail
// made of its authentication, or nil when its sender gives no way to.
func unsubscribing(u store.Unsubscribe, auth string) *Unsubscribing {
	if page, err := url.Parse(u.Web); err == nil && u.OneClick && auth == store.AuthPass && page.Scheme == "https" && page.Host != "" {
		return &Unsubscribing{By: "oneclick", To: page.Hostname()}
	}
	if to, _, _, err := mailtoOf(u.Mail); err == nil {
		return &Unsubscribing{By: "mail", To: to}
	}
	if page, err := url.Parse(u.Web); err == nil && u.Web != "" && page.Scheme == "https" && page.Host != "" {
		return &Unsubscribing{By: "web", To: page.Hostname()}
	}
	return nil
}

// mailtoOf reads a mailto: address: whom it writes to, and the subject and text it asks for.
func mailtoOf(address string) (to, subject, text string, err error) {
	if address == "" {
		return "", "", "", errors.New("no address to write to")
	}
	u, err := url.Parse(address)
	if err != nil || !strings.EqualFold(u.Scheme, "mailto") {
		return "", "", "", fmt.Errorf("%q is no mailto: address", address)
	}
	who, err := url.PathUnescape(u.Opaque)
	if err != nil {
		return "", "", "", err
	}
	parsed, err := mail.ParseAddress(who)
	if err != nil {
		return "", "", "", fmt.Errorf("%q is no address to write to: %w", who, err)
	}
	q := u.Query()
	return parsed.Address, q.Get("subject"), q.Get("body"), nil
}

// Unsubscribe asks a message's sender to stop their mail, the way its header says to: an
// email to the address it gives, from the address the message came to (100 units), or else
// its page, opened in the browser. It says which it did: "mail" or "web".
func (s *Service) Unsubscribe(ctx context.Context, name, threadID, messageID string) (string, error) {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return "", errors.Join(err, errors.New("the account isn't open yet"))
	}
	headers, _, err := db.Conversation(ctx, threadID)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(headers, func(h store.Header) bool { return h.ID == messageID })
	if i < 0 {
		return "", fmt.Errorf("there is no message %q in that conversation", messageID)
	}
	h := headers[i]
	way := unsubscribing(h.Unsubscribe, h.Auth)
	switch {
	case way == nil:
		return "", errors.New("the sender gives no way to unsubscribe")
	case way.By == "oneclick":
		if s.o.OneClick == nil {
			return "", errors.New("unsubscribing in one click isn't set up here")
		}
		if err := s.o.OneClick(ctx, h.Unsubscribe.Web); err != nil {
			return "", fmt.Errorf("%s didn't take the request to unsubscribe: %w", way.To, err)
		}
		return "oneclick", nil
	case way.By == "web":
		return "web", s.o.Open(h.Unsubscribe.Web)
	}
	to, subject, text, err := mailtoOf(h.Unsubscribe.Mail)
	if err != nil {
		return "", err
	}
	ids, err := s.Identities(ctx, name)
	if err != nil {
		return "", err
	}
	from, ok := cameTo(ids, h)
	if !ok {
		return "", errors.New("the account has no address to write from")
	}
	if subject == "" {
		subject = "Unsubscribe"
	}
	if text == "" {
		text = "Unsubscribe"
	}
	d := compose.Draft{From: store.Address{Name: from.Name, Email: from.Email}, To: []store.Address{{Email: to}}, Subject: subject, Text: text}
	return "mail", s.Send(ctx, name, d)
}

// cameTo is the address of the account's that a message came to: one it was sent To or Cc,
// or else the account's default.
func cameTo(ids []inkmail.Identity, h store.Header) (inkmail.Identity, bool) {
	for _, a := range append(slices.Clone(h.To), h.Cc...) {
		if i := slices.IndexFunc(ids, func(id inkmail.Identity) bool { return strings.EqualFold(id.Email, a.Email) }); i >= 0 {
			return ids[i], true
		}
	}
	if i := slices.IndexFunc(ids, func(id inkmail.Identity) bool { return id.Default }); i >= 0 {
		return ids[i], true
	}
	if len(ids) > 0 {
		return ids[0], true
	}
	return inkmail.Identity{}, false
}
