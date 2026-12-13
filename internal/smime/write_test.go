package smime

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"
)

func TestWhatIsWrittenIsRead(t *testing.T) {
	cert, key := person(t, "ana@example.test", 1, x509.ExtKeyUsageEmailProtection)
	ben, benKey := person(t, "ben@example.test", 2, x509.ExtKeyUsageEmailProtection)
	ana := Identity{Cert: cert, Chain: nil, key: key}
	entity := Canonical([]byte("Content-Type: text/plain; charset=utf-8\nContent-Transfer-Encoding: quoted-printable\n\nMeet at noon."))

	// Signed: as it goes into a message, it is found, and its signature is good.
	sig, micalg, err := Sign(entity, ana)
	if err != nil || micalg != "sha-256" {
		t.Fatalf("signed: %q, %v", micalg, err)
	}
	signed, err := BuildSigned(entity, sig, micalg)
	if err != nil {
		t.Fatal(err)
	}
	msg := append([]byte("From: ana@example.test\r\n"), signed.Bytes()...)
	found, ok, err := Find(msg)
	if !ok || err != nil || string(found.Signed) != string(entity) {
		t.Fatalf("found %q, %v, %v", found.Signed, ok, err)
	}
	if v := Verify(found.Signed, found.Signature, roots(t), time.Now()); v.Verdict != Good || !v.Signer.Equal(cert) {
		t.Errorf("its signature: %+v", v)
	}
	if !strings.Contains(signed.Header.Get("Content-Type"), `protocol="application/pkcs7-signature"`) {
		t.Errorf("Content-Type %q", signed.Header.Get("Content-Type"))
	}

	// Encrypted to Ben and Ana: each opens it.
	data, err := Encrypt(entity, []*x509.Certificate{ben, cert})
	if err != nil {
		t.Fatal(err)
	}
	enc := BuildEncrypted(data)
	found, ok, err = Find(append([]byte("From: ana@example.test\r\n"), enc.Bytes()...))
	if !ok || err != nil || found.Encrypted == nil {
		t.Fatalf("found %+v, %v, %v", found, ok, err)
	}
	for _, id := range []Identity{{Cert: ben, key: benKey}, ana} {
		if got, err := Decrypt(found.Encrypted, []Identity{id}); err != nil || string(got) != string(entity) {
			t.Errorf("%s opening it: %q, %v", Addresses(id.Cert), got, err)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(string(enc.Body)), "\r\n") {
		if len(line) > 76 {
			t.Fatalf("a base64 line of %d characters", len(line))
		}
	}

	// An elliptic-curve certificate can't be encrypted to by pkcs7: it says whose.
	ecKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{SerialNumber: big.NewInt(99), Subject: pkix.Name{CommonName: "ec"}, NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, template, template, &ecKey.PublicKey, ecKey)
	ec, _ := x509.ParseCertificate(der)
	var cant *CantEncryptError
	if _, err := Encrypt(entity, []*x509.Certificate{cert, ec}); !errors.As(err, &cant) || cant.Fingerprint != Fingerprint(ec) {
		t.Errorf("to an EC certificate: %v", err)
	}
	if _, _, err := Sign(entity, Identity{Cert: cert}); !errors.Is(err, ErrCantSign) {
		t.Errorf("signing with no key: %v", err)
	}
}
