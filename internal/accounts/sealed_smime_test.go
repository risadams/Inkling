package accounts

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/smime"
	"github.com/risadams/inkling/internal/store"
	"github.com/smallstep/pkcs7"
	"software.sslmate.com/src/go-pkcs12"
)

// issuedBy makes a certificate for address from an authority, valid from until, and its key,
// when the test runs.
func issuedBy(t *testing.T, ca *x509.Certificate, caKey *rsa.PrivateKey, address string, from, until time.Time) (*x509.Certificate, *rsa.PrivateKey) {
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
	der, err := x509.CreateCertificate(rand.Reader, template, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return c, key
}

// authority makes the tests' own certificate authority, to be trusted as a system's would be,
// and the time its certificates are valid: from before the bubble's clock, which pkcs7 signs
// with, to after the service's.
func authority(t *testing.T) (*x509.Certificate, *rsa.PrivateKey, time.Time, time.Time) {
	t.Helper()
	caKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	from, until := time.Now().Add(-24*time.Hour), accounttest.Now.Add(365*24*time.Hour)
	template := &x509.Certificate{
		SerialNumber: serialNumber(t), Subject: pkix.Name{CommonName: "The tests' authority"},
		NotBefore: from, NotAfter: until, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, _ := x509.ParseCertificate(der)
	return ca, caKey, from, until
}

func signedMIME(t *testing.T, from, entity string, cert *x509.Certificate, key *rsa.PrivateKey, change func(string) string) string {
	t.Helper()
	sd, err := pkcs7.NewSignedData([]byte(entity))
	if err != nil {
		t.Fatal(err)
	}
	sd.SetDigestAlgorithm(pkcs7.OIDDigestAlgorithmSHA256)
	if err := sd.AddSigner(cert, key, pkcs7.SignerInfoConfig{}); err != nil {
		t.Fatal(err)
	}
	sd.Detach()
	sig, err := sd.Finish()
	if err != nil {
		t.Fatal(err)
	}
	if change != nil {
		entity = change(entity)
	}
	return "From: " + from + "\r\nSubject: Signed\r\nMIME-Version: 1.0\r\nContent-Type: multipart/signed; protocol=\"application/pkcs7-signature\"; micalg=sha-256; boundary=s\r\n\r\n" +
		"--s\r\n" + entity + "\r\n--s\r\nContent-Type: application/pkcs7-signature; name=smime.p7s\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
		base64.StdEncoding.EncodeToString(sig) + "\r\n--s--\r\n"
}

func TestOpeningSMIMEMail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		frames := &framer{}
		r.frames = frames
		dir := t.TempDir()
		picked := filepath.Join(dir, "mine.p12")
		r.pickCert = func() (string, error) { return picked, nil }

		ca, caKey, from, until := authority(t)
		r.roots = x509.NewCertPool()
		r.roots.AddCert(ca)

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
		db, _ := s.storeOf(a.Name)
		at := s.o.Now()

		mine := importIssued(t, s, a.Name, picked, ca, caKey, a.Email, from, until)
		ben, benKey := issuedBy(t, ca, caKey, "ben@example.test", from, until)

		open := func(id string) Message {
			t.Helper()
			got, err := s.Open(ctx, a.Name, "thread-"+id)
			if err != nil || len(got) != 1 {
				t.Fatalf("opening %s: %v, %d messages", id, err, len(got))
			}
			return got[0]
		}

		// Signed by Ben: good, and his certificate kept to encrypt to him.
		entity := "Content-Type: text/plain\r\n\r\nSigned by Ben."
		keepRaw(t, db, "signed", signedMIME(t, "Ben <ben@example.test>", entity, ben, benKey, nil), at)
		m := open("signed")
		p := m.Protection
		if p == nil || p.Kind != "smime" || p.Signature != "good" || p.Signer != "ben@example.test" || p.Key != smime.Fingerprint(ben) || p.Encrypted || p.Partial {
			t.Fatalf("a good signature: %+v", p)
		}
		if !strings.Contains(frames.shown()[m.Frame], "Signed by Ben.") {
			t.Errorf("the frame shows %q", frames.shown()[m.Frame])
		}
		if certs, _ := s.SMIMECerts(ctx, a.Name); len(certs.Theirs) != 1 || certs.Theirs[0].Address != "ben@example.test" {
			t.Errorf("Ben's certificate wasn't kept: %+v", certs.Theirs)
		}

		// Changed on the way: bad.
		keepRaw(t, db, "changed", signedMIME(t, "Ben <ben@example.test>", entity, ben, benKey, func(e string) string {
			return strings.Replace(e, "Ben.", "Mallory.", 1)
		}), at)
		if p := open("changed").Protection; p.Signature != "bad" {
			t.Errorf("changed on the way: %+v", p)
		}

		// Carol's certificate is her own work: untrusted, and not kept.
		carol, carolKey := certFor(t, "carol@example.test", from, until)
		keepRaw(t, db, "carol", signedMIME(t, "carol@example.test", entity, carol, carolKey, nil), at)
		if p := open("carol").Protection; p.Signature != "untrusted" || !strings.Contains(p.Why, "authority") || p.Signer != "carol@example.test" {
			t.Errorf("a certificate from nobody trusted: %+v", p)
		}
		if certs, _ := s.SMIMECerts(ctx, a.Name); len(certs.Theirs) != 1 {
			t.Errorf("Carol's certificate was kept: %+v", certs.Theirs)
		}

		// Encrypted to me, with a file inside.
		inner := "Content-Type: multipart/mixed; boundary=m\r\n\r\n--m\r\nContent-Type: text/plain\r\n\r\nThe vault code is 7311.\r\n" +
			"--m\r\nContent-Type: text/plain\r\nContent-Disposition: attachment; filename=plans.txt\r\n\r\nPlans.\r\n--m--\r\n"
		pkcs7.ContentEncryptionAlgorithm = pkcs7.EncryptionAlgorithmAES256CBC
		enveloped := func(to ...*x509.Certificate) string {
			data, err := pkcs7.Encrypt([]byte(inner), to)
			if err != nil {
				t.Fatal(err)
			}
			return "From: Ben <ben@example.test>\r\nSubject: ...\r\nMIME-Version: 1.0\r\nContent-Type: application/pkcs7-mime; smime-type=enveloped-data; name=smime.p7m\r\n" +
				"Content-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString(data) + "\r\n"
		}
		keepRaw(t, db, "secret", enveloped(mine), at)
		m = open("secret")
		if p := m.Protection; p == nil || !p.Encrypted || p.Problem != "" || p.Kind != "smime" {
			t.Fatalf("encrypted to me: %+v", p)
		}
		if !strings.Contains(frames.shown()[m.Frame], "The vault code is 7311.") || len(m.Attachments) != 1 || m.Attachments[0].Name != "plans.txt" {
			t.Errorf("shown %q, files %+v", frames.shown()[m.Frame], m.Attachments)
		}
		d, err := s.Reply(ctx, a.Name, "thread-secret", "secret", false)
		if err != nil || !d.Encrypt || !strings.Contains(d.Text, "> The vault code is 7311.") {
			t.Errorf("the reply: %v, encrypt %v, %q", err, d.Encrypt, d.Text)
		}

		// Locked, it asks for the certificate's password.
		s.LockPGPKeys()
		if p := open("secret").Protection; p.Problem != "locked" || len(p.Locked) != 1 || p.Locked[0] != smime.Fingerprint(mine) {
			t.Errorf("locked: %+v", p)
		}
		if err := s.UnlockSMIMECert(ctx, a.Name, smime.Fingerprint(mine), "not a real password"); err != nil {
			t.Fatal(err)
		}

		// Encrypted to Ben alone: not for me.
		keepRaw(t, db, "bens", enveloped(ben), at)
		if p := open("bens").Protection; p.Problem != "notForMe" {
			t.Errorf("for Ben: %+v", p)
		}
	})
}

// unlockedCertOf opens the account's own certificate, as the reader would, and gives it.
func (s *Service) unlockedCertOf(t *testing.T, name string, cert *x509.Certificate) smime.Identity {
	t.Helper()
	if err := s.UnlockSMIMECert(t.Context(), name, smime.Fingerprint(cert), "not a real password"); err != nil {
		t.Fatal(err)
	}
	id, _ := s.unlockedCert(name, smime.Fingerprint(cert))
	return id
}

// importIssued makes the account a certificate for address from the authority, imports it, and
// gives it.
func importIssued(t *testing.T, s *Service, name, picked string, ca *x509.Certificate, caKey *rsa.PrivateKey, address string, from, until time.Time) *x509.Certificate {
	t.Helper()
	cert, key := issuedBy(t, ca, caKey, address, from, until)
	p12, err := pkcs12.Modern.Encode(key, cert, []*x509.Certificate{ca}, "not a real password")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(picked, p12, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ImportSMIMECert(t.Context(), name, "not a real password"); err != nil {
		t.Fatal(err)
	}
	return cert
}

// identityOf is someone else's certificate and key, as smime reads them, to open what they get.
func identityOf(t *testing.T, cert *x509.Certificate, key *rsa.PrivateKey) smime.Identity {
	t.Helper()
	p12, err := pkcs12.Modern.Encode(key, cert, nil, "not a real password")
	if err != nil {
		t.Fatal(err)
	}
	id, err := smime.ReadP12(p12, "not a real password")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSendingSMIMEMail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		picked := filepath.Join(t.TempDir(), "mine.p12")
		r.pickCert = func() (string, error) { return picked, nil }
		ca, caKey, from, until := authority(t)
		r.roots = x509.NewCertPool()
		r.roots.AddCert(ca)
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
		ids, _ := s.Identities(ctx, a.Name)
		me := store.Address{Name: ids[0].Name, Email: ids[0].Email}
		db, _ := s.storeOf(a.Name)
		now := s.o.Now()
		last := func() []byte {
			sent := r.google.gmail.Sent()
			return sent[len(sent)-1].Raw
		}

		secret := compose.Draft{From: me, To: []store.Address{{Email: "ben@example.test"}}, Subject: "Plans", Text: "The vault code is 7311.", Encrypt: true, Sign: true, SMIME: true}
		if err := s.Send(ctx, a.Name, secret); err == nil || !strings.Contains(err.Error(), "no S/MIME certificate") {
			t.Errorf("with no certificate: %v", err)
		}
		mine := importIssued(t, s, a.Name, picked, ca, caKey, me.Email, from, until)
		ben, benKey := issuedBy(t, ca, caKey, "ben@example.test", from, until)

		// Ben's certificate isn't held yet.
		var missing *MissingKeysError
		if err := s.Send(ctx, a.Name, secret); !errors.As(err, &missing) || len(missing.Addresses) != 1 {
			t.Errorf("to Ben, with no certificate for him: %v", err)
		}
		if got, _ := s.PGPFor(ctx, a.Name, []string{"ben@example.test", me.Email}); got.Cert != smime.Fingerprint(mine) || got.CertLocked || len(got.CertMissing) != 1 {
			t.Errorf("what the page is told: %+v", got)
		}
		if err := db.KeepTheirCert(ctx, store.TheirCert{Address: "ben@example.test", Fingerprint: smime.Fingerprint(ben), Cert: ben.Raw, Seen: now}); err != nil {
			t.Fatal(err)
		}

		// Encrypted and signed: Ben opens it, and so does the sender, from Sent; the signature
		// inside is good.
		if err := s.Send(ctx, a.Name, secret); err != nil {
			t.Fatal(err)
		}
		raw := last()
		if bytes.Contains(raw, []byte("7311")) || !bytes.Contains(raw, []byte("Subject: Plans")) {
			t.Fatal("what was sent shows the text, or hides the subject")
		}
		found, ok, err := smime.Find(raw)
		if !ok || err != nil || found.Encrypted == nil {
			t.Fatalf("what was sent: %v, %v", ok, err)
		}
		for _, who := range []smime.Identity{identityOf(t, ben, benKey), s.unlockedCertOf(t, a.Name, mine)} {
			opened, err := smime.Decrypt(found.Encrypted, []smime.Identity{who})
			if err != nil {
				t.Fatalf("%s opening it: %v", smime.Addresses(who.Cert), err)
			}
			inner, ok, _ := smime.Find(opened)
			if !ok || inner.Signed == nil || !bytes.Contains(inner.Signed, []byte("7311")) {
				t.Fatalf("inside: %q", opened)
			}
			if v := smime.Verify(inner.Signed, inner.Signature, r.roots, now); v.Verdict != smime.Good || !v.Signer.Equal(mine) {
				t.Errorf("its signature: %+v", v)
			}
		}

		// Bcc would be shown, so it's refused.
		bcc := secret
		bcc.Bcc = []store.Address{{Email: "ben@example.test"}}
		bcc.To = []store.Address{{Email: me.Email}}
		if err := s.Send(ctx, a.Name, bcc); err == nil || !strings.Contains(err.Error(), "Bcc") {
			t.Errorf("with Bcc: %v", err)
		}

		// Signed alone, it reads as it was written, by anyone.
		signed := secret
		signed.Encrypt = false
		if err := s.Send(ctx, a.Name, signed); err != nil {
			t.Fatal(err)
		}
		found, _, _ = smime.Find(last())
		if found.Signed == nil || !bytes.Contains(found.Signed, []byte("7311")) {
			t.Fatalf("signed alone: %q", last())
		}
		if v := smime.Verify(found.Signed, found.Signature, r.roots, now); v.Verdict != smime.Good {
			t.Errorf("signed alone: %+v", v)
		}

		// Locked, it can't be signed; a draft to encrypt is saved encrypted to the sender alone.
		s.LockPGPKeys()
		if err := s.Send(ctx, a.Name, signed); !errors.Is(err, ErrSMIMELocked) {
			t.Errorf("signing while locked: %v", err)
		}
		if got, _ := s.PGPFor(ctx, a.Name, nil); !got.CertLocked {
			t.Error("the certificate isn't said to be locked")
		}
		if _, err := s.SaveDraft(ctx, a.Name, secret); err != nil {
			t.Fatal(err)
		}
		var saved []byte
		for _, d := range r.google.gmail.Drafts() {
			saved = d.Raw
		}
		found, _, _ = smime.Find(saved)
		if bytes.Contains(saved, []byte("7311")) || found.Encrypted == nil {
			t.Fatal("the draft was saved as plain text")
		}
		if _, err := smime.Decrypt(found.Encrypted, []smime.Identity{identityOf(t, ben, benKey)}); !errors.Is(err, smime.ErrNotForMe) {
			t.Errorf("Ben opening the draft: %v", err)
		}
	})
}
