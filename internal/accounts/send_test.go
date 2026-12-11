package accounts

import (
	"bytes"
	"net/mail"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/store"
)

func TestSendingAndReplying(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		account := accounttest.New(1, accounttest.Small)
		var original, listed accounttest.Message
		for n := 0; listed.ID == ""; n++ {
			m := account.Message(n)
			if !m.Has("INBOX") || m.Has("SPAM") || m.Has("TRASH") || m.Has("SENT") {
				continue
			}
			if original.ID == "" {
				original = m
			} else if m.ThreadID != original.ThreadID {
				listed = m
			}
		}
		r.google.gmail.ReplyTo(listed.ID, `"The list" <list@example.org>`)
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
		r.google.gmail.Unverified("pending@example.com")

		ids, err := s.Identities(t.Context(), a.Name)
		if err != nil || len(ids) == 0 || !ids[0].Default {
			t.Fatalf("identities %+v, %v", ids, err)
		}
		me := store.Address{Name: ids[0].Name, Email: ids[0].Email}
		sent := func(n int) *mail.Message {
			t.Helper()
			all := r.google.gmail.Sent()
			if len(all) != n {
				t.Fatalf("%d sent, not %d", len(all), n)
			}
			m, err := mail.ReadMessage(bytes.NewReader(all[n-1].Raw))
			if err != nil {
				t.Fatal(err)
			}
			return m
		}

		// A new message.
		if err := s.Send(t.Context(), a.Name, compose.Draft{From: me, To: []store.Address{{Email: "friend@example.com"}}, Subject: "Hello", Text: "Hi there"}); err != nil {
			t.Fatal(err)
		}
		if m := sent(1); m.Header.Get("To") != "<friend@example.com>" || m.Header.Get("Subject") != "Hello" {
			t.Errorf("sent %v", m.Header)
		}

		// Not from an address the account sends as, nor one Gmail hasn't verified.
		for _, id := range ids {
			if id.Email == "pending@example.com" {
				t.Error("an unverified address is offered")
			}
		}
		if err := s.Send(t.Context(), a.Name, compose.Draft{From: store.Address{Email: "pending@example.com"}, To: []store.Address{{Email: "friend@example.com"}}}); err == nil {
			t.Error("sent from an unverified address")
		}
		if err := s.Send(t.Context(), a.Name, compose.Draft{From: store.Address{Email: "someone-else@example.com"}, To: []store.Address{{Email: "friend@example.com"}}}); err == nil {
			t.Error("sent from an address that isn't the account's")
		}
		sent(1)

		// A reply, in its conversation.
		d, err := s.Reply(t.Context(), a.Name, original.ThreadID, original.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		// A message that asks for replies elsewhere.
		if l, err := s.Reply(t.Context(), a.Name, listed.ThreadID, listed.ID, false); err != nil || len(l.To) != 1 || l.To[0].Email != "list@example.org" {
			t.Errorf("a reply to a list goes to %+v (%v)", l.To, err)
		}
		if len(d.To) != 1 || !strings.EqualFold(d.To[0].Email, original.From.Email) || d.ThreadID != original.ThreadID || d.InReplyTo == "" {
			t.Errorf("reply %+v", d)
		}
		if !strings.EqualFold(d.From.Email, me.Email) && !strings.Contains(strings.ToLower(original.To[0].Email), strings.ToLower(d.From.Email)) {
			t.Errorf("from %v", d.From)
		}
		d.Text = "Thanks!" + d.Text
		if err := s.Send(t.Context(), a.Name, d); err != nil {
			t.Fatal(err)
		}
		m := sent(2)
		if r.google.gmail.Sent()[1].ThreadID != original.ThreadID || m.Header.Get("In-Reply-To") != d.InReplyTo {
			t.Errorf("the reply isn't in its conversation: %v", m.Header)
		}
		if _, err := s.Reply(t.Context(), a.Name, original.ThreadID, "no-such-message", false); err == nil {
			t.Error("a reply to a message that isn't there")
		}
	})
}
