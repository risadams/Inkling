package accounts

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/smime"
	"github.com/risadams/inkling/internal/store"
	"software.sslmate.com/src/go-pkcs12"
)

// serialNumber is a certificate's, at random: the clock stands still in a test's bubble, and
// two certificates from one issuer with one serial would be taken for each other.
func serialNumber(t *testing.T) *big.Int {
	t.Helper()
	n, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// certFor makes a certificate for address, signed by itself (its issuer is itself), and its key: made when the test
// runs, never written down.
func certFor(t *testing.T, address string, from, until time.Time) (*x509.Certificate, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: serialNumber(t), Subject: pkix.Name{CommonName: address},
		EmailAddresses: []string{address}, NotBefore: from, NotAfter: until,
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageEmailProtection},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return c, key
}

func TestAnAccountsSMIMECertificates(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		dir := t.TempDir()
		picked := ""
		r.pickCert = func() (string, error) { return picked, nil }
		r.saveAs = func(suggested string) (string, error) { return filepath.Join(dir, suggested), nil }
		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		ctx := t.Context()
		now := s.o.Now()

		cert, key := certFor(t, a.Email, now.Add(-time.Hour), now.Add(365*24*time.Hour))
		p12, err := pkcs12.Modern.Encode(key, cert, nil, "not a real password")
		if err != nil {
			t.Fatal(err)
		}
		picked = filepath.Join(dir, "mine.p12")
		if err := os.WriteFile(picked, p12, 0o600); err != nil {
			t.Fatal(err)
		}

		if _, err := s.ImportSMIMECert(ctx, a.Name, "not the password"); !errors.Is(err, smime.ErrPassword) {
			t.Errorf("the wrong password: %v", err)
		}
		got, err := s.ImportSMIMECert(ctx, a.Name, "not a real password")
		if err != nil {
			t.Fatal(err)
		}
		fp := smime.Fingerprint(cert)
		if got.Fingerprint != fp || !got.Chosen || !got.Unlocked || !got.Usable || got.Issuer != a.Email || len(got.Addresses) != 1 {
			t.Errorf("imported %+v", got)
		}

		// Locked, it opens again with its password; the wrong one says so.
		s.LockPGPKeys()
		if all, _ := s.SMIMECerts(ctx, a.Name); len(all.Own) != 1 || all.Own[0].Unlocked {
			t.Errorf("locked: %+v", all.Own)
		}
		if err := s.UnlockSMIMECert(ctx, a.Name, fp, "wrong"); !errors.Is(err, smime.ErrPassword) {
			t.Errorf("unlocked with the wrong password: %v", err)
		}
		if err := s.UnlockSMIMECert(ctx, a.Name, fp, "not a real password"); err != nil {
			t.Fatal(err)
		}
		if _, ok := s.unlockedCert(a.Name, fp); !ok {
			t.Error("not unlocked")
		}

		// The user chose no file: nothing happens.
		picked = ""
		if got, err := s.ImportSMIMECert(ctx, a.Name, "x"); err != nil || got.Fingerprint != "" {
			t.Errorf("no file: %+v, %v", got, err)
		}

		// Saved, it is the certificate alone, as PEM.
		path, err := s.SaveSMIMECert(ctx, a.Name, fp)
		if err != nil {
			t.Fatal(err)
		}
		data, _ := os.ReadFile(path)
		block, rest := pem.Decode(data)
		if block == nil || block.Type != "CERTIFICATE" || len(rest) != 0 || string(block.Bytes) != string(cert.Raw) {
			t.Errorf("saved %q", data)
		}

		// Someone else's, held, listed, saved and forgotten.
		ben, _ := certFor(t, "ben@example.test", now.Add(-48*time.Hour), now.Add(-time.Hour))
		db, _ := s.storeOf(a.Name)
		if err := db.KeepTheirCert(ctx, store.TheirCert{Address: "ben@example.test", Fingerprint: smime.Fingerprint(ben), Cert: ben.Raw, Seen: now}); err != nil {
			t.Fatal(err)
		}
		all, _ := s.SMIMECerts(ctx, a.Name)
		if len(all.Theirs) != 1 || all.Theirs[0].Address != "ben@example.test" || all.Theirs[0].Usable {
			t.Errorf("Ben's, expired: %+v", all.Theirs)
		}
		if _, err := s.SaveSMIMECert(ctx, a.Name, smime.Fingerprint(ben)); err != nil {
			t.Errorf("saving Ben's: %v", err)
		}
		if err := s.ForgetSMIMECert(ctx, a.Name, "ben@example.test", smime.Fingerprint(ben)); err != nil {
			t.Fatal(err)
		}

		if err := s.RemoveSMIMECert(ctx, a.Name, fp); err != nil {
			t.Fatal(err)
		}
		if all, _ := s.SMIMECerts(ctx, a.Name); len(all.Own) != 0 || len(all.Theirs) != 0 {
			t.Errorf("after removing: %+v", all)
		}
		if _, ok := s.unlockedCert(a.Name, fp); ok {
			t.Error("still unlocked once removed")
		}
	})
}
