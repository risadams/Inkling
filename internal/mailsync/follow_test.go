package mailsync

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/gmailtest"
	"github.com/risadams/inkling/internal/mail"
	"github.com/risadams/inkling/internal/store"
)

func (r *rig) follow() *Follow {
	return &Follow{Provider: gmail.New(r.fake, r.limiter), Store: r.store, Now: r.first().Now}
}

// labelsOn reads a kept message's labels.
func labelsOn(t *testing.T, s *store.Store, threadID, id string) []string {
	t.Helper()
	headers, _, err := s.Conversation(t.Context(), threadID)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range headers {
		if h.ID == id {
			return h.Labels
		}
	}
	return nil
}

func TestFollowingKeepsTheStoreAsTheAccountIs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, accounttest.Small)
		r.fake.Hold(4) // the four newest messages haven't arrived yet
		if err := r.first().Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		ctx := t.Context()
		if missing, _ := r.store.Missing(ctx, []string{r.account.Message(0).ID}, false); len(missing) != 1 {
			t.Fatal("mail that hadn't arrived was kept")
		}
		f := r.follow()
		if n, err := f.Once(ctx); err != nil || n != 0 {
			t.Fatalf("nothing changed, and Once found %d (%v)", n, err)
		}

		// Three arrive; one of them is deleted again at once. A kept message is read and
		// starred, and another deleted.
		// Of the three that arrive (the 4th, 3rd and 2nd newest), the 2nd newest is spam,
		// which isn't kept, and the 4th is deleted again at once.
		r.fake.Arrive(3)
		arrived, spam, gone := r.account.Message(2), r.account.Message(1), r.account.Message(3)
		if !spam.Has("SPAM") || arrived.Has("SPAM") || arrived.Has("TRASH") {
			t.Fatalf("the account isn't as this test expects: %v, %v", spam.Labels, arrived.Labels)
		}
		r.fake.Delete(gone.ID)
		var read, deleted string
		var readThread string
		for m := range r.account.Messages() {
			if m.Time.Before(r.account.Message(4).Time) && m.Has("INBOX") && !m.Has("SPAM") && !m.Has("TRASH") {
				if read == "" && m.Has("UNREAD") {
					read, readThread = m.ID, m.ThreadID
				} else if deleted == "" && m.ID != read {
					deleted = m.ID
				}
			}
		}
		r.fake.Relabel(read, []string{"STARRED"}, []string{"UNREAD"})
		r.fake.Delete(deleted)

		n, err := f.Once(ctx)
		if err != nil || n == 0 {
			t.Fatalf("%d changes (%v)", n, err)
		}
		if missing, _ := r.store.Missing(ctx, []string{arrived.ID}, true); len(missing) != 0 {
			t.Error("new mail wasn't kept with its body")
		}
		if missing, _ := r.store.Missing(ctx, []string{spam.ID}, false); len(missing) != 1 {
			t.Error("new spam was kept")
		}
		if missing, _ := r.store.Missing(ctx, []string{gone.ID, deleted}, false); len(missing) != 2 {
			t.Errorf("of two deleted messages, %d are still kept", 2-len(missing))
		}
		if on := labelsOn(t, r.store, readThread, read); slices.Contains(on, "UNREAD") || !slices.Contains(on, "STARRED") {
			t.Errorf("the message read and starred carries %v", on)
		}
		if n, err := f.Once(ctx); err != nil || n != 0 {
			t.Errorf("asked again, %d changes (%v)", n, err)
		}
	})
}

// Mail that changes while the first sync runs is caught afterwards: the position is taken
// before anything is listed.
func TestChangesDuringTheFirstSyncAreCaught(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, accounttest.Small)
		r.fake.Hold(2)
		first := r.first()
		arrivedOnce := false
		first.Progress = func(p Progress) {
			if p.Stage == Listed && !arrivedOnce {
				arrivedOnce = true
				r.fake.Arrive(2)
			}
		}
		if err := first.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		if _, err := r.follow().Once(t.Context()); err != nil {
			t.Fatal(err)
		}
		// The newest is in the inbox; the one before it is spam, and isn't kept.
		if missing, _ := r.store.Missing(t.Context(), []string{r.account.Message(0).ID}, false); len(missing) != 0 {
			t.Error("the message that arrived during the first sync isn't kept")
		}
	})
}

func TestFollowingNeedsABeginning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, accounttest.Small)
		if _, err := r.follow().Once(t.Context()); !errors.Is(err, ErrNotBegun) {
			t.Errorf("got %v", err)
		}
		if err := r.first().Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		r.fake.Delete(r.account.Message(0).ID)
		r.fake.Forget()
		if _, err := r.follow().Once(t.Context()); !errors.Is(err, mail.ErrTooOld) {
			t.Errorf("got %v", err)
		}
	})
}

// Labels the user makes in Gmail aren't in its history; they are read again every so often.
func TestLabelsMadeLaterAreReadAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, accounttest.Small)
		if err := r.first().Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		now := accounttest.Now
		f := r.follow()
		f.Now = func() time.Time { return now }
		has := func(name string) bool {
			labels, err := r.store.Labels(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			return slices.ContainsFunc(labels, func(l store.Label) bool { return l.Name == name })
		}
		if _, err := f.Once(t.Context()); err != nil {
			t.Fatal(err)
		}
		if _, err := gmail.New(r.fake, r.limiter).CreateLabel(t.Context(), "Made by a test"); err != nil {
			t.Fatal(err)
		}
		now = now.Add(5 * time.Minute)
		before := r.fake.Units()
		if _, err := f.Once(t.Context()); err != nil {
			t.Fatal(err)
		}
		if has("Made by a test") || r.fake.Units()-before != gmailtest.CostHistory {
			t.Error("the labels were read again within ten minutes")
		}
		now = now.Add(6 * time.Minute)
		if _, err := f.Once(t.Context()); err != nil {
			t.Fatal(err)
		}
		if !has("Made by a test") {
			t.Error("a label made in Gmail wasn't read after ten minutes")
		}
	})
}

// New mail in the inbox, unread, is told of as it is kept; mail sent, drafts, spam and mail
// already read aren't, nor is what the first sync found.
func TestNewMailIsToldOf(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, accounttest.Small)
		const held = 40
		r.fake.Hold(held)
		var told []string
		f := r.follow()
		f.Arrived = func(arrived []store.Header) {
			for _, h := range arrived {
				told = append(told, h.ID)
			}
		}
		if err := r.first().Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Once(t.Context()); err != nil {
			t.Fatal(err)
		}
		if len(told) != 0 {
			t.Fatalf("told of %d before anything arrived", len(told))
		}
		r.fake.Arrive(held)
		if _, err := f.Once(t.Context()); err != nil {
			t.Fatal(err)
		}
		var want []string
		other := 0
		for n := range held {
			m := r.account.Message(n)
			if m.Has("INBOX") && m.Has("UNREAD") && !m.Has("SENT") && !m.Has("DRAFT") && !m.Has("SPAM") && !m.Has("TRASH") {
				want = append(want, m.ID)
			} else {
				other++
			}
		}
		slices.Sort(want)
		slices.Sort(told)
		if len(want) == 0 || other == 0 {
			t.Fatalf("the account isn't as this test needs: %d to tell of, %d not", len(want), other)
		}
		if !slices.Equal(told, want) {
			t.Errorf("told of %d, not the %d unread in the inbox", len(told), len(want))
		}
	})
}

func TestWhatIsNewMail(t *testing.T) {
	for _, c := range []struct {
		labels []string
		news   bool
	}{
		{[]string{"INBOX", "UNREAD"}, true},
		{[]string{"INBOX", "UNREAD", "CATEGORY_UPDATES"}, true},
		{[]string{"INBOX"}, false},
		{[]string{"UNREAD"}, false},
		{[]string{"INBOX", "UNREAD", "SENT"}, false},
		{[]string{"INBOX", "UNREAD", "DRAFT"}, false},
	} {
		if got := NewMail(c.labels); got != c.news {
			t.Errorf("%v: %v", c.labels, got)
		}
	}
}
