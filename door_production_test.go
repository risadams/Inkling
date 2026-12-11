//go:build production

package main

import (
	"errors"
	"net/http"
	"testing"

	"github.com/risadams/inkling/internal/door"
)

// This runs in a release build only: go test -tags production -run GosOwnClient .
//
// The address is under a name reserved for tests, which no machine answers to, so nothing is
// reached even if the client turns out to be open.
func TestAReleaseBuildShutsGosOwnClient(t *testing.T) {
	for name, client := range map[string]*http.Client{
		"Go's own client":                  http.DefaultClient,
		"a client made with nothing in it": {},
	} {
		resp, err := client.Get("https://outside.test/")
		if err == nil {
			_ = resp.Body.Close()
			t.Fatalf("%s made a request in a release build", name)
		}
		if _, refused := errors.AsType[*door.Refused](err); !refused {
			t.Errorf("%s failed with %v, want the door's refusal: door_production.go should have shut it", name, err)
		}
	}
}
