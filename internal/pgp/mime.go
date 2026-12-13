package pgp

import (
	"bytes"
	"errors"
	"fmt"
	"mime"
	"net/textproto"
	"strings"

	"github.com/risadams/inkling/internal/mimepart"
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
type Entity = mimepart.Entity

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

// split, entity and decode are mimepart's, with ErrNotPGPMIME on what they find wrong.
func split(body []byte, boundary string) ([][]byte, error) {
	parts, err := mimepart.Split(body, boundary)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotPGPMIME, err)
	}
	return parts, nil
}

func entity(raw []byte) (Entity, error) {
	e, err := mimepart.Read(raw)
	if err != nil {
		return Entity{}, fmt.Errorf("%w: %w", ErrNotPGPMIME, err)
	}
	return e, nil
}

func decode(e Entity) ([]byte, error) {
	data, err := mimepart.Decode(e)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotPGPMIME, err)
	}
	return data, nil
}

func crlf(b []byte) []byte { return mimepart.CRLF(b) }

func newBoundary() (string, error) { return mimepart.Boundary("inkling-pgp-") }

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
const maxDepth = mimepart.MaxDepth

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
