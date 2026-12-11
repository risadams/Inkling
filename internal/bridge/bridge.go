// Package bridge keeps the bridge between the page and Go for Inkling's own page (ADR 0006).
// Wails answers a call to Go from anything that can reach the app's address, frames included,
// so every call must carry a key that only the main page holds.
//
// Each launch makes a new key. Go hands it to the main page by running script in the window,
// which no frame and no request can intercept, and refuses every request to Wails that doesn't
// carry it.
package bridge

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"

	"github.com/risadams/inkling/internal/frame"
)

// Header is the request header the key travels in.
const Header = "X-Inkling-Key"

// Event is the event the page hears when the key has arrived.
const Event = "inkling:key"

// open are the paths under /wails/ that need no key: the runtime's own scripts, which hold
// nothing, and large events, which Wails parks under a random name that can be taken once, by
// the window it is for, with a request the page doesn't make itself. Every other path under
// /wails/ reaches Go.
var open = []string{"/wails/runtime.js", "/wails/transport.js", "/wails/custom.js"}

const eventPayloads = "/wails/eventpayload/"

// Gate holds one launch's key.
type Gate struct {
	key string
}

// New makes a key for this launch.
func New() *Gate {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // crypto/rand never fails
	return &Gate{key: hex.EncodeToString(b)}
}

// Script is what the window runs to hand the page its key. It is run in the main window each
// time its page loads.
func (g *Gate) Script() string {
	return "globalThis.__inklingKey=" + strconv.Quote(g.key) + ";globalThis.dispatchEvent(new Event(" + strconv.Quote(Event) + "));"
}

// Framing are the headers on everything Go serves but message frames: nothing may show the
// app's page, or anything else of it, in a frame. A message frame that follows a link to the
// app's own address would otherwise show the app's page inside the message.
var Framing = map[string]string{
	"Content-Security-Policy": "frame-ancestors 'none'",
	"X-Frame-Options":         "DENY",
}

// Middleware refuses requests to Wails that don't carry the key, passes every other request on,
// and forbids framing anything but a message.
func (g *Gate) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, frame.Prefix) {
			for k, v := range Framing {
				w.Header().Set(k, v)
			}
		}
		if g.lets(r) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "this request isn't from Inkling's page", http.StatusForbidden)
	})
}

func (g *Gate) lets(r *http.Request) bool {
	path := r.URL.Path
	if !strings.HasPrefix(path, "/wails/") && path != "/wails" {
		return true
	}
	for _, p := range open {
		if path == p {
			return true
		}
	}
	if strings.HasPrefix(path, eventPayloads) && r.Method == http.MethodGet {
		return true
	}
	given := r.Header.Get(Header)
	return len(given) == len(g.key) && subtle.ConstantTimeCompare([]byte(given), []byte(g.key)) == 1
}
