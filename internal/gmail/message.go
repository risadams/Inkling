package gmail

import (
	"encoding/base64"
	"html"
	"mime"
	"strconv"
	"strings"
	"time"

	msg "github.com/risadams/inkling/internal/message"
	"github.com/risadams/inkling/internal/store"
)

// message is Gmail's account of one message
// (https://developers.google.com/workspace/gmail/api/reference/rest/v1/users.messages).
type message struct {
	ID           string   `json:"id"`
	ThreadID     string   `json:"threadId"`
	LabelIDs     []string `json:"labelIds"`
	Snippet      string   `json:"snippet"`
	InternalDate string   `json:"internalDate"` // milliseconds since 1970, as a string
	SizeEstimate int      `json:"sizeEstimate"`
	Payload      part     `json:"payload"`
}

// part is one part of a message. The message itself is the outermost.
type part struct {
	MimeType string `json:"mimeType"`
	Filename string `json:"filename"`
	Headers  []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	} `json:"headers"`
	Body struct {
		AttachmentID string `json:"attachmentId"`
		Size         int    `json:"size"`
		Data         string `json:"data"` // base64 for addresses
	} `json:"body"`
	Parts []part `json:"parts"`
}

// header gives the first value of the named header, "" if there is none.
func (p *part) header(name string) string {
	for _, h := range p.Headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

// attachment says whether a part is a file the message brings rather than what it says.
func (p *part) attachment() bool {
	if p.Filename != "" {
		return true
	}
	disposition, _, _ := mime.ParseMediaType(p.header("Content-Disposition"))
	return disposition == "attachment"
}

func (m *message) header() store.Header {
	h := store.Header{
		ID:          m.ID,
		ThreadID:    m.ThreadID,
		Labels:      m.LabelIDs,
		Snippet:     html.UnescapeString(m.Snippet), // Gmail writes it for HTML: &#39; for '
		Size:        m.SizeEstimate,
		Subject:     msg.Decode(m.Payload.header("Subject")),
		MessageID:   strings.TrimSpace(m.Payload.header("Message-ID")),
		InReplyTo:   strings.TrimSpace(m.Payload.header("In-Reply-To")),
		References:  strings.Fields(m.Payload.header("References")),
		ListID:      strings.TrimSpace(m.Payload.header("List-Id")),
		To:          msg.Addresses(m.Payload.header("To")),
		Cc:          msg.Addresses(m.Payload.header("Cc")),
		ReplyTo:     msg.Addresses(m.Payload.header("Reply-To")),
		Auth:        msg.Auth(m.Payload.header("Authentication-Results"), "mx.google.com"),
		Unsubscribe: msg.Unsubscribe(m.Payload.header("List-Unsubscribe"), m.Payload.header("List-Unsubscribe-Post")),
	}
	if from := msg.Addresses(m.Payload.header("From")); len(from) > 0 {
		h.From = from[0]
	}
	if ms, err := strconv.ParseInt(m.InternalDate, 10, 64); err == nil {
		h.Received = time.UnixMilli(ms).UTC()
	}
	m.Payload.walk(func(p *part) {
		if p.attachment() {
			h.Attachments = append(h.Attachments, store.Attachment{Name: msg.Decode(p.Filename), Type: p.MimeType, Size: p.Body.Size})
		}
	})
	return h
}

func (m *message) body() store.Body {
	b := store.Body{ID: m.ID, Attachments: []store.Attachment{}}
	var text, page bool
	m.Payload.walk(func(p *part) {
		// PGP/MIME is opened from the message whole, which Gmail gives only as raw: it is
		// fetched when the message is opened (ADR 0017).
		if kind := strings.ToLower(p.MimeType); (kind == "multipart/encrypted" || kind == "multipart/signed") &&
			strings.Contains(strings.ToLower(p.header("Content-Type")), "application/pgp-") {
			b.PGP = true
		}
		// S/MIME likewise: a signed message, or an encrypted or signed one in a part of its own.
		if kind := strings.ToLower(p.MimeType); !b.PGP && (kind == "application/pkcs7-mime" || kind == "application/x-pkcs7-mime" ||
			kind == "multipart/signed" && strings.Contains(strings.ToLower(p.header("Content-Type")), "pkcs7-signature")) {
			b.SMIME = true
		}
		if p.attachment() {
			b.Attachments = append(b.Attachments, store.Attachment{Name: msg.Decode(p.Filename), Type: p.MimeType, Size: p.Body.Size})
		}
		// An image with a Content-ID is one the HTML may show, by cid:, whether or not it is
		// also listed as an attachment.
		if cid := strings.Trim(strings.TrimSpace(p.header("Content-ID")), "<>"); cid != "" && strings.HasPrefix(strings.ToLower(p.MimeType), "image/") {
			in := store.Inline{CID: cid, Type: strings.ToLower(p.MimeType), Attachment: p.Body.AttachmentID}
			if p.Body.Data != "" {
				in.Data, _ = unbase64(p.Body.Data)
			}
			if in.Attachment != "" || in.Data != nil {
				b.Inline = append(b.Inline, in)
			}
			return
		}
		if p.attachment() || p.Body.Data == "" {
			return
		}
		switch strings.ToLower(p.MimeType) {
		case "text/plain":
			if !text {
				b.Text, text = p.text(), true
			}
		case "text/html":
			if !page {
				b.HTML, page = p.text(), true
			}
		case "text/calendar", "application/ics":
			if b.Invitation == "" {
				b.Invitation = msg.Invitation(p.text())
			}
		}
	})
	return b
}

// walk visits a part and every part inside it, in order.
func (p *part) walk(visit func(*part)) {
	visit(p)
	for i := range p.Parts {
		p.Parts[i].walk(visit)
	}
}

// text is what a part says, in UTF-8, whatever charset it came in.
func (p *part) text() string {
	raw, err := unbase64(p.Body.Data)
	if err != nil {
		return ""
	}
	return msg.Text(raw, p.header("Content-Type"))
}

// unbase64 reads Gmail's base64 for addresses, with or without the padding.
func unbase64(data string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(data, "="))
}
