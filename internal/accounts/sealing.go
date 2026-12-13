package accounts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/pgp"
	"github.com/risadams/inkling/internal/store"
)

// Writing OpenPGP mail (ADR 0017). A message is sent as PGP/MIME: encrypted to every
// recipient's key and the sender's own, so the copy in Sent can be read, and signed inside
// the encryption; or only signed. Bcc recipients aren't named in what the others get. Every
// message from an account with a key of its own carries an Autocrypt header with it. A draft
// that is to be encrypted is saved encrypted to the sender's own key alone, never as plain text.

// Sealing is what the page needs to know to offer OpenPGP on a message being written.
type Sealing struct {
	// Key is the fingerprint of the key the account signs with; "" when it has none.
	Key string `json:"key"`
	// Locked says that key needs its passphrase before it can sign.
	Locked bool `json:"locked"`
	// Missing are the recipients with no key mail can be encrypted to.
	Missing []string `json:"missing"`
	// Mutual says every recipient asked for encrypted mail (Autocrypt), and each has a key.
	Mutual bool `json:"mutual"`
}

// ErrPGPLocked is the error for a message to be signed while the account's key is locked.
var ErrPGPLocked = errors.New("your key is locked: give its passphrase to sign or encrypt")

// MissingKeysError is the error for a message to be encrypted to someone whose key isn't held.
type MissingKeysError struct {
	Addresses []string
}

func (e *MissingKeysError) Error() string {
	return "there is no key to encrypt to for " + strings.Join(e.Addresses, ", ")
}

// chosenKey reads the key an account signs with, as kept, locked; nil when it has none it can
// still use.
func (s *Service) chosenKey(ctx context.Context, db *store.Store) *pgp.Key {
	own, err := db.OwnKeys(ctx)
	if err != nil {
		return nil
	}
	for _, k := range own {
		if !k.Chosen {
			continue
		}
		keys, err := pgp.Read(k.Private)
		now := s.o.Now()
		if err != nil || len(keys) != 1 || !keys[0].CanSign(now) || !keys[0].CanEncrypt(now) {
			return nil
		}
		return keys[0]
	}
	return nil
}

// keyFor finds the most trusted key held for an address that mail can be encrypted to. The
// account's own addresses take its own key.
func (s *Service) keyFor(ctx context.Context, db *store.Store, address string, own *pgp.Key) *pgp.Key {
	if own != nil && own.For(address) {
		return own
	}
	held, err := db.TheirKeys(ctx, address)
	if err != nil {
		return nil
	}
	for _, k := range held {
		if keys, err := pgp.Read(k.Public); err == nil && len(keys) == 1 && keys[0].CanEncrypt(s.o.Now()) {
			return keys[0]
		}
	}
	return nil
}

// PGPFor says what OpenPGP can do for a message from the account to recipients, by address.
func (s *Service) PGPFor(ctx context.Context, name string, recipients []string) (Sealing, error) {
	db, _, err := s.keysOf(name)
	if err != nil {
		return Sealing{}, err
	}
	out := Sealing{Missing: []string{}}
	own := s.chosenKey(ctx, db)
	if own != nil {
		out.Key = own.Fingerprint()
		out.Locked = s.unlockedKey(name, out.Key) == nil && own.Locked()
	}
	out.Mutual = len(recipients) > 0
	for _, address := range recipients {
		address = strings.ToLower(strings.TrimSpace(address))
		if address == "" || slices.Contains(out.Missing, address) {
			continue
		}
		if s.keyFor(ctx, db, address, own) == nil {
			out.Missing = append(out.Missing, address)
			out.Mutual = false
			continue
		}
		if own != nil && own.For(address) {
			continue
		}
		held, _ := db.TheirKeys(ctx, address)
		if len(held) == 0 || !held[0].Mutual {
			out.Mutual = false
		}
	}
	return out, nil
}

// seal makes a message Write wrote ready to go: with the account's Autocrypt header, and signed
// or encrypted as the draft asks. A draft to be saved is encrypted to the sender's own key
// alone, and not signed: it is signed when it is sent.
func (s *Service) seal(ctx context.Context, name string, d compose.Draft, raw []byte, saving bool) ([]byte, error) {
	db, err := s.storeOf(name)
	if err != nil || db == nil {
		return nil, errors.Join(err, errors.New("the account isn't open yet"))
	}
	own := s.chosenKey(ctx, db)
	outer, entity := compose.Split(raw)
	if entity == nil {
		return raw, nil
	}
	if own != nil && own.For(d.From.Email) {
		if header, err := (pgp.Autocrypt{Address: strings.ToLower(d.From.Email), Key: own}).Header(); err == nil {
			outer = append(outer, []byte("Autocrypt: "+header+"\r\n")...)
		}
	}
	signing := d.Sign && !saving
	if !d.Encrypt && !signing {
		return append(outer, entity...), nil
	}
	if own == nil {
		return nil, errors.New("the account has no key of its own to sign or encrypt with: make one in Settings, Encryption")
	}
	now := s.o.Now()
	var signer *pgp.Key
	if signing {
		if signer = s.unlockedKey(name, own.Fingerprint()); signer == nil {
			return nil, ErrPGPLocked
		}
	}
	var sealed pgp.Entity
	switch {
	case d.Encrypt && saving:
		msg, err := pgp.Encrypt(entity, []*pgp.Key{own}, nil, nil, now)
		if err != nil {
			return nil, err
		}
		sealed, err = pgp.BuildEncrypted(msg)
		if err != nil {
			return nil, err
		}
	case d.Encrypt:
		to, hidden := []*pgp.Key{own}, []*pgp.Key{}
		var missing []string
		for _, field := range []struct {
			list []store.Address
			into *[]*pgp.Key
		}{{d.To, &to}, {d.Cc, &to}, {d.Bcc, &hidden}} {
			for _, a := range field.list {
				k := s.keyFor(ctx, db, a.Email, own)
				if k == nil {
					missing = append(missing, strings.ToLower(a.Email))
					continue
				}
				if k != own {
					*field.into = append(*field.into, k)
				}
			}
		}
		if len(missing) > 0 {
			return nil, &MissingKeysError{Addresses: missing}
		}
		msg, err := pgp.Encrypt(entity, to, hidden, signer, now)
		if err != nil {
			return nil, err
		}
		sealed, err = pgp.BuildEncrypted(msg)
		if err != nil {
			return nil, err
		}
	default:
		signed := pgp.Canonical(entity)
		sig, micalg, err := pgp.Sign(signed, signer, now)
		if err != nil {
			return nil, err
		}
		if sealed, err = pgp.BuildSigned(signed, sig, micalg); err != nil {
			return nil, err
		}
	}
	var b bytes.Buffer
	b.Write(outer)
	b.Write(sealed.Bytes())
	return b.Bytes(), nil
}

// readable gives what a kept message says, decrypted if it was encrypted, to quote or to go on
// writing, and whether it was encrypted. A message for a locked key gives ErrPGPLocked.
func (s *Service) readable(ctx context.Context, name string, db *store.Store, h store.Header, b *store.Body) (*store.Body, bool, error) {
	if b == nil || (!b.PGP && !b.SMIME && !strings.Contains(b.Text, "-----BEGIN PGP ")) {
		return b, false, nil
	}
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return b, false, fmt.Errorf("there is no account %q", name)
	}
	r := s.reveal(ctx, y, db, name, h, b)
	if r.protection == nil {
		return b, false, nil
	}
	if r.protection.Problem == "locked" {
		return nil, true, ErrPGPLocked
	}
	if r.body == nil {
		return nil, r.protection.Encrypted, nil
	}
	return r.body, r.protection.Encrypted, nil
}
