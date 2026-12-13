package accounts

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/smime"
	"github.com/risadams/inkling/internal/store"
)

// S/MIME certificates (ADR 0017). The account's own come from .p12 files, kept as they came,
// under their password, which is asked for once a session. Other people's come from their
// signed mail.

// OwnSMIMECert is one of the account's own certificates, as the page lists it.
type OwnSMIMECert struct {
	Fingerprint string   `json:"fingerprint"`
	Addresses   []string `json:"addresses"`
	Issuer      string   `json:"issuer"`
	Expires     string   `json:"expires"` // RFC 3339
	Chosen      bool     `json:"chosen"`
	Unlocked    bool     `json:"unlocked"`
	// Usable says it is valid now, and for mail.
	Usable bool `json:"usable"`
}

// TheirSMIMECert is someone else's certificate, for one of their addresses.
type TheirSMIMECert struct {
	Address     string `json:"address"`
	Fingerprint string `json:"fingerprint"`
	Issuer      string `json:"issuer"`
	Expires     string `json:"expires"` // RFC 3339
	Seen        string `json:"seen"`    // RFC 3339
	Usable      bool   `json:"usable"`
}

// SMIMECerts are an account's own certificates and those it holds for other people.
type SMIMECerts struct {
	Own    []OwnSMIMECert   `json:"own"`
	Theirs []TheirSMIMECert `json:"theirs"`
}

// errNoCertFile is the error for importing with no way to ask for the file.
var errNoCertFile = errors.New("no way to ask for a certificate file")

// issuer names who issued a certificate.
func issuer(c *x509.Certificate) string {
	switch {
	case c.Issuer.CommonName != "":
		return c.Issuer.CommonName
	case len(c.Issuer.Organization) > 0:
		return c.Issuer.Organization[0]
	}
	return c.Issuer.String()
}

// forMail says a certificate is valid at now, and may be used for mail.
func forMail(c *x509.Certificate, now time.Time) bool {
	if now.Before(c.NotBefore) || now.After(c.NotAfter) {
		return false
	}
	return len(c.ExtKeyUsage) == 0 || slices.ContainsFunc(c.ExtKeyUsage, func(u x509.ExtKeyUsage) bool {
		return u == x509.ExtKeyUsageEmailProtection || u == x509.ExtKeyUsageAny
	})
}

// unlockedCert gives an account's certificate opened this session, if it was.
func (s *Service) unlockedCert(name, fingerprint string) (smime.Identity, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.unlockedCerts[unlockedName(name, fingerprint)]
	return id, ok
}

// SMIMECerts lists an account's own certificates and those it holds for other people.
func (s *Service) SMIMECerts(ctx context.Context, name string) (SMIMECerts, error) {
	db, _, err := s.keysOf(name)
	if err != nil {
		return SMIMECerts{}, err
	}
	now := s.o.Now()
	out := SMIMECerts{Own: []OwnSMIMECert{}, Theirs: []TheirSMIMECert{}}
	own, err := db.OwnCerts(ctx)
	if err != nil {
		return SMIMECerts{}, err
	}
	for _, o := range own {
		c, err := x509.ParseCertificate(o.Cert)
		if err != nil {
			continue
		}
		_, unlocked := s.unlockedCert(name, o.Fingerprint)
		out.Own = append(out.Own, OwnSMIMECert{
			Fingerprint: o.Fingerprint, Addresses: nonNil(smime.Addresses(c)), Issuer: issuer(c),
			Expires: c.NotAfter.UTC().Format(time.RFC3339), Chosen: o.Chosen, Unlocked: unlocked, Usable: forMail(c, now),
		})
	}
	theirs, err := db.TheirCerts(ctx, "")
	if err != nil {
		return SMIMECerts{}, err
	}
	for _, t := range theirs {
		c, err := x509.ParseCertificate(t.Cert)
		if err != nil {
			continue
		}
		out.Theirs = append(out.Theirs, TheirSMIMECert{
			Address: t.Address, Fingerprint: t.Fingerprint, Issuer: issuer(c),
			Expires: c.NotAfter.UTC().Format(time.RFC3339), Seen: t.Seen.UTC().Format(time.RFC3339), Usable: forMail(c, now),
		})
	}
	return out, nil
}

// ImportSMIMECert asks the user for a .p12 file, opens it with password, and keeps it as one of
// the account's own certificates, opened for the session. It gives the certificate, or one with
// no fingerprint when the user chose no file.
func (s *Service) ImportSMIMECert(ctx context.Context, name, password string) (OwnSMIMECert, error) {
	db, _, err := s.keysOf(name)
	if err != nil {
		return OwnSMIMECert{}, err
	}
	if s.o.PickCertificate == nil {
		return OwnSMIMECert{}, errNoCertFile
	}
	path, err := s.o.PickCertificate()
	if err != nil || path == "" {
		return OwnSMIMECert{}, err
	}
	// The user chose this file in the app's own dialog.
	data, err := os.ReadFile(path)
	if err != nil {
		return OwnSMIMECert{}, err
	}
	id, err := smime.ReadP12(data, password)
	if err != nil {
		return OwnSMIMECert{}, err
	}
	fp := smime.Fingerprint(id.Cert)
	if err := db.AddOwnCert(ctx, store.OwnCert{Fingerprint: fp, P12: data, Cert: id.Cert.Raw, Added: s.o.Now()}); err != nil {
		return OwnSMIMECert{}, err
	}
	s.mu.Lock()
	s.unlockedCerts[unlockedName(name, fp)] = id
	s.mu.Unlock()
	all, err := s.SMIMECerts(ctx, name)
	if err != nil {
		return OwnSMIMECert{}, err
	}
	for _, c := range all.Own {
		if c.Fingerprint == fp {
			return c, nil
		}
	}
	return OwnSMIMECert{}, errors.New("the certificate wasn't kept")
}

// ownCert reads one of the account's own certificates, as kept.
func (s *Service) ownCert(ctx context.Context, name, fingerprint string) (store.OwnCert, error) {
	db, _, err := s.keysOf(name)
	if err != nil {
		return store.OwnCert{}, err
	}
	own, err := db.OwnCerts(ctx)
	if err != nil {
		return store.OwnCert{}, err
	}
	i := slices.IndexFunc(own, func(c store.OwnCert) bool { return c.Fingerprint == fingerprint })
	if i < 0 {
		return store.OwnCert{}, store.ErrNoKey
	}
	return own[i], nil
}

// UnlockSMIMECert opens one of the account's certificates with its .p12 password, for the
// session.
func (s *Service) UnlockSMIMECert(ctx context.Context, name, fingerprint, password string) error {
	c, err := s.ownCert(ctx, name, fingerprint)
	if err != nil {
		return err
	}
	id, err := smime.ReadP12(c.P12, password)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.unlockedCerts[unlockedName(name, fingerprint)] = id
	s.mu.Unlock()
	return nil
}

// ChooseSMIMECert makes one of the account's certificates the one it signs with.
func (s *Service) ChooseSMIMECert(ctx context.Context, name, fingerprint string) error {
	db, _, err := s.keysOf(name)
	if err != nil {
		return err
	}
	return db.ChooseOwnCert(ctx, fingerprint)
}

// RemoveSMIMECert forgets one of the account's certificates. Mail encrypted to it can't be read
// after, unless it is imported again: the page asks first.
func (s *Service) RemoveSMIMECert(ctx context.Context, name, fingerprint string) error {
	db, _, err := s.keysOf(name)
	if err != nil {
		return err
	}
	if err := db.RemoveOwnCert(ctx, fingerprint); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.unlockedCerts, unlockedName(name, fingerprint))
	s.mu.Unlock()
	return nil
}

// SaveSMIMECert saves a certificate, the account's own or someone else's, to a file the user
// chooses, as PEM: the certificate alone, never its key. It gives where it was saved, or "".
func (s *Service) SaveSMIMECert(ctx context.Context, name, fingerprint string) (string, error) {
	if s.o.SaveAs == nil {
		return "", errors.New("no way to ask where to save")
	}
	db, _, err := s.keysOf(name)
	if err != nil {
		return "", err
	}
	var der []byte
	if own, err := s.ownCert(ctx, name, fingerprint); err == nil {
		der = own.Cert
	} else {
		theirs, err := db.TheirCerts(ctx, "")
		if err != nil {
			return "", err
		}
		for _, t := range theirs {
			if t.Fingerprint == fingerprint {
				der = t.Cert
			}
		}
	}
	if der == nil {
		return "", store.ErrNoKey
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		return "", err
	}
	who := "certificate"
	if a := smime.Addresses(c); len(a) > 0 {
		who = strings.ReplaceAll(a[0], "@", "-at-")
	}
	path, err := s.o.SaveAs(fmt.Sprintf("%s-%s.pem", who, fingerprint[:min(16, len(fingerprint))]))
	if err != nil || path == "" {
		return "", err
	}
	// The user chose this path in the app's own dialog.
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

// ForgetSMIMECert forgets a certificate held for someone's address.
func (s *Service) ForgetSMIMECert(ctx context.Context, name, address, fingerprint string) error {
	db, _, err := s.keysOf(name)
	if err != nil {
		return err
	}
	return db.ForgetTheirCert(ctx, address, fingerprint)
}
