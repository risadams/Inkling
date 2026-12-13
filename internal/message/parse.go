package message

import (
	"bufio"
	"bytes"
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
	"unicode"

	"golang.org/x/net/html"

	"github.com/risadams/inkling/internal/pgp"
	"github.com/risadams/inkling/internal/smime"
	"github.com/risadams/inkling/internal/store"
)

// The most a message may nest parts inside parts. Mail in the wild needs a few; a message
// made to nest thousands is refused rather than followed.
const maxDepth = 20

// snippetLength is how many characters of what a message says its snippet keeps.
const snippetLength = 200

// Parse reads a message as it came, in RFC 5322 form, into what the store keeps of it: its
// header and, if it has more than a header, what it says. by is the server whose
// Authentication-Results header is trusted (Auth); "" trusts none.
//
// ID, ThreadID and Labels are the caller's to set. Received is the date the message says it
// was written, if it says one the caller can't better; Size is the length of raw.
func Parse(raw []byte, by string) (store.Header, store.Body, error) {
	m, err := netmail.ReadMessage(bytes.NewReader(withEnd(raw)))
	if err != nil {
		return store.Header{}, store.Body{}, fmt.Errorf("message: its header can't be read: %w", err)
	}
	get := func(name string) string { return m.Header.Get(name) }
	h := store.Header{
		Subject:     Decode(get("Subject")),
		Size:        len(raw),
		MessageID:   strings.TrimSpace(get("Message-ID")),
		InReplyTo:   strings.TrimSpace(get("In-Reply-To")),
		References:  strings.Fields(get("References")),
		ListID:      strings.TrimSpace(get("List-Id")),
		To:          Addresses(get("To")),
		Cc:          Addresses(get("Cc")),
		ReplyTo:     Addresses(get("Reply-To")),
		Auth:        Auth(get("Authentication-Results"), by),
		Unsubscribe: Unsubscribe(get("List-Unsubscribe"), get("List-Unsubscribe-Post")),
	}
	if from := Addresses(get("From")); len(from) > 0 {
		h.From = from[0]
	}
	if date, err := m.Header.Date(); err == nil {
		h.Received = date.UTC()
	}

	b := store.Body{Attachments: []store.Attachment{}}
	var text, page bool
	err = walk(textproto.MIMEHeader(m.Header), m.Body, 0, func(p leaf) {
		if p.attachment() {
			a := store.Attachment{Name: p.name(), Type: p.kind, Size: len(p.data)}
			b.Attachments = append(b.Attachments, a)
			h.Attachments = append(h.Attachments, a)
		}
		// An image with a Content-ID is one the HTML may show, by cid:, whether or not it is
		// also listed as an attachment.
		if cid := strings.Trim(strings.TrimSpace(p.header.Get("Content-ID")), "<>"); cid != "" && strings.HasPrefix(p.kind, "image/") {
			if len(p.data) > 0 {
				b.Inline = append(b.Inline, store.Inline{CID: cid, Type: p.kind, Data: p.data})
			}
			return
		}
		if p.attachment() || len(p.data) == 0 {
			return
		}
		switch p.kind {
		case "text/plain":
			if !text {
				b.Text, text = Text(p.data, p.header.Get("Content-Type")), true
			}
		case "text/html":
			if !page {
				b.HTML, page = Text(p.data, p.header.Get("Content-Type")), true
			}
		case "text/calendar", "application/ics":
			if b.Invitation == "" {
				b.Invitation = Invitation(Text(p.data, p.header.Get("Content-Type")))
			}
		}
	})
	if err != nil {
		return h, b, err
	}
	b.PGP = carriesPGP(raw)
	b.SMIME = !b.PGP && carriesSMIME(raw)
	if b.PGP || b.SMIME {
		b.Sealed = bytes.Clone(raw)
	}
	h.Snippet = snippet(b)
	return h, b, nil
}

// carriesPGP says whether a message has a PGP/MIME part (ADR 0017), or one that says it is
// and is broken: either is opened through internal/pgp, which needs the message whole.
func carriesPGP(raw []byte) bool {
	if !bytes.Contains(raw, []byte("pgp-")) && !bytes.Contains(raw, []byte("PGP-")) {
		return false
	}
	_, ok, err := pgp.Find(raw)
	return ok || errors.Is(err, pgp.ErrNotPGPMIME)
}

// carriesSMIME says whether a message has an S/MIME part (ADR 0017), or one that says it is and
// is broken: either is opened through internal/smime, which needs the message whole.
func carriesSMIME(raw []byte) bool {
	if !bytes.Contains(bytes.ToLower(raw), []byte("pkcs7-")) {
		return false
	}
	_, ok, err := smime.Find(raw)
	return ok || errors.Is(err, smime.ErrNotSMIME)
}

// File gives the attachment at position n among a message's attachments, in the order Parse
// lists them, with its bytes.
func File(raw []byte, n int) (store.Attachment, []byte, error) {
	m, err := netmail.ReadMessage(bytes.NewReader(withEnd(raw)))
	if err != nil {
		return store.Attachment{}, nil, fmt.Errorf("message: its header can't be read: %w", err)
	}
	var found *leaf
	seen := 0
	err = walk(textproto.MIMEHeader(m.Header), m.Body, 0, func(p leaf) {
		if p.attachment() {
			if seen == n {
				found = &p
			}
			seen++
		}
	})
	if err != nil {
		return store.Attachment{}, nil, err
	}
	if found == nil {
		return store.Attachment{}, nil, fmt.Errorf("message: it has %d attachments, not %d", seen, n+1)
	}
	return store.Attachment{Name: found.name(), Type: found.kind, Size: len(found.data)}, found.data, nil
}

// withEnd makes sure a message that is only a header ends it, as a whole message would.
func withEnd(raw []byte) []byte {
	if bytes.Contains(raw, []byte("\r\n\r\n")) || bytes.Contains(raw, []byte("\n\n")) {
		return raw
	}
	return append(bytes.TrimRight(raw, "\r\n"), "\r\n\r\n"...)
}

// leaf is one part of a message that isn't made of other parts, with its bytes decoded from
// how they travelled.
type leaf struct {
	header textproto.MIMEHeader
	kind   string // its type, in lower case: text/plain when it doesn't say
	params map[string]string
	data   []byte
}

// attachment says whether a part is a file the message brings rather than what it says: it
// has a file name, or says it is an attachment.
func (p leaf) attachment() bool {
	if p.name() != "" {
		return true
	}
	disposition, _, _ := mime.ParseMediaType(p.header.Get("Content-Disposition"))
	return disposition == "attachment"
}

// name is the file name a part gives itself, in its Content-Disposition or else its
// Content-Type.
func (p leaf) name() string {
	if _, params, err := mime.ParseMediaType(p.header.Get("Content-Disposition")); err == nil && params["filename"] != "" {
		return Decode(params["filename"])
	}
	return Decode(p.params["name"])
}

var errTooDeep = errors.New("message: its parts are nested deeper than Inkling follows")

// walk visits every part of a message that isn't made of other parts, in order.
func walk(header textproto.MIMEHeader, body io.Reader, depth int, visit func(leaf)) error {
	if depth > maxDepth {
		return errTooDeep
	}
	kind, params, err := mime.ParseMediaType(header.Get("Content-Type"))
	if err != nil || kind == "" {
		kind, params = "text/plain", map[string]string{}
	}
	if strings.HasPrefix(kind, "multipart/") && params["boundary"] != "" {
		r := multipart.NewReader(body, params["boundary"])
		for {
			p, err := r.NextRawPart()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return nil // what came before a broken boundary is kept
			}
			if err := walk(p.Header, p, depth+1, visit); err != nil {
				return err
			}
		}
	}
	data, err := io.ReadAll(decoded(header.Get("Content-Transfer-Encoding"), body))
	if err != nil && len(data) == 0 {
		return nil
	}
	visit(leaf{header: header, kind: kind, params: params, data: data})
	return nil
}

// decoded undoes how a part's bytes travelled.
func decoded(encoding string, body io.Reader) io.Reader {
	switch strings.ToLower(strings.TrimSpace(encoding)) {
	case "base64":
		return base64.NewDecoder(base64.StdEncoding, &base64Only{r: bufio.NewReader(body)})
	case "quoted-printable":
		return quotedprintable.NewReader(body)
	}
	return body
}

// base64Only passes on the characters of base64 and drops the rest: the line breaks base64 in
// mail comes in, and the stray spaces some senders add.
type base64Only struct{ r *bufio.Reader }

func (b *base64Only) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		c, err := b.r.ReadByte()
		if err != nil {
			return n, err
		}
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '=' {
			p[n] = c
			n++
		}
	}
	return n, nil
}

// snippet is the start of what a message says, on one line: from its plain text, or the text
// of its HTML.
func snippet(b store.Body) string {
	from := b.Text
	if strings.TrimSpace(from) == "" && b.HTML != "" {
		from = textOf(b.HTML)
	}
	words := strings.FieldsFunc(from, unicode.IsSpace)
	var s strings.Builder
	for _, w := range words {
		if s.Len() > 0 {
			s.WriteByte(' ')
		}
		s.WriteString(w)
		if len([]rune(s.String())) >= snippetLength {
			break
		}
	}
	r := []rune(s.String())
	if len(r) > snippetLength {
		r = r[:snippetLength]
	}
	return string(r)
}

// textOf is the text an HTML page shows, without its tags, scripts or styles.
func textOf(page string) string {
	z := html.NewTokenizer(strings.NewReader(page))
	var s strings.Builder
	skip := 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			return s.String()
		case html.StartTagToken:
			if name, _ := z.TagName(); string(name) == "script" || string(name) == "style" || string(name) == "head" {
				skip++
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); (string(name) == "script" || string(name) == "style" || string(name) == "head") && skip > 0 {
				skip--
			}
		case html.TextToken:
			if skip == 0 {
				s.Write(z.Text())
				s.WriteByte(' ')
			}
		}
	}
}
