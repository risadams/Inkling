package store

import (
	"bytes"
	"context"
	"testing"

	"github.com/risadams/inkling/internal/keychain"
)

func TestInlineImagesAreKeptWithTheirBody(t *testing.T) {
	ctx := context.Background()
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := openFor(t, folder, "1", keys, Adiantum)
	if err := s.PutHeaders(ctx, []Header{{ID: "m", ThreadID: "t", Subject: "pictures"}}); err != nil {
		t.Fatal(err)
	}
	body := Body{ID: "m", HTML: `<img src="cid:logo">`, Inline: []Inline{
		{CID: "logo", Type: "image/png", Attachment: "att-1"},
		{CID: "small", Type: "image/gif", Attachment: "att-2", Data: []byte("GIF89a")},
	}}
	if err := s.PutBodies(ctx, []Body{body}); err != nil {
		t.Fatal(err)
	}
	_, bodies, err := s.Conversation(ctx, "t")
	if err != nil || len(bodies) != 1 || !bodies[0].PartsKnown {
		t.Fatalf("bodies %+v, %v", bodies, err)
	}
	if err := s.KeepInline(ctx, "m", "logo", []byte("PNG")); err != nil {
		t.Fatal(err)
	}
	// Kept again, as a sync might: the bytes fetched stay.
	if err := s.PutBodies(ctx, []Body{body}); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	s = openFor(t, folder, "1", keys, Adiantum)
	list, err := s.InlineOf(ctx, "m")
	if err != nil || len(list) != 2 {
		t.Fatalf("%+v, %v", list, err)
	}
	if list[0].CID != "logo" || !bytes.Equal(list[0].Data, []byte("PNG")) || list[1].Attachment != "att-2" || !bytes.Equal(list[1].Data, []byte("GIF89a")) {
		t.Errorf("kept %+v", list)
	}
	// Gone with their message.
	if err := s.DeleteMessages(ctx, []string{"m"}); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.InlineOf(ctx, "m"); len(list) != 0 {
		t.Errorf("still kept: %+v", list)
	}
}

// A body kept before Inkling recorded inline images says so, so the message can be fetched
// again once to find them.
func TestABodyFromVersionTwoSaysItsPartsArentKnown(t *testing.T) {
	ctx := context.Background()
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := openFor(t, folder, "1", keys, Adiantum)
	if err := s.PutHeaders(ctx, []Header{{ID: "m", ThreadID: "t"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutBodies(ctx, []Body{{ID: "m", HTML: "<p>old</p>"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`ALTER TABLE messages DROP COLUMN reply_to; DROP TABLE inline; ALTER TABLE bodies DROP COLUMN parts_known; PRAGMA user_version = 2`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	s = openFor(t, folder, "1", keys, Adiantum)
	_, bodies, err := s.Conversation(ctx, "t")
	if err != nil || len(bodies) != 1 || bodies[0] == nil {
		t.Fatalf("%+v, %v", bodies, err)
	}
	if bodies[0].PartsKnown || bodies[0].HTML != "<p>old</p>" {
		t.Errorf("an old body reads %+v", bodies[0])
	}
}
