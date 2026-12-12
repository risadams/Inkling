package accounts

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/store"
)

func TestSendingLater(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newRig(t)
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
		message := func(subject string) compose.Draft {
			return compose.Draft{From: me, To: []store.Address{{Email: "sam@example.org"}}, Subject: subject, Text: "Hello"}
		}
		inAnHour := accounttest.Now.Add(time.Hour).Format(time.RFC3339)
		db, _ := s.storeOf(a.Name)
		waiting := func() []store.Scheduled {
			list, err := s.Scheduled(t.Context(), a.Name)
			if err != nil {
				t.Fatal(err)
			}
			return list
		}
		turn := func() {
			if err := s.Refresh(a.Name); err != nil {
				t.Fatal(err)
			}
			time.Sleep(time.Second)
		}

		// Not to nobody, nor at a time gone by.
		if err := s.SendLater(t.Context(), a.Name, compose.Draft{From: me, Subject: "Nobody"}, inAnHour); err == nil {
			t.Error("scheduled a message to nobody")
		}
		if err := s.SendLater(t.Context(), a.Name, message("Too late"), accounttest.Now.Add(-time.Minute).Format(time.RFC3339)); err == nil {
			t.Error("scheduled a message for a time gone by")
		}

		// It waits in Drafts until its time; then it goes, and is forgotten.
		if err := s.SendLater(t.Context(), a.Name, message("On time"), inAnHour); err != nil {
			t.Fatal(err)
		}
		list := waiting()
		if len(list) != 1 || list[0].Subject != "On time" || list[0].Missed || len(r.google.gmail.Drafts()) != 1 {
			t.Fatalf("waiting %+v, %d drafts", list, len(r.google.gmail.Drafts()))
		}
		turn()
		if len(r.google.gmail.Sent()) != 0 {
			t.Fatal("sent before its time")
		}
		_ = db.Schedule(t.Context(), list[0].DraftID, accounttest.Now.Add(-time.Minute), "On time")
		turn()
		if len(r.google.gmail.Sent()) != 1 || len(waiting()) != 0 {
			t.Fatalf("%d sent once its time came, %d waiting", len(r.google.gmail.Sent()), len(waiting()))
		}

		// Its time long gone, as when Inkling was closed: it doesn't go on its own, but asks.
		if err := s.SendLater(t.Context(), a.Name, message("Missed"), inAnHour); err != nil {
			t.Fatal(err)
		}
		missed := waiting()[0].DraftID
		_ = db.Schedule(t.Context(), missed, accounttest.Now.Add(-time.Hour), "Missed")
		turn()
		if len(r.google.gmail.Sent()) != 1 {
			t.Fatal("sent a message long past its time on its own")
		}
		if list := waiting(); len(list) != 1 || !list[0].Missed {
			t.Fatalf("waiting %+v", list)
		}
		turn()
		if err := s.SendNow(t.Context(), a.Name, missed); err != nil {
			t.Fatal(err)
		}
		if len(r.google.gmail.Sent()) != 2 || len(waiting()) != 0 {
			t.Errorf("%d sent when asked, %d waiting", len(r.google.gmail.Sent()), len(waiting()))
		}

		// Not sent after all: it stays in Drafts. One deleted elsewhere is forgotten.
		if err := s.SendLater(t.Context(), a.Name, message("Kept"), inAnHour); err != nil {
			t.Fatal(err)
		}
		drafts := len(r.google.gmail.Drafts())
		if err := s.DontSend(t.Context(), a.Name, waiting()[0].DraftID); err != nil {
			t.Fatal(err)
		}
		if len(waiting()) != 0 || len(r.google.gmail.Drafts()) != drafts {
			t.Error("not kept as a draft")
		}
		_ = db.Schedule(t.Context(), "no-such-draft", accounttest.Now.Add(-time.Minute), "Gone")
		turn()
		if len(waiting()) != 0 || len(r.google.gmail.Sent()) != 2 {
			t.Errorf("a draft gone elsewhere: %d waiting, %d sent", len(waiting()), len(r.google.gmail.Sent()))
		}
	})
}
