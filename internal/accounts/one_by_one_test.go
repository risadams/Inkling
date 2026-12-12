package accounts

import (
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// Mail not grouped into conversations: listed a message a row, and acted on a message at a
// time, here and in Gmail, the rest of its conversation left as it was.
func TestActingOnOneMessageOfAConversation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		r.frames = &framer{}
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
		synctest.Wait()

		// A conversation with two messages in the inbox.
		inInbox := map[string][]string{}
		for m := range account.Messages() {
			if m.Has("INBOX") && !m.Has("TRASH") && !m.Has("SPAM") {
				inInbox[m.ThreadID] = append(inInbox[m.ThreadID], m.ID)
			}
		}
		var thread string
		for id, ms := range inInbox {
			if len(ms) >= 2 && (thread == "" || id < thread) {
				thread = id
			}
		}
		if thread == "" {
			t.Fatal("the generated account has no conversation with two messages in the inbox")
		}
		one, other := inInbox[thread][0], inInbox[thread][1]
		listed := func() map[string]bool {
			t.Helper()
			l, err := s.ListMessages(t.Context(), a.Name, "INBOX", "", 1000)
			if err != nil {
				t.Fatal(err)
			}
			rows := map[string]bool{}
			for _, c := range l.Conversations {
				if c.ThreadID == thread {
					rows[c.MessageID] = true
				}
			}
			return rows
		}
		if rows := listed(); !rows[one] || !rows[other] {
			t.Fatalf("the conversation's messages aren't each a row: %v", rows)
		}
		gmailHas := func(id, label string) bool {
			headers, _, err := gmail.New(r.google.gmail, quota.Gmail()).Conversation(t.Context(), thread)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(headers, func(h store.Header) bool { return h.ID == id })
			return i >= 0 && slices.Contains(headers[i].Labels, label)
		}

		// Opened alone, a message is the one shown and marked read.
		for _, id := range []string{one, other} {
			if err := s.ActOnMessage(t.Context(), a.Name, thread, id, "unread"); err != nil {
				t.Fatal(err)
			}
		}
		time.Sleep(time.Second)
		synctest.Wait()
		shown, err := s.OpenMessage(t.Context(), a.Name, thread, one, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(shown) != 1 || shown[0].ID != one || !shown[0].Unread {
			t.Fatalf("opened %+v", shown)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if gmailHas(one, "UNREAD") || !gmailHas(other, "UNREAD") {
			t.Error("opening one message marked the wrong ones read")
		}
		if _, err := s.OpenMessage(t.Context(), a.Name, thread, "nothing", ""); err == nil {
			t.Error("opened a message that isn't in the conversation")
		}
		if err := s.ActOnMessage(t.Context(), a.Name, thread, one, "archive"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if rows := listed(); rows[one] || !rows[other] {
			t.Errorf("archived one message: listed %v", rows)
		}
		if gmailHas(one, "INBOX") || !gmailHas(other, "INBOX") {
			t.Error("Gmail wasn't told of one message alone")
		}
		asked := strings.Join(r.google.gmail.Requests(), "\n")
		if !strings.Contains(asked, "messages/"+one+"/modify") || strings.Contains(asked, "threads/"+thread+"/modify") {
			t.Errorf("asked Gmail:\n%s", asked)
		}

		// The bin, and out of it, a message alone.
		if err := s.ActOnMessage(t.Context(), a.Name, thread, other, "trash"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if !gmailHas(other, "TRASH") || gmailHas(one, "TRASH") {
			t.Error("binned the wrong messages")
		}
		if err := s.ActOnMessage(t.Context(), a.Name, thread, other, "untrash"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if gmailHas(other, "TRASH") || !gmailHas(other, "INBOX") || !listed()[other] {
			t.Error("not out of the bin and back in the inbox")
		}

		if err := s.ActOnMessage(t.Context(), a.Name, thread, "nothing", "archive"); err == nil {
			t.Error("acted on a message that isn't in the conversation")
		}
		if err := s.ActOnMessage(t.Context(), a.Name, thread, "", "archive"); err == nil {
			t.Error("acted on no message")
		}
	})
}
