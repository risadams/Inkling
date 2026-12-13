// Package smime reads S/MIME mail (RFC 8551): it checks signatures against the certificate
// authorities the system trusts, and decrypts mail with a certificate and key imported from a
// .p12 file (ADR 0017). CMS is smallstep/pkcs7's, and .p12 files are go-pkcs12's.
//
// Nothing here keeps anything: internal/accounts keeps certificates in each account's store.
package smime

import (
	"bytes"
	"crypto"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"slices"
	"strings"
	"time"

	"github.com/risadams/inkling/internal/mimepart"
	"github.com/smallstep/pkcs7"
	"software.sslmate.com/src/go-pkcs12"
)

var (
	// ErrPassword is the error for a .p12 file opened with the wrong password.
	ErrPassword = errors.New("smime: that password doesn't open the file")
	// ErrNotForMe is the error for encrypted mail none of the user's certificates can open.
	ErrNotForMe = errors.New("smime: the message isn't encrypted to any of your certificates")
	// ErrAuthEnveloped is the error for mail encrypted with AES-GCM as AuthEnvelopedData (RFC
	// 5083), which Inkling can't read yet (ADR 0017).
	ErrAuthEnveloped = errors.New("smime: the message is encrypted in a form Inkling can't read yet (AES-GCM, as AuthEnvelopedData)")
	// ErrNotSMIME is the error for a part that says it is S/MIME but isn't built as RFC 8551
	// says, or holds CMS that can't be read.
	ErrNotSMIME = errors.New("smime: the part isn't S/MIME as RFC 8551 builds it")
)

// Identity is a certificate of the user's own, with its private key and the certificates that
// lead from it to an authority, as a .p12 file holds them.
type Identity struct {
	Cert  *x509.Certificate
	Chain []*x509.Certificate
	key   crypto.PrivateKey
}

// ReadP12 opens a .p12 (PKCS #12) file with its password.
func ReadP12(data []byte, password string) (Identity, error) {
	key, cert, chain, err := pkcs12.DecodeChain(data, password)
	if errors.Is(err, pkcs12.ErrIncorrectPassword) {
		return Identity{}, ErrPassword
	}
	if err != nil {
		return Identity{}, fmt.Errorf("smime: the file can't be read: %w", err)
	}
	return Identity{Cert: cert, Chain: chain, key: key}, nil
}

// Fingerprint names a certificate: the SHA-256 of it, in capitals.
func Fingerprint(c *x509.Certificate) string {
	sum := sha256.Sum256(c.Raw)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// Addresses are the mail addresses a certificate is for, in small letters: those in its
// subject alternative name, as the S/MIME Baseline Requirements put them, or else its
// subject's.
func Addresses(c *x509.Certificate) []string {
	var out []string
	for _, a := range c.EmailAddresses {
		out = append(out, strings.ToLower(a))
	}
	if len(out) == 0 {
		for _, n := range c.Subject.Names {
			// emailAddress, from PKCS #9, in subjects issued before the requirements.
			if n.Type.Equal([]int{1, 2, 840, 113549, 1, 9, 1}) {
				if s, ok := n.Value.(string); ok {
					out = append(out, strings.ToLower(s))
				}
			}
		}
	}
	return out
}

// For says a certificate is for address.
func For(c *x509.Certificate, address string) bool {
	return slices.Contains(Addresses(c), strings.ToLower(strings.TrimSpace(address)))
}

// Verdict is what a signature check found.
type Verdict string

const (
	// Good is a signature that matches what was signed, by a certificate that leads to an
	// authority the system trusts and was valid, for mail, at the time.
	Good Verdict = "good"
	// Untrusted is a signature that matches, by a certificate that doesn't lead to a trusted
	// authority, or has expired, or isn't for mail.
	Untrusted Verdict = "untrusted"
	// Bad is a signature that doesn't match what was signed: it was changed on the way.
	Bad Verdict = "bad"
	// Unknown is a signature that carries no certificate to check it with.
	Unknown Verdict = "unknown"
)

// Signature is what a signature check found, and whose it is.
type Signature struct {
	Verdict Verdict
	// Signer is the certificate that signed, when the signature carries it.
	Signer *x509.Certificate
	// Certs are every certificate the signature carries: the signer's, and those that lead
	// to an authority.
	Certs []*x509.Certificate
	// Why is what was wrong, for a signature that isn't good.
	Why string
}

// Verify checks a detached signature of a multipart/signed message: signed is the first part,
// byte for byte, and signature the second, decoded. roots are the authorities trusted; nil is
// the system's.
func Verify(signed, signature []byte, roots *x509.CertPool, now time.Time) Signature {
	p7, err := pkcs7.Parse(signature)
	if err != nil {
		return Signature{Verdict: Bad, Why: "the signature can't be read"}
	}
	p7.Content = signed
	return check(p7, roots, now)
}

// Opaque checks a signed-data message that carries what it signs, and gives what it signs.
func Opaque(data []byte, roots *x509.CertPool, now time.Time) ([]byte, Signature, error) {
	p7, err := pkcs7.Parse(data)
	if err != nil || len(p7.Signers) == 0 {
		return nil, Signature{}, fmt.Errorf("%w: the signed data can't be read", ErrNotSMIME)
	}
	return p7.Content, check(p7, roots, now), nil
}

func check(p7 *pkcs7.PKCS7, roots *x509.CertPool, now time.Time) Signature {
	sig := Signature{Certs: p7.Certificates}
	if len(p7.Signers) != 1 {
		sig.Verdict, sig.Why = Bad, "it isn't signed by one signer"
		return sig
	}
	sig.Signer = p7.GetOnlySigner()
	if sig.Signer == nil {
		sig.Verdict, sig.Why = Unknown, "it carries no certificate to check it with"
		return sig
	}
	// Whether it matches, first, with no authority asked.
	if err := p7.Verify(); err != nil {
		var digest *pkcs7.MessageDigestMismatchError
		var when *pkcs7.SigningTimeNotValidError
		switch {
		case errors.As(err, &when):
			sig.Verdict, sig.Why = Untrusted, "it was signed when its certificate wasn't valid"
		case errors.As(err, &digest):
			sig.Verdict, sig.Why = Bad, "what was signed has been changed"
		default:
			sig.Verdict, sig.Why = Bad, "the signature doesn't match"
		}
		return sig
	}
	intermediates := x509.NewCertPool()
	for _, c := range p7.Certificates {
		intermediates.AddCert(c)
	}
	_, err := sig.Signer.Verify(x509.VerifyOptions{
		Roots:         roots,
		Intermediates: intermediates,
		KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageEmailProtection},
		CurrentTime:   now,
	})
	var expired x509.CertificateInvalidError
	switch {
	case err == nil:
		sig.Verdict = Good
	case errors.As(err, &expired) && expired.Reason == x509.Expired:
		sig.Verdict, sig.Why = Untrusted, "its certificate has expired"
	case errors.As(err, &expired) && expired.Reason == x509.IncompatibleUsage:
		sig.Verdict, sig.Why = Untrusted, "its certificate isn't for mail"
	default:
		sig.Verdict, sig.Why = Untrusted, "its certificate isn't from an authority this computer trusts"
	}
	return sig
}

// Decrypt opens an enveloped-data message with one of the user's identities.
func Decrypt(data []byte, ids []Identity) ([]byte, error) {
	p7, err := pkcs7.Parse(data)
	if bytes.Contains(data, authEnvelopedData) {
		return nil, ErrAuthEnveloped
	}
	if err != nil {
		return nil, fmt.Errorf("%w: the encrypted data can't be read: %w", ErrNotSMIME, err)
	}
	for _, id := range ids {
		out, err := p7.Decrypt(id.Cert, id.key)
		if err == nil {
			return out, nil
		}
		if !strings.Contains(err.Error(), "no enveloped recipient") {
			return nil, fmt.Errorf("smime: the message can't be decrypted: %w", err)
		}
	}
	return nil, ErrNotForMe
}

// authEnvelopedData is id-ct-authEnvelopedData (1.2.840.113549.1.9.16.1.23), as DER.
var authEnvelopedData = []byte{0x06, 0x0b, 0x2a, 0x86, 0x48, 0x86, 0xf7, 0x0d, 0x01, 0x09, 0x10, 0x01, 0x17}

// Found is the S/MIME a message carries.
type Found struct {
	// Encrypted is the CMS of an enveloped-data part.
	Encrypted []byte
	// Signed and Signature are what a multipart/signed entity signed, byte for byte, and its
	// signature.
	Signed, Signature []byte
	// Opaque is the CMS of a signed-data part, which carries what it signs.
	Opaque []byte
	// Whole says the entity is the message's whole body. When it isn't, the message has parts
	// that the encryption or signature doesn't cover.
	Whole bool
}

// Find finds the first S/MIME entity in a whole message, looking inside multipart parts for
// one, as a mailing list that adds a footer leaves it. ok is false for a message with none.
func Find(raw []byte) (Found, bool, error) {
	e, err := mimepart.Read(raw)
	if err != nil {
		return Found{}, false, fmt.Errorf("%w: %w", ErrNotSMIME, err)
	}
	return find(e, 0)
}

// The media types S/MIME uses, with the x- forms older clients send (RFC 8551 §3.2.1).
func pkcs7Mime(kind string) bool {
	return kind == "application/pkcs7-mime" || kind == "application/x-pkcs7-mime"
}

func pkcs7Signature(kind string) bool {
	return kind == "application/pkcs7-signature" || kind == "application/x-pkcs7-signature"
}

func find(e mimepart.Entity, depth int) (Found, bool, error) {
	if depth > mimepart.MaxDepth {
		return Found{}, false, nil
	}
	whole := depth == 0
	kind, params, err := mime.ParseMediaType(e.Header.Get("Content-Type"))
	if err != nil {
		return Found{}, false, nil
	}
	switch {
	case pkcs7Mime(kind):
		data, err := mimepart.Decode(e)
		if err != nil {
			return Found{}, false, fmt.Errorf("%w: %w", ErrNotSMIME, err)
		}
		switch strings.ToLower(params["smime-type"]) {
		case "enveloped-data", "authenveloped-data":
			return Found{Encrypted: data, Whole: whole}, true, nil
		case "signed-data":
			return Found{Opaque: data, Whole: whole}, true, nil
		}
		// Older clients leave smime-type out: what it is, is in the CMS.
		if p7, err := pkcs7.Parse(data); err == nil && len(p7.Signers) > 0 {
			return Found{Opaque: data, Whole: whole}, true, nil
		}
		return Found{Encrypted: data, Whole: whole}, true, nil
	case kind == "multipart/signed" && pkcs7Signature(strings.ToLower(params["protocol"])):
		parts, err := mimepart.Split(e.Body, params["boundary"])
		if err != nil || len(parts) != 2 {
			return Found{}, false, fmt.Errorf("%w: a signed message needs two parts", ErrNotSMIME)
		}
		sig, err := mimepart.Read(parts[1])
		if err != nil {
			return Found{}, false, fmt.Errorf("%w: %w", ErrNotSMIME, err)
		}
		if k, _, _ := mime.ParseMediaType(sig.Header.Get("Content-Type")); !pkcs7Signature(k) {
			return Found{}, false, fmt.Errorf("%w: its second part isn't a signature", ErrNotSMIME)
		}
		signature, err := mimepart.Decode(sig)
		if err != nil {
			return Found{}, false, fmt.Errorf("%w: %w", ErrNotSMIME, err)
		}
		return Found{Signed: parts[0], Signature: signature, Whole: whole}, true, nil
	case strings.HasPrefix(kind, "multipart/"):
		parts, err := mimepart.Split(e.Body, params["boundary"])
		if err != nil {
			return Found{}, false, nil
		}
		for _, p := range parts {
			inner, err := mimepart.Read(p)
			if err != nil {
				continue
			}
			if f, ok, err := find(inner, depth+1); ok || err != nil {
				return f, ok, err
			}
		}
	}
	return Found{}, false, nil
}
