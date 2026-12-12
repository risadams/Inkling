package accounts

import (
	"slices"
	"testing"
	"testing/synctest"

	"github.com/risadams/inkling/internal/accounttest"
)

func TestEachViewKeepsItsOwnConversationShown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
		frames := &framer{}
		r.frames = frames
		account := accounttest.New(1, accounttest.Small)
		var threads []string
		for n := 0; len(threads) < 3; n++ {
			if m := account.Message(n); m.Has("INBOX") && !slices.Contains(threads, m.ThreadID) {
				threads = append(threads, m.ThreadID)
			}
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
		synctest.Wait()
		framesOf := func(messages []Message) []string {
			var all []string
			for _, m := range messages {
				if m.Frame != "" {
					all = append(all, m.Frame)
				}
			}
			return all
		}
		shown := func(addresses []string) bool {
			docs := frames.shown()
			for _, a := range addresses {
				if _, ok := docs[a]; !ok {
					return false
				}
			}
			return len(addresses) > 0
		}

		inWindow, err := s.OpenIn(t.Context(), a.Name, threads[0], "window-1")
		if err != nil {
			t.Fatal(err)
		}
		first, err := s.Open(t.Context(), a.Name, threads[1])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Open(t.Context(), a.Name, threads[2]); err != nil {
			t.Fatal(err)
		}
		// The main view moved on: its first conversation's frames are gone, the window's stay.
		if shown(framesOf(first)) {
			t.Error("the main view's earlier conversation is still shown")
		}
		if !shown(framesOf(inWindow)) {
			t.Fatal("opening in the main view closed the window's conversation")
		}
		s.CloseView("window-1")
		if shown(framesOf(inWindow)) {
			t.Error("the window closed, and its conversation is still shown")
		}
	})
}
