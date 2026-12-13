package store

import (
	"context"
	"slices"
	"testing"

	"github.com/risadams/inkling/internal/accounttest"
	"github.com/risadams/inkling/internal/keychain"
)

func TestTheSyncPositionIsKept(t *testing.T) {
	folder := t.TempDir()
	keys := keychain.NewMemory()
	s := openFor(t, folder, "1", keys, Adiantum)
	ctx := context.Background()
	if got, err := s.SyncedTo(ctx); err != nil || got != "" {
		t.Errorf("a new store is synced to %q (%v)", got, err)
	}
	for _, position := range []string{"12345", "12399"} {
		if err := s.SetSyncedTo(ctx, position); err != nil {
			t.Fatal(err)
		}
	}
	_ = s.Close()
	again := openFor(t, folder, "1", keys, Adiantum)
	if got, _ := again.SyncedTo(ctx); got != "12399" {
		t.Errorf("reopened, synced to %q", got)
	}
	if err := again.SetSyncedTo(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if got, _ := again.SyncedTo(ctx); got != "" {
		t.Errorf("forgotten, synced to %q", got)
	}
}

// A database made before the sync position was kept takes it on when opened.
func TestADatabaseFromVersionOneTakesOnTheSyncPosition(t *testing.T) {
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := openFor(t, folder, "1", keys, Adiantum)
	if err := s.PutHeaders(context.Background(), []Header{{ID: "1", ThreadID: "1", Subject: "kept"}}); err != nil {
		t.Fatal(err)
	}
	// Undo steps 4, 3 and 2.
	if _, err := s.DB().Exec(`ALTER TABLE bodies DROP COLUMN smime; ALTER TABLE bodies DROP COLUMN sealed; ALTER TABLE bodies DROP COLUMN pgp; ALTER TABLE messages DROP COLUMN unsubscribe; ALTER TABLE messages DROP COLUMN auth; ALTER TABLE bodies DROP COLUMN invitation; DROP TABLE events; DROP TABLE calendars; DROP TABLE calendar_kept; ALTER TABLE messages DROP COLUMN reply_to; DROP TABLE inline; ALTER TABLE bodies DROP COLUMN parts_known; DROP TABLE synced; PRAGMA user_version = 1`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	again := openFor(t, folder, "1", keys, Adiantum)
	if again.Fresh {
		t.Error("a version 1 database was begun again")
	}
	if err := again.SetSyncedTo(context.Background(), "5"); err != nil {
		t.Errorf("version 1 brought up to date: %v", err)
	}
	if missing, _ := again.Missing(context.Background(), []string{"1"}, false); len(missing) != 0 {
		t.Error("what version 1 kept is gone")
	}
}

func TestRelabelingAsTheUserDoesInGmail(t *testing.T) {
	account := accounttest.New(1, accounttest.Small)
	s := loaded(t, account)
	ctx := context.Background()
	var read accounttest.Message
	for m := range account.Messages() {
		if m.Has("INBOX") && m.Has("UNREAD") && !m.Has("STARRED") {
			read = m
			break
		}
	}
	if read.ID == "" {
		t.Fatal("the account has no unread message in the inbox")
	}
	before, _ := s.Count(ctx, "INBOX")
	starred, _ := s.Count(ctx, "STARRED")
	err := s.Relabel(ctx, []Relabel{
		{ID: read.ID, Remove: []string{"UNREAD"}},
		{ID: read.ID, Add: []string{"STARRED"}},
		{ID: "not-kept", Add: []string{"STARRED"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.Count(ctx, "INBOX")
	if after.UnreadMessages != before.UnreadMessages-1 || after.Messages != before.Messages {
		t.Errorf("the inbox counted %+v, then %+v", before, after)
	}
	if now, _ := s.Count(ctx, "STARRED"); now.Messages != starred.Messages+1 {
		t.Errorf("starred counted %+v, then %+v", starred, now)
	}
	headers, _, err := s.Conversation(ctx, read.ThreadID)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range headers {
		if h.ID == read.ID && (slices.Contains(h.Labels, "UNREAD") || !slices.Contains(h.Labels, "STARRED")) {
			t.Errorf("the message carries %v", h.Labels)
		}
	}
	// Archived: out of the inbox's list, and its counts.
	if err := s.Relabel(ctx, []Relabel{{ID: read.ID, Remove: []string{"INBOX"}}}); err != nil {
		t.Fatal(err)
	}
	if now, _ := s.Count(ctx, "INBOX"); now.Messages != before.Messages-1 {
		t.Errorf("archived, the inbox counts %+v", now)
	}
	counted(t, s)
}
