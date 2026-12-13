// Package mimepart reads and writes MIME entities byte for byte, as signed and encrypted mail
// needs them: OpenPGP's PGP/MIME (RFC 3156) and S/MIME (RFC 8551) both sign an entity exactly
// as it was sent, with CRLF line ends, and carry what they encrypt as an entity of its own.
package mimepart

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net/textproto"
	"slices"
	"strings"
)

// ErrMalformed is the error for an entity that isn't built as MIME says.
var ErrMalformed = errors.New("mimepart: the part isn't built as MIME says")

// Entity is one MIME entity: its header, and its body as it came, still transfer-encoded.
type Entity struct {
	Header textproto.MIMEHeader
	Body   []byte
}

// MaxDepth is the most a message may nest parts inside parts before a search stops looking.
const MaxDepth = 20

// Read reads an entity from its bytes: a header, a blank line, and its body, which comes back
// with CRLF line ends. A whole message is one, and so is a part Split gives.
func Read(raw []byte) (Entity, error) {
	raw = CRLF(raw)
	r := textproto.NewReader(bufio.NewReader(bytes.NewReader(raw)))
	h, err := r.ReadMIMEHeader()
	if err != nil && (!errors.Is(err, io.EOF) || len(h) == 0) {
		return Entity{}, fmt.Errorf("%w: a part's header can't be read: %w", ErrMalformed, err)
	}
	body := []byte{}
	if at := bytes.Index(raw, []byte("\r\n\r\n")); at >= 0 {
		body = raw[at+4:]
	} else if bytes.HasPrefix(raw, []byte("\r\n")) {
		body = raw[2:]
	}
	return Entity{Header: h, Body: body}, nil
}

// Bytes gives the entity as it goes into a message: its header, a blank line and its body.
func (e Entity) Bytes() []byte {
	var b bytes.Buffer
	keys := make([]string, 0, len(e.Header))
	for k := range e.Header {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		for _, v := range e.Header[k] {
			b.WriteString(k + ": " + v + "\r\n")
		}
	}
	b.WriteString("\r\n")
	b.Write(e.Body)
	return b.Bytes()
}

// Split gives the parts of a multipart body, each byte for byte with its header, with CRLF line
// ends: the form a signature covers (RFC 3156 §5, RFC 8551 §3.5, RFC 2046 §5.1.1). The CRLF in
// front of each boundary belongs to the boundary, not the part.
func Split(body []byte, boundary string) ([][]byte, error) {
	if boundary == "" || len(boundary) > 70 {
		return nil, ErrMalformed
	}
	b := CRLF(body)
	dash := []byte("\r\n--" + boundary)
	b = append([]byte("\r\n"), b...)
	var parts [][]byte
	start := -1
	for i := 0; ; {
		at := bytes.Index(b[i:], dash)
		if at < 0 {
			return nil, ErrMalformed
		}
		at += i
		after := at + len(dash)
		closing := bytes.HasPrefix(b[after:], []byte("--"))
		// The boundary line may carry spaces after it, and nothing else.
		eol := bytes.Index(b[after:], []byte("\r\n"))
		rest := b[after:]
		if eol >= 0 {
			rest = b[after : after+eol]
		}
		if closing {
			rest = rest[2:]
		}
		if strings.TrimRight(string(rest), " \t") != "" {
			i = after
			continue
		}
		if start >= 0 {
			parts = append(parts, b[start:at])
		}
		if closing {
			return parts, nil
		}
		if eol < 0 {
			return nil, ErrMalformed
		}
		start = after + eol + 2
		i = start - 2
	}
}

// Decode undoes an entity's transfer encoding.
func Decode(e Entity) ([]byte, error) {
	switch strings.ToLower(strings.TrimSpace(e.Header.Get("Content-Transfer-Encoding"))) {
	case "base64":
		clean := bytes.Map(func(r rune) rune {
			if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
				return -1
			}
			return r
		}, e.Body)
		out := make([]byte, base64.StdEncoding.DecodedLen(len(clean)))
		n, err := base64.StdEncoding.Decode(out, clean)
		if err != nil {
			return nil, fmt.Errorf("%w: base64: %w", ErrMalformed, err)
		}
		return out[:n], nil
	case "quoted-printable":
		out, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(e.Body)))
		if err != nil {
			return nil, fmt.Errorf("%w: quoted-printable: %w", ErrMalformed, err)
		}
		return out, nil
	}
	return e.Body, nil
}

// CRLF gives b with every line ending in CRLF.
func CRLF(b []byte) []byte {
	return bytes.ReplaceAll(bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
}

// Boundary makes a multipart boundary no content will hold by chance, starting with prefix.
func Boundary(prefix string) (string, error) {
	var r [18]byte
	if _, err := rand.Read(r[:]); err != nil {
		return "", err
	}
	return prefix + hex.EncodeToString(r[:]), nil
}
