package message

import "strings"

// Invitation reads the iCalendar a message carries, and gives the UID of the event it invites
// to: "" unless it is an invitation (METHOD:REQUEST), a reply, a cancellation or an event
// merely published being no invitation to answer.
func Invitation(ics string) string {
	// Long lines are folded: a line that begins with a space or a tab goes on the one before.
	ics = strings.NewReplacer("\r\n ", "", "\r\n\t", "", "\n ", "", "\n\t", "").Replace(ics)
	method, uid, inEvent := "", "", false
	for line := range strings.Lines(ics) {
		line = strings.TrimRight(line, "\r\n")
		name, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		// A property's parameters follow its name, after a semicolon.
		name, _, _ = strings.Cut(name, ";")
		switch strings.ToUpper(name) {
		case "METHOD":
			if !inEvent {
				method = strings.ToUpper(strings.TrimSpace(value))
			}
		case "BEGIN":
			inEvent = inEvent || strings.EqualFold(value, "VEVENT")
		case "UID":
			if inEvent && uid == "" {
				uid = strings.TrimSpace(value)
			}
		}
	}
	if method != "REQUEST" {
		return ""
	}
	return uid
}
