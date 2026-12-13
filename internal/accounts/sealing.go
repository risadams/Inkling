package accounts

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/pgp"
	"github.com/risadams/inkling/internal/smime"
	"github.com/risadams/inkling/internal/store"
)

// Writing OpenPGP mail (ADR 0017). A message is sent as PGP/MIME: encrypted to every
// recipient's key and the sender's own, so the copy in Sent can be read, and signed inside
// the encryption; or only signed. Bcc recipients aren't named in what the others get. Every
// message from an account with a key of its own carries an Autocrypt header with it. A draft
// that is to be encrypted is saved encrypted to the sender's own key alone, never as plain text.

// Sealing is what the page needs to know to offer OpenPGP or S/MIME on a message being written.
type Sealing struct {
	// Key is the fingerprint of the key the account signs with; "" when it has none.
	Key string `json:"key"`
	// Locked says that key needs its passphrase before it can sign.
	Locked bool `json:"locked"`
	// Missing are the recipients with no key mail can be encrypted to.
	Missing []string `json:"missing"`
	// Mutual says every recipient asked for encrypted mail (Autocrypt), and each has a key.
	Mutual bool `json:"mutual"`
	// Cert is the fingerprint of the S/MIME certificate the account signs with; "" when it has
	// none. CertLocked says its password is needed to sign, and CertMissing are the recipients
	// with no certificate mail can be encrypted to.
	Cert        string   `json:"cert"`
	CertLocked  bool     `json:"certLocked"`
	CertMissing []string `json:"certMissing"`
}

// ErrSMIMELocked is the error for a message to be signed while the account's certificate is
// locked; ErrSMIMECertLocked for one to be read.
var (
	ErrSMIMELocked     = errors.New("your certificate is locked: give its password to sign")
	ErrSMIMECertLocked = errors.New("your certificate is locked: give its password to read the message")
)

// errSMIMEBcc is the error for S/MIME encrypted mail with Bcc recipients, whom it would show.
var errSMIMEBcc = errors.New("S/MIME names every recipient's certificate in an encrypted message, so Bcc would show: send them a copy of their own, or don't encrypt")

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
	out := Sealing{Missing: []string{}, CertMissing: []string{}}
	if cert, fp := s.chosenCert(ctx, db); cert != nil {
		out.Cert = fp
		_, unlocked := s.unlockedCert(name, fp)
		out.CertLocked = !unlocked
		for _, address := range recipients {
			address = strings.ToLower(strings.TrimSpace(address))
			if address != "" && !slices.Contains(out.CertMissing, address) && s.certFor(ctx, db, address, cert) == nil {
				out.CertMissing = append(out.CertMissing, address)
			}
		}
	}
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
	if d.SMIME {
		return s.sealSMIME(ctx, db, name, d, outer, entity, saving)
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

// readable gives a kept body to reply to, forward or edit as a draft: decrypted when it was
// encrypted, as only the reader's own session can. encrypted says it was, and smime that it was
// with S/MIME, so what is written back is encrypted the same way.
func (s *Service) readable(ctx context.Context, name string, db *store.Store, h store.Header, b *store.Body) (body *store.Body, encrypted, isSMIME bool, err error) {
	if b == nil || (!b.PGP && !b.SMIME && !strings.Contains(b.Text, "-----BEGIN PGP ")) {
		return b, false, false, nil
	}
	s.mu.Lock()
	y := s.syncs[name]
	s.mu.Unlock()
	if y == nil {
		return b, false, false, fmt.Errorf("there is no account %q", name)
	}
	r := s.reveal(ctx, y, db, name, h, b)
	p := r.protection
	if p == nil {
		return b, false, false, nil
	}
	isSMIME = p.Kind == "smime"
	if p.Problem == "locked" {
		if isSMIME {
			return nil, true, true, ErrSMIMECertLocked
		}
		return nil, true, false, ErrPGPLocked
	}
	return r.body, p.Encrypted, isSMIME, nil
}

// chosenCert is the S/MIME certificate an account signs with, if it has one it can still use,
// and its fingerprint.
func (s *Service) chosenCert(ctx context.Context, db *store.Store) (*x509.Certificate, string) {
	own, err := db.OwnCerts(ctx)
	if err != nil {
		return nil, ""
	}
	for _, c := range own {
		if !c.Chosen {
			continue
		}
		cert, err := x509.ParseCertificate(c.Cert)
		if err != nil || !forMail(cert, s.o.Now()) {
			return nil, ""
		}
		return cert, c.Fingerprint
	}
	return nil, ""
}

// certFor finds a certificate held for an address that mail can be encrypted to, the most
// recently seen first. The account's own addresses take its own.
func (s *Service) certFor(ctx context.Context, db *store.Store, address string, own *x509.Certificate) *x509.Certificate {
	if own != nil && smime.For(own, address) {
		return own
	}
	held, err := db.TheirCerts(ctx, address)
	if err != nil {
		return nil
	}
	for _, c := range held {
		if cert, err := x509.ParseCertificate(c.Cert); err == nil && forMail(cert, s.o.Now()) {
			return cert
		}
	}
	return nil
}

// sealSMIME signs and encrypts a message with S/MIME: signed first, and encrypted around the
// signature, to every recipient's certificate and the sender's own; or signed alone. A draft
// is encrypted to the sender's own alone, and not signed.
func (s *Service) sealSMIME(ctx context.Context, db *store.Store, name string, d compose.Draft, outer, entity []byte, saving bool) ([]byte, error) {
	own, fp := s.chosenCert(ctx, db)
	if own == nil {
		return nil, errors.New("the account has no S/MIME certificate of its own to sign or encrypt with: import one in Settings, Encryption")
	}
	body := smime.Canonical(entity)
	if d.Sign && !saving {
		id, ok := s.unlockedCert(name, fp)
		if !ok {
			return nil, ErrSMIMELocked
		}
		sig, micalg, err := smime.Sign(body, id)
		if err != nil {
			return nil, err
		}
		signed, err := smime.BuildSigned(body, sig, micalg)
		if err != nil {
			return nil, err
		}
		body = signed.Bytes()
	}
	if d.Encrypt {
		to := []*x509.Certificate{own}
		if !saving {
			if len(d.Bcc) > 0 {
				return nil, errSMIMEBcc
			}
			var missing []string
			for _, a := range slices.Concat(d.To, d.Cc) {
				c := s.certFor(ctx, db, a.Email, own)
				switch {
				case c == nil:
					missing = append(missing, strings.ToLower(a.Email))
				case c != own:
					to = append(to, c)
				}
			}
			if len(missing) > 0 {
				return nil, &MissingKeysError{Addresses: missing}
			}
		}
		data, err := smime.Encrypt(body, to)
		if err != nil {
			return nil, err
		}
		body = smime.BuildEncrypted(data).Bytes()
	}
	return append(outer, body...), nil
}
