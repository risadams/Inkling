package pgp

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
	pgperrors "github.com/ProtonMail/go-crypto/openpgp/errors"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	openpgp "github.com/ProtonMail/go-crypto/openpgp/v2"
)

var (
	// ErrNotForMe is the error for a message encrypted to no key the user holds.
	ErrNotForMe = errors.New("pgp: the message isn't encrypted to any key held")
	// ErrUnprotected is the error for an encrypted message without an integrity check: the old
	// format with no MDC. What it says isn't shown (ADR 0017).
	ErrUnprotected = errors.New("pgp: the message has no integrity check, so it isn't opened")
	// ErrTampered is the error for an encrypted message that failed its integrity check: it was
	// changed after it was sent, or broken on the way. What it says isn't shown.
	ErrTampered = errors.New("pgp: the message failed its integrity check, so it isn't opened")
	// ErrNotMessage is the error for data that isn't an OpenPGP message.
	ErrNotMessage = errors.New("pgp: it isn't an OpenPGP message")
)

// LockedError is the error for a message that one of the user's own keys could open once it is
// unlocked. Keys names them, by fingerprint.
type LockedError struct {
	Keys []string
}

func (e *LockedError) Error() string {
	return "pgp: the key the message is for is locked: " + strings.Join(e.Keys, ", ")
}

// Verdict is what a signature turned out to be.
type Verdict int

const (
	// Unsigned is for data with no signature.
	Unsigned Verdict = iota
	// Good is a signature made by a key held, that matches what was signed.
	Good
	// Bad is a signature that doesn't match what was signed, or was made by a key that couldn't
	// sign then: revoked, expired, or not a signing key.
	Bad
	// Unknown is a signature by a key not held, so it can't be checked.
	Unknown
)

func (v Verdict) String() string {
	switch v {
	case Good:
		return "good"
	case Bad:
		return "bad"
	case Unknown:
		return "unknown"
	}
	return "unsigned"
}

// Signature is what was found of a signature.
type Signature struct {
	Verdict Verdict
	// Signer is the fingerprint of the key that made a Good or Bad signature, when it is held.
	Signer string
	// KeyID is the ID, in capital hex, of the key the signature says made it, when it says.
	KeyID string
	// Made is when the signature says it was made, when it says.
	Made time.Time
}

// Opened is a decrypted message.
type Opened struct {
	Data []byte
	// Key is the fingerprint of the user's own key it was opened with.
	Key       string
	Signature Signature
}

// Decrypt opens an encrypted message, armored or not, with the user's keys, and checks any
// signature inside it against both sides of ring. It gives back nothing of a message with no
// integrity check (ErrUnprotected) or one that fails it (ErrTampered). A message for a locked
// key gives a LockedError.
//
// A message that is signed and not encrypted gives ErrNotMessage: Verify and Clearsigned check
// those, where they are found.
func Decrypt(msg []byte, ring Keyring, now time.Time) (Opened, error) {
	body, err := unarmor(msg, openpgp.MessageType)
	if err != nil {
		return Opened{}, err
	}
	if err := protected(body); err != nil {
		return Opened{}, err
	}
	var locked *LockedError
	prompt := func(keys []openpgp.Key, _ bool) ([]byte, error) {
		if len(keys) == 0 {
			return nil, ErrNotForMe
		}
		locked = &LockedError{}
		for _, k := range keys {
			if fp := fingerprintOf(k.Entity); fp != "" && !slices.Contains(locked.Keys, fp) {
				locked.Keys = append(locked.Keys, fp)
			}
		}
		return nil, locked
	}
	md, err := openpgp.ReadMessage(bytes.NewReader(body), ring.list(), prompt, config(now))
	switch {
	case locked != nil:
		return Opened{}, locked
	case errors.Is(err, ErrNotForMe), errors.Is(err, pgperrors.ErrKeyIncorrect):
		return Opened{}, ErrNotForMe
	case err != nil:
		return Opened{}, fmt.Errorf("%w: %w", ErrTampered, err)
	case !md.IsEncrypted:
		return Opened{}, ErrNotMessage
	}
	// The data is only known to be whole once it has all been read: until then, none of it is
	// handed on.
	data, err := readAll(md.UnverifiedBody, maxOpened)
	if err != nil {
		return Opened{}, fmt.Errorf("%w: %w", ErrTampered, err)
	}
	out := Opened{Data: data, Key: fingerprintOf(md.DecryptedWith.Entity)}
	if md.IsSigned {
		out.Signature = verdict(md.SignatureError, md.SignedBy, md.Signature, md.SelectedCandidate)
	}
	return out, nil
}

// Verify checks a detached signature, armored or not, over signed, the bytes exactly as they
// were signed, against the keys in ring.
func Verify(signed, signature []byte, ring Keyring, now time.Time) Signature {
	sig, err := unarmor(signature, openpgp.SignatureType)
	if err != nil {
		return Signature{Verdict: Bad}
	}
	md, err := openpgp.VerifyDetachedSignatureReader(ring.list(), bytes.NewReader(signed), bytes.NewReader(sig), config(now))
	if err != nil {
		return Signature{Verdict: unknownOrBad(err), KeyID: issuer(sig)}
	}
	if _, err := io.Copy(io.Discard, md.UnverifiedBody); err != nil {
		return Signature{Verdict: Bad, KeyID: issuer(sig)}
	}
	s := verdict(md.SignatureError, md.SignedBy, md.Signature, md.SelectedCandidate)
	if s.KeyID == "" {
		s.KeyID = issuer(sig)
	}
	return s
}

// Clearsigned reads a cleartext-signed block (-----BEGIN PGP SIGNED MESSAGE-----), as inline PGP
// puts it in a plain-text body, and checks its signature. It gives the text the block holds.
func Clearsigned(block []byte, ring Keyring, now time.Time) ([]byte, Signature, error) {
	b, _ := clearsign.Decode(block)
	if b == nil {
		return nil, Signature{}, ErrNotMessage
	}
	sig, err := io.ReadAll(b.ArmoredSignature.Body)
	if err != nil {
		return b.Plaintext, Signature{Verdict: Bad}, nil
	}
	return b.Plaintext, Verify(b.Bytes, sig, ring, now), nil
}

// verdict turns what go-crypto found of a signature into a Signature.
func verdict(err error, by *openpgp.Key, sig *packet.Signature, candidate *openpgp.SignatureCandidate) Signature {
	var s Signature
	if sig != nil {
		s.Made = sig.CreationTime
	}
	if candidate != nil {
		s.KeyID = keyID(candidate.IssuerKeyId)
		if candidate.CorrespondingSig != nil && s.Made.IsZero() {
			s.Made = candidate.CorrespondingSig.CreationTime
		}
		if by == nil && candidate.SignedByEntity != nil {
			s.Signer = fingerprintOf(candidate.SignedByEntity)
		}
	}
	if by != nil {
		s.Signer = fingerprintOf(by.Entity)
	}
	if err == nil && by != nil {
		s.Verdict = Good
		return s
	}
	s.Verdict = unknownOrBad(err)
	if s.Verdict == Unknown {
		s.Signer = ""
	}
	return s
}

func unknownOrBad(err error) Verdict {
	if errors.Is(err, pgperrors.ErrUnknownIssuer) {
		return Unknown
	}
	return Bad
}

// issuer gives the ID of the key a signature says made it, or "".
func issuer(sig []byte) string {
	p, err := packet.NewReader(bytes.NewReader(sig)).Next()
	if err != nil {
		return ""
	}
	s, ok := p.(*packet.Signature)
	if !ok {
		return ""
	}
	if s.IssuerFingerprint != nil {
		return strings.ToUpper(hex.EncodeToString(s.IssuerFingerprint))
	}
	if s.IssuerKeyId != nil {
		return keyID(*s.IssuerKeyId)
	}
	return ""
}

func keyID(id uint64) string {
	if id == 0 {
		return ""
	}
	return fmt.Sprintf("%016X", id)
}

// unarmor gives the bytes of an armored block of the kind given, or data as it is if it isn't
// armored.
func unarmor(data []byte, kind string) ([]byte, error) {
	at := bytes.Index(data, []byte("-----BEGIN PGP "))
	if at < 0 {
		if len(data) == 0 {
			return nil, ErrNotMessage
		}
		return data, nil
	}
	b, err := armor.Decode(bytes.NewReader(data[at:]))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotMessage, err)
	}
	if b.Type != kind {
		return nil, ErrNotMessage
	}
	body, err := readAll(b.Body, maxOpened)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotMessage, err)
	}
	return body, nil
}

// protected looks through the packets in front of an encrypted message's data, and refuses data
// in the old format that has no integrity check, before anything is decrypted.
func protected(msg []byte) error {
	r := packet.NewReader(bytes.NewReader(msg))
	for {
		p, err := r.Next()
		if err != nil {
			// What can't be read here is go-crypto's to refuse, with its own reason.
			return nil
		}
		switch p := p.(type) {
		case *packet.SymmetricallyEncrypted:
			if !p.IntegrityProtected {
				return ErrUnprotected
			}
			return nil
		case *packet.AEADEncrypted:
			return nil
		case *packet.EncryptedKey, *packet.SymmetricKeyEncrypted:
			continue
		default:
			return nil
		}
	}
}
