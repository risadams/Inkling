package accounts

import (
	"bytes"
	"net/mail"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/gmailtest"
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

func TestDrafts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		account := accounttest.New(1, accounttest.Small)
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
		ids, err := s.Identities(t.Context(), a.Name)
		if err != nil {
			t.Fatal(err)
		}
		me := store.Address{Name: ids[0].Name, Email: ids[0].Email}
		saved := func() []string {
			var subjects []string
			for _, d := range r.google.gmail.Drafts() {
				m, err := mail.ReadMessage(bytes.NewReader(d.Raw))
				if err != nil {
					t.Fatal(err)
				}
				subjects = append(subjects, m.Header.Get("Subject"))
			}
			return subjects
		}

		// Saved before it goes to anybody, then saved again in place.
		d := compose.Draft{From: me, Subject: "Half written", Text: "So far"}
		if d.DraftID, err = s.SaveDraft(t.Context(), a.Name, d); err != nil || d.DraftID == "" {
			t.Fatalf("saved as %q: %v", d.DraftID, err)
		}
		d.Subject, d.To = "Nearly done", []store.Address{{Email: "friend@example.com"}}
		if again, err := s.SaveDraft(t.Context(), a.Name, d); err != nil || again != d.DraftID {
			t.Fatalf("saved again as %q: %v", again, err)
		}
		if got := saved(); len(got) != 1 || got[0] != "Nearly done" {
			t.Errorf("drafts %v", got)
		}
		if _, err := s.SaveDraft(t.Context(), a.Name, compose.Draft{From: store.Address{Email: "someone-else@example.com"}}); err == nil {
			t.Error("a draft from an address that isn't the account's")
		}

		// Sent as the draft: it leaves Drafts, as it is now.
		d.Text = "Done"
		if err := s.Send(t.Context(), a.Name, d); err != nil {
			t.Fatal(err)
		}
		if got := saved(); len(got) != 0 {
			t.Errorf("drafts after sending %v", got)
		}
		if sent := r.google.gmail.Sent(); len(sent) != 1 || !bytes.Contains(sent[0].Raw, []byte("Done")) {
			t.Errorf("sent %d", len(sent))
		}

		// Discarded.
		other, err := s.SaveDraft(t.Context(), a.Name, compose.Draft{From: me, Subject: "Never mind"})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.DiscardDraft(t.Context(), a.Name, other); err != nil {
			t.Fatal(err)
		}
		if got := saved(); len(got) != 0 {
			t.Errorf("drafts after discarding %v", got)
		}

		// A draft the account already had opens to go on writing.
		var kept accounttest.Message
		for n := 0; ; n++ {
			if kept = account.Message(n); kept.Has("DRAFT") && !kept.Has("TRASH") && accounttest.Now.Sub(kept.Time) < 20*24*time.Hour {
				break
			}
		}
		opened, err := s.EditDraft(t.Context(), a.Name, kept.ThreadID, kept.ID)
		if err != nil {
			t.Fatal(err)
		}
		if opened.DraftID != "draft-"+kept.ID || opened.Subject != kept.Subject || opened.Text == "" {
			t.Errorf("opened %+v", opened)
		}
		// One with files brings them, so saving it again keeps them.
		found := false
		for withFiles := range account.Messages() {
			if !withFiles.Has("DRAFT") || len(withFiles.Attachments) == 0 || withFiles.Has("TRASH") || accounttest.Now.Sub(withFiles.Time) >= 20*24*time.Hour {
				continue
			}
			opened, err := s.EditDraft(t.Context(), a.Name, withFiles.ThreadID, withFiles.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(opened.Files) != len(withFiles.Attachments) || opened.Files[0].Name != withFiles.Attachments[0].Name || opened.Files[0].Size != withFiles.Attachments[0].Size {
				t.Fatalf("opened with %+v, not %+v", opened.Files, withFiles.Attachments)
			}
			files, err := s.attached(opened.Files)
			if err != nil || !bytes.Equal(files[0].Data, gmailtest.FileOf(withFiles, 0)) {
				t.Errorf("its file isn't what Gmail has: %v", err)
			}
			found = true
			break
		}
		if !found {
			t.Error("no draft with files to open")
		}
		var notDraft accounttest.Message
		for n := 0; ; n++ {
			if notDraft = account.Message(n); notDraft.Has("INBOX") && !notDraft.Has("DRAFT") && !notDraft.Has("SPAM") && !notDraft.Has("TRASH") {
				break
			}
		}
		if _, err := s.EditDraft(t.Context(), a.Name, notDraft.ThreadID, notDraft.ID); err == nil {
			t.Error("a message that isn't a draft opened as one")
		}
	})
}

func TestForwarding(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		account := accounttest.New(1, accounttest.Small)
		var m accounttest.Message
		for each := range account.Messages() {
			if len(each.Attachments) > 0 && each.Has("INBOX") && !each.Has("SPAM") && !each.Has("TRASH") && accounttest.Now.Sub(each.Time) < 20*24*time.Hour {
				m = each
				break
			}
		}
		if m.ID == "" {
			t.Fatal("no recent message with a file")
		}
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

		d, err := s.Forward(t.Context(), a.Name, m.ThreadID, m.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(d.Subject, m.Subject) || !strings.Contains(d.Text, "Forwarded message") || d.ThreadID != "" || len(d.To) != 0 {
			t.Errorf("%+v", d)
		}
		if len(d.Files) != len(m.Attachments) || d.Files[0].Name != m.Attachments[0].Name {
			t.Fatalf("files %+v, not %+v", d.Files, m.Attachments)
		}
		// Sent on, its files go with it.
		d.To = []store.Address{{Email: "friend@example.com"}}
		if err := s.Send(t.Context(), a.Name, d); err != nil {
			t.Fatal(err)
		}
		sent := r.google.gmail.Sent()
		if len(sent) != 1 || !bytes.Contains(sent[0].Raw, []byte("Forwarded message")) {
			t.Fatalf("sent %d", len(sent))
		}
		var want []string
		for _, f := range m.Attachments {
			want = append(want, f.Name)
		}
		if names := attachmentNames(t, sent[0].Raw); !slices.Equal(names, want) {
			t.Errorf("sent with %q", names)
		}
		if _, err := s.Forward(t.Context(), a.Name, m.ThreadID, "no-such-message"); err == nil {
			t.Error("forwarded a message that isn't there")
		}
	})
}

func TestQuotingWhatAnHTMLMessageSays(t *testing.T) {
	if got := quotable(&store.Body{HTML: "<p>Only <b>HTML</b></p>"}); got != "Only HTML" {
		t.Errorf("%q", got)
	}
	if got := quotable(&store.Body{Text: "plain", HTML: "<p>rich</p>"}); got != "plain" {
		t.Errorf("%q", got)
	}
	if got := quotable(nil); got != "" {
		t.Errorf("%q", got)
	}
}

func TestARichDraftOpensAsRichText(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		account := accounttest.New(1, accounttest.Small)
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
		// A recent draft written in HTML.
		var kept accounttest.Message
		found := false
		for n := 0; n < 5000 && !found; n++ {
			kept = account.Message(n)
			found = kept.Has("DRAFT") && !kept.Has("TRASH") && accounttest.Now.Sub(kept.Time) < 20*24*time.Hour && account.Body(n).HTML != ""
		}
		if !found {
			t.Skip("the generator wrote no recent draft in HTML")
		}
		opened, err := s.EditDraft(t.Context(), a.Name, kept.ThreadID, kept.ID)
		if err != nil {
			t.Fatal(err)
		}
		if opened.HTML == "" || opened.HTML != compose.Plain(opened.HTML) {
			t.Errorf("opened as %.80q, which isn't plain HTML", opened.HTML)
		}
	})
}

func TestPastingIsCleaned(t *testing.T) {
	s := &Service{}
	got := s.CleanPaste(`<html><head><style>p{color:red}</style></head><body><p style="x" onclick="steal()">Hi <img src="https://tracker.example/p.gif"><a href="javascript:x()">there</a> <b>you</b></p><script>bad()</script></body></html>`)
	if got != compose.Plain(got) || strings.Contains(got, "img") || strings.Contains(got, "javascript") || strings.Contains(got, "steal") || !strings.Contains(got, "<strong>you</strong>") {
		t.Errorf("pasted as %q", got)
	}
}
