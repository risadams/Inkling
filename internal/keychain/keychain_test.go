package keychain

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/about"
)

// keeps checks what every keychain must do. Each name it uses starts with prefix.
func keeps(t *testing.T, k Keychain, prefix string) {
	t.Helper()
	name := prefix + "secret"
	t.Cleanup(func() { _ = k.Delete(name) })

	if _, err := k.Get(name); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a secret that was never kept gave the error %v, want ErrNotFound", err)
	}
	if err := k.Delete(name); err != nil {
		t.Errorf("forgetting a secret that was never kept gave the error %v, want none", err)
	}

	first := []byte{0, 1, 2, 0xff, 'a', 0, '\n'} // anything at all, zeros included
	if err := k.Set(name, first); err != nil {
		t.Fatal(err)
	}
	first[0] = 9 // the caller's slice is its own
	got, err := k.Get(name)
	if err != nil || !bytes.Equal(got, []byte{0, 1, 2, 0xff, 'a', 0, '\n'}) {
		t.Fatalf("the secret came back as %v with the error %v", got, err)
	}
	got[1] = 9
	if again, _ := k.Get(name); again[1] != 1 {
		t.Error("changing what Get returned changed the secret that is kept")
	}

	second := bytes.Repeat([]byte{7}, Most)
	if err := k.Set(name, second); err != nil {
		t.Fatalf("a secret of %d bytes: %v", Most, err)
	}
	if got, err := k.Get(name); err != nil || !bytes.Equal(got, second) {
		t.Errorf("a secret set again came back with %d bytes and the error %v, want the second one", len(got), err)
	}

	if err := k.Delete(name); err != nil {
		t.Fatal(err)
	}
	if _, err := k.Get(name); !errors.Is(err, ErrNotFound) {
		t.Errorf("a forgotten secret gave the error %v, want ErrNotFound", err)
	}

	for _, bad := range []string{"", "Secret", "a b", "../up", "-dash", "a\\b", "a:b", strings.Repeat("a", 129)} {
		if err := k.Set(bad, first); err == nil {
			_ = k.Delete(bad)
			t.Errorf("the name %q was taken", bad)
		}
		if _, err := k.Get(bad); err == nil || errors.Is(err, ErrNotFound) {
			t.Errorf("asking for the name %q gave the error %v, want one that says the name is wrong", bad, err)
		}
	}
	if err := k.Set(name, nil); err == nil {
		t.Error("an empty secret was taken")
	}
	if err := k.Set(name, make([]byte, Most+1)); err == nil {
		t.Errorf("a secret of %d bytes was taken", Most+1)
	}
	if _, err := k.Get(name); !errors.Is(err, ErrNotFound) {
		t.Errorf("after the refusals, the secret gave the error %v, want ErrNotFound", err)
	}
}

func TestAKeychainInMemoryKeepsSecrets(t *testing.T) {
	keeps(t, NewMemory(), "")
}

func TestTwoKeychainsInMemoryShareNothing(t *testing.T) {
	one, other := NewMemory(), NewMemory()
	if err := one.Set("key", []byte{1}); err != nil {
		t.Fatal(err)
	}
	if _, err := other.Get("key"); !errors.Is(err, ErrNotFound) {
		t.Errorf("one keychain's secret was found in another, with the error %v", err)
	}
}

// The system's keychain is the user's own, so this asks for it only when INKLING_TEST_KEYCHAIN
// is set, as CI sets it. It keeps its secrets apart from Inkling's, under a name of its own,
// and forgets them when it is done.
func TestTheSystemsKeychainKeepsSecrets(t *testing.T) {
	if os.Getenv("INKLING_TEST_KEYCHAIN") == "" {
		t.Skip("set INKLING_TEST_KEYCHAIN=1 to try the system's keychain")
	}
	nonce := make([]byte, 4)
	_, _ = rand.Read(nonce)
	keeps(t, system{service: about.Identifier + ".test"}, fmt.Sprintf("run-%x/", nonce))
}
