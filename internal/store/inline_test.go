package store

import (
	"bytes"
	"context"
	"slices"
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
	if _, err := s.DB().Exec(`ALTER TABLE bodies DROP COLUMN smime; ALTER TABLE bodies DROP COLUMN sealed; ALTER TABLE bodies DROP COLUMN pgp; ALTER TABLE messages DROP COLUMN unsubscribe; ALTER TABLE messages DROP COLUMN auth; ALTER TABLE bodies DROP COLUMN invitation; DROP TABLE events; DROP TABLE calendars; DROP TABLE calendar_kept; ALTER TABLE messages DROP COLUMN reply_to; DROP TABLE inline; ALTER TABLE bodies DROP COLUMN parts_known; PRAGMA user_version = 2`); err != nil {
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

// A body fetched whole brings its message's attachments, which a header in metadata form
// doesn't list; one that doesn't say leaves them as they were.
func TestAttachmentsComeWithTheBody(t *testing.T) {
	ctx := context.Background()
	s := openFor(t, t.TempDir(), "1", keychain.NewMemory(), Adiantum)
	if err := s.PutHeaders(ctx, []Header{{ID: "m", ThreadID: "t"}}); err != nil {
		t.Fatal(err)
	}
	files := []Attachment{{Name: "plan.pdf", Type: "application/pdf", Size: 2000}}
	if err := s.PutBodies(ctx, []Body{{ID: "m", Text: "see attached", Attachments: files}}); err != nil {
		t.Fatal(err)
	}
	attached := func() []Attachment {
		headers, _, err := s.Conversation(ctx, "t")
		if err != nil || len(headers) != 1 {
			t.Fatalf("%+v, %v", headers, err)
		}
		return headers[0].Attachments
	}
	if got := attached(); !slices.Equal(got, files) {
		t.Errorf("attachments %+v", got)
	}
	if err := s.PutBodies(ctx, []Body{{ID: "m", Text: "again"}}); err != nil {
		t.Fatal(err)
	}
	if got := attached(); !slices.Equal(got, files) {
		t.Errorf("after a body that doesn't say: %+v", got)
	}
}

// Bodies kept before attachments were recorded with them are fetched again when opened.
func TestABodyFromVersionFourSaysItsPartsArentKnown(t *testing.T) {
	ctx := context.Background()
	folder, keys := t.TempDir(), keychain.NewMemory()
	s := openFor(t, folder, "1", keys, Adiantum)
	if err := s.PutHeaders(ctx, []Header{{ID: "m", ThreadID: "t"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.PutBodies(ctx, []Body{{ID: "m", HTML: "<p>kept</p>"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`ALTER TABLE bodies DROP COLUMN smime; ALTER TABLE bodies DROP COLUMN sealed; ALTER TABLE bodies DROP COLUMN pgp; ALTER TABLE messages DROP COLUMN unsubscribe; ALTER TABLE messages DROP COLUMN auth; ALTER TABLE bodies DROP COLUMN invitation; DROP TABLE events; DROP TABLE calendars; DROP TABLE calendar_kept; PRAGMA user_version = 4`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	s = openFor(t, folder, "1", keys, Adiantum)
	_, bodies, err := s.Conversation(ctx, "t")
	if err != nil || len(bodies) != 1 || bodies[0] == nil || bodies[0].PartsKnown {
		t.Errorf("%+v, %v", bodies, err)
	}
	// Once kept again, they are known.
	if err := s.PutBodies(ctx, []Body{{ID: "m", HTML: "<p>kept</p>", Attachments: []Attachment{}}}); err != nil {
		t.Fatal(err)
	}
	if _, bodies, _ := s.Conversation(ctx, "t"); !bodies[0].PartsKnown {
		t.Error("still not known")
	}
}
