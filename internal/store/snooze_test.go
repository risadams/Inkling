package store

import (
	"slices"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/keychain"
)

func TestSnoozedConversations(t *testing.T) {
	s := openFor(t, t.TempDir(), "1", keychain.NewMemory(), Adiantum)
	ctx := t.Context()
	at := time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC)
	if _, some, err := s.NextSnooze(ctx); err != nil || some {
		t.Fatalf("snoozed before anything was: %v %v", some, err)
	}
	for thread, h := range map[string]int{"t1": 3, "t2": 1, "t3": 48} {
		if err := s.Snooze(ctx, thread, at.Add(time.Duration(h)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	// Snoozed again, a conversation keeps only its new time.
	if err := s.Snooze(ctx, "t1", at.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if until, ok, _ := s.SnoozedUntil(ctx, "t1"); !ok || !until.Equal(at.Add(2*time.Hour)) {
		t.Errorf("t1 until %v %v", until, ok)
	}
	if next, ok, _ := s.NextSnooze(ctx); !ok || !next.Equal(at.Add(time.Hour)) {
		t.Errorf("next %v %v", next, ok)
	}
	if due, _ := s.DueSnoozes(ctx, at.Add(2*time.Hour)); !slices.Equal(due, []string{"t2", "t1"}) {
		t.Errorf("due %v", due)
	}
	if err := s.Unsnooze(ctx, "t2"); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := s.SnoozedUntil(ctx, "t2"); ok {
		t.Error("t2 still snoozed")
	}
	if due, _ := s.DueSnoozes(ctx, at); len(due) != 0 {
		t.Errorf("due before its time: %v", due)
	}
}
