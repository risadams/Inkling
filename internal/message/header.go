// Package message reads mail as it travels (RFC 5322 and MIME) into what the store keeps of
// it, for every provider: its header, what it says, its attachments and the invitation it
// carries. A provider that gets messages whole, as IMAP does, uses Parse; Gmail, which gives
// them already taken apart, uses the pieces.
package message

import (
	"io"
	"mime"
	netmail "net/mail"
	"strings"

	"golang.org/x/text/encoding/htmlindex"

	"github.com/risadams/inkling/internal/store"
)

// The decoder for words like =?ISO-8859-1?Q?caf=E9?=, in any charset a browser knows.
var words = &mime.WordDecoder{CharsetReader: func(charset string, input io.Reader) (io.Reader, error) {
	e, err := htmlindex.Get(charset)
	if err != nil {
		return nil, err
	}
	return e.NewDecoder().Reader(input), nil
}}

var addresses = &netmail.AddressParser{WordDecoder: words}

// Decode reads a header's encoded words, if it has any.
func Decode(value string) string {
	if decoded, err := words.DecodeHeader(value); err == nil {
		value = decoded
	}
	return strings.TrimSpace(strings.ToValidUTF8(value, "\uFFFD"))
}

// Addresses reads a list of addresses. Mail in the wild breaks the rules, so what can't be
// read as the rules say is kept as written, one address for each comma.
func Addresses(value string) []store.Address {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	if list, err := addresses.ParseList(value); err == nil {
		out := make([]store.Address, 0, len(list))
		for _, a := range list {
			out = append(out, store.Address{Name: a.Name, Email: a.Address})
		}
		return out
	}
	var out []store.Address
	for _, one := range strings.Split(value, ",") {
		one = strings.TrimSpace(one)
		if one == "" {
			continue
		}
		if a, err := addresses.Parse(one); err == nil {
			out = append(out, store.Address{Name: a.Name, Email: a.Address})
		} else {
			out = append(out, store.Address{Email: Decode(one)})
		}
	}
	return out
}

// Text is a part's bytes as UTF-8, whatever charset its Content-Type names. What can't be
// read in it is replaced, never passed on.
func Text(raw []byte, contentType string) string {
	_, params, _ := mime.ParseMediaType(contentType)
	if charset := params["charset"]; charset != "" {
		if e, err := htmlindex.Get(charset); err == nil {
			if decoded, err := e.NewDecoder().Bytes(raw); err == nil {
				raw = decoded
			}
		}
	}
	return strings.ToValidUTF8(string(raw), "\uFFFD")
}
