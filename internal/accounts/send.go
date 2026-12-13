package accounts

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/clean"
	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// Identities lists the addresses an account sends as, the default first, as Gmail has them
// (1 unit, then kept for the launch).
func (s *Service) Identities(ctx context.Context, name string) ([]mail.Identity, error) {
	y, provider, err := s.connectedTo(name)
	if err != nil {
		return nil, err
	}
	y.mu.Lock()
	known := y.identities
	y.mu.Unlock()
	if known != nil {
		return known, nil
	}
	list, err := provider.SendAs(quota.WithPriority(ctx, quota.Foreground))
	if err != nil {
		return nil, err
	}
	// Only addresses Gmail lets the account send as.
	list = slices.DeleteFunc(list, func(i mail.Identity) bool { return !i.Primary && !i.Verified })
	slices.SortStableFunc(list, func(a, b mail.Identity) int {
		switch {
		case a.Default == b.Default:
			return 0
		case a.Default:
			return -1
		}
		return 1
	})
	y.mu.Lock()
	y.identities = list
	y.mu.Unlock()
	return list, nil
}

// Reply starts a reply to a message in a conversation, or, with all, a reply to everyone it
// went to. It comes from the address the message was sent to, when that is one of the
// account's, or from the account's default.
func (s *Service) Reply(ctx context.Context, name, threadID, messageID string, all bool) (compose.Draft, error) {
	ids, err := s.Identities(ctx, name)
	if err != nil {
		return compose.Draft{}, err
	}
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return compose.Draft{}, errors.Join(err, errors.New("the account isn't open yet"))
	}
	headers, bodies, err := db.Conversation(ctx, threadID)
	if err != nil {
		return compose.Draft{}, err
	}
	i := slices.IndexFunc(headers, func(h store.Header) bool { return h.ID == messageID })
	if i < 0 {
		return compose.Draft{}, fmt.Errorf("there is no message %q in that conversation", messageID)
	}
	original := headers[i]
	body, encrypted, isSMIME, err := s.readable(ctx, name, db, original, bodies[i])
	if err != nil {
		return compose.Draft{}, err
	}
	text := quotable(body)
	var mine []string
	for _, id := range ids {
		mine = append(mine, id.Email)
	}
	d := compose.Reply(original, text, mine, all)
	d.From = from(ids, append(append([]store.Address{}, original.To...), original.Cc...))
	// A reply to encrypted mail is encrypted too, unless the user says otherwise.
	d.Encrypt, d.SMIME = encrypted, isSMIME
	return d, nil
}

// quotable is what a message says, to quote: its text, or what its HTML says when it has
// none.
func quotable(b *store.Body) string {
	switch {
	case b == nil:
		return ""
	case strings.TrimSpace(b.Text) != "":
		return b.Text
	default:
		return compose.TextOf(b.HTML)
	}
}

// Forward starts passing a message on: its text quoted under who wrote it, when and to whom,
// and its files attached (fetched from Gmail, 65 units each). It comes from the address the
// message was sent to, when that is one of the account's.
func (s *Service) Forward(ctx context.Context, name, threadID, messageID string) (compose.Draft, error) {
	ids, err := s.Identities(ctx, name)
	if err != nil {
		return compose.Draft{}, err
	}
	if _, _, err := s.connectedTo(name); err != nil {
		return compose.Draft{}, err
	}
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return compose.Draft{}, errors.Join(err, errors.New("the account isn't open yet"))
	}
	headers, bodies, err := db.Conversation(ctx, threadID)
	if err != nil {
		return compose.Draft{}, err
	}
	i := slices.IndexFunc(headers, func(h store.Header) bool { return h.ID == messageID })
	if i < 0 {
		return compose.Draft{}, fmt.Errorf("there is no message %q in that conversation", messageID)
	}
	original := headers[i]
	body, encrypted, isSMIME, err := s.readable(ctx, name, db, original, bodies[i])
	if err != nil {
		return compose.Draft{}, err
	}
	d := compose.Forward(original, quotable(body))
	d.Encrypt, d.SMIME = encrypted, isSMIME
	d.From = from(ids, append(append([]store.Address{}, original.To...), original.Cc...))
	if d.Files, err = s.holdFilesOf(ctx, name, original); err != nil {
		return compose.Draft{}, err
	}
	return d, nil
}

// holdFilesOf fetches a message's files (65 units each from Gmail; from inside it, for
// encrypted mail) and holds them to attach.
func (s *Service) holdFilesOf(ctx context.Context, name string, h store.Header) ([]compose.Attached, error) {
	list, fetch, err := s.filesOf(ctx, name, h.ThreadID, h.ID)
	if err != nil {
		return nil, err
	}
	var files []compose.Attached
	for n, a := range list {
		data, err := fetch(n)
		if err != nil {
			return nil, err
		}
		files = append(files, s.hold(heldFile{name: a.Name, kind: a.Type, data: data, size: len(data)}))
	}
	return files, nil
}

// from is who a reply comes from: the first of the account's addresses among those given, or
// its default.
func from(ids []mail.Identity, to []store.Address) store.Address {
	for _, a := range to {
		for _, id := range ids {
			if strings.EqualFold(id.Email, a.Email) {
				return store.Address{Name: id.Name, Email: id.Email}
			}
		}
	}
	if len(ids) == 0 {
		return store.Address{}
	}
	return store.Address{Name: ids[0].Name, Email: ids[0].Email}
}

// Send sends a draft from one of the account's addresses (100 units), then asks for the
// account's changes, so the message shows in Sent and its conversation.
func (s *Service) Send(ctx context.Context, name string, d compose.Draft) error {
	ids, err := s.Identities(ctx, name)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(ids, func(i mail.Identity) bool { return strings.EqualFold(i.Email, d.From.Email) }) {
		return fmt.Errorf("the account doesn't send as %q", d.From.Email)
	}
	files, err := s.attached(d.Files)
	if err != nil {
		return err
	}
	raw, err := compose.Write(d, time.Now(), files...)
	if err != nil {
		return err
	}
	if raw, err = s.seal(ctx, name, d, raw, false); err != nil {
		return err
	}
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return err
	}
	user := quota.WithPriority(ctx, quota.Foreground)
	if d.DraftID != "" {
		// A saved draft is sent as it is now, and leaves Drafts.
		// Over IMAP the draft saved anew is a new message, and the old one is gone.
		saved, err := provider.SaveDraft(user, d.DraftID, raw, d.ThreadID)
		if err != nil {
			return err
		}
		if err := provider.SendDraft(user, saved); err != nil {
			return err
		}
	} else if _, _, err := provider.Send(user, raw, d.ThreadID); err != nil {
		return err
	}
	return s.Refresh(name)
}

// SaveDraft saves what the user is writing as a Gmail draft, which shows in Drafts on every
// device: a new one, or in place of d.DraftID (15 units). It gives the draft's ID. It may go
// to nobody yet, but only from one of the account's addresses.
func (s *Service) SaveDraft(ctx context.Context, name string, d compose.Draft) (string, error) {
	return s.saveDraft(ctx, name, d, false)
}

// saveDraft saves a draft; ready, it is saved as it is to be sent, signed and encrypted to its
// recipients, as one to be sent later is.
func (s *Service) saveDraft(ctx context.Context, name string, d compose.Draft, ready bool) (string, error) {
	ids, err := s.Identities(ctx, name)
	if err != nil {
		return "", err
	}
	if !slices.ContainsFunc(ids, func(i mail.Identity) bool { return strings.EqualFold(i.Email, d.From.Email) }) {
		return "", fmt.Errorf("the account doesn't send as %q", d.From.Email)
	}
	files, err := s.attached(d.Files)
	if err != nil {
		return "", err
	}
	raw, err := compose.WriteDraft(d, time.Now(), files...)
	if err != nil {
		return "", err
	}
	// A draft to be encrypted is saved encrypted to the sender's own key, never as plain text.
	if raw, err = s.seal(ctx, name, d, raw, !ready); err != nil {
		return "", err
	}
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return "", err
	}
	return provider.SaveDraft(quota.WithPriority(ctx, quota.Foreground), d.DraftID, raw, d.ThreadID)
}

// DiscardDraft deletes a saved draft for good (10 units). Nothing is done for "".
func (s *Service) DiscardDraft(ctx context.Context, name, draftID string) error {
	if draftID == "" {
		return nil
	}
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return err
	}
	if err := provider.DeleteDraft(quota.WithPriority(ctx, quota.Foreground), draftID); err != nil {
		return err
	}
	return s.Refresh(name)
}

// EditDraft opens a draft kept in Drafts for the user to go on writing: what the store keeps
// of it, and the Gmail draft it is (5 units a page of drafts). Bcc isn't kept, so it is
// empty.
func (s *Service) EditDraft(ctx context.Context, name, threadID, messageID string) (compose.Draft, error) {
	_, provider, err := s.connectedTo(name)
	if err != nil {
		return compose.Draft{}, err
	}
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return compose.Draft{}, errors.Join(err, errors.New("the account isn't open yet"))
	}
	headers, bodies, err := db.Conversation(ctx, threadID)
	if err != nil {
		return compose.Draft{}, err
	}
	i := slices.IndexFunc(headers, func(h store.Header) bool { return h.ID == messageID })
	if i < 0 || !slices.Contains(headers[i].Labels, "DRAFT") {
		return compose.Draft{}, fmt.Errorf("there is no draft %q in that conversation", messageID)
	}
	draftID, err := provider.DraftOf(quota.WithPriority(ctx, quota.Foreground), messageID)
	if err != nil {
		return compose.Draft{}, err
	}
	if draftID == "" {
		return compose.Draft{}, errors.New("that draft is no longer in Gmail")
	}
	h := headers[i]
	d := compose.Draft{From: h.From, To: h.To, Cc: h.Cc, Subject: h.Subject, InReplyTo: h.InReplyTo, References: h.References, DraftID: draftID}
	if len(headers) > 1 {
		d.ThreadID = threadID
	}
	body, encrypted, isSMIME, err := s.readable(ctx, name, db, h, bodies[i])
	if err != nil {
		return compose.Draft{}, err
	}
	d.Encrypt, d.SMIME = encrypted, isSMIME
	if body != nil {
		d.Text = body.Text
		// Written as rich text, it opens as rich text, made plain as it would be sent.
		if strings.TrimSpace(body.HTML) != "" {
			d.HTML = compose.Plain(clean.HTML(body.HTML, clean.Options{}).HTML)
		}
	}
	// Its files come with it, or saving it again would drop them.
	if d.Files, err = s.holdFilesOf(ctx, name, h); err != nil {
		return compose.Draft{}, err
	}
	return d, nil
}

// connectedTo is an account's sync and Gmail, once it is connected.
func (s *Service) connectedTo(name string) (*syncing, mail.Account, error) {
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return nil, nil, fmt.Errorf("there is no account %q", name)
	}
	y.mu.Lock()
	provider := y.mailbox
	y.mu.Unlock()
	if provider == nil {
		return nil, nil, errors.New("the account isn't connected yet")
	}
	return y, provider, nil
}

// People suggests whom to write to from an account's mail kept on this computer, by the start
// of an address or of a word of a name: those written to first, then those heard from. It
// asks Google nothing.
func (s *Service) People(ctx context.Context, name, typed string, limit int) ([]store.Person, error) {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return []store.Person{}, err
	}
	return db.People(ctx, typed, min(max(limit, 1), 50))
}

// CleanPaste makes what is pasted into the composer as HTML fit to write in: it passes the
// cleaner that received mail passes, and is made the plain HTML that Inkling sends.
func (s *Service) CleanPaste(page string) string {
	return compose.Plain(clean.HTML(page, clean.Options{}).HTML)
}
