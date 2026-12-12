// Package senders checks that a message's sender is who they seem: that the provider could
// confirm the message came from the domain it says, that the name shown doesn't show another
// address, and that the domain isn't made to look like one the user writes to.
//
// A warning says what was seen, in words for the user. None is no promise: a sender can pass
// every check and still not be who they seem.
package senders

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/store"
)

// Check gives the warnings about a message from this address, with what its provider made of
// its authentication (store.AuthPass, store.AuthFail or ""), knowing the domains the user
// writes to, in lower case.
func Check(from store.Address, auth string, writesTo []string) []string {
	warnings := []string{}
	email := strings.ToLower(strings.TrimSpace(from.Email))
	_, domain, _ := strings.Cut(email, "@")
	if auth == store.AuthFail {
		warnings = append(warnings, fmt.Sprintf("Gmail couldn't confirm this message came from %s. The sender may not be who they seem.", orAddress(domain, email)))
	}
	for _, shown := range addressIn.FindAllString(from.Name, -1) {
		if !strings.EqualFold(shown, email) {
			warnings = append(warnings, fmt.Sprintf("The name shows the address %s, but the message came from %s.", shown, email))
			break
		}
	}
	if domain == "" || slices.Contains(writesTo, domain) {
		return warnings
	}
	known := slices.Clone(writesTo)
	slices.Sort(known)
	for _, k := range known {
		if LookAlike(domain, k) {
			return append(warnings, fmt.Sprintf("%s looks like %s, which you write to, but isn't the same.", domain, k))
		}
	}
	for _, label := range strings.Split(domain, ".") {
		if strings.HasPrefix(label, "xn--") {
			return append(warnings, fmt.Sprintf("%s is written with letters that can look like others.", domain))
		}
	}
	return warnings
}

func orAddress(domain, email string) string {
	if domain != "" {
		return domain
	}
	if email != "" {
		return email
	}
	return "its sender"
}

// addressIn finds what reads as an email address in a name.
var addressIn = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+`)

// LookAlike says whether two different domains could be taken for one another: the same once
// letters that look alike are made one ("rn" and "m", "0" and "o"), or one letter apart in one
// part of the name, as a typo or a swap makes them, when that part is long enough for it to be
// no accident: "harbor" for "harbour", not "ups" for "usps".
func LookAlike(a, b string) bool {
	if a == b {
		return false
	}
	if skeleton(a) == skeleton(b) {
		return true
	}
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	if len(as) != len(bs) {
		return false
	}
	differ := -1
	for i := range as {
		if as[i] != bs[i] {
			if differ >= 0 {
				return false
			}
			differ = i
		}
	}
	return min(len(as[differ]), len(bs[differ])) >= 5 && oneApart(as[differ], bs[differ])
}

var alike = strings.NewReplacer("rn", "m", "vv", "w", "cl", "d", "0", "o", "1", "l", "i", "l", "5", "s")

func skeleton(domain string) string { return alike.Replace(domain) }

// oneApart says whether one letter added, taken away, changed, or swapped with the next
// makes a into b.
func oneApart(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	switch len(b) - len(a) {
	case 0:
		var diff []int
		for i := range len(a) {
			if a[i] != b[i] {
				diff = append(diff, i)
			}
		}
		return len(diff) == 1 || (len(diff) == 2 && diff[1] == diff[0]+1 && a[diff[0]] == b[diff[1]] && a[diff[1]] == b[diff[0]])
	case 1:
		i := 0
		for i < len(a) && a[i] == b[i] {
			i++
		}
		return a[i:] == b[i+1:]
	}
	return false
}
