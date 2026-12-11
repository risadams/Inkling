package mailsync

import (
	"errors"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/gmail"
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
