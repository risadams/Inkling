package accounts

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/gmailtest"
	"github.com/risadams/inkling/internal/quota"
	"github.com/risadams/inkling/internal/store"
)

// Archiving, starring and the bin, each undone, show here at once and reach Gmail; one Gmail
// refuses is put back.
func TestActingOnAConversation(t *testing.T) {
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
		var thread string
		for n := 0; thread == ""; n++ {
			if m := account.Message(n); m.Has("INBOX") && !m.Has("STARRED") && !m.Has("SPAM") && !m.Has("TRASH") {
				thread = m.ThreadID
			}
		}
		// What this store shows, and what Gmail holds, for the conversation.
		here := func() (inInbox, starred bool) {
			list, err := s.Inbox(t.Context(), a.Name, 200)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range list {
				if c.ThreadID == thread {
					return true, c.Starred
				}
			}
			return false, false
		}
		gmailHas := func(label string) bool {
			headers, _, err := gmail.New(r.google.gmail, quota.Gmail()).Conversation(t.Context(), thread)
			if err != nil {
				t.Fatal(err)
			}
			return slices.ContainsFunc(headers, func(h store.Header) bool { return slices.Contains(h.Labels, label) })
		}
		act := func(action string) {
			t.Helper()
			if err := s.Act(t.Context(), a.Name, thread, action); err != nil {
				t.Fatalf("%s: %v", action, err)
			}
		}

		// Read by opening it, then marked unread: here at once, and in Gmail.
		unread := func() bool {
			list, err := s.Inbox(t.Context(), a.Name, 200)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(list, func(c store.Conversation) bool { return c.ThreadID == thread })
			return i >= 0 && list[i].Unread
		}
		if _, err := s.Open(t.Context(), a.Name, thread); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if unread() || gmailHas("UNREAD") {
			t.Fatal("still unread once opened")
		}
		act("unread")
		if !unread() {
			t.Error("not unread here at once")
		}
		time.Sleep(time.Second)
		if !gmailHas("UNREAD") {
			t.Error("not unread in Gmail")
		}
		// And read again without opening it, as a choice of several in the list does.
		act("read")
		if unread() {
			t.Error("still unread here once marked read")
		}
		time.Sleep(time.Second)
		if gmailHas("UNREAD") {
			t.Error("still unread in Gmail")
		}
		act("unread")
		time.Sleep(time.Second)

		act("star")
		if _, starred := here(); !starred {
			t.Error("not starred here at once")
		}
		time.Sleep(time.Second)
		if !gmailHas("STARRED") {
			t.Error("not starred in Gmail")
		}
		act("unstar")
		time.Sleep(time.Second)
		if _, starred := here(); starred || gmailHas("STARRED") {
			t.Error("still starred")
		}

		act("archive")
		if in, _ := here(); in {
			t.Error("still in the inbox here once archived")
		}
		time.Sleep(time.Second)
		if gmailHas("INBOX") {
			t.Error("still in Gmail's inbox once archived")
		}
		act("unarchive")
		time.Sleep(time.Second)
		if in, _ := here(); !in || !gmailHas("INBOX") {
			t.Error("not back in the inbox")
		}

		act("trash")
		if in, _ := here(); in {
			t.Error("still in the inbox here once in the bin")
		}
		time.Sleep(time.Second)
		if !gmailHas("TRASH") {
			t.Error("not in Gmail's bin")
		}
		before := r.google.gmail.Units()
		act("untrash")
		time.Sleep(time.Second)
		// Out of the bin, and back in the inbox: two requests.
		if spent := r.google.gmail.Units() - before; spent != 2*gmailtest.CostModify {
			t.Errorf("taking it out of the bin cost %d units", spent)
		}
		if in, _ := here(); !in || gmailHas("TRASH") || !gmailHas("INBOX") {
			t.Error("not back out of the bin")
		}

		// Following Gmail's history afterwards changes nothing.
		if err := s.Refresh(a.Name); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if in, starred := here(); !in || starred {
			t.Errorf("after following Gmail: in the inbox %v, starred %v", in, starred)
		}

		// Gmail refuses: it is put back, and the account says so.
		r.google.gmail.Forbid("threads/" + thread + "/modify")
		act("archive")
		time.Sleep(time.Second)
		if in, _ := here(); !in {
			t.Error("archived here though Gmail refused")
		}
		if p := s.State().Accounts[0].Problem; !strings.Contains(p, "couldn't archive") {
			t.Errorf("the account says %q", p)
		}
		// Putting back changes only what was changed: in a conversation where only some
		// messages are in the inbox, a refused unarchive leaves those in it.
		var mixed string
		threads := threadsOf(account)
		for _, c := range slices.Sorted(maps.Keys(threads)) {
			ns := threads[c]
			in := 0
			for _, n := range ns {
				if account.Message(n).Has("INBOX") {
					in++
				}
			}
			if in > 0 && in < len(ns) && !slices.ContainsFunc(ns, func(n int) bool { m := account.Message(n); return m.Has("SPAM") || m.Has("TRASH") }) {
				mixed = c
				break
			}
		}
		if mixed == "" {
			t.Fatal("no conversation is partly in the inbox")
		}
		r.google.gmail.Forbid("threads/" + mixed + "/modify")
		thread = mixed
		act("unarchive")
		time.Sleep(time.Second)
		if in, _ := here(); !in {
			t.Error("a refused unarchive took the conversation out of the inbox")
		}

		if err := s.Act(t.Context(), a.Name, thread, "delete forever"); err == nil {
			t.Error("an unknown action was done")
		}
	})
}

// threadsOf lists a generated account's conversations by their messages, among those Gmail
// still has.
func threadsOf(a *accounttest.Account) map[string][]int {
	threads := map[string][]int{}
	n := 0
	for m := range a.Messages() {
		threads[m.ThreadID] = append(threads[m.ThreadID], n)
		n++
	}
	return threads
}

func TestLabellingAConversation(t *testing.T) {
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
		var label string
		for _, l := range account.Labels {
			if !l.System {
				label = l.ID
				break
			}
		}
		var m accounttest.Message
		for each := range account.Messages() {
			if each.Has("INBOX") && !each.Has(label) && !each.Has("SPAM") && !each.Has("TRASH") && accounttest.Now.Sub(each.Time) < 20*24*time.Hour {
				m = each
				break
			}
		}
		here := func() bool {
			opened, err := s.Open(t.Context(), a.Name, m.ThreadID)
			if err != nil {
				t.Fatal(err)
			}
			return slices.ContainsFunc(opened, func(o Message) bool { return slices.Contains(o.Labels, label) })
		}
		inGmail := func() bool {
			headers, _, err := gmail.New(r.google.gmail, quota.Gmail()).Conversation(t.Context(), m.ThreadID)
			if err != nil {
				t.Fatal(err)
			}
			return slices.ContainsFunc(headers, func(h store.Header) bool { return slices.Contains(h.Labels, label) })
		}
		if here() {
			t.Fatal("labelled already")
		}
		if err := s.Label(t.Context(), a.Name, m.ThreadID, label, true); err != nil {
			t.Fatal(err)
		}
		if !here() {
			t.Error("not labelled here at once")
		}
		time.Sleep(time.Second)
		if !inGmail() {
			t.Error("not labelled in Gmail")
		}
		in, err := s.List(t.Context(), a.Name, label, "", 1000)
		if err != nil || !slices.ContainsFunc(in.Conversations, func(c store.Conversation) bool { return c.ThreadID == m.ThreadID }) {
			t.Errorf("not in the label's folder: %v", err)
		}
		if err := s.Label(t.Context(), a.Name, m.ThreadID, label, false); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if here() || inGmail() {
			t.Error("still labelled")
		}
		// Gmail's own aren't labels to put on this way, nor are ones that don't exist.
		for _, other := range []string{"INBOX", "TRASH", "Label_nothing"} {
			if err := s.Label(t.Context(), a.Name, m.ThreadID, other, true); err == nil {
				t.Errorf("put %s on", other)
			}
		}
	})
}

// Changes made one after another reach Gmail in the order they were made, however fast they
// come: archive and undo it at once, and Gmail ends where the user did (#320).
func TestChangesReachGmailInTheOrderMade(t *testing.T) {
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
		var thread string
		for n := 0; thread == ""; n++ {
			if m := account.Message(n); m.Has("INBOX") && !m.Has("STARRED") && !m.Has("SPAM") && !m.Has("TRASH") {
				thread = m.ThreadID
			}
		}
		gmailHas := func(label string) bool {
			headers, _, err := gmail.New(r.google.gmail, quota.Gmail()).Conversation(t.Context(), thread)
			if err != nil {
				t.Fatal(err)
			}
			return slices.ContainsFunc(headers, func(h store.Header) bool { return slices.Contains(h.Labels, label) })
		}
		// Archived, with Gmail slow to answer, and undone at once: the undo goes after it.
		r.google.gmail.Slow(time.Second)
		for _, action := range []string{"archive", "unarchive"} {
			if err := s.Act(t.Context(), a.Name, thread, action); err != nil {
				t.Fatalf("%s: %v", action, err)
			}
		}
		time.Sleep(time.Minute)
		if !gmailHas("INBOX") {
			t.Error("archived in Gmail, though the archive was undone")
		}
		// Starred and unstarred, the same.
		r.google.gmail.Slow(time.Second)
		for _, action := range []string{"star", "unstar"} {
			if err := s.Act(t.Context(), a.Name, thread, action); err != nil {
				t.Fatalf("%s: %v", action, err)
			}
		}
		time.Sleep(time.Minute)
		if gmailHas("STARRED") {
			t.Error("starred in Gmail, though the star was taken off")
		}
	})
}
