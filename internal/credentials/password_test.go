package credentials

import (
	"errors"
	"testing"

	"github.com/risadams/inkling/internal/keychain"
)

func TestAnAppPasswordIsKeptAndForgotten(t *testing.T) {
	v := New(keychain.NewMemory())
	if _, err := v.Password("a1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("before it is kept: %v", err)
	}
	if err := v.PutPassword("a1", "fake-app-password"); err != nil {
		t.Fatal(err)
	}
	if got, err := v.Password("a1"); err != nil || got != "fake-app-password" {
		t.Errorf("%q %v", got, err)
	}
	if err := v.DeletePassword("a1"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Password("a1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("after it is forgotten: %v", err)
	}
	if err := v.PutPassword("a1", ""); err == nil {
		t.Error("an empty password kept")
	}
	if err := v.PutPassword("../x", "p"); err == nil {
		t.Error("a password kept under a name no account has")
	}
}
