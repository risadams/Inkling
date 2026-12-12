package accounts

import (
	"bytes"
	"context"
	"errors"
	"net/mail"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/accounttest"
)

func TestUnsubscribingAsTheSenderSays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.frames = &framer{}
		account := accounttest.New(1, accounttest.Small)
		var received []accounttest.Message
		for n := 0; len(received) < 3; n++ {
			m := account.Message(n)
			if m.Has("INBOX") && !m.Has("SENT") && !m.Has("SPAM") && !m.Has("TRASH") &&
				!slices.ContainsFunc(received, func(o accounttest.Message) bool { return o.ThreadID == m.ThreadID }) {
				received = append(received, m)
			}
		}
		g := r.google.gmail
		g.ListUnsubscribe(received[0].ID, "<mailto:leave@list.example?subject=Stop%20please>, <https://list.example/u/1>", "List-Unsubscribe=One-Click")
		g.ListUnsubscribe(received[1].ID, "<https://list.example/u/2>", "")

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
		offered := func(m accounttest.Message) *Unsubscribing {
			t.Helper()
			messages, err := s.Open(t.Context(), a.Name, m.ThreadID)
			if err != nil {
				t.Fatal(err)
			}
			return messages[slices.IndexFunc(messages, func(o Message) bool { return o.ID == m.ID })].Unsubscribe
		}

		// By email first, when there is an address: sent from the account, as it asks.
		if got := offered(received[0]); got == nil || *got != (Unsubscribing{By: "mail", To: "leave@list.example"}) {
			t.Fatalf("offered %+v", got)
		}
		by, err := s.Unsubscribe(t.Context(), a.Name, received[0].ThreadID, received[0].ID)
		if err != nil || by != "mail" {
			t.Fatalf("Unsubscribe = %q, %v", by, err)
		}
		sent := g.Sent()
		if len(sent) != 1 {
			t.Fatalf("%d sent, want 1", len(sent))
		}
		m, err := mail.ReadMessage(bytes.NewReader(sent[0].Raw))
		if err != nil {
			t.Fatal(err)
		}
		if m.Header.Get("To") != "<leave@list.example>" && m.Header.Get("To") != "leave@list.example" {
			t.Errorf("sent to %q", m.Header.Get("To"))
		}
		if m.Header.Get("Subject") != "Stop please" {
			t.Errorf("subject %q", m.Header.Get("Subject"))
		}
		if len(r.opened) != 0 {
			t.Errorf("opened %v in the browser as well", r.opened)
		}

		// A page only: opened in the browser, and nothing sent.
		if got := offered(received[1]); got == nil || *got != (Unsubscribing{By: "web", To: "list.example"}) {
			t.Fatalf("offered %+v", got)
		}
		if by, err := s.Unsubscribe(t.Context(), a.Name, received[1].ThreadID, received[1].ID); err != nil || by != "web" {
			t.Fatalf("Unsubscribe = %q, %v", by, err)
		}
		if !slices.Equal(r.opened, []string{"https://list.example/u/2"}) || len(g.Sent()) != 1 {
			t.Errorf("opened %v and sent %d", r.opened, len(g.Sent()))
		}

		// No way given: none offered, and none taken.
		if got := offered(received[2]); got != nil {
			t.Errorf("offered %+v for a message that gives no way", got)
		}
		if _, err := s.Unsubscribe(t.Context(), a.Name, received[2].ThreadID, received[2].ID); err == nil {
			t.Error("unsubscribed from a message that gives no way to")
		}
	})
}

// One click, when the sender offers it over HTTPS and Gmail confirmed the message is theirs:
// a request to the sender's page, and nothing sent or opened. Not confirmed, it isn't offered.
func TestUnsubscribingInOneClick(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.frames = &framer{}
		var asked []string
		refuse := false
		r.oneClick = func(_ context.Context, address string) error {
			asked = append(asked, address)
			if refuse {
				return errors.New("the sender's page answered 400")
			}
			return nil
		}
		account := accounttest.New(1, accounttest.Small)
		var received []accounttest.Message
		for n := 0; len(received) < 2; n++ {
			m := account.Message(n)
			if m.Has("INBOX") && !m.Has("SENT") && !m.Has("SPAM") && !m.Has("TRASH") &&
				!slices.ContainsFunc(received, func(o accounttest.Message) bool { return o.ThreadID == m.ThreadID }) {
				received = append(received, m)
			}
		}
		g := r.google.gmail
		for _, m := range received {
			g.ListUnsubscribe(m.ID, "<mailto:leave@list.example>, <https://list.example/u/1>", "List-Unsubscribe=One-Click")
		}
		g.Authenticate(received[0].ID, "mx.google.com; dkim=pass header.i=@list.example; spf=pass; dmarc=pass")
		g.Authenticate(received[1].ID, "mx.google.com; dkim=fail header.i=@list.example; dmarc=fail")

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
		offered := func(m accounttest.Message) *Unsubscribing {
			t.Helper()
			messages, err := s.Open(t.Context(), a.Name, m.ThreadID)
			if err != nil {
				t.Fatal(err)
			}
			return messages[slices.IndexFunc(messages, func(o Message) bool { return o.ID == m.ID })].Unsubscribe
		}

		if got := offered(received[0]); got == nil || *got != (Unsubscribing{By: "oneclick", To: "list.example"}) {
			t.Fatalf("offered %+v", got)
		}
		by, err := s.Unsubscribe(t.Context(), a.Name, received[0].ThreadID, received[0].ID)
		if err != nil || by != "oneclick" {
			t.Fatalf("Unsubscribe = %q, %v", by, err)
		}
		if !slices.Equal(asked, []string{"https://list.example/u/1"}) || len(g.Sent()) != 0 || len(r.opened) != 0 {
			t.Errorf("asked %v, sent %d, opened %v", asked, len(g.Sent()), r.opened)
		}

		// Turned down, it says so, and nothing else is tried behind the user's back.
		refuse = true
		if _, err := s.Unsubscribe(t.Context(), a.Name, received[0].ThreadID, received[0].ID); err == nil || !strings.Contains(err.Error(), "list.example") {
			t.Errorf("a refusal gave %v", err)
		}
		if len(g.Sent()) != 0 || len(r.opened) != 0 {
			t.Error("fell back to another way unasked")
		}

		// Gmail couldn't confirm the sender: by email instead.
		if got := offered(received[1]); got == nil || got.By != "mail" {
			t.Errorf("offered %+v for a message Gmail couldn't confirm", got)
		}
	})
}
