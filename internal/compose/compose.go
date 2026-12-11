// Package compose writes the messages the user sends: plain text, in UTF-8, with headers that
// say only what the user put in them. Nothing in a header can end it early, so no address,
// name or subject can add a header of its own.
package compose

import (
	"bytes"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	netmail "net/mail"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/store"
)

// Draft is a message the user is writing.
type Draft struct {
	From       store.Address   `json:"from"`
	To         []store.Address `json:"to"`
	Cc         []store.Address `json:"cc"`
	Bcc        []store.Address `json:"bcc"`
	Subject    string          `json:"subject"`
	Text       string          `json:"text"`
	InReplyTo  string          `json:"inReplyTo"`  // the Message-ID replied to, with its angle brackets
	References []string        `json:"references"` // the conversation's Message-IDs, oldest first
	ThreadID   string          `json:"threadId"`   // Gmail's conversation, for a reply
	DraftID    string          `json:"draftId"`    // Gmail's draft it is saved as, once saved
}

// ErrNoRecipient is what Write returns for a draft addressed to nobody.
var ErrNoRecipient = errors.New("compose: the message has nobody to go to")

// Write writes a draft as a message (RFC 5322), ready for Gmail to send. Bcc is written too:
// Gmail sends to it and takes it out of what the other recipients get.
func Write(d Draft, now time.Time) ([]byte, error) {
	if len(d.To)+len(d.Cc)+len(d.Bcc) == 0 {
		return nil, ErrNoRecipient
	}
	return write(d, now)
}

// WriteDraft writes a draft to be saved, not sent: it may go to nobody yet.
func WriteDraft(d Draft, now time.Time) ([]byte, error) {
	return write(d, now)
}

func write(d Draft, now time.Time) ([]byte, error) {
	var b bytes.Buffer
	header := func(name, value string) {
		if value != "" {
			b.WriteString(name + ": " + value + "\r\n")
		}
	}
	from, err := address(d.From)
	if err != nil {
		return nil, fmt.Errorf("compose: from: %w", err)
	}
	header("From", from)
	for _, field := range []struct {
		name string
		list []store.Address
	}{{"To", d.To}, {"Cc", d.Cc}, {"Bcc", d.Bcc}} {
		var written []string
		for _, a := range field.list {
			w, err := address(a)
			if err != nil {
				return nil, fmt.Errorf("compose: %s: %w", strings.ToLower(field.name), err)
			}
			written = append(written, w)
		}
		header(field.name, strings.Join(written, ", "))
	}
	header("Subject", mime.QEncoding.Encode("utf-8", oneLine(d.Subject)))
	header("Date", now.Format(time.RFC1123Z))
	if id := messageID(d.InReplyTo); id != "" {
		header("In-Reply-To", id)
	}
	var refs []string
	for _, r := range d.References {
		if id := messageID(r); id != "" {
			refs = append(refs, id)
		}
	}
	header("References", strings.Join(refs, " "))
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	w := quotedprintable.NewWriter(&b)
	text := strings.ReplaceAll(strings.ReplaceAll(d.Text, "\r\n", "\n"), "\n", "\r\n")
	if _, err := w.Write([]byte(text)); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// address writes an address, checked: its name encoded when it has to be, on one line.
func address(a store.Address) (string, error) {
	email := strings.TrimSpace(a.Email)
	parsed, err := netmail.ParseAddress(email)
	if err != nil || parsed.Address != email || parsed.Name != "" {
		return "", fmt.Errorf("%q isn't an email address", a.Email)
	}
	return (&netmail.Address{Name: oneLine(a.Name), Address: email}).String(), nil
}

// messageID keeps a Message-ID only when it is one: <...> with nothing that could end a header.
func messageID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) < 3 || id[0] != '<' || id[len(id)-1] != '>' || strings.ContainsAny(id, " \t\r\n") || strings.Count(id, "<") != 1 {
		return ""
	}
	return id
}

// oneLine turns every line break and control character into a space.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, s)
}
