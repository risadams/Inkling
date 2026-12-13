package pgp

import (
	"bytes"
	"crypto"
	"errors"
	"fmt"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	openpgp "github.com/ProtonMail/go-crypto/openpgp/v2"
)

var (
	// ErrNoRecipients is the error for encrypting to no one.
	ErrNoRecipients = errors.New("pgp: there is no one to encrypt to")
	// ErrCantSign is the error for signing with a key that is locked, or can't sign.
	ErrCantSign = errors.New("pgp: the key can't sign: it is locked, or isn't a signing key")
)

// CantEncryptError is the error for a recipient whose key can't be encrypted to: revoked,
// expired, or with no key to encrypt with. Key is its fingerprint.
type CantEncryptError struct {
	Key string
}

func (e *CantEncryptError) Error() string {
	return "pgp: mail can't be encrypted to key " + e.Key
}

// Encrypt encrypts data to the keys in to, and signs it inside the encryption with signer if
// one is given, unlocked. It gives an armored message in the MDC format (ADR 0017). The sender's
// own key belongs in to as well, or they can't read what they sent.
func Encrypt(data []byte, to []*Key, signer *Key, now time.Time) ([]byte, error) {
	if len(to) == 0 {
		return nil, ErrNoRecipients
	}
	var recipients []*openpgp.Entity
	for _, k := range to {
		if !k.CanEncrypt(now) {
			return nil, &CantEncryptError{Key: k.Fingerprint()}
		}
		recipients = append(recipients, k.e)
	}
	var signers []*openpgp.Entity
	if signer != nil {
		if signer.Locked() || !signer.CanSign(now) {
			return nil, ErrCantSign
		}
		signers = []*openpgp.Entity{signer.e}
	}
	var b bytes.Buffer
	a, err := armor.Encode(&b, openpgp.MessageType, nil)
	if err != nil {
		return nil, err
	}
	w, err := openpgp.Encrypt(a, recipients, nil, signers, &openpgp.FileHints{ModTime: now}, config(now))
	if err != nil {
		return nil, fmt.Errorf("pgp: the message can't be encrypted: %w", err)
	}
	if _, err := w.Write(data); err != nil {
		return nil, fmt.Errorf("pgp: the message can't be encrypted: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("pgp: the message can't be encrypted: %w", err)
	}
	if err := a.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// Sign makes an armored detached signature over data, exactly as given, with signer, unlocked.
// It also gives the micalg that PGP/MIME names the hash by, such as "pgp-sha256".
func Sign(data []byte, signer *Key, now time.Time) ([]byte, string, error) {
	if signer == nil || signer.Locked() || !signer.CanSign(now) {
		return nil, "", ErrCantSign
	}
	var raw bytes.Buffer
	if err := openpgp.DetachSign(&raw, []*openpgp.Entity{signer.e}, bytes.NewReader(data), config(now)); err != nil {
		return nil, "", fmt.Errorf("pgp: the message can't be signed: %w", err)
	}
	p, err := packet.NewReader(bytes.NewReader(raw.Bytes())).Next()
	if err != nil {
		return nil, "", fmt.Errorf("pgp: the signature made can't be read: %w", err)
	}
	sig, ok := p.(*packet.Signature)
	if !ok {
		return nil, "", errors.New("pgp: what was made isn't a signature")
	}
	micalg, ok := micalgs[sig.Hash]
	if !ok {
		return nil, "", fmt.Errorf("pgp: the signature's hash has no PGP/MIME name: %v", sig.Hash)
	}
	var b bytes.Buffer
	a, err := armor.Encode(&b, openpgp.SignatureType, nil)
	if err != nil {
		return nil, "", err
	}
	if _, err := a.Write(raw.Bytes()); err != nil {
		return nil, "", err
	}
	if err := a.Close(); err != nil {
		return nil, "", err
	}
	return b.Bytes(), micalg, nil
}

// micalgs are the names PGP/MIME gives hashes (RFC 3156 §5, and RFC 9580's registry).
var micalgs = map[crypto.Hash]string{
	crypto.SHA256:   "pgp-sha256",
	crypto.SHA384:   "pgp-sha384",
	crypto.SHA512:   "pgp-sha512",
	crypto.SHA224:   "pgp-sha224",
	crypto.SHA3_256: "pgp-sha3-256",
	crypto.SHA3_512: "pgp-sha3-512",
}
