package accounts

import "errors"

// The pages of Google's that the setup screen's steps open, for making an OAuth client of
// one's own (ADR 0003): only these, from Inkling's own list, in the user's browser.
var googlePages = map[string]string{
	"project":   "https://console.cloud.google.com/projectcreate",
	"gmail":     "https://console.cloud.google.com/apis/library/gmail.googleapis.com",
	"calendar":  "https://console.cloud.google.com/apis/library/calendar-json.googleapis.com",
	"people":    "https://console.cloud.google.com/apis/library/people.googleapis.com",
	"tasks":     "https://console.cloud.google.com/apis/library/tasks.googleapis.com",
	"branding":  "https://console.cloud.google.com/auth/branding",
	"personal":  "https://console.cloud.google.com/auth/overview/personal",
	"clients":   "https://console.cloud.google.com/auth/clients",
	"audiences": "https://support.google.com/cloud/answer/15549945",
}

// OpenGooglePage opens one of the pages the setup screen's steps name, by its name there.
func (s *Service) OpenGooglePage(name string) error {
	address, ok := googlePages[name]
	if !ok {
		return errors.New("there is no such page in Inkling's steps")
	}
	if s.o.Open == nil {
		return errors.New("accounts: there is no browser to open")
	}
	return s.o.Open(address)
}
