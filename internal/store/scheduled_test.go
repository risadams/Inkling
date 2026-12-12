package store

import (
	"testing"
	"time"

	"github.com/risadams/inkling/internal/keychain"
)

func TestMessagesToSendLater(t *testing.T) {
	s := openFor(t, t.TempDir(), "1", keychain.NewMemory(), Adiantum)
	ctx := t.Context()
	at := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	if list, err := s.ScheduledMessages(ctx); err != nil || len(list) != 0 {
		t.Fatalf("waiting before any was: %v %v", list, err)
	}
	_ = s.Schedule(ctx, "d1", at.Add(2*time.Hour), "Later")
	_ = s.Schedule(ctx, "d2", at, "Sooner")
	if err := s.Missed(ctx, "d2"); err != nil {
		t.Fatal(err)
	}
	list, err := s.ScheduledMessages(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("%v %v", list, err)
	}
	if list[0].DraftID != "d2" || !list[0].Missed || !list[0].At.Equal(at) || list[1].Subject != "Later" || list[1].Missed {
		t.Errorf("listed %+v", list)
	}
	// Scheduled again, a missed one waits for its new time.
	_ = s.Schedule(ctx, "d2", at.Add(3*time.Hour), "Sooner")
	_ = s.Unschedule(ctx, "d1")
	if list, _ := s.ScheduledMessages(ctx); len(list) != 1 || list[0].Missed || !list[0].At.Equal(at.Add(3*time.Hour)) {
		t.Errorf("listed %+v", list)
	}
}
