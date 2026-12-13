package accounts

import (
	"strings"
	"testing"
)

func TestOpeningGooglesPages(t *testing.T) {
	r := newRig(t)
	s := r.service(t)
	defer s.stop()
	if err := s.OpenGooglePage("clients"); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenGooglePage("https://example.test/"); err == nil {
		t.Error("an address not on the list was opened")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.opened) != 1 || r.opened[0] != "https://console.cloud.google.com/auth/clients" {
		t.Errorf("opened %v", r.opened)
	}
	for name, address := range googlePages {
		if !strings.HasPrefix(address, "https://console.cloud.google.com/") && !strings.HasPrefix(address, "https://support.google.com/") {
			t.Errorf("%s is %s, not one of Google's", name, address)
		}
	}
}
