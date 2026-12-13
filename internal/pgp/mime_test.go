package pgp

import (
	"bytes"
	"errors"
	"net/textproto"
	"strings"
	"testing"
)

func TestPGPMIMEEncryptedRoundTrip(t *testing.T) {
	ben := newPerson(t, "Ben", "ben@example.test")
	inner := "Content-Type: text/plain; charset=utf-8\r\n\r\nThe plan.\r\n"
	msg, err := Encrypt([]byte(inner), []*Key{ben.public(t)}, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	e, err := BuildEncrypted(msg)
	if err != nil {
		t.Fatal(err)
	}
	// As it would arrive: the message's own header, then the entity, with LF line ends after a
	// trip through a store that keeps them.
	raw := "From: ana@example.test\r\nSubject: ...\r\nMIME-Version: 1.0\r\n" + string(e.Bytes())
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	got, err := ReadEntity([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	found, ok, err := Encrypted(got)
	if !ok || err != nil {
		t.Fatalf("ok %v, %v", ok, err)
	}
	opened, err := Decrypt(found, Keyring{Mine: []*Key{ben.open}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if string(opened.Data) != inner {
		t.Errorf("opened %q", opened.Data)
	}
}

func TestPGPMIMESignedRoundTrip(t *testing.T) {
	ana := newPerson(t, "Ana", "ana@example.test")
	inner := Canonical([]byte("Content-Type: text/plain; charset=utf-8\nContent-Transfer-Encoding: quoted-printable\n\nSigned, line one.\nLine two.\n"))
	sig, micalg, err := Sign(inner, ana.open, now)
	if err != nil {
		t.Fatal(err)
	}
	e, err := BuildSigned(inner, sig, micalg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(e.Header.Get("Content-Type"), `micalg=pgp-sha256`) {
		t.Errorf("content type %q", e.Header.Get("Content-Type"))
	}
	for _, ends := range []string{"\r\n", "\n"} {
		raw := strings.ReplaceAll("Subject: s\r\n"+string(e.Bytes()), "\r\n", ends)
		got, err := ReadEntity([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		signed, signature, ok, err := Signed(got)
		if !ok || err != nil {
			t.Fatalf("ok %v, %v", ok, err)
		}
		if !bytes.Equal(signed, inner) {
			t.Errorf("with %q: signed part\n%q\nwant\n%q", ends, signed, inner)
		}
		if s := Verify(signed, signature, Keyring{Theirs: []*Key{ana.public(t)}}, now); s.Verdict != Good {
			t.Errorf("with %q: %+v", ends, s)
		}
	}
}

func entityOf(contentType, body string) Entity {
	h := textproto.MIMEHeader{}
	h.Set("Content-Type", contentType)
	return Entity{Header: h, Body: []byte(body)}
}

func TestPartsThatArentPGPMIME(t *testing.T) {
	if _, ok, err := Encrypted(entityOf("multipart/mixed; boundary=b", "--b\r\n\r\nx\r\n--b--\r\n")); ok || err != nil {
		t.Errorf("multipart/mixed: ok %v, %v", ok, err)
	}
	if _, _, ok, err := Signed(entityOf(`multipart/signed; protocol="application/pkcs7-signature"; boundary=b`, "")); ok || err != nil {
		t.Errorf("an S/MIME signature: ok %v, %v", ok, err)
	}
	three := "--b\r\nContent-Type: application/pgp-encrypted\r\n\r\nVersion: 1\r\n" +
		"--b\r\nContent-Type: application/octet-stream\r\n\r\nx\r\n" +
		"--b\r\nContent-Type: text/html\r\n\r\n<img src=x>\r\n--b--\r\n"
	if _, ok, err := Encrypted(entityOf(`multipart/encrypted; protocol="application/pgp-encrypted"; boundary=b`, three)); !ok || !errors.Is(err, ErrNotPGPMIME) {
		t.Errorf("three parts: ok %v, %v", ok, err)
	}
	wrongControl := "--b\r\nContent-Type: text/plain\r\n\r\nVersion: 1\r\n" +
		"--b\r\nContent-Type: application/octet-stream\r\n\r\nx\r\n--b--\r\n"
	if _, _, err := Encrypted(entityOf(`multipart/encrypted; protocol="application/pgp-encrypted"; boundary=b`, wrongControl)); !errors.Is(err, ErrNotPGPMIME) {
		t.Errorf("the wrong control part: %v", err)
	}
	if _, _, err := Encrypted(entityOf(`multipart/encrypted; protocol="application/pgp-encrypted"; boundary=b`, "--b\r\n\r\nnever closed")); !errors.Is(err, ErrNotPGPMIME) {
		t.Errorf("no closing boundary: %v", err)
	}
}

func TestSplitKeepsPartsExactly(t *testing.T) {
	body := "preamble\r\n--b \r\nA: 1\r\n\r\none\r\n--bb is not it\r\n\r\n--b\r\n\r\ntwo  \r\n--b--\r\nepilogue"
	parts, err := split([]byte(body), "b")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"A: 1\r\n\r\none\r\n--bb is not it\r\n", "\r\ntwo  "}
	if len(parts) != len(want) {
		t.Fatalf("%d parts: %q", len(parts), parts)
	}
	for i := range want {
		if string(parts[i]) != want[i] {
			t.Errorf("part %d: %q, want %q", i, parts[i], want[i])
		}
	}
}

func TestEncodedPartsAreDecoded(t *testing.T) {
	h := textproto.MIMEHeader{}
	h.Set("Content-Transfer-Encoding", "base64")
	if b, err := decode(Entity{Header: h, Body: []byte("aGVs\r\nbG8=\r\n")}); err != nil || string(b) != "hello" {
		t.Errorf("base64: %q, %v", b, err)
	}
	h.Set("Content-Transfer-Encoding", "quoted-printable")
	if b, err := decode(Entity{Header: h, Body: []byte("a=3Db=\r\nc")}); err != nil || string(b) != "a=bc" {
		t.Errorf("quoted-printable: %q, %v", b, err)
	}
	h.Set("Content-Transfer-Encoding", "base64")
	if _, err := decode(Entity{Header: h, Body: []byte("!!!")}); err == nil {
		t.Error("bad base64 gave no error")
	}
}

func TestFindPGPMIMEInAMessage(t *testing.T) {
	ana := newPerson(t, "Ana", "ana@example.test")
	inner := Canonical([]byte("Content-Type: text/plain\n\nSigned.\n"))
	sig, micalg, err := Sign(inner, ana.open, now)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := BuildSigned(inner, sig, micalg)
	if err != nil {
		t.Fatal(err)
	}
	whole := "From: ana@example.test\r\n" + string(signed.Bytes())
	f, ok, err := Find([]byte(whole))
	if !ok || err != nil || !f.Whole || !bytes.Equal(f.Signed, inner) {
		t.Errorf("a signed message: %+v, %v, %v", f, ok, err)
	}

	// A list's footer, added around the signed part.
	listed := "From: list@example.test\r\nContent-Type: multipart/mixed; boundary=outer\r\n\r\n" +
		"--outer\r\n" + string(signed.Bytes()) + "\r\n" +
		"--outer\r\nContent-Type: text/plain\r\n\r\nUnsubscribe here.\r\n--outer--\r\n"
	f, ok, err = Find([]byte(listed))
	if !ok || err != nil || f.Whole || !bytes.Equal(f.Signed, inner) {
		t.Errorf("a signed part in a list's message: %+v, %v, %v", f, ok, err)
	}
	if s := Verify(f.Signed, f.Signature, Keyring{Theirs: []*Key{ana.public(t)}}, now); s.Verdict != Good {
		t.Errorf("its signature: %+v", s)
	}

	msg, err := Encrypt([]byte("x"), []*Key{ana.public(t)}, nil, nil, now)
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := BuildEncrypted(msg)
	if err != nil {
		t.Fatal(err)
	}
	f, ok, err = Find(append([]byte("Subject: s\r\n"), encrypted.Bytes()...))
	if !ok || err != nil || !f.Whole || f.Encrypted == nil {
		t.Errorf("an encrypted message: %+v, %v, %v", f, ok, err)
	}

	if _, ok, err := Find([]byte("Content-Type: text/plain\r\n\r\nNothing here.\r\n")); ok || err != nil {
		t.Errorf("a plain message: %v, %v", ok, err)
	}
	broken := "Content-Type: multipart/encrypted; protocol=\"application/pgp-encrypted\"; boundary=b\r\n\r\n--b\r\n\r\nnever closed"
	if _, ok, err := Find([]byte(broken)); ok || err == nil {
		t.Errorf("a broken encrypted message: %v, %v", ok, err)
	}
}
