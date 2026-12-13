// Package compose writes the messages the user sends: plain text, in UTF-8, with headers that
// say only what the user put in them. Nothing in a header can end it early, so no address,
// name or subject can add a header of its own.
package compose

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	netmail "net/mail"
	"net/textproto"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/store"
)

// Draft is a message the user is writing.
type Draft struct {
	From    store.Address   `json:"from"`
	To      []store.Address `json:"to"`
	Cc      []store.Address `json:"cc"`
	Bcc     []store.Address `json:"bcc"`
	Subject string          `json:"subject"`
	Text    string          `json:"text"`
	// HTML is what the user wrote, when they wrote rich text; "" for plain. It is sent made
	// Plain, with its Twin as the text beside it, whatever Text says.
	HTML       string     `json:"html"`
	InReplyTo  string     `json:"inReplyTo"`  // the Message-ID replied to, with its angle brackets
	References []string   `json:"references"` // the conversation's Message-IDs, oldest first
	ThreadID   string     `json:"threadId"`   // Gmail's conversation, for a reply
	DraftID    string     `json:"draftId"`    // Gmail's draft it is saved as, once saved
	Files      []Attached `json:"files"`      // what is attached, as internal/accounts holds it
	// Calendar is an iCalendar file sent beside the text, as calendar programs send theirs: a
	// proposal of a new time. Go sets it; the page never does.
	Calendar string `json:"-"`
	// Encrypt and Sign say to send it with OpenPGP (ADR 0017): encrypted to every recipient's
	// key and the sender's own, and signed by the sender's key.
	Encrypt bool `json:"encrypt"`
	Sign    bool `json:"sign"`
	// SMIME says to encrypt and sign with S/MIME, the account's certificate and theirs, in
	// place of OpenPGP.
	SMIME bool `json:"smime"`
}

// Split parts a message Write wrote into its own header, which goes as it is, and the entity
// it carries: the Content- fields of its header and its body, which OpenPGP signs or encrypts
// whole (RFC 3156). Both keep CRLF line ends.
func Split(raw []byte) (outer, entity []byte) {
	end := bytes.Index(raw, []byte("\r\n\r\n"))
	if end < 0 {
		return raw, nil
	}
	var mine, carried bytes.Buffer
	into := &mine
	for _, line := range strings.SplitAfter(string(raw[:end+2]), "\r\n") {
		if line == "" {
			continue
		}
		// A line that starts with a space goes on the field before it.
		if line[0] != ' ' && line[0] != '\t' {
			into = &mine
			if name, _, ok := strings.Cut(line, ":"); ok && strings.HasPrefix(strings.ToLower(name), "content-") {
				into = &carried
			}
		}
		into.WriteString(line)
	}
	carried.WriteString("\r\n")
	carried.Write(raw[end+4:])
	return mine.Bytes(), carried.Bytes()
}

// ErrNoRecipient is what Write returns for a draft addressed to nobody.
var ErrNoRecipient = errors.New("compose: the message has nobody to go to")

// Write writes a draft as a message (RFC 5322), ready for Gmail to send. Bcc is written too:
// Gmail sends to it and takes it out of what the other recipients get.
func Write(d Draft, now time.Time, files ...File) ([]byte, error) {
	if len(d.To)+len(d.Cc)+len(d.Bcc) == 0 {
		return nil, ErrNoRecipient
	}
	return write(d, now, files)
}

// WriteDraft writes a draft to be saved, not sent: it may go to nobody yet.
func WriteDraft(d Draft, now time.Time, files ...File) ([]byte, error) {
	return write(d, now, files)
}

// Attached is a file attached to a draft, as the page knows it: internal/accounts holds the
// file itself, by ID, and its name and size are what it says.
type Attached struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size int    `json:"size"`
}

// File is a file a message brings.
type File struct {
	Name string // as the recipient sees it
	Type string // its media type; application/octet-stream when "" or not one
	Data []byte
}

func write(d Draft, now time.Time, files []File) ([]byte, error) {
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
	// Gmail.com turns back mail with no Message-ID, and Gmail doesn't always add one: a new one
	// each time, at the sender's domain.
	_, domain, _ := strings.Cut(strings.TrimSpace(d.From.Email), "@")
	header("Message-ID", "<"+strings.ToLower(rand.Text())+"@"+domain+">")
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
	text, page := d.Text, ""
	if strings.TrimSpace(d.HTML) != "" {
		page = Plain(d.HTML)
		text = Twin(page)
	}
	if d.Calendar != "" && len(files) == 0 {
		alt := multipart.NewWriter(&b)
		header("Content-Type", "multipart/alternative; boundary="+alt.Boundary())
		b.WriteString("\r\n")
		if err := writeAlternatives(alt, text, page, d.Calendar); err != nil {
			return nil, err
		}
		return b.Bytes(), nil
	}
	if len(files) == 0 {
		if page == "" {
			header("Content-Type", textType)
			header("Content-Transfer-Encoding", "quoted-printable")
			b.WriteString("\r\n")
			if err := writeText(&b, text); err != nil {
				return nil, err
			}
			return b.Bytes(), nil
		}
		alt := multipart.NewWriter(&b)
		header("Content-Type", "multipart/alternative; boundary="+alt.Boundary())
		b.WriteString("\r\n")
		if err := writeAlternatives(alt, text, page, ""); err != nil {
			return nil, err
		}
		return b.Bytes(), nil
	}
	m := multipart.NewWriter(&b)
	header("Content-Type", "multipart/mixed; boundary="+m.Boundary())
	b.WriteString("\r\n")
	if page == "" {
		part, err := m.CreatePart(textproto.MIMEHeader{"Content-Type": {textType}, "Content-Transfer-Encoding": {"quoted-printable"}})
		if err != nil {
			return nil, err
		}
		if err := writeText(part, text); err != nil {
			return nil, err
		}
	} else {
		var inner bytes.Buffer
		alt := multipart.NewWriter(&inner)
		if err := writeAlternatives(alt, text, page, ""); err != nil {
			return nil, err
		}
		part, err := m.CreatePart(textproto.MIMEHeader{"Content-Type": {"multipart/alternative; boundary=" + alt.Boundary()}})
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(inner.Bytes()); err != nil {
			return nil, err
		}
	}
	for _, f := range files {
		if err := writeFile(m, f); err != nil {
			return nil, err
		}
	}
	if err := m.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// calendarType is what an iCalendar file is sent as: with its method, as calendar programs
// look for it.
func calendarType(ics string) string {
	method := "PUBLISH"
	for line := range strings.SplitSeq(ics, "\r\n") {
		if m, ok := strings.CutPrefix(line, "METHOD:"); ok && m != "" && !strings.ContainsAny(m, " ;\"") {
			method = m
			break
		}
	}
	return "text/calendar; charset=utf-8; method=" + method
}

// textType is what the text a user writes is.
const textType = "text/plain; charset=utf-8"

// htmlType is what the rich text a user writes is sent as.
const htmlType = "text/html; charset=utf-8"

// writeAlternatives writes a message's text and its HTML, if it has any, then an iCalendar
// file, if it has one: the plainer first, as the rules ask. It closes them.
func writeAlternatives(alt *multipart.Writer, text, page, ics string) error {
	parts := []struct{ kind, body string }{{textType, text}}
	if page != "" {
		parts = append(parts, struct{ kind, body string }{htmlType, page})
	}
	if ics != "" {
		parts = append(parts, struct{ kind, body string }{calendarType(ics), ics})
	}
	for _, p := range parts {
		part, err := alt.CreatePart(textproto.MIMEHeader{"Content-Type": {p.kind}, "Content-Transfer-Encoding": {"quoted-printable"}})
		if err != nil {
			return err
		}
		if err := writeText(part, p.body); err != nil {
			return err
		}
	}
	return alt.Close()
}

// writeText writes the text, in quoted-printable.
func writeText(w io.Writer, text string) error {
	q := quotedprintable.NewWriter(w)
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	if _, err := q.Write([]byte(text)); err != nil {
		return err
	}
	return q.Close()
}

// writeFile writes a file as a part of its own, in base64 lines of 76.
func writeFile(m *multipart.Writer, f File) error {
	kind, _, err := mime.ParseMediaType(f.Type)
	if err != nil || !strings.Contains(kind, "/") {
		kind = "application/octet-stream"
	}
	name := oneLine(f.Name)
	if name == "" {
		name = "attachment"
	}
	part, err := m.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {mime.FormatMediaType(kind, map[string]string{"name": name})},
		"Content-Disposition":       {mime.FormatMediaType("attachment", map[string]string{"filename": name})},
		"Content-Transfer-Encoding": {"base64"},
	})
	if err != nil {
		return err
	}
	encoded := base64.StdEncoding.EncodeToString(f.Data)
	for len(encoded) > 76 {
		if _, err := io.WriteString(part, encoded[:76]+"\r\n"); err != nil {
			return err
		}
		encoded = encoded[76:]
	}
	_, err = io.WriteString(part, encoded+"\r\n")
	return err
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
