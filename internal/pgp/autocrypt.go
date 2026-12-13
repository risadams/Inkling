package pgp

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/mail"
	"strings"
)

// Autocrypt is what an Autocrypt header says (Autocrypt Level 1, §2.1): the sender's address,
// their public key, and whether they would rather mail to them is encrypted.
type Autocrypt struct {
	Address string
	// Mutual is prefer-encrypt=mutual: the sender would rather mail is encrypted, where both
	// sides would.
	Mutual bool
	Key    *Key
}

// ErrNotAutocrypt is the error for an Autocrypt header that Level 1 says to ignore.
var ErrNotAutocrypt = errors.New("pgp: the Autocrypt header can't be used")

// ParseAutocrypt reads an Autocrypt header's value. A header with an attribute it doesn't know
// that doesn't start with "_", without addr or keydata, or whose keydata isn't exactly one
// public key that can be encrypted to, is refused whole, as Level 1 asks. Whether Address is
// the message's From is the caller's to check.
func ParseAutocrypt(value string) (Autocrypt, error) {
	var a Autocrypt
	var keydata string
	seen := map[string]bool{}
	for _, attr := range strings.Split(value, ";") {
		attr = strings.TrimSpace(attr)
		if attr == "" {
			continue
		}
		name, val, ok := strings.Cut(attr, "=")
		if !ok {
			return Autocrypt{}, fmt.Errorf("%w: %q has no value", ErrNotAutocrypt, attr)
		}
		name = strings.ToLower(strings.TrimSpace(name))
		if seen[name] {
			return Autocrypt{}, fmt.Errorf("%w: %s is given twice", ErrNotAutocrypt, name)
		}
		seen[name] = true
		switch name {
		case "addr":
			addr, err := mail.ParseAddress(strings.TrimSpace(val))
			if err != nil {
				return Autocrypt{}, fmt.Errorf("%w: addr: %w", ErrNotAutocrypt, err)
			}
			a.Address = strings.ToLower(addr.Address)
		case "prefer-encrypt":
			a.Mutual = strings.TrimSpace(val) == "mutual"
		case "keydata":
			keydata = val
		default:
			if !strings.HasPrefix(name, "_") {
				return Autocrypt{}, fmt.Errorf("%w: it has %q, which Level 1 doesn't know", ErrNotAutocrypt, name)
			}
		}
	}
	if a.Address == "" || keydata == "" {
		return Autocrypt{}, fmt.Errorf("%w: it needs both addr and keydata", ErrNotAutocrypt)
	}
	raw, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(keydata), ""))
	if err != nil {
		return Autocrypt{}, fmt.Errorf("%w: keydata: %w", ErrNotAutocrypt, err)
	}
	keys, err := Read(raw)
	if err != nil || len(keys) != 1 {
		return Autocrypt{}, fmt.Errorf("%w: keydata isn't one key", ErrNotAutocrypt)
	}
	if keys[0].Secret() {
		return Autocrypt{}, fmt.Errorf("%w: keydata holds a private key", ErrNotAutocrypt)
	}
	a.Key = keys[0]
	return a, nil
}

// Header gives the value of the Autocrypt header that sends a's key, folded into lines short
// enough for mail: each line after the first starts with a space.
func (a Autocrypt) Header() (string, error) {
	if a.Key == nil || a.Address == "" {
		return "", errors.New("pgp: an Autocrypt header needs an address and a key")
	}
	raw, err := a.Key.PublicBinary()
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("addr=" + a.Address + ";")
	if a.Mutual {
		b.WriteString(" prefer-encrypt=mutual;")
	}
	b.WriteString(" keydata=")
	data := base64.StdEncoding.EncodeToString(raw)
	for len(data) > 0 {
		n := min(len(data), 72)
		b.WriteString("\r\n " + data[:n])
		data = data[n:]
	}
	return b.String(), nil
}
