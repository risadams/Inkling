package gmail

import (
	"encoding/base64"
	"reflect"
	"testing"

	"github.com/risadams/inkling/internal/store"
)

func leaf(contentType, disposition string, data []byte) part {
	var p part
	p.MimeType, _, _ = splitType(contentType)
	p.Headers = append(p.Headers, struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}{"Content-Type", contentType})
	if disposition != "" {
		p.Headers = append(p.Headers, struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		}{"Content-Disposition", disposition})
	}
	p.Body.Data = base64.URLEncoding.EncodeToString(data)
	p.Body.Size = len(data)
	return p
}

func splitType(contentType string) (string, string, error) {
	for i := range contentType {
		if contentType[i] == ';' {
			return contentType[:i], contentType[i:], nil
		}
	}
	return contentType, "", nil
}

func TestBodiesInOtherCharsetsComeOutInUTF8(t *testing.T) {
	for _, c := range []struct {
		contentType string
		raw         []byte
		want        string
	}{
		{"text/plain; charset=ISO-8859-1", []byte("caf\xe9"), "café"},
		{"text/plain; charset=windows-1252", []byte("\x93quoted\x94 \x80"), "“quoted” €"},
		{"text/plain; charset=\"Shift_JIS\"", []byte("\x93\xfa\x96\x7b"), "日本"},
		{"text/plain; charset=utf-8", []byte("naïve"), "naïve"},
		{"text/plain", []byte("plain"), "plain"},
		{"text/plain; charset=no-such-charset", []byte("kept"), "kept"},
		{"text/plain; charset=utf-8", []byte("broken \xff here"), "broken \uFFFD here"},
	} {
		m := message{Payload: leaf(c.contentType, "", c.raw)}
		if got := m.body().Text; got != c.want {
			t.Errorf("%s: got %q, want %q", c.contentType, got, c.want)
		}
	}
}

func TestBase64WithOrWithoutPadding(t *testing.T) {
	for _, data := range []string{"aGk", "aGk="} {
		p := leaf("text/plain", "", nil)
		p.Body.Data = data
		if got := (&message{Payload: p}).body().Text; got != "hi" {
			t.Errorf("%q came out as %q", data, got)
		}
	}
}

func TestTheFirstTextAndHTMLAreTheBodyAndAttachedTextIsnt(t *testing.T) {
	m := message{ID: "m", Payload: part{MimeType: "multipart/mixed", Parts: []part{
		{MimeType: "multipart/alternative", Parts: []part{
			leaf("text/plain; charset=utf-8", "", []byte("the text")),
			leaf("text/html; charset=utf-8", "", []byte("<p>the page</p>")),
		}},
		leaf("text/plain; charset=utf-8", "attachment; filename=notes.txt", []byte("an attached file")),
		leaf("text/html", "attachment", []byte("<p>attached, with no name</p>")),
	}}}
	files := []store.Attachment{{Type: "text/plain", Size: 16}, {Type: "text/html", Size: 29}}
	if got, want := m.body(), (store.Body{ID: "m", Text: "the text", HTML: "<p>the page</p>", Attachments: files}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	// An attached file that comes first is still not the body.
	first := message{ID: "f", Payload: part{MimeType: "multipart/mixed", Parts: []part{
		leaf("text/plain; charset=utf-8", "attachment; filename=notes.txt", []byte("an attached file")),
		leaf("text/plain; charset=utf-8", "", []byte("the text")),
		leaf("text/plain; charset=utf-8", "", []byte("a second text part")),
	}}}
	if got := first.body().Text; got != "the text" {
		t.Errorf("the body of a message whose attachment comes first is %q", got)
	}
	h := m.header()
	if len(h.Attachments) != 2 || h.Attachments[0].Type != "text/plain" || h.Attachments[1].Type != "text/html" {
		t.Errorf("attachments %+v", h.Attachments)
	}
}

func header(name, value string) part {
	var p part
	p.Headers = append(p.Headers, struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}{name, value})
	return p
}

func TestHeadersAsMailWritesThem(t *testing.T) {
	for _, c := range []struct {
		name, value string
		check       func(store.Header) any
		want        any
	}{
		{"Subject", "=?ISO-8859-1?Q?caf=E9?= time", func(h store.Header) any { return h.Subject }, "café time"},
		{"Subject", "=?UTF-8?B?8J+OiQ==?=", func(h store.Header) any { return h.Subject }, "🎉"},
		{"Subject", "  already decoded: Björn  ", func(h store.Header) any { return h.Subject }, "already decoded: Björn"},
		{"From", `"Doe, Jane" <jane@example.com>`, func(h store.Header) any { return h.From }, store.Address{Name: "Doe, Jane", Email: "jane@example.com"}},
		{"From", "=?UTF-8?Q?Bj=C3=B6rn?= <bjorn@example.com>", func(h store.Header) any { return h.From }, store.Address{Name: "Björn", Email: "bjorn@example.com"}},
		{"From", "田中 美咲 <misaki@example.com>", func(h store.Header) any { return h.From }, store.Address{Name: "田中 美咲", Email: "misaki@example.com"}},
		{"From", "", func(h store.Header) any { return h.From }, store.Address{}},
		{"To", "a@example.com, Broken <<b@example.com>, c@example.com", func(h store.Header) any { return h.To },
			[]store.Address{{Email: "a@example.com"}, {Email: "Broken <<b@example.com>"}, {Email: "c@example.com"}}},
		{"To", "undisclosed-recipients:;", func(h store.Header) any { return len(h.To) }, 0},
		{"References", " <a@example.com>\r\n <b@example.com> ", func(h store.Header) any { return h.References }, []string{"<a@example.com>", "<b@example.com>"}},
	} {
		m := message{Payload: header(c.name, c.value)}
		if got := c.check(m.header()); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q gave %#v, want %#v", c.name, c.value, got, c.want)
		}
	}
}

func TestTheSnippetIsTextNotHTML(t *testing.T) {
	m := message{Snippet: "Don&#39;t forget: 3 &lt; 4 &amp; &quot;so&quot;", InternalDate: "1764590400000"}
	h := m.header()
	if h.Snippet != `Don't forget: 3 < 4 & "so"` {
		t.Errorf("snippet %q", h.Snippet)
	}
	if h.Received.Unix() != 1764590400 || h.Received.Location().String() != "UTC" {
		t.Errorf("received %v", h.Received)
	}
}

// Images with a Content-ID are recorded for the HTML to show, small ones with their bytes,
// whether or not they are also attachments; other parts with one aren't.
func TestABodyRecordsItsInlineImages(t *testing.T) {
	withID := func(p part, cid string) part {
		p.Headers = append(p.Headers, struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		}{"Content-ID", cid})
		return p
	}
	big := withID(leaf("image/png", "inline; filename=logo.png", nil), "<logo@example.com>")
	big.Body.Data, big.Body.AttachmentID = "", "att-logo"
	small := withID(leaf("image/GIF", "", []byte("GIF89a")), "dot")
	notImage := withID(leaf("text/plain", "", []byte("words")), "<words>")
	m := message{ID: "m", Payload: part{MimeType: "multipart/related", Parts: []part{
		leaf("text/html; charset=utf-8", "", []byte(`<img src="cid:logo@example.com"><img src="cid:dot">`)),
		big, small, notImage,
	}}}
	b := m.body()
	want := []store.Inline{
		{CID: "logo@example.com", Type: "image/png", Attachment: "att-logo"},
		{CID: "dot", Type: "image/gif", Data: []byte("GIF89a")},
	}
	if !reflect.DeepEqual(b.Inline, want) {
		t.Errorf("got %+v", b.Inline)
	}
	if b.HTML == "" {
		t.Error("the HTML is lost")
	}
}

// PGP/MIME is opened from the whole message, which only format=raw gives: the body says so.
func TestABodyMarksPGPMIME(t *testing.T) {
	encrypted := header("Content-Type", `multipart/encrypted; protocol="application/pgp-encrypted"; boundary=b`)
	encrypted.MimeType = "multipart/encrypted"
	encrypted.Parts = []part{
		leaf("application/pgp-encrypted", "", []byte("Version: 1")),
		leaf("application/octet-stream", "inline; filename=encrypted.asc", []byte("-----BEGIN PGP MESSAGE-----")),
	}
	if b := (&message{ID: "e", Payload: encrypted}).body(); !b.PGP {
		t.Error("an encrypted message isn't marked")
	}
	signed := header("Content-Type", `multipart/signed; micalg=pgp-sha256; protocol="application/pgp-signature"; boundary=b`)
	signed.MimeType = "multipart/signed"
	signed.Parts = []part{leaf("text/plain", "", []byte("hello")), leaf("application/pgp-signature", "attachment; filename=signature.asc", []byte("sig"))}
	nested := message{ID: "s", Payload: part{MimeType: "multipart/mixed", Parts: []part{signed, leaf("text/plain", "", []byte("footer"))}}}
	if b := nested.body(); !b.PGP || b.Text != "hello" {
		t.Errorf("a signed part in a list's message: %+v", b)
	}
	smime := header("Content-Type", `multipart/signed; protocol="application/pkcs7-signature"; boundary=b`)
	smime.MimeType = "multipart/signed"
	if b := (&message{ID: "x", Payload: smime}).body(); b.PGP || !b.SMIME {
		t.Errorf("an S/MIME signature: PGP %v, S/MIME %v", b.PGP, b.SMIME)
	}
	enveloped := header("Content-Type", `application/pkcs7-mime; smime-type=enveloped-data; name=smime.p7m`)
	enveloped.MimeType = "application/x-pkcs7-mime"
	if b := (&message{ID: "y", Payload: enveloped}).body(); !b.SMIME {
		t.Error("an S/MIME encrypted message isn't marked")
	}
	if b := (&message{ID: "z", Payload: leaf("text/plain", "", []byte("hi"))}).body(); b.SMIME || b.PGP {
		t.Error("plain mail is marked")
	}
}
