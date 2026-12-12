package senders_test

import (
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/senders"
	"github.com/risadams/inkling/internal/store"
)

func TestASenderWhoIsWhoTheySeemHasNoWarning(t *testing.T) {
	writesTo := []string{"bank.example", "shop.example"}
	for _, from := range []store.Address{
		{Name: "Bank", Email: "alerts@bank.example"},
		{Name: "alerts@bank.example", Email: "Alerts@Bank.example"},
		{Name: "Someone new", Email: "hello@elsewhere.example"},
		{Name: "", Email: "news@mail.shop.example"},
	} {
		if got := senders.Check(from, store.AuthPass, writesTo); len(got) != 0 {
			t.Errorf("Check(%+v) = %q", from, got)
		}
	}
	if got := senders.Check(store.Address{Email: "a@b.example"}, "", nil); len(got) != 0 {
		t.Errorf("a message Gmail said nothing of warns: %q", got)
	}
}

func TestASenderWhoMayNotBeWhoTheySeemIsWarnedOf(t *testing.T) {
	writesTo := []string{"paypal.example", "harbourbank.example", "lighthouse.example"}
	for _, c := range []struct {
		from store.Address
		auth string
		want []string // a word from each warning, in order
	}{
		{store.Address{Name: "Bank", Email: "alerts@harbourbank.example"}, store.AuthFail, []string{"couldn't confirm this message came from harbourbank.example"}},
		{store.Address{Name: "service@paypal.example", Email: "x@mailer.example"}, store.AuthPass, []string{"shows the address service@paypal.example, but the message came from x@mailer.example"}},
		{store.Address{Name: "Pay", Email: "help@paypa1.example"}, store.AuthPass, []string{"paypa1.example looks like paypal.example"}},
		{store.Address{Name: "Bank", Email: "help@harbourbamk.example"}, "", []string{"looks like harbourbank.example"}},
		{store.Address{Name: "Bank", Email: "help@harbuorbank.example"}, "", []string{"looks like harbourbank.example"}},
		{store.Address{Name: "Light", Email: "a@lighthouses.example"}, "", []string{"looks like lighthouse.example"}},
		{store.Address{Name: "Light", Email: "a@xn--lghthouse-8cb.example"}, "", []string{"letters that can look like others"}},
		{store.Address{Name: "support@harbourbank.example", Email: "a@harbourbamk.example"}, store.AuthFail, []string{"couldn't confirm", "shows the address", "looks like"}},
	} {
		got := senders.Check(c.from, c.auth, writesTo)
		if len(got) != len(c.want) {
			t.Errorf("Check(%+v, %q) = %q, want %d warnings", c.from, c.auth, got, len(c.want))
			continue
		}
		for i, w := range c.want {
			if !strings.Contains(got[i], w) {
				t.Errorf("Check(%+v, %q)[%d] = %q, want it to say %q", c.from, c.auth, i, got[i], w)
			}
		}
	}
}

func TestDomainsThatLookAlike(t *testing.T) {
	alike := [][2]string{{"modern.example", "rnodern.example"}, {"google.example", "goog1e.example"}, {"harbour.example", "harbor.example"}, {"bank.example", "bank.exampel"}}
	unlike := [][2]string{{"ups.example", "usps.example"}, {"a.example", "b.example"}, {"shop.example", "shop.example"}, {"github.example", "gitlab.example"}}
	for _, p := range alike {
		if !senders.LookAlike(p[0], p[1]) || !senders.LookAlike(p[1], p[0]) {
			t.Errorf("%s and %s don't look alike", p[0], p[1])
		}
	}
	for _, p := range unlike {
		if senders.LookAlike(p[0], p[1]) {
			t.Errorf("%s and %s look alike", p[0], p[1])
		}
	}
}
