package people

import (
	"strings"
	"unicode/utf8"
)

// VCard writes a contact as a vCard 3.0 file (RFC 2426), for another address book to add,
// from what was read: no photo, as none is fetched (ADR 0008).
func VCard(c Contact) string {
	var b strings.Builder
	line := func(s string) {
		// Lines longer than 75 bytes are folded, each fold starting with a space, and never
		// inside a character.
		for len(s) > 75 {
			cut := 75
			for cut > 0 && !utf8.RuneStart(s[cut]) {
				cut--
			}
			b.WriteString(s[:cut] + "\r\n")
			s = " " + s[cut:]
		}
		b.WriteString(s + "\r\n")
	}
	name := strings.TrimSpace(c.Name)
	if name == "" && len(c.Emails) > 0 {
		name = c.Emails[0]
	}
	given, family := name, ""
	if i := strings.LastIndex(name, " "); i > 0 && !strings.Contains(name, "@") {
		given, family = name[:i], name[i+1:]
	}
	line("BEGIN:VCARD")
	line("VERSION:3.0")
	line("FN:" + escape(name))
	line("N:" + escape(family) + ";" + escape(given) + ";;;")
	for _, e := range c.Emails {
		line("EMAIL;TYPE=INTERNET:" + escape(e))
	}
	for _, p := range c.Phones {
		line("TEL:" + escape(p))
	}
	if c.Company != "" {
		line("ORG:" + escape(c.Company))
	}
	if c.Title != "" {
		line("TITLE:" + escape(c.Title))
	}
	if strings.TrimSpace(c.Notes) != "" {
		line("NOTE:" + escape(c.Notes))
	}
	line("END:VCARD")
	return b.String()
}

// escape is a value as a vCard carries it: backslashes, commas, semicolons and line breaks
// escaped.
func escape(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.NewReplacer(`\`, `\\`, ",", `\,`, ";", `\;`, "\n", `\n`, "\r", `\n`).Replace(s)
}
