package smime

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"math/big"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/smallstep/pkcs7"
	"software.sslmate.com/src/go-pkcs12"
)

// The tests' own authority, and certificates from it, made when the tests run: no key is
// written down anywhere.
type authority struct {
	cert *x509.Certificate
	key  *rsa.PrivateKey
}

var (
	made     sync.Once
	ca       authority
	keys     []*rsa.PrivateKey
	serial   int64 = 1
	serialMu sync.Mutex
)

func setUp(t *testing.T) {
	t.Helper()
	made.Do(func() {
		for range 3 {
			k, err := rsa.GenerateKey(rand.Reader, 2048)
			if err != nil {
				t.Fatal(err)
			}
			keys = append(keys, k)
		}
		ca = authority{key: keys[0]}
		template := &x509.Certificate{
			SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "The tests' authority"},
			NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
			IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
		}
		der, err := x509.CreateCertificate(rand.Reader, template, template, &ca.key.PublicKey, ca.key)
		if err != nil {
			t.Fatal(err)
		}
		ca.cert, _ = x509.ParseCertificate(der)
	})
	if ca.cert == nil {
		t.Fatal("the authority wasn't made")
	}
}

// person is a certificate from the authority for address, with the n-th key.
func person(t *testing.T, address string, n int, usage x509.ExtKeyUsage) (*x509.Certificate, *rsa.PrivateKey) {
	t.Helper()
	setUp(t)
	serialMu.Lock()
	serial++
	s := serial
	serialMu.Unlock()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(s), Subject: pkix.Name{CommonName: address},
		EmailAddresses: []string{address},
		NotBefore:      time.Now().Add(-time.Hour), NotAfter: time.Now().Add(12 * time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{usage},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca.cert, &keys[n].PublicKey, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return c, keys[n]
}

func roots(t *testing.T) *x509.CertPool {
	t.Helper()
	setUp(t)
	p := x509.NewCertPool()
	p.AddCert(ca.cert)
	return p
}

func sign(t *testing.T, content []byte, cert *x509.Certificate, key *rsa.PrivateKey, detached bool) []byte {
	t.Helper()
	sd, err := pkcs7.NewSignedData(content)
	if err != nil {
		t.Fatal(err)
	}
	sd.SetDigestAlgorithm(pkcs7.OIDDigestAlgorithmSHA256)
	if err := sd.AddSignerChain(cert, key, []*x509.Certificate{ca.cert}, pkcs7.SignerInfoConfig{}); err != nil {
		t.Fatal(err)
	}
	if detached {
		sd.Detach()
	}
	der, err := sd.Finish()
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func TestP12(t *testing.T) {
	cert, key := person(t, "Ana@Example.test", 1, x509.ExtKeyUsageEmailProtection)
	p12, err := pkcs12.Modern.Encode(key, cert, []*x509.Certificate{ca.cert}, "not a real password")
	if err != nil {
		t.Fatal(err)
	}
	id, err := ReadP12(p12, "not a real password")
	if err != nil {
		t.Fatal(err)
	}
	if !id.Cert.Equal(cert) || len(id.Chain) != 1 || !For(id.Cert, " ana@example.test") || For(id.Cert, "ben@example.test") {
		t.Errorf("the identity: %v, chain %d, addresses %v", id.Cert.Subject, len(id.Chain), Addresses(id.Cert))
	}
	if fp := Fingerprint(cert); len(fp) != 64 || fp != strings.ToUpper(fp) {
		t.Errorf("fingerprint %q", fp)
	}
	if _, err := ReadP12(p12, "not the password"); !errors.Is(err, ErrPassword) {
		t.Errorf("the wrong password: %v", err)
	}
	if _, err := ReadP12([]byte("not a p12 file"), ""); err == nil || errors.Is(err, ErrPassword) {
		t.Errorf("not a file: %v", err)
	}
}

func TestSignatures(t *testing.T) {
	cert, key := person(t, "ana@example.test", 1, x509.ExtKeyUsageEmailProtection)
	signed := []byte("Content-Type: text/plain\r\n\r\nMeet at noon.\r\n")
	sig := sign(t, signed, cert, key, true)
	now := time.Now()

	got := Verify(signed, sig, roots(t), now)
	if got.Verdict != Good || !got.Signer.Equal(cert) || got.Why != "" {
		t.Errorf("a good signature: %+v", got)
	}
	if got := Verify([]byte("Content-Type: text/plain\r\n\r\nMeet at one.\r\n"), sig, roots(t), now); got.Verdict != Bad {
		t.Errorf("changed on the way: %+v", got)
	}
	if got := Verify(signed, sig, x509.NewCertPool(), now); got.Verdict != Untrusted || !strings.Contains(got.Why, "authority") {
		t.Errorf("from an authority nobody trusts: %+v", got)
	}
	if got := Verify(signed, sig, roots(t), now.Add(48*time.Hour)); got.Verdict != Untrusted || !strings.Contains(got.Why, "expired") {
		t.Errorf("expired: %+v", got)
	}
	if got := Verify(signed, []byte("not CMS"), roots(t), now); got.Verdict != Bad {
		t.Errorf("not a signature: %+v", got)
	}
	server, serverKey := person(t, "web@example.test", 2, x509.ExtKeyUsageServerAuth)
	if got := Verify(signed, sign(t, signed, server, serverKey, true), roots(t), now); got.Verdict != Untrusted || !strings.Contains(got.Why, "isn't for mail") {
		t.Errorf("a certificate for a web server: %+v", got)
	}

	// Signed data that carries what it signs.
	content, got, err := Opaque(sign(t, signed, cert, key, false), roots(t), now)
	if err != nil || string(content) != string(signed) || got.Verdict != Good {
		t.Errorf("opaque: %q, %+v, %v", content, got, err)
	}
}

func TestDecrypt(t *testing.T) {
	cert, key := person(t, "ana@example.test", 1, x509.ExtKeyUsageEmailProtection)
	other, otherKey := person(t, "ben@example.test", 2, x509.ExtKeyUsageEmailProtection)
	pkcs7.ContentEncryptionAlgorithm = pkcs7.EncryptionAlgorithmAES256CBC
	data, err := pkcs7.Encrypt([]byte("The vault code is 7311."), []*x509.Certificate{cert})
	if err != nil {
		t.Fatal(err)
	}
	ana := Identity{Cert: cert, key: key}
	ben := Identity{Cert: other, key: otherKey}
	if got, err := Decrypt(data, []Identity{ben, ana}); err != nil || string(got) != "The vault code is 7311." {
		t.Errorf("decrypted %q, %v", got, err)
	}
	if _, err := Decrypt(data, []Identity{ben}); !errors.Is(err, ErrNotForMe) {
		t.Errorf("not for Ben: %v", err)
	}
	if _, err := Decrypt([]byte("not CMS"), []Identity{ana}); !errors.Is(err, ErrNotSMIME) {
		t.Errorf("not CMS: %v", err)
	}
	if _, err := Decrypt(append([]byte{0x30, 0x0d}, authEnvelopedData...), []Identity{ana}); !errors.Is(err, ErrAuthEnveloped) {
		t.Errorf("AuthEnvelopedData: %v", err)
	}
}

func TestFind(t *testing.T) {
	cert, key := person(t, "ana@example.test", 1, x509.ExtKeyUsageEmailProtection)
	b64 := func(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
	// What is signed is the first part byte for byte, up to the CRLF in front of the boundary,
	// which belongs to the boundary.
	signedPart := "Content-Type: text/plain\r\n\r\nMeet at noon."
	sig := sign(t, []byte(signedPart), cert, key, true)
	signedMail := "From: ana@example.test\r\nContent-Type: multipart/signed; protocol=\"application/x-pkcs7-signature\"; micalg=sha-256; boundary=s\r\n\r\n" +
		"--s\r\n" + signedPart + "\r\n--s\r\nContent-Type: application/pkcs7-signature; name=smime.p7s\r\nContent-Transfer-Encoding: base64\r\n\r\n" + b64(sig) + "\r\n--s--\r\n"
	f, ok, err := Find([]byte(signedMail))
	if !ok || err != nil || string(f.Signed) != signedPart || !f.Whole {
		t.Fatalf("signed: %q, %v, %v", f.Signed, ok, err)
	}
	if v := Verify(f.Signed, f.Signature, roots(t), time.Now()); v.Verdict != Good {
		t.Errorf("the signature found: %+v", v)
	}

	enveloped := "Content-Type: application/pkcs7-mime; smime-type=enveloped-data; name=smime.p7m\r\nContent-Transfer-Encoding: base64\r\n\r\n" + b64([]byte("cms")) + "\r\n"
	if f, ok, err := Find([]byte(enveloped)); !ok || err != nil || string(f.Encrypted) != "cms" || !f.Whole {
		t.Errorf("enveloped: %+v, %v, %v", f, ok, err)
	}
	opaque := "Content-Type: application/x-pkcs7-mime; name=smime.p7m\r\nContent-Transfer-Encoding: base64\r\n\r\n" + b64(sign(t, []byte("hi"), cert, key, false)) + "\r\n"
	if f, ok, err := Find([]byte(opaque)); !ok || err != nil || f.Opaque == nil {
		t.Errorf("signed data with no smime-type: %+v, %v, %v", f, ok, err)
	}
	// Inside a list's footer: not the whole message.
	listed := "Content-Type: multipart/mixed; boundary=m\r\n\r\n--m\r\n" + enveloped + "\r\n--m\r\nContent-Type: text/plain\r\n\r\nUnsubscribe here.\r\n--m--\r\n"
	if f, ok, err := Find([]byte(listed)); !ok || err != nil || f.Whole || string(f.Encrypted) != "cms" {
		t.Errorf("in a list: %+v, %v, %v", f, ok, err)
	}
	if _, ok, err := Find([]byte("Content-Type: text/plain\r\n\r\nhi")); ok || err != nil {
		t.Errorf("plain mail: %v, %v", ok, err)
	}
	broken := "Content-Type: multipart/signed; protocol=\"application/pkcs7-signature\"; boundary=s\r\n\r\n--s\r\nContent-Type: text/plain\r\n\r\nhi\r\n--s--\r\n"
	if _, _, err := Find([]byte(broken)); !errors.Is(err, ErrNotSMIME) {
		t.Errorf("one part: %v", err)
	}
}
