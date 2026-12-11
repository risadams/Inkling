package compose

import (
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/store"
)

// Reply starts a reply to a message: to whoever wrote it, or, with all, to everyone it went
// to as well, leaving out the user's own addresses (mine). A reply to a message the user sent
// goes to whom it went to, and one to a message that asks for replies elsewhere (Reply-To)
// goes there. The subject gains "Re: ", the original is quoted, and the reply joins the
// conversation (In-Reply-To, References and the thread).
func Reply(original store.Header, text string, mine []string, all bool) Draft {
	own := func(a store.Address) bool {
		return slices.ContainsFunc(mine, func(m string) bool { return strings.EqualFold(m, a.Email) })
	}
	d := Draft{Subject: subject(original.Subject), ThreadID: original.ThreadID}
	switch {
	case own(original.From):
		d.To = slices.Clone(original.To)
	case len(original.ReplyTo) > 0:
		d.To = slices.Clone(original.ReplyTo)
	default:
		d.To = []store.Address{original.From}
	}
	if all {
		for _, a := range append(slices.Clone(original.To), original.Cc...) {
			if !own(a) && !has(d.To, a) && !has(d.Cc, a) {
				d.Cc = append(d.Cc, a)
			}
		}
	}
	d.To = slices.DeleteFunc(d.To, func(a store.Address) bool { return own(a) && !own(original.From) })
	if original.MessageID != "" {
		d.InReplyTo = original.MessageID
	}
	d.References = slices.Clone(original.References)
	if original.MessageID != "" && !slices.Contains(d.References, original.MessageID) {
		d.References = append(d.References, original.MessageID)
	}
	d.Text = "\n\n" + quote(original, text)
	return d
}

// subject is a reply's subject: the original's with "Re: " once.
func subject(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 3 && strings.EqualFold(s[:3], "re:") {
		return s
	}
	return "Re: " + s
}

func has(list []store.Address, a store.Address) bool {
	return slices.ContainsFunc(list, func(b store.Address) bool { return strings.EqualFold(a.Email, b.Email) })
}

// quote writes who wrote the original and when, then its text, each line marked.
func quote(original store.Header, text string) string {
	who := original.From.Email
	if original.From.Name != "" {
		who = original.From.Name + " <" + original.From.Email + ">"
	}
	var b strings.Builder
	b.WriteString("On " + original.Received.Format("Mon, 2 Jan 2006 at 15:04") + ", " + who + " wrote:\n")
	for _, line := range strings.Split(strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n") {
		if strings.HasPrefix(line, ">") {
			b.WriteString(">" + line + "\n")
		} else {
			b.WriteString("> " + line + "\n")
		}
	}
	return b.String()
}
