package imap

import "strings"

// Known is what Inkling knows of a mail provider: its IMAP and SMTP servers, and the page where
// its users make an app password (ADR 0015).
type Known struct {
	Provider string `json:"provider"` // its name, as its users know it
	Host     string `json:"host"`     // its IMAP server, reached on 993
	SMTP     string `json:"smtp"`     // its SMTP server, for sending
	SMTPPort int    `json:"smtpPort"` // 465, or 587 where TLS is started when asked
	Help     string `json:"help"`     // where to make an app password; "" when Inkling knows none
	// Elsewhere says why the address isn't added over IMAP, when it isn't: "" when it is.
	Elsewhere string `json:"elsewhere"`
	// Microsoft says the address is Microsoft's, added with Sign in with Microsoft.
	Microsoft bool `json:"microsoft"`
	// CalDAV is where its calendars are found over CalDAV (ADR 0016): "" when Inkling knows
	// no place, and its domain's records may say.
	CalDAV string `json:"caldav"`
}

// known is the providers Inkling knows, by the domain of their addresses.
var known = map[string]Known{}

func init() {
	add := func(k Known, domains ...string) {
		for _, d := range domains {
			known[d] = k
		}
	}
	add(Known{Provider: "iCloud", Host: "imap.mail.me.com", SMTP: "smtp.mail.me.com", SMTPPort: 587, Help: "https://support.apple.com/en-us/102654", CalDAV: "https://caldav.icloud.com/"}, "icloud.com", "me.com", "mac.com")
	add(Known{Provider: "Fastmail", Host: "imap.fastmail.com", SMTP: "smtp.fastmail.com", SMTPPort: 465, Help: "https://www.fastmail.help/hc/en-us/articles/1500000278342-Server-names-and-ports", CalDAV: "https://caldav.fastmail.com/"}, "fastmail.com", "fastmail.fm")
	add(Known{Provider: "Yahoo", Host: "imap.mail.yahoo.com", SMTP: "smtp.mail.yahoo.com", SMTPPort: 465, Help: "https://help.yahoo.com/kb/SLN4075.html", CalDAV: "https://caldav.calendar.yahoo.com/"}, "yahoo.com", "ymail.com", "rocketmail.com")
	add(Known{Provider: "AOL", Host: "imap.aol.com", SMTP: "smtp.aol.com", SMTPPort: 465}, "aol.com")
	add(Known{Provider: "Google", Elsewhere: "Add a Google account with Sign in with Google: Inkling reads Gmail through Google's own API."}, "gmail.com", "googlemail.com")
	add(Known{Provider: "Microsoft", Microsoft: true, Elsewhere: "Add a Microsoft account with Sign in with Microsoft: its servers take no app passwords."}, "outlook.com", "hotmail.com", "live.com", "msn.com")
}

// Lookup gives what Inkling knows of the provider of an address, if anything.
func Lookup(address string) (Known, bool) {
	at := strings.LastIndexByte(address, '@')
	if at < 0 {
		return Known{}, false
	}
	return ForDomain(address[at+1:])
}

// ForDomain gives what Inkling knows of the provider of a domain's addresses, if anything.
func ForDomain(domain string) (Known, bool) {
	k, ok := known[strings.ToLower(strings.TrimSpace(domain))]
	return k, ok
}
