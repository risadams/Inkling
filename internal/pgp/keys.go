// Package pgp signs, encrypts, checks and decrypts mail with OpenPGP (RFC 9580), in the forms
// ADR 0017 chose, and reads and builds the PGP/MIME parts that carry it (RFC 3156).
//
// It makes and reads keys (Generate, Read), opens what was sent (Decrypt, Verify, Clearsigned)
// and seals what is to be sent (Encrypt, Sign). Decrypted data that has no integrity check, or
// fails one, is never given back: Decrypt refuses it whole. Keys are v4, Ed25519 to sign and
// X25519 to encrypt, and messages use the MDC format, because GnuPG reads those; v4 and v6 keys,
// and AEAD messages, are all read.
//
// Where keys are kept, and how much they are trusted, is for the caller.
package pgp

import (
	"bytes"
	"crypto"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	openpgp "github.com/ProtonMail/go-crypto/openpgp/v2"
)

var (
	// ErrPassphrase is the error for a passphrase that doesn't unlock a key.
	ErrPassphrase = errors.New("pgp: the passphrase doesn't unlock the key")
	// ErrNoKeys is the error for data that holds no OpenPGP key.
	ErrNoKeys = errors.New("pgp: there is no key in it")
	// ErrUnlocked is the error for writing out the private half of a key that was unlocked here:
	// what is written out is the key as it was kept, under its passphrase.
	ErrUnlocked = errors.New("pgp: an unlocked key isn't written out")
	// ErrNotSecret is the error for asking a public key for what only a private one has.
	ErrNotSecret    = errors.New("pgp: the key has no private half")
	errNoPassphrase = errors.New("pgp: a new key needs a passphrase")
)

// Key is one OpenPGP key: someone's public key, or one of the user's own with its private half.
// A private key read from where it is kept is usually locked under its passphrase; Unlock gives
// a copy that can decrypt and sign.
type Key struct {
	e        *openpgp.Entity
	unlocked bool
}

// config is how Inkling makes keys and messages: the forms GnuPG reads (ADR 0017).
func config(now time.Time) *packet.Config {
	return &packet.Config{
		DefaultHash:   crypto.SHA256,
		DefaultCipher: packet.CipherAES256,
		Algorithm:     packet.PubKeyAlgoEdDSA,
		Curve:         packet.Curve25519,
		Time:          func() time.Time { return now },
		// A compressed message may say it is anything once opened. Mail bigger than this, once
		// decompressed, isn't mail.
		MaxDecompressedMessageSize: &maxOpened,
	}
}

// maxOpened is the most a message may grow to once decompressed.
var maxOpened int64 = 64 << 20

// Generate makes a key for one address: Ed25519 to sign, with an X25519 subkey to encrypt, kept
// under passphrase. It doesn't expire. The key it gives is locked.
func Generate(name, address string, passphrase []byte, now time.Time) (*Key, error) {
	if len(passphrase) == 0 {
		return nil, errNoPassphrase
	}
	c := config(now)
	e, err := openpgp.NewEntity(name, "", address, c)
	if err != nil {
		return nil, fmt.Errorf("pgp: the key can't be made: %w", err)
	}
	if err := e.EncryptPrivateKeys(passphrase, c); err != nil {
		return nil, fmt.Errorf("pgp: the key can't be locked: %w", err)
	}
	return &Key{e: e}, nil
}

// Read reads every key in data: armored blocks, one after another with anything between them,
// or a binary keyring.
func Read(data []byte) ([]*Key, error) {
	var list openpgp.EntityList
	if bytes.Contains(data, []byte("-----BEGIN PGP ")) {
		for rest := data; ; {
			at := bytes.Index(rest, []byte("-----BEGIN PGP "))
			if at < 0 {
				break
			}
			rest = rest[at:]
			end := bytes.Index(rest[1:], []byte("-----BEGIN PGP "))
			block := rest
			if end >= 0 {
				block, rest = rest[:end+1], rest[end+1:]
			} else {
				rest = nil
			}
			b, err := armor.Decode(bytes.NewReader(block))
			if err != nil {
				return nil, fmt.Errorf("pgp: an armored block can't be read: %w", err)
			}
			if b.Type != openpgp.PublicKeyType && b.Type != openpgp.PrivateKeyType {
				continue
			}
			el, err := openpgp.ReadKeyRing(b.Body)
			if err != nil {
				return nil, fmt.Errorf("pgp: a key can't be read: %w", err)
			}
			list = append(list, el...)
		}
	} else {
		el, err := openpgp.ReadKeyRing(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("pgp: a key can't be read: %w", err)
		}
		list = el
	}
	if len(list) == 0 {
		return nil, ErrNoKeys
	}
	keys := make([]*Key, len(list))
	for i, e := range list {
		keys[i] = &Key{e: e}
	}
	return keys, nil
}

// Fingerprint is the key's fingerprint in capital hex: 40 characters for a v4 key, 64 for v6.
func (k *Key) Fingerprint() string {
	return strings.ToUpper(hex.EncodeToString(k.e.PrimaryKey.Fingerprint))
}

// Version is the key's version: 4, or 6.
func (k *Key) Version() int { return k.e.PrimaryKey.Version }

// Created is when the key was made.
func (k *Key) Created() time.Time { return k.e.PrimaryKey.CreationTime }

// Addresses are the email addresses the key's identities name, in lower case and in order, each
// once.
func (k *Key) Addresses() []string {
	var out []string
	for _, id := range k.e.Identities {
		if id.UserId == nil {
			continue
		}
		if a := strings.ToLower(strings.TrimSpace(id.UserId.Email)); a != "" && !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	slices.Sort(out)
	return out
}

// For says whether one of the key's identities names address.
func (k *Key) For(address string) bool {
	return slices.Contains(k.Addresses(), strings.ToLower(strings.TrimSpace(address)))
}

// Secret says whether the key has its private half.
func (k *Key) Secret() bool { return k.e.PrivateKey != nil }

// Locked says whether the key's private half is still under its passphrase.
func (k *Key) Locked() bool {
	if k.e.PrivateKey == nil {
		return false
	}
	if k.e.PrivateKey.Encrypted {
		return true
	}
	for _, s := range k.e.Subkeys {
		if s.PrivateKey != nil && s.PrivateKey.Encrypted {
			return true
		}
	}
	return false
}

// CanEncrypt says whether mail can be encrypted to the key at now: it isn't revoked or expired,
// and it has a key to encrypt with.
func (k *Key) CanEncrypt(now time.Time) bool {
	_, ok := k.e.EncryptionKey(now, nil)
	return ok
}

// CanSign says whether the key can sign at now.
func (k *Key) CanSign(now time.Time) bool {
	if k.e.PrivateKey == nil {
		return false
	}
	_, ok := k.e.SigningKey(now, nil)
	return ok
}

// Unlock gives a copy of the key with its private half unlocked by passphrase. The key itself
// stays as it was. A key that has no passphrase comes back as it is.
func (k *Key) Unlock(passphrase []byte) (*Key, error) {
	if k.e.PrivateKey == nil {
		return nil, ErrNotSecret
	}
	if !k.Locked() {
		return k, nil
	}
	var b bytes.Buffer
	if err := k.e.SerializePrivateWithoutSigning(&b, nil); err != nil {
		return nil, fmt.Errorf("pgp: the key can't be copied: %w", err)
	}
	el, err := openpgp.ReadKeyRing(&b)
	if err != nil || len(el) != 1 {
		return nil, fmt.Errorf("pgp: the key can't be copied: %w", err)
	}
	if err := el[0].DecryptPrivateKeys(passphrase); err != nil {
		return nil, ErrPassphrase
	}
	return &Key{e: el[0], unlocked: true}, nil
}

// Public is the key's public half, armored.
func (k *Key) Public() ([]byte, error) {
	var b bytes.Buffer
	w, err := armor.Encode(&b, openpgp.PublicKeyType, nil)
	if err != nil {
		return nil, err
	}
	if err := k.e.Serialize(w); err != nil {
		return nil, fmt.Errorf("pgp: the public key can't be written: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// PublicBinary is the key's public half, unarmored, as an Autocrypt header carries it.
func (k *Key) PublicBinary() ([]byte, error) {
	var b bytes.Buffer
	if err := k.e.Serialize(&b); err != nil {
		return nil, fmt.Errorf("pgp: the public key can't be written: %w", err)
	}
	return b.Bytes(), nil
}

// Private is the key with its private half, armored, still under its passphrase: what is kept,
// and what an export gives. A key Unlock gave isn't written out.
func (k *Key) Private() ([]byte, error) {
	if k.e.PrivateKey == nil {
		return nil, ErrNotSecret
	}
	if k.unlocked {
		return nil, ErrUnlocked
	}
	var b bytes.Buffer
	w, err := armor.Encode(&b, openpgp.PrivateKeyType, nil)
	if err != nil {
		return nil, err
	}
	if err := k.e.SerializePrivateWithoutSigning(w, nil); err != nil {
		return nil, fmt.Errorf("pgp: the private key can't be written: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Keyring is the keys a message is opened with: the user's own, unlocked or not, and other
// people's public keys.
type Keyring struct {
	Mine   []*Key
	Theirs []*Key
}

func (r Keyring) list() openpgp.EntityList {
	var el openpgp.EntityList
	for _, k := range slices.Concat(r.Mine, r.Theirs) {
		if k != nil {
			el = append(el, k.e)
		}
	}
	return el
}

// fingerprintOf gives the fingerprint of the key an entity is, or "".
func fingerprintOf(e *openpgp.Entity) string {
	if e == nil || e.PrimaryKey == nil {
		return ""
	}
	return strings.ToUpper(hex.EncodeToString(e.PrimaryKey.Fingerprint))
}

// readAll reads r to its end, or to limit bytes and an error past it.
func readAll(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("pgp: the message is too big once opened")
	}
	return b, nil
}
