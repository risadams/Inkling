package accounts

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/smime"
	"github.com/risadams/inkling/internal/store"
)

// Opening S/MIME mail (ADR 0017), as OpenPGP mail is opened: from the message whole, each
// time, with what it says decrypted shown alone and never kept. A signature is checked against
// the authorities the system trusts. The certificate of a good signature is kept for the
// sender's address, to encrypt to them later.

// unsealSMIME opens a message that carries S/MIME.
func (s *Service) unsealSMIME(ctx context.Context, y *syncing, db *store.Store, name string, h store.Header, b *store.Body) revealed {
	raw, err := whole(ctx, y, db, h)
	if err != nil {
		return s.unreadable(ctx, y, db, b, "smime")
	}
	found, ok, err := smime.Find(raw)
	if err != nil {
		return s.unreadable(ctx, y, db, b, "smime")
	}
	if !ok {
		shown, images := s.inlineImages(ctx, y, db, b)
		return revealed{body: shown, images: images}
	}
	p := &Protection{Kind: "smime", Encrypted: found.Encrypted != nil, Partial: !found.Whole, Locked: []string{}}
	now := s.o.Now()

	switch {
	case found.Signed != nil:
		s.smimeSigned(ctx, db, p, smime.Verify(found.Signed, found.Signature, s.o.SMIMERoots, now), h)
		shown, images := s.inlineImages(ctx, y, db, b)
		return revealed{body: shown, images: images, protection: p}
	case found.Opaque != nil:
		content, sig, err := smime.Opaque(found.Opaque, s.o.SMIMERoots, now)
		if err != nil {
			p.Problem = "unreadable"
			return revealed{protection: p}
		}
		s.smimeSigned(ctx, db, p, sig, h)
		return inside(content, h, p)
	}

	ids, locked := s.identities(ctx, db, name)
	opened, err := smime.Decrypt(found.Encrypted, ids)
	switch {
	case errors.Is(err, smime.ErrNotForMe) && len(locked) > 0:
		// It may be for a certificate not opened yet this session.
		p.Problem, p.Locked = "locked", locked
		return revealed{protection: p}
	case errors.Is(err, smime.ErrNotForMe):
		p.Problem = "notForMe"
		return revealed{protection: p}
	case errors.Is(err, smime.ErrAuthEnveloped):
		p.Problem = "unsupported"
		return revealed{protection: p}
	case err != nil:
		p.Problem = "unreadable"
		return revealed{protection: p}
	}
	// Signed, then encrypted around it: the signature is inside.
	if f, ok, err := smime.Find(opened); err == nil && ok {
		switch {
		case f.Signed != nil:
			s.smimeSigned(ctx, db, p, smime.Verify(f.Signed, f.Signature, s.o.SMIMERoots, now), h)
		case f.Opaque != nil:
			content, sig, err := smime.Opaque(f.Opaque, s.o.SMIMERoots, now)
			if err != nil {
				p.Problem = "unreadable"
				return revealed{protection: p}
			}
			s.smimeSigned(ctx, db, p, sig, h)
			opened = content
		}
	}
	return inside(opened, h, p)
}

// identities are the account's own certificates opened this session, and the fingerprints of
// those that aren't.
func (s *Service) identities(ctx context.Context, db *store.Store, name string) ([]smime.Identity, []string) {
	own, err := db.OwnCerts(ctx)
	if err != nil {
		return nil, []string{}
	}
	var ids []smime.Identity
	locked := []string{}
	for _, c := range own {
		if id, ok := s.unlockedCert(name, c.Fingerprint); ok {
			ids = append(ids, id)
		} else {
			locked = append(locked, c.Fingerprint)
		}
	}
	return ids, locked
}

// smimeSigned says what an S/MIME signature found, and whose it is, and keeps the certificate
// of a good one for the sender's address.
func (s *Service) smimeSigned(ctx context.Context, db *store.Store, p *Protection, sig smime.Signature, h store.Header) {
	p.Signature, p.Why = string(sig.Verdict), sig.Why
	if sig.Signer == nil {
		return
	}
	p.Key = smime.Fingerprint(sig.Signer)
	from := strings.ToLower(h.From.Email)
	addresses := smime.Addresses(sig.Signer)
	switch {
	case slices.Contains(addresses, from):
		p.Signer = from
	case len(addresses) > 0:
		p.Signer = addresses[0]
	}
	if own, err := db.OwnCerts(ctx); err == nil && slices.ContainsFunc(own, func(c store.OwnCert) bool { return c.Fingerprint == p.Key }) {
		p.Trust = "own"
		return
	}
	// Kept only when good and for the sender: a certificate that doesn't lead to a trusted
	// authority could be anyone's, and mail encrypted to it, theirs.
	if sig.Verdict == smime.Good && p.Signer == from {
		_ = db.KeepTheirCert(ctx, store.TheirCert{Address: from, Fingerprint: p.Key, Cert: sig.Signer.Raw, Seen: h.Received})
	}
}
