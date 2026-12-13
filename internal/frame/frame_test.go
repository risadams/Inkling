package frame

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/clean"
)

// serve sends one request through the middleware, with everything else answered "next".
func serve(f *Frames, method, path string) *httptest.ResponseRecorder {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("next")) })
	w := httptest.NewRecorder()
	f.Middleware(next).ServeHTTP(w, httptest.NewRequest(method, "http://wails.localhost"+path, nil))
	return w
}

func TestAMessageIsServedWithItsPolicy(t *testing.T) {
	f := New(nil)
	address := f.Show(`<p>Hello</p>`)
	if !strings.HasPrefix(address, Prefix) || len(address) != len(Prefix)+32 {
		t.Fatalf("the address is %q", address)
	}
	w := serve(f, http.MethodGet, address)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "<p>Hello</p>") {
		t.Fatalf("got %d: %s", w.Code, w.Body)
	}
	for header, want := range map[string]string{
		"Content-Security-Policy": Policy,
		"Content-Type":            "text/html; charset=utf-8",
		"X-Content-Type-Options":  "nosniff",
		"Referrer-Policy":         "no-referrer",
		"Cache-Control":           "no-store",
	} {
		if got := w.Header().Get(header); got != want {
			t.Errorf("%s is %q, want %q", header, got, want)
		}
	}
	for _, directive := range []string{"default-src 'none'", "img-src data:", "base-uri 'none'", "form-action 'none'", "sandbox"} {
		if !slices.Contains(strings.Split(Policy, "; "), directive) {
			t.Errorf("the policy lacks %s", directive)
		}
	}
	// The policy can't allow scripts, other frames or any address on the network.
	for _, never := range []string{"script-src", "http", "*", "allow-", "unsafe-eval", "blob:"} {
		if strings.Contains(Policy, never) {
			t.Errorf("the policy holds %q", never)
		}
	}
}

func TestThePolicyIsInThePageToo(t *testing.T) {
	page, _ := Document(`<p>x</p>`, "/l/")
	want := `<meta http-equiv="Content-Security-Policy" content="default-src &#39;none&#39;; img-src data:; style-src &#39;unsafe-inline&#39;; base-uri &#39;none&#39;; form-action &#39;none&#39;">`
	if !strings.Contains(string(page), want) {
		t.Errorf("the page doesn't carry the policy as a meta tag:\n%s", page)
	}
	if !strings.HasPrefix(string(page), `<!doctype html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy"`) {
		t.Errorf("the policy isn't the first thing in the page after its charset:\n%s", page)
	}
}

func TestLinksGoToGoAndNotToTheirAddress(t *testing.T) {
	var clicked, in []string
	f := New(func(frame, address string) { clicked, in = append(clicked, address), append(in, frame) })
	cleaned := clean.HTML(`<a href="https://example.com/one">one</a> <a href="mailto:user@example.com">two</a> <a name="x">three</a>`, clean.Options{}).HTML
	address := f.Show(cleaned)
	page := serve(f, http.MethodGet, address).Body.String()
	for _, want := range []string{`<a href="` + address + `/link/0">one</a>`, `<a href="` + address + `/link/1">two</a>`, `<a>three</a>`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %s:\n%s", want, page)
		}
	}
	if strings.Contains(page, "example.com") {
		t.Errorf("the page names where its links go:\n%s", page)
	}

	w := serve(f, http.MethodGet, address+"/link/1")
	if w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Errorf("a click was answered %d %q, want no content", w.Code, w.Body)
	}
	if !slices.Equal(clicked, []string{"mailto:user@example.com"}) || !slices.Equal(in, []string{address}) {
		t.Errorf("clicked %v in %v, want in %s", clicked, in, address)
	}
	for _, bad := range []string{"/link/2", "/link/-1", "/link/01", "/link/1x", "/link/", "/link/9999999999999999999999"} {
		if w := serve(f, http.MethodGet, address+bad); w.Code != http.StatusNotFound {
			t.Errorf("%s was answered %d", bad, w.Code)
		}
	}
	if len(clicked) != 1 {
		t.Errorf("clicks that aren't links were passed on: %v", clicked)
	}
}

func TestOnlyFollowableAddressesBecomeLinks(t *testing.T) {
	// The frame doesn't count on the cleaner: whatever the page says, only these are links.
	page, links := Document(`<a data-inkling-href="javascript:alert(1)">a</a><a data-inkling-href="file:///etc/passwd">b</a>`+
		`<a data-inkling-href="https://example.com/" href="https://evil.example/" target="_top" ping="https://evil.example/">c</a>`+
		`<a data-inkling-href="http:///nohost">d</a><a href="https://evil.example/">e</a>`, "/l/")
	if !slices.Equal(links, []string{"https://example.com/"}) {
		t.Errorf("links are %v", links)
	}
	for _, never := range []string{"javascript", "passwd", "evil", "target", "ping", "data-inkling-href"} {
		if strings.Contains(string(page), never) {
			t.Errorf("%q is in the page:\n%s", never, page)
		}
	}
}

func TestOnlyWhatIsShownIsServed(t *testing.T) {
	f := New(nil)
	address := f.Show(`<p>x</p>`)
	for _, c := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, Prefix + "0123456789abcdef0123456789abcdef", http.StatusNotFound},
		{http.MethodGet, Prefix, http.StatusNotFound},
		{http.MethodPost, address, http.StatusMethodNotAllowed},
		{http.MethodPost, address + "/link/0", http.StatusMethodNotAllowed},
		{http.MethodGet, address + "/other", http.StatusNotFound},
	} {
		w := serve(f, c.method, c.path)
		if w.Code != c.want {
			t.Errorf("%s %s was answered %d, want %d", c.method, c.path, w.Code, c.want)
		}
		if w.Header().Get("Content-Security-Policy") != Policy {
			t.Errorf("%s %s was answered without the policy", c.method, c.path)
		}
	}
	if w := serve(f, http.MethodGet, "/index.html"); w.Body.String() != "next" {
		t.Errorf("a request for the app's own page didn't reach the app: %q", w.Body)
	}
	f.Close(address)
	if w := serve(f, http.MethodGet, address); w.Code != http.StatusNotFound {
		t.Errorf("a closed message is still served: %d", w.Code)
	}
}

func TestEachMessageHasItsOwnAddress(t *testing.T) {
	f := New(nil)
	seen := map[string]bool{}
	for range 1000 {
		address := f.Show(`<p>x</p>`)
		if seen[address] {
			t.Fatalf("%s was given twice", address)
		}
		seen[address] = true
	}
}

func TestTheTextSizeAskedForIsSet(t *testing.T) {
	f := New(nil)
	address := f.Show(`<p>Hello</p>`)
	const set = "<style>body{font-size:18px}</style></head>"
	if body := serve(f, http.MethodGet, address+"?text=18").Body.String(); !strings.Contains(body, set) {
		t.Fatalf("asked for 18 px, got %s", body)
	}
	// None asked for, or one Inkling doesn't offer, leaves the page as it is.
	plain := serve(f, http.MethodGet, address).Body.String()
	for _, text := range []string{"", "9", "33", "018", "18px", "18;color:red", "-1"} {
		if body := serve(f, http.MethodGet, address+"?text="+text).Body.String(); body != plain {
			t.Errorf("text=%q changed the page: %s", text, body)
		}
	}
}
