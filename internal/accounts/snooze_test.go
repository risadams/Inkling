package accounts

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/gmail"
	"github.com/risadams/inkling/internal/quota"
)

func TestSnoozingAConversation(t *testing.T) {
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
		var m accounttest.Message
		for each := range account.Messages() {
			if each.Has("INBOX") && !each.Has("SPAM") && !each.Has("TRASH") && accounttest.Now.Sub(each.Time) < 20*24*time.Hour {
				m = each
				break
			}
		}
		labels := func() []string {
			db, _ := s.storeOf(a.Name)
			headers, _, err := db.Conversation(t.Context(), m.ThreadID)
			if err != nil {
				t.Fatal(err)
			}
			var all []string
			for _, h := range headers {
				all = append(all, h.Labels...)
			}
			return all
		}
		inGmail := func() []string {
			headers, _, err := gmail.New(r.google.gmail, quota.Gmail()).Conversation(t.Context(), m.ThreadID)
			if err != nil {
				t.Fatal(err)
			}
			var all []string
			for _, h := range headers {
				all = append(all, h.Labels...)
			}
			return all
		}
		db, _ := s.storeOf(a.Name)
		later := accounttest.Now.Add(3 * time.Hour).Format(time.RFC3339)

		// Not to a time gone by.
		if err := s.Snooze(t.Context(), a.Name, m.ThreadID, accounttest.Now.Add(-time.Minute).Format(time.RFC3339)); err == nil {
			t.Error("snoozed until a time gone by")
		}
		if err := s.Snooze(t.Context(), a.Name, m.ThreadID, later); err != nil {
			t.Fatal(err)
		}
		// Out of the Inbox here at once, and in Gmail, under a Snoozed label Inkling made.
		kept, _ := db.Labels(t.Context())
		snoozed := labelNamed(kept, "Snoozed")
		if snoozed == "" {
			t.Fatal("no Snoozed label")
		}
		if got := labels(); slices.Contains(got, "INBOX") || !slices.Contains(got, snoozed) {
			t.Errorf("labels here %v", got)
		}
		time.Sleep(time.Second)
		if got := inGmail(); slices.Contains(got, "INBOX") || !slices.Contains(got, snoozed) {
			t.Errorf("labels in Gmail %v", got)
		}
		if until, err := s.SnoozedUntil(t.Context(), a.Name, m.ThreadID); err != nil || !sameTime(until, later) {
			t.Errorf("until %q, %v", until, err)
		}

		// Its time not yet come, it stays.
		if err := s.Refresh(a.Name); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if slices.Contains(inGmail(), "INBOX") {
			t.Error("back before its time")
		}

		// Its time come (or missed while Inkling was closed): back in the Inbox, out of
		// Snoozed, its newest message unread, and forgotten.
		if err := db.Snooze(t.Context(), m.ThreadID, accounttest.Now.Add(-time.Minute)); err != nil {
			t.Fatal(err)
		}
		if err := s.Refresh(a.Name); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		for where, got := range map[string][]string{"here": labels(), "in Gmail": inGmail()} {
			if !slices.Contains(got, "INBOX") || slices.Contains(got, snoozed) || !slices.Contains(got, "UNREAD") {
				t.Errorf("labels %s once its time came: %v", where, got)
			}
		}
		if until, _ := s.SnoozedUntil(t.Context(), a.Name, m.ThreadID); until != "" {
			t.Errorf("still snoozed until %s", until)
		}

		// Snoozed again, it reuses the label; brought back by hand, it comes as it is.
		made := len(r.google.gmail.Made())
		if err := s.Snooze(t.Context(), a.Name, m.ThreadID, later); err != nil {
			t.Fatal(err)
		}
		if len(r.google.gmail.Made()) != made {
			t.Error("made another Snoozed label")
		}
		if err := s.Unsnooze(t.Context(), a.Name, m.ThreadID); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if got := inGmail(); !slices.Contains(got, "INBOX") || slices.Contains(got, snoozed) {
			t.Errorf("labels in Gmail brought back: %v", got)
		}
		if until, _ := s.SnoozedUntil(t.Context(), a.Name, m.ThreadID); until != "" {
			t.Errorf("still snoozed until %s", until)
		}

		// One moved out of Snoozed elsewhere is forgotten when its time comes, not moved.
		if err := s.Snooze(t.Context(), a.Name, m.ThreadID, later); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if err := gmail.New(r.google.gmail, quota.Gmail()).ModifyThread(t.Context(), m.ThreadID, []string{"TRASH"}, []string{snoozed}); err != nil {
			t.Fatal(err)
		}
		_ = db.Snooze(t.Context(), m.ThreadID, accounttest.Now.Add(-time.Minute))
		_ = s.Refresh(a.Name)
		time.Sleep(time.Second)
		if got := inGmail(); slices.Contains(got, "INBOX") {
			t.Errorf("a conversation trashed elsewhere came back: %v", got)
		}
		if until, _ := s.SnoozedUntil(t.Context(), a.Name, m.ThreadID); until != "" {
			t.Error("not forgotten")
		}
	})
}

func sameTime(a, b string) bool {
	x, err1 := time.Parse(time.RFC3339, a)
	y, err2 := time.Parse(time.RFC3339, b)
	return err1 == nil && err2 == nil && x.Equal(y)
}
