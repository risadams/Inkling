// Package mailto reads mailto: addresses (RFC 6068), as the system hands them to Inkling when
// it is the default mail app, into a message to write. Only the recipients, the subject and
// the text are read: other headers an address may carry, such as In-Reply-To, are left out,
// as a link mustn't make a message pass for a reply, and nothing is ever attached.
package mailto

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strings"

	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/store"
)

// Limits on what an address may ask for: a link is no way to hand over a long message.
const (
	longest    = 64 << 10 // the whole address, in bytes
	mostPeople = 100      // recipients, To, Cc and Bcc together
)

// Find returns the first mailto: address among a program's arguments.
func Find(args []string) (string, bool) {
	for _, a := range args {
		if len(a) > len("mailto:") && strings.EqualFold(a[:len("mailto:")], "mailto:") {
			return a, true
		}
	}
	return "", false
}

// Parse reads a mailto: address into a message to write. Every recipient must read as an
// address, or none is taken.
func Parse(address string) (compose.Draft, error) {
	d := compose.Draft{To: []store.Address{}, Cc: []store.Address{}, Bcc: []store.Address{}}
	if len(address) > longest {
		return d, errors.New("mailto: the address is too long to be a link to write to")
	}
	u, err := url.Parse(address)
	if err != nil || !strings.EqualFold(u.Scheme, "mailto") {
		return d, fmt.Errorf("mailto: %q isn't a mailto: address", clip(address))
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return d, fmt.Errorf("mailto: what %q asks for can't be read: %w", clip(address), err)
	}
	// The query is read case ignored, as header names are; repeated fields add up.
	fields := map[string][]string{}
	for k, vs := range q {
		fields[strings.ToLower(k)] = append(fields[strings.ToLower(k)], vs...)
	}
	path := u.Opaque
	if path == "" {
		path = u.Path
	}
	to, err := url.PathUnescape(path)
	if err != nil {
		return d, fmt.Errorf("mailto: whom %q writes to can't be read: %w", clip(address), err)
	}
	for _, f := range []struct {
		into *[]store.Address
		from []string
	}{{&d.To, append([]string{to}, fields["to"]...)}, {&d.Cc, fields["cc"]}, {&d.Bcc, fields["bcc"]}} {
		for _, list := range f.from {
			if strings.TrimSpace(list) == "" {
				continue
			}
			people, err := mail.ParseAddressList(list)
			if err != nil {
				return d, fmt.Errorf("mailto: %q isn't a list of addresses: %w", clip(list), err)
			}
			for _, p := range people {
				*f.into = append(*f.into, store.Address{Name: p.Name, Email: p.Address})
			}
		}
	}
	if len(d.To)+len(d.Cc)+len(d.Bcc) > mostPeople {
		return d, fmt.Errorf("mailto: the address writes to more than %d people", mostPeople)
	}
	if s := fields["subject"]; len(s) > 0 {
		d.Subject = oneLine(s[0])
	}
	if b := fields["body"]; len(b) > 0 {
		d.Text = strings.ReplaceAll(b[0], "\r\n", "\n")
	}
	return d, nil
}

// oneLine is a subject as one line: a link can't add headers by breaking it.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// clip is the start of something long, for an error to quote.
func clip(s string) string {
	if len(s) > 80 {
		return s[:80] + "…"
	}
	return s
}
