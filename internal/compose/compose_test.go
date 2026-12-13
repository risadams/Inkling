package compose

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	netmail "net/mail"
	"strings"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/store"
)

var at = time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC)

// read parses what Write wrote, as a receiving server would.
func read(t *testing.T, raw []byte) (*netmail.Message, string) {
	t.Helper()
	m, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(m.Body))
	if err != nil {
		t.Fatal(err)
	}
	return m, string(body)
}

func TestAMessageSaysWhatTheDraftSays(t *testing.T) {
	raw, err := Write(Draft{
		From:       store.Address{Name: "Zoë Ünal", Email: "zoe@example.com"},
		To:         []store.Address{{Name: "Ada", Email: "ada@example.com"}, {Email: "bob@example.org"}},
		Cc:         []store.Address{{Name: "Smith, Jo", Email: "jo@example.net"}},
		Bcc:        []store.Address{{Email: "hidden@example.com"}},
		Subject:    "Re: Café plans — Friday",
		Text:       "Line one\nLine two, with a long line that goes on and on past seventy-six characters so it wraps.\n\n— Zoë",
		InReplyTo:  "<abc@mail.example.com>",
		References: []string{"<first@example.com>", "<abc@mail.example.com>"},
	}, at)
	if err != nil {
		t.Fatal(err)
	}
	m, body := read(t, raw)
	dec := new(mime.WordDecoder)
	subject, _ := dec.DecodeHeader(m.Header.Get("Subject"))
	if subject != "Re: Café plans — Friday" {
		t.Errorf("subject %q", subject)
	}
	from, err := m.Header.AddressList("From")
	if err != nil || len(from) != 1 || from[0].Name != "Zoë Ünal" || from[0].Address != "zoe@example.com" {
		t.Errorf("from %v, %v", from, err)
	}
	to, _ := m.Header.AddressList("To")
	cc, _ := m.Header.AddressList("Cc")
	bcc, _ := m.Header.AddressList("Bcc")
	if len(to) != 2 || len(cc) != 1 || cc[0].Name != "Smith, Jo" || len(bcc) != 1 {
		t.Errorf("to %v, cc %v, bcc %v", to, cc, bcc)
	}
	if m.Header.Get("In-Reply-To") != "<abc@mail.example.com>" || m.Header.Get("References") != "<first@example.com> <abc@mail.example.com>" {
		t.Errorf("threading: %q, %q", m.Header.Get("In-Reply-To"), m.Header.Get("References"))
	}
	if d, err := m.Header.Date(); err != nil || !d.Equal(at) {
		t.Errorf("date %v, %v", d, err)
	}
	if want := strings.ReplaceAll("Line one\nLine two, with a long line that goes on and on past seventy-six characters so it wraps.\n\n— Zoë", "\n", "\r\n"); body != want {
		t.Errorf("body %q", body)
	}
	for _, line := range strings.Split(string(raw), "\r\n") {
		if len(line) > 998 {
			t.Errorf("a line of %d bytes", len(line))
		}
	}
}

// Nothing the user types can add a header.
func TestNothingTypedEndsAHeader(t *testing.T) {
	raw, err := Write(Draft{
		From:       store.Address{Name: "Me\r\nBcc: stolen@example.com", Email: "me@example.com"},
		To:         []store.Address{{Name: "You\nX-Injected: 1", Email: "you@example.com"}},
		Subject:    "Hello\r\nBcc: stolen@example.com\r\n\r\nbody",
		Text:       "hi",
		InReplyTo:  "<a@b>\r\nBcc: stolen@example.com",
		References: []string{"<x@y> <z@w>", "nope", "<ok@example.com>"},
	}, at)
	if err != nil {
		t.Fatal(err)
	}
	m, body := read(t, raw)
	if m.Header.Get("Bcc") != "" || m.Header.Get("X-Injected") != "" {
		t.Errorf("a header was added:\n%s", raw)
	}
	if m.Header.Get("In-Reply-To") != "" || m.Header.Get("References") != "<ok@example.com>" {
		t.Errorf("threading: %q, %q", m.Header.Get("In-Reply-To"), m.Header.Get("References"))
	}
	if body != "hi" {
		t.Errorf("body %q", body)
	}
}

func TestOnlyAddressesAreAddressed(t *testing.T) {
	for _, bad := range []string{"", "not an address", "a@example.com, c@example.com", "Name <a@example.com>", "a@example.com\r\nBcc: c@example.com"} {
		if _, err := Write(Draft{From: store.Address{Email: "me@example.com"}, To: []store.Address{{Email: bad}}}, at); err == nil {
			t.Errorf("%q was addressed", bad)
		}
	}
	if _, err := Write(Draft{From: store.Address{Email: "me@example.com"}}, at); !errors.Is(err, ErrNoRecipient) {
		t.Errorf("addressed to nobody: %v", err)
	}
	if _, err := Write(Draft{From: store.Address{Email: "bad"}, To: []store.Address{{Email: "a@example.com"}}}, at); err == nil {
		t.Error("from a non-address")
	}
}

func TestFilesComeAsTheyWere(t *testing.T) {
	big := bytes.Repeat([]byte{0, 1, 2, 250, 255, '\n', '\r'}, 40_000)
	d := Draft{From: store.Address{Email: "me@example.com"}, To: []store.Address{{Email: "you@example.com"}}, Subject: "Files", Text: "Two files.\nSee them."}
	raw, err := Write(d, at,
		File{Name: "Résumé \"final\".pdf", Type: "application/pdf", Data: []byte("%PDF-1.7")},
		File{Name: "data.bin\r\nBcc: x@example.com", Type: "not a type", Data: big},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range bytes.Split(raw, []byte("\r\n")) {
		if len(line) > 998 {
			t.Fatalf("a line of %d bytes", len(line))
		}
	}
	m, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if m.Header.Get("Bcc") != "" {
		t.Error("a file's name added a header")
	}
	kind, params, err := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if err != nil || kind != "multipart/mixed" {
		t.Fatalf("%q %v", kind, err)
	}
	parts := multipart.NewReader(m.Body, params["boundary"])
	type got struct{ kind, name, disposition, data string }
	var all []got
	for {
		p, err := parts.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		kind, _, _ := mime.ParseMediaType(p.Header.Get("Content-Type"))
		disposition, dp, _ := mime.ParseMediaType(p.Header.Get("Content-Disposition"))
		var body io.Reader = p
		switch p.Header.Get("Content-Transfer-Encoding") {
		case "base64":
			body = base64.NewDecoder(base64.StdEncoding, p)
		case "quoted-printable":
			body = quotedprintable.NewReader(p)
		}
		data, err := io.ReadAll(body)
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, got{kind, dp["filename"], disposition, string(data)})
	}
	if len(all) != 3 {
		t.Fatalf("%d parts", len(all))
	}
	if all[0].kind != "text/plain" || all[0].disposition != "" || all[0].data != "Two files.\r\nSee them." {
		t.Errorf("the text: %+v", all[0])
	}
	if all[1] != (got{"application/pdf", "Résumé \"final\".pdf", "attachment", "%PDF-1.7"}) {
		t.Errorf("the first file: %+v", all[1])
	}
	if all[2].kind != "application/octet-stream" || all[2].name != "data.bin  Bcc: x@example.com" || all[2].data != string(big) {
		t.Errorf("the second file: %s %q, %d bytes", all[2].kind, all[2].name, len(all[2].data))
	}
}

func TestEveryMessageHasItsOwnMessageID(t *testing.T) {
	d := Draft{From: store.Address{Email: "me@example.com"}, To: []store.Address{{Email: "you@example.org"}}}
	seen := map[string]bool{}
	for range 3 {
		raw, err := Write(d, at)
		if err != nil {
			t.Fatal(err)
		}
		m, _ := read(t, raw)
		id := m.Header.Get("Message-ID")
		if messageID(id) != id || !strings.HasSuffix(id, "@example.com>") || seen[id] {
			t.Errorf("Message-ID %q", id)
		}
		seen[id] = true
	}
	// A draft has one too.
	raw, err := WriteDraft(Draft{From: d.From}, at)
	if err != nil {
		t.Fatal(err)
	}
	if m, _ := read(t, raw); m.Header.Get("Message-ID") == "" {
		t.Error("a draft has no Message-ID")
	}
}

// parts reads a multipart body, a part in a part read as its own parts, each to its type and
// what it says.
func parts(t *testing.T, kind string, body io.Reader) [][2]string {
	t.Helper()
	media, params, err := mime.ParseMediaType(kind)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(media, "multipart/") {
		data, err := io.ReadAll(quotedprintable.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		return [][2]string{{media, string(data)}}
	}
	out := [][2]string{{media, ""}}
	mr := multipart.NewReader(body, params["boundary"])
	for {
		p, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		if p.Header.Get("Content-Transfer-Encoding") == "base64" {
			out = append(out, [2]string{p.Header.Get("Content-Type"), "(file)"})
			continue
		}
		out = append(out, parts(t, p.Header.Get("Content-Type"), p)...)
	}
}

func TestRichTextGoesWithItsTwin(t *testing.T) {
	d := Draft{
		From: store.Address{Email: "me@example.com"}, To: []store.Address{{Email: "you@example.com"}}, Subject: "Rich",
		Text: "what the page said, not sent",
		HTML: `<p>Hello <b>you</b><img src="https://tracker.example/p.gif"></p><ul><li>one</li></ul>`,
	}
	raw, err := Write(d, at)
	if err != nil {
		t.Fatal(err)
	}
	m, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	got := parts(t, m.Header.Get("Content-Type"), m.Body)
	want := [][2]string{
		{"multipart/alternative", ""},
		{"text/plain", "Hello you\r\n\r\n- one"},
		{"text/html", "<p>Hello <strong>you</strong></p><ul><li>one</li></ul>"},
	}
	if len(got) != len(want) {
		t.Fatalf("parts %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("part %d: %q, want %q", i, got[i], want[i])
		}
	}

	// With a file: the two together, then the file.
	raw, err = Write(d, at, File{Name: "a.txt", Type: "text/plain", Data: []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	m, _ = netmail.ReadMessage(bytes.NewReader(raw))
	got = parts(t, m.Header.Get("Content-Type"), m.Body)
	kinds := []string{}
	for _, p := range got {
		kinds = append(kinds, strings.SplitN(p[0], ";", 2)[0])
	}
	if strings.Join(kinds, " ") != "multipart/mixed multipart/alternative text/plain text/html text/plain" || got[4][1] != "(file)" {
		t.Errorf("with a file: %q", got)
	}
}

// A message with a calendar file sends it beside its text, as calendar programs do, with its
// method in its type.
func TestACalendarFileBesideTheText(t *testing.T) {
	ics := "BEGIN:VCALENDAR\r\nMETHOD:COUNTER\r\nBEGIN:VEVENT\r\nUID:x\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	d := Draft{
		From: store.Address{Email: "user@example.com"}, To: []store.Address{{Email: "sam@example.org"}},
		Subject: "New time", Text: "How about 2?", Calendar: ics,
	}
	raw, err := Write(d, time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	m, err := netmail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	media, params, _ := mime.ParseMediaType(m.Header.Get("Content-Type"))
	if media != "multipart/alternative" {
		t.Fatalf("sent as %s", media)
	}
	r := multipart.NewReader(m.Body, params["boundary"])
	var kinds []string
	var calendar string
	for {
		p, err := r.NextPart()
		if err != nil {
			break
		}
		kinds = append(kinds, p.Header.Get("Content-Type"))
		if strings.HasPrefix(p.Header.Get("Content-Type"), "text/calendar") {
			body, _ := io.ReadAll(quotedprintable.NewReader(p))
			calendar = string(body)
		}
	}
	if len(kinds) != 2 || kinds[0] != "text/plain; charset=utf-8" || kinds[1] != "text/calendar; charset=utf-8; method=COUNTER" {
		t.Errorf("parts %q", kinds)
	}
	if calendar != ics {
		t.Errorf("calendar %q", calendar)
	}
}

func TestSplitPartsAMessageFromWhatItCarries(t *testing.T) {
	d := Draft{From: store.Address{Name: "Ana", Email: "ana@example.test"}, To: []store.Address{{Email: "ben@example.test"}}, Subject: "Plans", Text: "Meet at noon."}
	raw, err := Write(d, time.Date(2027, 1, 4, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	outer, entity := Split(raw)
	for _, want := range []string{"From: ", "To: ", "Subject: Plans", "Date: ", "Message-ID: ", "MIME-Version: 1.0"} {
		if !strings.Contains(string(outer), want) {
			t.Errorf("the message's own header has no %q:\n%s", want, outer)
		}
	}
	if strings.Contains(string(outer), "Content-") || !strings.HasSuffix(string(outer), "\r\n") {
		t.Errorf("the message's own header:\n%q", outer)
	}
	if !strings.HasPrefix(string(entity), "Content-Type: text/plain") || !strings.Contains(string(entity), "Content-Transfer-Encoding: quoted-printable\r\n\r\nMeet at noon.") {
		t.Errorf("the entity:\n%q", entity)
	}
	// Put back together, it is the message.
	if string(outer)+string(entity) != string(raw) {
		t.Errorf("the parts don't make the message:\n%q", string(outer)+string(entity))
	}
	// A folded field goes whole with the field it is part of.
	folded := "Subject: a\r\nContent-Type: multipart/mixed;\r\n boundary=b\r\nX-Other: c\r\n\r\nbody"
	o, e := Split([]byte(folded))
	if string(o) != "Subject: a\r\nX-Other: c\r\n" || string(e) != "Content-Type: multipart/mixed;\r\n boundary=b\r\n\r\nbody" {
		t.Errorf("folded: %q, %q", o, e)
	}
}
