package accounts

import (
	"bytes"
	"context"
	"errors"
	"net/mail"
	"strings"

	"github.com/risadams/inkling/internal/clean"
	"github.com/risadams/inkling/internal/message"
	"github.com/risadams/inkling/internal/pgp"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// Opening OpenPGP mail (ADR 0017). The store keeps a PGP message as it came, and it is
// decrypted, or its signature checked, each time it is opened: what it says decrypted goes to
// its frame and nowhere else. A decrypted part is shown alone, as its own document; text
// outside an inline block is shown apart from it, marked as not protected. Remote content stays
// blocked, as it is in all mail.

// Protection is what OpenPGP or S/MIME says of a message, as the page shows it.
type Protection struct {
	// Kind is "openpgp" or "smime".
	Kind string `json:"kind"`
	// Encrypted says it came encrypted.
	Encrypted bool `json:"encrypted"`
	// Problem is why an encrypted message isn't shown, or why a signature couldn't be checked:
	// "locked" (Locked names the account's keys, or certificates, to unlock), "notForMe",
	// "tampered", "unprotected" (no integrity check), "unsupported" (S/MIME in a form Inkling
	// can't read yet), or "unreadable". "" when nothing went wrong.
	Problem string   `json:"problem"`
	Locked  []string `json:"locked"`
	// Signature is "good", "bad" or "unknown" (made by a key not held), or "" for none; for
	// S/MIME also "untrusted": it matches, but its certificate isn't from an authority the
	// system trusts, or has expired, or isn't for mail.
	Signature string `json:"signature"`
	// Why is what was wrong with an S/MIME signature that isn't good.
	Why string `json:"why"`
	// Signer is the address the key that made a good or bad signature is held for: the
	// message's From, when the key is held for it.
	Signer string `json:"signer"`
	// Key is the fingerprint of the key that signed, or, for one not held, the ID it gives.
	Key string `json:"key"`
	// Trust is how far that key is trusted: "own", "verified", "imported" or "seen"; for
	// S/MIME, "own" or "".
	Trust string `json:"trust"`
	// Partial says the encryption or signature covers only part of the message.
	Partial bool `json:"partial"`
	// Unprotected is the text around an inline PGP block, which the block doesn't cover.
	Unprotected string `json:"unprotected"`
}

// revealed is a body ready to clean and show, and what OpenPGP says of it.
type revealed struct {
	body       *store.Body // nil when nothing can be shown
	images     map[string]clean.Image
	protection *Protection
	// files are the files inside an encrypted message, and inside is what was decrypted, to
	// take one from: held while the call lasts, never kept.
	files  []store.Attachment
	inside []byte
}

// reveal makes a kept body ready to show: decrypting it, or checking its signature, when it
// carries OpenPGP; fetching its images otherwise.
func (s *Service) reveal(ctx context.Context, y *syncing, db *store.Store, name string, h store.Header, b *store.Body) revealed {
	if b.PGP {
		return s.unseal(ctx, y, db, name, h, b)
	}
	if b.SMIME {
		return s.unsealSMIME(ctx, y, db, name, h, b)
	}
	if strings.Contains(b.Text, "-----BEGIN PGP ") {
		if in, ok := pgp.FindInline(b.Text); ok {
			return s.inline(ctx, db, name, h, in)
		}
	}
	b, images := s.inlineImages(ctx, y, db, b)
	return revealed{body: b, images: images}
}

// ring is the keys an account opens mail with, and what is known of each.
type ring struct {
	keys   pgp.Keyring
	own    map[string]bool
	theirs []store.TheirKey
}

// keyring reads an account's keys: its own, unlocked where they were in this session, and the
// keys it holds for other people.
func (s *Service) keyring(ctx context.Context, db *store.Store, name string) ring {
	r := ring{own: map[string]bool{}}
	own, _ := db.OwnKeys(ctx)
	for _, k := range own {
		r.own[k.Fingerprint] = true
		if open := s.unlockedKey(name, k.Fingerprint); open != nil {
			r.keys.Mine = append(r.keys.Mine, open)
			continue
		}
		if keys, err := pgp.Read(k.Private); err == nil && len(keys) == 1 {
			r.keys.Mine = append(r.keys.Mine, keys[0])
		}
	}
	r.theirs, _ = db.TheirKeys(ctx, "")
	seen := map[string]bool{}
	for _, k := range r.theirs {
		if seen[k.Fingerprint] {
			continue
		}
		seen[k.Fingerprint] = true
		if keys, err := pgp.Read(k.Public); err == nil && len(keys) == 1 {
			r.keys.Theirs = append(r.keys.Theirs, keys[0])
		}
	}
	return r
}

// unseal opens a message that carries PGP/MIME, from the message whole: kept, or fetched as the
// user's own work and kept.
func (s *Service) unseal(ctx context.Context, y *syncing, db *store.Store, name string, h store.Header, b *store.Body) revealed {
	raw, err := whole(ctx, y, db, h)
	if err != nil {
		return s.unreadable(ctx, y, db, b, "openpgp")
	}
	found, ok, err := pgp.Find(raw)
	if err != nil {
		return s.unreadable(ctx, y, db, b, "openpgp")
	}
	if !ok {
		shown, images := s.inlineImages(ctx, y, db, b)
		return revealed{body: shown, images: images}
	}
	r := s.keyring(ctx, db, name)
	auto := autocrypt(raw, h.From.Email)
	if auto != nil {
		r.keys.Theirs = append(r.keys.Theirs, auto.Key)
	}
	p := &Protection{Kind: "openpgp", Encrypted: found.Encrypted != nil, Partial: !found.Whole, Locked: []string{}}
	now := s.o.Now()

	if found.Signed != nil {
		sig := pgp.Verify(found.Signed, found.Signature, r.keys, now)
		s.signed(ctx, db, p, sig, h, auto, r)
		shown, images := s.inlineImages(ctx, y, db, b)
		return revealed{body: shown, images: images, protection: p}
	}

	opened, err := pgp.Decrypt(found.Encrypted, r.keys, now)
	if err != nil {
		p.Problem = problem(err, p)
		return revealed{protection: p}
	}
	sig := opened.Signature
	// Signed with PGP/MIME, then encrypted around it.
	if f, ok, err := pgp.Find(opened.Data); err == nil && ok && f.Signed != nil {
		sig = pgp.Verify(f.Signed, f.Signature, r.keys, now)
	}
	s.signed(ctx, db, p, sig, h, auto, r)
	return inside(opened.Data, h, p)
}

// whole gives a message that carries PGP/MIME or S/MIME as it came: kept, or fetched as the
// user's own work and kept.
func whole(ctx context.Context, y *syncing, db *store.Store, h store.Header) ([]byte, error) {
	raw, ok, err := db.Sealed(ctx, h.ID)
	if err != nil || ok {
		return raw, err
	}
	y.mu.Lock()
	provider := y.mailbox
	y.mu.Unlock()
	if provider == nil {
		return nil, errors.New("the account isn't connected")
	}
	if raw, err = provider.Raw(quota.WithPriority(ctx, quota.Foreground), h.ID); err != nil {
		return nil, err
	}
	_ = db.KeepSealed(ctx, h.ID, raw)
	return raw, nil
}

// inside shows what was decrypted, or what a signed-data message carries: a MIME entity of its
// own, parsed here, shown, and not kept.
func inside(data []byte, h store.Header, p *Protection) revealed {
	innerHeader, inner, err := message.Parse(data, "")
	if err != nil {
		p.Problem = "unreadable"
		return revealed{protection: p}
	}
	inner.ID = h.ID
	images := map[string]clean.Image{}
	for _, in := range inner.Inline {
		images[strings.ToLower(in.CID)] = clean.Image{Type: in.Type, Data: in.Data}
	}
	inner.Sealed, inner.Inline = nil, nil
	return revealed{body: &inner, images: images, protection: p, files: nonNil(innerHeader.Attachments), inside: data}
}

// unreadable is a PGP message whose whole couldn't be had or read: what was kept of it is shown
// as it is, which for an encrypted message is nothing.
func (s *Service) unreadable(ctx context.Context, y *syncing, db *store.Store, b *store.Body, kind string) revealed {
	p := &Protection{Kind: kind, Problem: "unreadable", Locked: []string{}}
	if strings.TrimSpace(b.Text) == "" && strings.TrimSpace(b.HTML) == "" {
		p.Encrypted = true
		return revealed{protection: p}
	}
	shown, images := s.inlineImages(ctx, y, db, b)
	return revealed{body: shown, images: images, protection: p}
}

// inline opens an inline PGP block in a plain-text body. The text around it is passed on apart,
// as not protected.
func (s *Service) inline(ctx context.Context, db *store.Store, name string, h store.Header, in pgp.Inline) revealed {
	r := s.keyring(ctx, db, name)
	p := &Protection{Kind: "openpgp", Locked: []string{}, Unprotected: strings.TrimSpace(in.Before + "\n\n" + in.After)}
	p.Partial = p.Unprotected != ""
	now := s.o.Now()
	if in.Signed {
		text, sig, err := pgp.Clearsigned([]byte(in.Block), r.keys, now)
		if err != nil {
			p.Problem = "unreadable"
			return revealed{protection: p}
		}
		s.signed(ctx, db, p, sig, h, nil, r)
		return revealed{body: &store.Body{ID: h.ID, Text: string(text)}, protection: p}
	}
	p.Encrypted = true
	opened, err := pgp.Decrypt([]byte(in.Block), r.keys, now)
	if err != nil {
		p.Problem = problem(err, p)
		return revealed{protection: p}
	}
	s.signed(ctx, db, p, opened.Signature, h, nil, r)
	return revealed{body: &store.Body{ID: h.ID, Text: string(opened.Data)}, protection: p}
}

// problem says why a message couldn't be decrypted, and which keys would open it.
func problem(err error, p *Protection) string {
	var locked *pgp.LockedError
	switch {
	case errors.As(err, &locked):
		p.Locked = locked.Keys
		return "locked"
	case errors.Is(err, pgp.ErrNotForMe):
		return "notForMe"
	case errors.Is(err, pgp.ErrUnprotected):
		return "unprotected"
	case errors.Is(err, pgp.ErrTampered):
		return "tampered"
	}
	return "unreadable"
}

// signed records what a signature turned out to be, and whose key made it. A good signature
// by the key in the sender's own Autocrypt header keeps that key, as seen.
func (s *Service) signed(ctx context.Context, db *store.Store, p *Protection, sig pgp.Signature, h store.Header, auto *pgp.Autocrypt, r ring) {
	if sig.Verdict == pgp.Unsigned {
		return
	}
	p.Signature = sig.Verdict.String()
	p.Key = sig.KeyID
	if sig.Signer == "" {
		return
	}
	p.Key = sig.Signer
	from := strings.ToLower(h.From.Email)
	if sig.Verdict == pgp.Good && auto != nil && auto.Key.Fingerprint() == sig.Signer {
		public, err := auto.Key.Public()
		if err == nil {
			k := store.TheirKey{Address: from, Fingerprint: sig.Signer, Public: public, Trust: store.Seen, Mutual: auto.Mutual, Seen: h.Received}
			if db.KeepTheirKey(ctx, k) == nil {
				r.theirs = append(r.theirs, k)
			}
		}
	}
	if r.own[sig.Signer] {
		p.Signer, p.Trust = from, "own"
		return
	}
	for _, k := range r.theirs {
		if k.Fingerprint != sig.Signer {
			continue
		}
		// The key held for the sender's own address says the most; any other says whose it is.
		if p.Signer == "" || k.Address == from {
			p.Signer, p.Trust = k.Address, k.Trust
		}
		if k.Address == from {
			break
		}
	}
}

// autocrypt reads the Autocrypt header of a message, if it has one that is from its sender.
func autocrypt(raw []byte, from string) *pgp.Autocrypt {
	m, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	values := m.Header["Autocrypt"]
	if len(values) != 1 {
		// Level 1 ignores a message with more than one.
		return nil
	}
	a, err := pgp.ParseAutocrypt(values[0])
	if err != nil || !strings.EqualFold(a.Address, from) {
		return nil
	}
	return &a
}
