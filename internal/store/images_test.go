package store

import (
	"testing"

	"github.com/risadams/inkling/internal/keychain"
)

func TestTheSendersWhoseImagesShowAreKept(t *testing.T) {
	s, err := Open(t.TempDir(), "1", keychain.NewMemory(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	ctx := t.Context()
	shows := func(address string) bool {
		t.Helper()
		ok, err := s.ShowsImagesFrom(ctx, address)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if shows("news@example.com") {
		t.Error("a sender's images show before the user said")
	}
	for range 2 { // saying it twice is saying it once
		if err := s.ShowImagesFrom(ctx, " News@Example.com", true); err != nil {
			t.Fatal(err)
		}
	}
	if !shows("news@example.com") || !shows("NEWS@example.COM") {
		t.Error("a sender's images don't show once the user said, whatever the address's case")
	}
	if shows("other@example.com") {
		t.Error("another sender's images show")
	}
	if err := s.ShowImagesFrom(ctx, "news@example.com", false); err != nil {
		t.Fatal(err)
	}
	if shows("news@example.com") {
		t.Error("a sender's images still show once the user said not to")
	}
	if err := s.ShowImagesFrom(ctx, "", true); err != nil {
		t.Fatal(err)
	}
	if shows("") {
		t.Error("no address was taken for a sender")
	}
}
