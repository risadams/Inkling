package accounts

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/accounttest"
)

func TestAMessageOpensWithWarningsAboutItsSender(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.frames = &framer{}
		account := accounttest.New(1, accounttest.Small)
		// Messages received in the inbox, each its own conversation, and one the account sent.
		var received []accounttest.Message
		var sent accounttest.Message
		for n := 0; len(received) < 3 || sent.ID == ""; n++ {
			m := account.Message(n)
			switch {
			case m.Has("SENT") && !m.Has("DRAFT") && sent.ID == "":
				sent = m
			case m.Has("INBOX") && !m.Has("SENT") && !m.Has("SPAM") && !m.Has("TRASH") && len(received) < 3 &&
				!slices.ContainsFunc(received, func(o accounttest.Message) bool { return o.ThreadID == m.ThreadID }):
				received = append(received, m)
			}
		}
		g := r.google.gmail
		g.Authenticate(received[0].ID, "mx.google.com; spf=pass smtp.mailfrom=a@relay.example; dmarc=fail (p=REJECT) header.from=bank.example")
		g.Authenticate(received[1].ID, "mx.google.com; dkim=pass header.i=@x.example; dmarc=pass header.from=x.example")
		// Not Gmail's: not to be trusted, either way.
		g.Authenticate(received[2].ID, "mail.attacker.example; dmarc=fail header.from=x.example")
		g.Authenticate(sent.ID, "mx.google.com; dmarc=fail header.from=x.example")

		s := r.service(t)
		defer s.stop()
		if err := s.SaveClient(oauth.ID, oauth.Secret); err != nil {
			t.Fatal(err)
		}
		a, err := s.SignIn(t.Context(), "")
		if err != nil {
			t.Fatal(err)
		}
		settle(t, s)
		synctest.Wait()
		warningsOf := func(m accounttest.Message) []string {
			t.Helper()
			messages, err := s.Open(t.Context(), a.Name, m.ThreadID)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(messages, func(o Message) bool { return o.ID == m.ID })
			if i < 0 {
				t.Fatalf("%s isn't in its conversation", m.ID)
			}
			return messages[i].Warnings
		}
		if got := warningsOf(received[0]); len(got) == 0 || !strings.Contains(got[0], "Gmail couldn't confirm this message came from") {
			t.Errorf("failing DMARC: warnings %q", got)
		}
		for _, m := range []accounttest.Message{received[1], received[2], sent} {
			for _, w := range warningsOf(m) {
				if strings.Contains(w, "couldn't confirm") {
					t.Errorf("%s warns %q", m.ID, w)
				}
			}
		}
		if got := warningsOf(sent); len(got) != 0 {
			t.Errorf("a message the account sent warns %q", got)
		}
	})
}
