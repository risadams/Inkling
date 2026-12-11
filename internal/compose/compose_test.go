package compose

import (
	"bytes"
	"errors"
	"io"
	"mime"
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
