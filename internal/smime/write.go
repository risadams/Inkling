package smime

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net/textproto"
	"sync"

	"github.com/risadams/inkling/internal/mimepart"
	"github.com/smallstep/pkcs7"
)

// Writing S/MIME (ADR 0017): signed with SHA-256, and encrypted with AES-256-CBC, the cipher
// every S/MIME client reads, until Inkling writes AES-GCM as AuthEnvelopedData. The content key
// goes to each recipient with RSA (PKCS #1 v1.5), as RFC 8551 requires every client to read.

// ErrCantSign is the error for signing with an identity whose key can't sign.
var ErrCantSign = errors.New("smime: the certificate's key can't sign")

// CantEncryptError names a recipient's certificate mail can't be encrypted to: not RSA, which
// is all pkcs7 encrypts to.
type CantEncryptError struct {
	Fingerprint string
}

func (e *CantEncryptError) Error() string {
	return "smime: mail can't be encrypted to certificate " + e.Fingerprint
}

// ciphers guards pkcs7's choice of cipher, which is a package variable.
var ciphers sync.Mutex

// Sign makes a detached signature of entity, byte for byte as it is to be sent (Canonical
// gives it), with id, and gives it as DER with its micalg.
func Sign(entity []byte, id Identity) (signature []byte, micalg string, err error) {
	if _, ok := id.key.(crypto.Signer); !ok || id.Cert == nil {
		return nil, "", ErrCantSign
	}
	sd, err := pkcs7.NewSignedData(entity)
	if err != nil {
		return nil, "", fmt.Errorf("smime: %w", err)
	}
	sd.SetDigestAlgorithm(pkcs7.OIDDigestAlgorithmSHA256)
	if err := sd.AddSignerChain(id.Cert, id.key, id.Chain, pkcs7.SignerInfoConfig{}); err != nil {
		return nil, "", fmt.Errorf("smime: the message can't be signed: %w", err)
	}
	sd.Detach()
	signature, err = sd.Finish()
	if err != nil {
		return nil, "", fmt.Errorf("smime: the message can't be signed: %w", err)
	}
	return signature, "sha-256", nil
}

// Encrypt encrypts entity to the certificates in to, which should hold the sender's own, or
// they can't read what they sent. It gives the enveloped data as DER.
func Encrypt(entity []byte, to []*x509.Certificate) ([]byte, error) {
	if len(to) == 0 {
		return nil, errors.New("smime: the message has nobody to be encrypted to")
	}
	for _, c := range to {
		if _, ok := c.PublicKey.(*rsa.PublicKey); !ok {
			return nil, &CantEncryptError{Fingerprint: Fingerprint(c)}
		}
	}
	ciphers.Lock()
	defer ciphers.Unlock()
	pkcs7.ContentEncryptionAlgorithm = pkcs7.EncryptionAlgorithmAES256CBC
	pkcs7.KeyEncryptionAlgorithm = pkcs7.OIDEncryptionAlgorithmRSA
	data, err := pkcs7.Encrypt(entity, to)
	if err != nil {
		return nil, fmt.Errorf("smime: the message can't be encrypted: %w", err)
	}
	return data, nil
}

// Canonical gives an entity in the form S/MIME signs: CRLF line ends (RFC 8551 §3.1.1). The
// entity is the caller's to make 7-bit, as quoted-printable and base64 make it.
func Canonical(raw []byte) []byte { return mimepart.CRLF(raw) }

// BuildSigned makes a multipart/signed entity from the entity signed, byte for byte as Sign
// signed it, and the signature and micalg Sign gave (RFC 8551 §3.5).
func BuildSigned(signed, signature []byte, micalg string) (mimepart.Entity, error) {
	boundary, err := mimepart.Boundary("inkling-smime-")
	if err != nil {
		return mimepart.Entity{}, err
	}
	if bytes.Contains(signed, []byte("--"+boundary)) {
		return mimepart.Entity{}, errors.New("smime: the signed part holds the boundary")
	}
	var b bytes.Buffer
	b.WriteString("This is an S/MIME signed message (RFC 8551)\r\n")
	b.WriteString("--" + boundary + "\r\n")
	b.Write(signed)
	b.WriteString("\r\n--" + boundary + "\r\n")
	b.WriteString("Content-Type: application/pkcs7-signature; name=\"smime.p7s\"\r\n")
	b.WriteString("Content-Transfer-Encoding: base64\r\n")
	b.WriteString("Content-Disposition: attachment; filename=\"smime.p7s\"\r\n")
	b.WriteString("Content-Description: S/MIME digital signature\r\n\r\n")
	b.Write(wrapped(signature))
	b.WriteString("--" + boundary + "--\r\n")
	h := textproto.MIMEHeader{}
	h.Set("Content-Type", mime.FormatMediaType("multipart/signed", map[string]string{
		"protocol": "application/pkcs7-signature",
		"micalg":   micalg,
		"boundary": boundary,
	}))
	return mimepart.Entity{Header: h, Body: b.Bytes()}, nil
}

// BuildEncrypted makes the application/pkcs7-mime entity that carries enveloped data, as
// Encrypt gives it (RFC 8551 §3.3). The header it gives holds only the Content- fields: the
// caller adds the message's own.
func BuildEncrypted(data []byte) mimepart.Entity {
	h := textproto.MIMEHeader{}
	h.Set("Content-Type", `application/pkcs7-mime; smime-type=enveloped-data; name="smime.p7m"`)
	h.Set("Content-Transfer-Encoding", "base64")
	h.Set("Content-Disposition", `attachment; filename="smime.p7m"`)
	h.Set("Content-Description", "S/MIME encrypted message")
	return mimepart.Entity{Header: h, Body: wrapped(data)}
}

// wrapped is data in base64, in lines of 76 characters, each ending in CRLF.
func wrapped(data []byte) []byte {
	encoded := base64.StdEncoding.EncodeToString(data)
	var b bytes.Buffer
	for len(encoded) > 76 {
		b.WriteString(encoded[:76] + "\r\n")
		encoded = encoded[76:]
	}
	b.WriteString(encoded + "\r\n")
	return b.Bytes()
}
