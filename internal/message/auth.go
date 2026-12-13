package message

import (
	"strings"

	"github.com/risadams/inkling/internal/store"
)

// Auth is what the receiving server made of a message's authentication, from the topmost
// Authentication-Results header, and only if that server is by: mx.google.com for Gmail. One
// written by anyone else, or further down, was written by whoever passed the message on, the
// sender included, and can say anything. With by empty, no header is trusted.
//
// DMARC decides when the server checked it: whether the address the message is from was proven by
// SPF or DKIM, for its own domain. Without it, the message passes when SPF or DKIM passed, and
// fails when they were checked and neither did. Otherwise the server didn't say: "".
func Auth(header, by string) string {
	results := strings.Split(withoutComments(header), ";")
	if by == "" || !strings.EqualFold(strings.TrimSpace(results[0]), by) {
		return ""
	}
	got := map[string][]string{}
	for _, r := range results[1:] {
		for _, word := range strings.Fields(r) {
			method, result, ok := strings.Cut(word, "=")
			if ok && (method == "dmarc" || method == "spf" || method == "dkim") {
				got[method] = append(got[method], strings.ToLower(result))
				break // the rest of the result's words say what was checked
			}
		}
	}
	has := func(method, result string) bool {
		for _, r := range got[method] {
			if r == result {
				return true
			}
		}
		return false
	}
	switch {
	case has("dmarc", "fail"):
		return store.AuthFail
	case has("dmarc", "pass"), has("spf", "pass"), has("dkim", "pass"):
		return store.AuthPass
	case len(got["spf"]) > 0 || len(got["dkim"]) > 0:
		return store.AuthFail
	}
	return ""
}

// withoutComments takes the comments, in brackets, out of a header's value.
func withoutComments(value string) string {
	var b strings.Builder
	depth := 0
	for _, r := range value {
		switch {
		case r == '(':
			depth++
		case r == ')' && depth > 0:
			depth--
		case depth == 0:
			b.WriteRune(r)
		}
	}
	return b.String()
}
