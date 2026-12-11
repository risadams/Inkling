package bridge

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/frame"
)

func serve(g *Gate, method, path string, header map[string]string) *httptest.ResponseRecorder {
	reached := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("reached")) })
	r := httptest.NewRequest(method, "http://wails.localhost"+path, strings.NewReader(`{"object":0,"method":0}`))
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	g.Middleware(reached).ServeHTTP(w, r)
	return w
}

func TestACallWithTheKeyReachesGo(t *testing.T) {
	g := New()
	for _, path := range []string{"/wails/runtime", "/wails/stream/poll", "/wails/anything"} {
		if w := serve(g, http.MethodPost, path, map[string]string{Header: g.key}); w.Body.String() != "reached" {
			t.Errorf("%s with the key was answered %d: %s", path, w.Code, w.Body)
		}
	}
}

func TestACallWithoutTheKeyDoesnt(t *testing.T) {
	g := New()
	other := New()
	for _, header := range []map[string]string{
		nil,
		{Header: ""},
		{Header: other.key},
		{Header: g.key[:len(g.key)-1]},
		{Header: g.key + "0"},
		{Header: strings.ToUpper(g.key)},
		{"X-Wails-Client-Id": g.key},
	} {
		for _, path := range []string{"/wails/runtime", "/wails%2Fruntime", "/wails/runtime/", "/wails/stream/poll", "/wails/stream/send", "/wails", "/wails/", "/wails/eventpayload/x"} {
			for _, method := range []string{http.MethodPost, http.MethodGet, http.MethodHead} {
				if path == "/wails/eventpayload/x" && method == http.MethodGet {
					continue
				}
				w := serve(g, method, path, header)
				if w.Code != http.StatusForbidden || w.Body.String() == "reached" {
					t.Errorf("%s %s with %v was answered %d", method, path, header, w.Code)
				}
			}
		}
	}
}

func TestWhatHoldsNothingIsOpen(t *testing.T) {
	g := New()
	for _, path := range []string{"/", "/index.html", "/assets/index.js", "/inkling/frame/0123", "/wails/runtime.js", "/wails/transport.js", "/wails/custom.js", "/wailsx", "/wails/eventpayload/0123456789abcdef0123456789abcdef"} {
		if w := serve(g, http.MethodGet, path, nil); w.Body.String() != "reached" {
			t.Errorf("GET %s without the key was answered %d", path, w.Code)
		}
	}
}

func TestEachLaunchHasItsOwnKey(t *testing.T) {
	seen := map[string]bool{}
	for range 100 {
		g := New()
		if len(g.key) != 64 || seen[g.key] {
			t.Fatalf("the key %q is short or was made twice", g.key)
		}
		seen[g.key] = true
	}
}

func TestTheScriptHandsOverTheKeyAndNothingElse(t *testing.T) {
	g := New()
	want := `globalThis.__inklingKey="` + g.key + `";globalThis.dispatchEvent(new Event("inkling:key"));`
	if got := g.Script(); got != want {
		t.Errorf("the script is\n  %s\nwant\n  %s", got, want)
	}
}

func TestNothingButAMessageCanBeFramed(t *testing.T) {
	g := New()
	for _, path := range []string{"/", "/index.html", "/assets/index.js", "/wails/runtime", "/wails/runtime.js", "/beacon/x"} {
		w := serve(g, http.MethodGet, path, nil)
		if got := w.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
			t.Errorf("%s has the policy %q", path, got)
		}
		if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
			t.Errorf("%s has X-Frame-Options %q", path, got)
		}
	}
	// A message frame keeps its own policy, which lets the app's page frame it.
	w := serve(g, http.MethodGet, frame.Prefix+"0123456789abcdef0123456789abcdef", nil)
	if len(w.Header().Values("Content-Security-Policy")) != 0 || w.Header().Get("X-Frame-Options") != "" {
		t.Errorf("a message frame gets %v", w.Header())
	}
}
