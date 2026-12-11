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
	var b strings.Builder
	b.WriteString("On " + original.Received.Format("Mon, 2 Jan 2006 at 15:04") + ", " + person(original.From) + " wrote:\n")
	for _, line := range strings.Split(strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n") {
		if strings.HasPrefix(line, ">") {
			b.WriteString(">" + line + "\n")
		} else {
			b.WriteString("> " + line + "\n")
		}
	}
	return b.String()
}

// Forward starts passing a message on to someone new: "Fwd: " once, and the original under a
// line that says it is one, with who wrote it, when, to whom and about what. It starts a
// conversation of its own, to nobody yet; the original's files are the caller's to attach.
func Forward(original store.Header, text string) Draft {
	s := strings.TrimSpace(original.Subject)
	if lower := strings.ToLower(s); !strings.HasPrefix(lower, "fwd:") && !strings.HasPrefix(lower, "fw:") {
		s = "Fwd: " + s
	}
	var b strings.Builder
	b.WriteString("\n\n---------- Forwarded message ---------\n")
	b.WriteString("From: " + person(original.From) + "\n")
	b.WriteString("Date: " + original.Received.Format("Mon, 2 Jan 2006 at 15:04") + "\n")
	b.WriteString("Subject: " + oneLine(original.Subject) + "\n")
	for _, field := range []struct {
		name string
		list []store.Address
	}{{"To", original.To}, {"Cc", original.Cc}} {
		if len(field.list) == 0 {
			continue
		}
		var people []string
		for _, a := range field.list {
			people = append(people, person(a))
		}
		b.WriteString(field.name + ": " + strings.Join(people, ", ") + "\n")
	}
	b.WriteString("\n" + strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n") + "\n")
	return Draft{Subject: s, Text: b.String()}
}

// person is an address as people read it: Name <email>, or the email alone.
func person(a store.Address) string {
	if a.Name == "" {
		return a.Email
	}
	return oneLine(a.Name) + " <" + a.Email + ">"
}
