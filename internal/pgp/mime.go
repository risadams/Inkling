package pgp

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net/textproto"
	"slices"
	"strings"
)

// The media types PGP/MIME uses (RFC 3156).
const (
	encryptedProtocol = "application/pgp-encrypted"
	signatureProtocol = "application/pgp-signature"
)

// ErrNotPGPMIME is the error for an entity that says it is PGP/MIME but isn't built as RFC 3156
// says.
var ErrNotPGPMIME = errors.New("pgp: the part isn't PGP/MIME as RFC 3156 builds it")

// Entity is one MIME entity: its header, and its body as it came, still transfer-encoded.
type Entity struct {
	Header textproto.MIMEHeader
	Body   []byte
}

// Encrypted gives the OpenPGP message a multipart/encrypted entity carries (RFC 3156 §4). ok is
// false for an entity that isn't one.
func Encrypted(e Entity) (msg []byte, ok bool, err error) {
	kind, params, perr := mime.ParseMediaType(e.Header.Get("Content-Type"))
	if perr != nil || kind != "multipart/encrypted" || !strings.EqualFold(params["protocol"], encryptedProtocol) {
		return nil, false, nil
	}
	parts, err := split(e.Body, params["boundary"])
	if err != nil {
		return nil, true, err
	}
	if len(parts) != 2 {
		return nil, true, ErrNotPGPMIME
	}
	control, err := entity(parts[0])
	if err != nil {
		return nil, true, err
	}
	if k, _, _ := mime.ParseMediaType(control.Header.Get("Content-Type")); k != encryptedProtocol {
		return nil, true, ErrNotPGPMIME
	}
	data, err := entity(parts[1])
	if err != nil {
		return nil, true, err
	}
	if k, _, _ := mime.ParseMediaType(data.Header.Get("Content-Type")); k != "application/octet-stream" {
		return nil, true, ErrNotPGPMIME
	}
	msg, err = decode(data)
	if err != nil {
		return nil, true, err
	}
	return msg, true, nil
}

// Signed gives what a multipart/signed entity signed, byte for byte as it was signed (with CRLF
// line ends, header and all), and its signature (RFC 3156 §5). ok is false for an entity that
// isn't one.
func Signed(e Entity) (signed, signature []byte, ok bool, err error) {
	kind, params, perr := mime.ParseMediaType(e.Header.Get("Content-Type"))
	if perr != nil || kind != "multipart/signed" || !strings.EqualFold(params["protocol"], signatureProtocol) {
		return nil, nil, false, nil
	}
	parts, err := split(e.Body, params["boundary"])
	if err != nil {
		return nil, nil, true, err
	}
	if len(parts) != 2 {
		return nil, nil, true, ErrNotPGPMIME
	}
	sig, err := entity(parts[1])
	if err != nil {
		return nil, nil, true, err
	}
	if k, _, _ := mime.ParseMediaType(sig.Header.Get("Content-Type")); k != signatureProtocol {
		return nil, nil, true, ErrNotPGPMIME
	}
	signature, err = decode(sig)
	if err != nil {
		return nil, nil, true, err
	}
	return parts[0], signature, true, nil
}

// ReadEntity reads an entity from its bytes: a header, a blank line, and its body, which comes
// back with CRLF line ends. A whole message is one, and so is the part Signed gives.
func ReadEntity(raw []byte) (Entity, error) { return entity(raw) }

// BuildEncrypted makes a multipart/encrypted entity around an armored OpenPGP message, as Encrypt
// gives one. The header it gives holds only Content-Type: the caller adds the message's own.
func BuildEncrypted(msg []byte) (Entity, error) {
	boundary, err := newBoundary()
	if err != nil {
		return Entity{}, err
	}
	var b bytes.Buffer
	b.WriteString("This is an OpenPGP/MIME encrypted message (RFC 4880 and 3156)\r\n")
	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: " + encryptedProtocol + "\r\n")
	b.WriteString("Content-Description: PGP/MIME version identification\r\n\r\n")
	b.WriteString("Version: 1\r\n\r\n")
	b.WriteString("--" + boundary + "\r\n")
	b.WriteString("Content-Type: application/octet-stream; name=\"encrypted.asc\"\r\n")
	b.WriteString("Content-Description: OpenPGP encrypted message\r\n")
	b.WriteString("Content-Disposition: inline; filename=\"encrypted.asc\"\r\n\r\n")
	b.Write(crlf(msg))
	b.WriteString("\r\n--" + boundary + "--\r\n")
	h := textproto.MIMEHeader{}
	h.Set("Content-Type", mime.FormatMediaType("multipart/encrypted", map[string]string{
		"protocol": encryptedProtocol,
		"boundary": boundary,
	}))
	return Entity{Header: h, Body: b.Bytes()}, nil
}

// BuildSigned makes a multipart/signed entity from the entity that was signed, byte for byte
// as Sign signed it, and the signature and micalg Sign gave. Canonical gives the bytes to sign.
func BuildSigned(signed, signature []byte, micalg string) (Entity, error) {
	boundary, err := newBoundary()
	if err != nil {
		return Entity{}, err
	}
	if bytes.Contains(signed, []byte("--"+boundary)) {
		return Entity{}, errors.New("pgp: the signed part holds the boundary")
	}
	var b bytes.Buffer
	b.WriteString("This is an OpenPGP/MIME signed message (RFC 4880 and 3156)\r\n")
	b.WriteString("--" + boundary + "\r\n")
	b.Write(signed)
	b.WriteString("\r\n--" + boundary + "\r\n")
	b.WriteString("Content-Type: " + signatureProtocol + "; name=\"signature.asc\"\r\n")
	b.WriteString("Content-Description: OpenPGP digital signature\r\n")
	b.WriteString("Content-Disposition: attachment; filename=\"signature.asc\"\r\n\r\n")
	b.Write(crlf(signature))
	b.WriteString("\r\n--" + boundary + "--\r\n")
	h := textproto.MIMEHeader{}
	h.Set("Content-Type", mime.FormatMediaType("multipart/signed", map[string]string{
		"protocol": signatureProtocol,
		"micalg":   micalg,
		"boundary": boundary,
	}))
	return Entity{Header: h, Body: b.Bytes()}, nil
}

// Canonical gives an entity in the form RFC 3156 signs: CRLF line ends. The entity is the
// caller's to make safe for the way: 7-bit, and with no line that ends in a space, which a server
// on the way may strip (quoted-printable or base64 see to both).
func Canonical(raw []byte) []byte { return crlf(raw) }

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

// Inline is an armored OpenPGP block found in a plain-text body, as inline PGP sends one.
type Inline struct {
	// Signed is true for a cleartext-signed block, false for an encrypted message.
	Signed bool
	// Before and After are the text around the block: they aren't protected by it.
	Before, Block, After string
}

// FindInline finds the first armored message or cleartext-signed block in text. ok is false
// for text with neither.
func FindInline(text string) (Inline, bool) {
	type kind struct {
		begin, end string
		signed     bool
	}
	var best Inline
	found := -1
	for _, k := range []kind{
		{"-----BEGIN PGP MESSAGE-----", "-----END PGP MESSAGE-----", false},
		{"-----BEGIN PGP SIGNED MESSAGE-----", "-----END PGP SIGNATURE-----", true},
	} {
		at := lineStart(text, k.begin)
		if at < 0 || (found >= 0 && at > found) {
			continue
		}
		end := strings.Index(text[at:], k.end)
		if end < 0 {
			continue
		}
		stop := at + end + len(k.end)
		if nl := strings.IndexByte(text[stop:], '\n'); nl >= 0 && strings.TrimSpace(text[stop:stop+nl]) == "" {
			stop += nl + 1
		}
		found = at
		best = Inline{Signed: k.signed, Before: text[:at], Block: text[at:stop], After: text[stop:]}
	}
	return best, found >= 0
}

// lineStart gives where marker starts a line of text, or -1.
func lineStart(text, marker string) int {
	for from := 0; ; {
		i := strings.Index(text[from:], marker)
		if i < 0 {
			return -1
		}
		i += from
		if i == 0 || text[i-1] == '\n' {
			return i
		}
		from = i + len(marker)
	}
}

// split gives the parts of a multipart body, each byte for byte with its header, with CRLF line
// ends: the form a signature covers (RFC 3156 §5, RFC 2046 §5.1.1). The CRLF in front of each
// boundary belongs to the boundary, not the part.
func split(body []byte, boundary string) ([][]byte, error) {
	if boundary == "" || len(boundary) > 70 {
		return nil, ErrNotPGPMIME
	}
	b := crlf(body)
	dash := []byte("\r\n--" + boundary)
	b = append([]byte("\r\n"), b...)
	var parts [][]byte
	start := -1
	for i := 0; ; {
		at := bytes.Index(b[i:], dash)
		if at < 0 {
			return nil, ErrNotPGPMIME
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
			return nil, ErrNotPGPMIME
		}
		start = after + eol + 2
		i = start - 2
	}
}

// entity reads a part's header and body.
func entity(raw []byte) (Entity, error) {
	raw = crlf(raw)
	r := textproto.NewReader(bufio.NewReader(bytes.NewReader(raw)))
	h, err := r.ReadMIMEHeader()
	if err != nil && (!errors.Is(err, io.EOF) || len(h) == 0) {
		return Entity{}, fmt.Errorf("%w: a part's header can't be read: %w", ErrNotPGPMIME, err)
	}
	body := []byte{}
	if at := bytes.Index(raw, []byte("\r\n\r\n")); at >= 0 {
		body = raw[at+4:]
	} else if bytes.HasPrefix(raw, []byte("\r\n")) {
		body = raw[2:]
	}
	return Entity{Header: h, Body: body}, nil
}

// decode undoes a part's transfer encoding.
func decode(e Entity) ([]byte, error) {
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
			return nil, fmt.Errorf("%w: base64: %w", ErrNotPGPMIME, err)
		}
		return out[:n], nil
	case "quoted-printable":
		out, err := io.ReadAll(quotedprintable.NewReader(bytes.NewReader(e.Body)))
		if err != nil {
			return nil, fmt.Errorf("%w: quoted-printable: %w", ErrNotPGPMIME, err)
		}
		return out, nil
	}
	return e.Body, nil
}

// crlf gives b with every line ending in CRLF.
func crlf(b []byte) []byte {
	return bytes.ReplaceAll(bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
}

func newBoundary() (string, error) {
	var r [18]byte
	if _, err := rand.Read(r[:]); err != nil {
		return "", err
	}
	return "inkling-pgp-" + hex.EncodeToString(r[:]), nil
}

// Found is the PGP/MIME a message carries: an encrypted entity, or a signed one.
type Found struct {
	// Encrypted is the OpenPGP message of a multipart/encrypted entity.
	Encrypted []byte
	// Signed and Signature are what a multipart/signed entity signed, byte for byte, and its
	// signature.
	Signed, Signature []byte
	// Whole says the entity is the message's whole body. When it isn't, the message has parts
	// that the encryption or signature doesn't cover.
	Whole bool
}

// maxDepth is the most a message may nest parts inside parts before Find stops looking.
const maxDepth = 20

// Find finds the first PGP/MIME entity in a whole message, looking inside multipart parts
// for one, as a mailing list that adds a footer leaves it. ok is false for a message with
// none.
func Find(raw []byte) (Found, bool, error) {
	e, err := entity(raw)
	if err != nil {
		return Found{}, false, err
	}
	return find(e, 0)
}

func find(e Entity, depth int) (Found, bool, error) {
	if depth > maxDepth {
		return Found{}, false, nil
	}
	if msg, ok, err := Encrypted(e); ok {
		return Found{Encrypted: msg, Whole: depth == 0}, err == nil, err
	}
	if signed, sig, ok, err := Signed(e); ok {
		return Found{Signed: signed, Signature: sig, Whole: depth == 0}, err == nil, err
	}
	kind, params, err := mime.ParseMediaType(e.Header.Get("Content-Type"))
	if err != nil || !strings.HasPrefix(kind, "multipart/") {
		return Found{}, false, nil
	}
	parts, err := split(e.Body, params["boundary"])
	if err != nil {
		return Found{}, false, nil
	}
	for _, p := range parts {
		inner, err := entity(p)
		if err != nil {
			continue
		}
		if f, ok, err := find(inner, depth+1); ok || err != nil {
			return f, ok, err
		}
	}
	return Found{}, false, nil
}
