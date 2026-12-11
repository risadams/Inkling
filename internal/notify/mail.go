package notify

import (
	"fmt"
	"slices"
	"strings"

	"github.com/risadams/inkling/internal/store"
)

// NewMail is the notification for mail that came into an account's inbox: who it is from and
// what about, for one message; how many and from whom, for more. A newer one for the same
// account takes its place.
func NewMail(email string, arrived []store.Header) Notification {
	note := Notification{ID: "mail-" + email}
	who := func(h store.Header) string {
		if name := strings.TrimSpace(h.From.Name); name != "" {
			return name
		}
		return h.From.Email
	}
	if len(arrived) == 1 {
		subject := strings.TrimSpace(arrived[0].Subject)
		if subject == "" {
			subject = "(no subject)"
		}
		note.Title, note.Body = who(arrived[0]), subject+"\n"+email
		return note
	}
	var names []string
	for _, h := range arrived {
		if name := who(h); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	from := names[0]
	switch {
	case len(names) == 2:
		from = names[0] + " and " + names[1]
	case len(names) > 2:
		from = fmt.Sprintf("%s, %s and %d more", names[0], names[1], len(names)-2)
	}
	note.Title, note.Body = fmt.Sprintf("%d new messages", len(arrived)), "From "+from+"\n"+email
	return note
}
