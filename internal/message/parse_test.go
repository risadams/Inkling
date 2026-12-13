package message

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/store"
)

// crlf writes a message the way it travels, with CRLF at the end of each line.
func crlf(s string) []byte {
	return []byte(strings.ReplaceAll(strings.TrimPrefix(s, "\n"), "\n", "\r\n"))
}

var whole = crlf(`
Authentication-Results: mx.mail.example; dmarc=pass header.from=shop.example
Authentication-Results: mx.attacker.example; dmarc=fail
From: =?UTF-8?Q?Caf=C3=A9_Shop?= <orders@shop.example>
To: user@example.com, "Someone Else" <else@example.org>
Cc: copy@example.net
Reply-To: help@shop.example
Subject: =?ISO-8859-1?Q?Votre_commande_=E0_emporter?=
Date: Thu, 10 Dec 2026 09:30:00 +0100
Message-ID: <order-1@shop.example>
In-Reply-To: <asked@example.com>
References: <first@example.com> <asked@example.com>
List-Id: Orders <orders.shop.example>
List-Unsubscribe: <https://shop.example/stop?u=1>, <mailto:stop@shop.example>
List-Unsubscribe-Post: List-Unsubscribe=One-Click
MIME-Version: 1.0
Content-Type: multipart/mixed; boundary="outer"

--outer
Content-Type: multipart/related; boundary="rel"

--rel
Content-Type: multipart/alternative; boundary="alt"

--alt
Content-Type: text/plain; charset=utf-8
Content-Transfer-Encoding: quoted-printable

Your order is ready =E2=80=94 come and get it.
This line is long enough that it is broken in t=
wo.

--alt
Content-Type: text/html; charset=iso-8859-1
Content-Transfer-Encoding: base64

PHA+Q29tbWFuZGUgcHLqdGU8L3A+PGltZyBzcmM9ImNpZDpsb2dvQHNob3AiPg==
--alt--

--rel
Content-Type: image/png
Content-ID: <logo@shop>
Content-Transfer-Encoding: base64

iVBORw0K
GgoA
--rel--

--outer
Content-Type: application/pdf
Content-Disposition: attachment; filename*=UTF-8''re%C3%A7u.pdf
Content-Transfer-Encoding: base64

JVBERi0xLjQ=
--outer
Content-Type: text/calendar; method=REQUEST; charset=utf-8

BEGIN:VCALENDAR
METHOD:REQUEST
BEGIN:VEVENT
UID:pickup-1@shop.example
END:VEVENT
END:VCALENDAR
--outer
Content-Type: text/plain; name="notes.txt"

These are notes.
--outer--
`)

func TestParseReadsAWholeMessage(t *testing.T) {
	h, b, err := Parse(whole, "mx.mail.example")
	if err != nil {
		t.Fatal(err)
	}
	if h.From != (store.Address{Name: "Café Shop", Email: "orders@shop.example"}) {
		t.Errorf("from %+v", h.From)
	}
	if len(h.To) != 2 || h.To[1].Name != "Someone Else" || len(h.Cc) != 1 || len(h.ReplyTo) != 1 {
		t.Errorf("to %+v cc %+v reply-to %+v", h.To, h.Cc, h.ReplyTo)
	}
	if h.Subject != "Votre commande à emporter" {
		t.Errorf("subject %q", h.Subject)
	}
	if want := time.Date(2026, 12, 10, 8, 30, 0, 0, time.UTC); !h.Received.Equal(want) {
		t.Errorf("received %v", h.Received)
	}
	if h.MessageID != "<order-1@shop.example>" || h.InReplyTo != "<asked@example.com>" || len(h.References) != 2 || h.ListID != "Orders <orders.shop.example>" {
		t.Errorf("ids %q %q %v %q", h.MessageID, h.InReplyTo, h.References, h.ListID)
	}
	if h.Auth != store.AuthPass {
		t.Errorf("auth %q: the topmost header, from the trusted server, says pass", h.Auth)
	}
	if h.Unsubscribe != (store.Unsubscribe{Mail: "mailto:stop@shop.example", Web: "https://shop.example/stop?u=1", OneClick: true}) {
		t.Errorf("unsubscribe %+v", h.Unsubscribe)
	}
	if h.Size != len(whole) {
		t.Errorf("size %d", h.Size)
	}
	if b.Text != "Your order is ready — come and get it.\r\nThis line is long enough that it is broken in two.\r\n" {
		t.Errorf("text %q", b.Text)
	}
	if b.HTML != `<p>Commande prête</p><img src="cid:logo@shop">` {
		t.Errorf("html %q", b.HTML)
	}
	if len(b.Inline) != 1 || b.Inline[0].CID != "logo@shop" || b.Inline[0].Type != "image/png" || !bytes.Equal(b.Inline[0].Data, []byte("\x89PNG\r\n\x1a\n\x00")) {
		t.Errorf("inline %+v", b.Inline)
	}
	want := []store.Attachment{{Name: "reçu.pdf", Type: "application/pdf", Size: 8}, {Name: "notes.txt", Type: "text/plain", Size: 16}}
	if len(b.Attachments) != 2 || b.Attachments[0] != want[0] || b.Attachments[1] != want[1] {
		t.Errorf("attachments %+v", b.Attachments)
	}
	if len(h.Attachments) != 2 {
		t.Errorf("the header's attachments %+v", h.Attachments)
	}
	if b.Invitation != "pickup-1@shop.example" {
		t.Errorf("invitation %q", b.Invitation)
	}
	if h.Snippet != "Your order is ready — come and get it. This line is long enough that it is broken in two." {
		t.Errorf("snippet %q", h.Snippet)
	}

	if h, _, _ := Parse(whole, ""); h.Auth != "" {
		t.Errorf("trusting no server, auth %q", h.Auth)
	}
	if h, _, _ := Parse(whole, "mx.attacker.example"); h.Auth != "" {
		t.Errorf("a header further down is never trusted: %q", h.Auth)
	}
}

func TestFileGivesOneAttachment(t *testing.T) {
	a, data, err := File(whole, 0)
	if err != nil || a.Name != "reçu.pdf" || string(data) != "%PDF-1.4" {
		t.Errorf("first: %+v %q %v", a, data, err)
	}
	a, data, err = File(whole, 1)
	if err != nil || a.Name != "notes.txt" || string(data) != "These are notes." {
		t.Errorf("second: %+v %q %v", a, data, err)
	}
	if _, _, err := File(whole, 2); err == nil {
		t.Error("a third attachment that isn't there")
	}
}

func TestParseReadsAHeaderAlone(t *testing.T) {
	h, b, err := Parse(crlf("From: a@example.com\nSubject: Only a header\n"), "")
	if err != nil || h.Subject != "Only a header" || h.From.Email != "a@example.com" {
		t.Errorf("%+v %v", h, err)
	}
	if b.Text != "" || b.HTML != "" || len(b.Attachments) != 0 || h.Snippet != "" {
		t.Errorf("a body from nothing: %+v", b)
	}
}

func TestParseCopesWithMailInTheWild(t *testing.T) {
	// No Content-Type: plain text. A snippet from HTML alone leaves out its tags and style.
	_, b, err := Parse(crlf("Subject: x\n\nJust words.\n"), "")
	if err != nil || b.Text != "Just words.\r\n" {
		t.Errorf("%q %v", b.Text, err)
	}
	h, _, _ := Parse(crlf("Content-Type: text/html\n\n<html><head><title>T</title><style>p{}</style></head><body><p>Hello&nbsp;<b>there</b></p><script>x()</script></body></html>\n"), "")
	if h.Snippet != "Hello\u00a0 there" && h.Snippet != "Hello there" {
		t.Errorf("snippet from html %q", h.Snippet)
	}
	// A boundary that never closes keeps what came before it.
	_, b, err = Parse(crlf("Content-Type: multipart/alternative; boundary=b\n\n--b\nContent-Type: text/plain\n\nkept\n--b\nContent-Type: text/html\n\n<p>cut"), "")
	if err != nil || b.Text != "kept" {
		t.Errorf("unclosed: %q %v", b.Text, err)
	}
	// A charset nobody knows is read as it is, and bytes that aren't UTF-8 are replaced.
	_, b, _ = Parse([]byte("Content-Type: text/plain; charset=x-unknown\r\n\r\nok \xff\r\n"), "")
	if b.Text != "ok \uFFFD\r\n" {
		t.Errorf("unknown charset %q", b.Text)
	}
	// Parts nested past what Inkling follows are refused, not followed.
	var deep strings.Builder
	for i := range maxDepth + 2 {
		deep.WriteString("Content-Type: multipart/mixed; boundary=b" + strings.Repeat("x", i) + "\r\n\r\n--b" + strings.Repeat("x", i) + "\r\n")
	}
	if _, _, err := Parse([]byte(deep.String()), ""); !errors.Is(err, errTooDeep) {
		t.Errorf("nested too deep: %v", err)
	}
	if _, _, err := Parse([]byte("not a header at all"), ""); err == nil {
		t.Log("a message that is one line of nonsense reads as a header with nothing in it")
	}
}

func TestLinesReadsTheHeaderInOrder(t *testing.T) {
	lines := Lines(crlf("Received: from a\n\tby b\nSubject: x\nNot a line\nreceived: c\n\nBody: not a header\n"))
	want := []mail.Line{{Name: "Received", Value: "from a by b"}, {Name: "Subject", Value: "x"}, {Name: "received", Value: "c"}}
	if len(lines) != len(want) {
		t.Fatalf("%+v", lines)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d: %+v, want %+v", i, lines[i], want[i])
		}
	}
}

// A message with PGP/MIME is kept whole, to be opened through internal/pgp (ADR 0017).
func TestPGPMIMEIsKeptWhole(t *testing.T) {
	signed := "From: a@example.test\r\nContent-Type: multipart/signed; micalg=pgp-sha256; protocol=\"application/pgp-signature\"; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nSigned.\r\n--b\r\nContent-Type: application/pgp-signature\r\n\r\n-----BEGIN PGP SIGNATURE-----\r\n--b--\r\n"
	_, b, err := Parse([]byte(signed), "")
	if err != nil {
		t.Fatal(err)
	}
	if !b.PGP || string(b.Sealed) != signed || b.Text != "Signed." {
		t.Errorf("a signed message: pgp %v, kept %d bytes, text %q", b.PGP, len(b.Sealed), b.Text)
	}
	broken := "From: a@example.test\r\nContent-Type: multipart/encrypted; protocol=\"application/pgp-encrypted\"; boundary=b\r\n\r\n--b\r\n\r\nnever closed"
	if _, b, _ := Parse([]byte(broken), ""); !b.PGP {
		t.Error("a broken encrypted message isn't marked, to be shown as one that can't be read")
	}
	plain := "From: a@example.test\r\nContent-Type: text/plain\r\n\r\nAbout pgp-signature files.\r\n"
	if _, b, _ := Parse([]byte(plain), ""); b.PGP || b.Sealed != nil {
		t.Error("a plain message is marked")
	}
}

func TestSMIMEIsKeptWhole(t *testing.T) {
	signed := "From: a@example.test\r\nContent-Type: multipart/signed; micalg=sha-256; protocol=\"application/pkcs7-signature\"; boundary=b\r\n\r\n" +
		"--b\r\nContent-Type: text/plain\r\n\r\nSigned.\r\n--b\r\nContent-Type: application/pkcs7-signature; name=smime.p7s\r\nContent-Transfer-Encoding: base64\r\n\r\nc2ln\r\n--b--\r\n"
	_, b, err := Parse([]byte(signed), "")
	if err != nil {
		t.Fatal(err)
	}
	if !b.SMIME || b.PGP || string(b.Sealed) != signed || b.Text != "Signed." {
		t.Errorf("a signed message: smime %v, pgp %v, kept %d bytes, text %q", b.SMIME, b.PGP, len(b.Sealed), b.Text)
	}
	enveloped := "From: a@example.test\r\nContent-Type: application/x-pkcs7-mime; smime-type=enveloped-data; name=smime.p7m\r\nContent-Transfer-Encoding: base64\r\n\r\nY21z\r\n"
	if _, b, _ := Parse([]byte(enveloped), ""); !b.SMIME || b.Sealed == nil {
		t.Error("an encrypted message isn't marked")
	}
	plain := "From: a@example.test\r\nContent-Type: text/plain\r\n\r\nAbout application/pkcs7-mime files.\r\n"
	if _, b, _ := Parse([]byte(plain), ""); b.SMIME || b.Sealed != nil {
		t.Error("a plain message is marked")
	}
}
