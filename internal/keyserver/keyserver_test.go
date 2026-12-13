package keyserver

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.EscapedPath())
		switch r.URL.Path {
		case "/vks/v1/by-email/ben+mail@example.test":
			_, _ = w.Write([]byte("-----BEGIN PGP PUBLIC KEY BLOCK-----\nnot a real key\n"))
		case "/vks/v1/by-email/huge@example.test":
			_, _ = w.Write([]byte(strings.Repeat("x", most+1)))
		case "/vks/v1/by-email/broken@example.test":
			http.Error(w, "down", http.StatusServiceUnavailable)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	base := server.URL + "/vks/v1/by-email/"

	got, err := Find(t.Context(), server.Client(), base, " ben+mail@example.test ")
	if err != nil || !strings.HasPrefix(string(got), "-----BEGIN PGP PUBLIC KEY BLOCK-----") {
		t.Fatalf("found %q, %v", got, err)
	}
	if _, err := Find(t.Context(), server.Client(), base, "nobody@example.test"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an address with no key: %v", err)
	}
	if _, err := Find(t.Context(), server.Client(), base, "broken@example.test"); err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("a server that is down: %v", err)
	}
	if _, err := Find(t.Context(), server.Client(), base, "huge@example.test"); err == nil {
		t.Error("an answer too large to be a key was taken")
	}
	n := len(asked)
	for _, bad := range []string{"", "no-at-sign", "a@b/../../x", "a b@example.test"} {
		if _, err := Find(t.Context(), server.Client(), base, bad); err == nil {
			t.Errorf("%q was asked for", bad)
		}
	}
	if len(asked) != n {
		t.Errorf("addresses that aren't were sent: %v", asked[n:])
	}
}
