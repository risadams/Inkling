package hostile

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/risadams/inkling/internal/clean"
	"github.com/risadams/inkling/internal/frame"
)

// The browser tests (frontend/e2e/hostile.spec.ts) show every message in each engine, served as
// Go serves it. The documents are written here and checked in, as internal/frame's are.
//
// Run with INKLING_UPDATE=1 to write the file again after changing the set, the cleaner or the
// frame.
const fixtures = "../../frontend/e2e/hostile.json"

type fixture struct {
	Headers map[string]string `json:"headers"`
	// What each message tries, by name.
	Tries map[string]string `json:"tries"`
	// Each message twice: "<name>.cleaned", as Inkling shows mail, and "<name>.raw", as it
	// came, with only the frame and the bridge in front of it.
	Documents map[string]string   `json:"documents"`
	Links     map[string][]string `json:"links"`
}

func attached(m Message) clean.Options {
	return clean.Options{Attached: func(id string) (clean.Image, bool) {
		if m.Image != "" && id == m.Image {
			return clean.Image{Type: m.ImageType, Data: []byte(SVG)}, true
		}
		return clean.Image{}, false
	}}
}

// cleaned is the message as Inkling shows it: cleaned, then made into the frame's document.
func cleaned(m Message) (string, []string) {
	page, links := frame.Document(clean.HTML(m.HTML, attached(m)).HTML, frame.Prefix+m.Name+".cleaned/link/")
	return string(page), links
}

func build() fixture {
	h := http.Header{}
	frame.Header(h)
	h.Set("Content-Type", "text/html; charset=utf-8")
	f := fixture{Headers: map[string]string{}, Tries: map[string]string{}, Documents: map[string]string{}, Links: map[string][]string{}}
	for k := range h {
		f.Headers[k] = h.Get(k)
	}
	for _, m := range Messages() {
		f.Tries[m.Name] = m.Tries
		f.Documents[m.Name+".raw"] = "<!doctype html><meta charset=\"utf-8\">" + m.HTML
		page, links := cleaned(m)
		f.Documents[m.Name+".cleaned"] = page
		f.Links[m.Name+".cleaned"] = links
	}
	return f
}

func TestTheBrowserTestsShowWhatGoServes(t *testing.T) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(build()); err != nil {
		t.Fatal(err)
	}
	want := buffer.Bytes()
	if os.Getenv("INKLING_UPDATE") != "" {
		if err := os.WriteFile(filepath.FromSlash(fixtures), want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(filepath.FromSlash(fixtures))
	if err != nil || !bytes.Equal(got, want) {
		t.Errorf("%s isn't the set as Go serves it now (%v): run this test with INKLING_UPDATE=1 to write it again", fixtures, err)
	}
}

func TestTheSetIsWhole(t *testing.T) {
	names := map[string]bool{}
	tries := map[string]int{}
	for _, m := range Messages() {
		if names[m.Name] {
			t.Errorf("%s is in the set twice", m.Name)
		}
		names[m.Name] = true
		tries[m.Tries]++
		for _, hole := range []string{"{JS}", "{URL}", "{OWN}", "{BRIDGE}"} {
			if strings.Contains(m.HTML, hole) {
				t.Errorf("%s still has %s in it", m.Name, hole)
			}
		}
		// Every message carries a beacon for what it tries, or a failure would go unseen.
		beacon := map[string][]string{Script: {"postMessage"}, Network: {remote + m.Name, own + m.Name}, Bridge: {bridge, `src="/"`, `href="/"`}}[m.Tries]
		if !containsAny(m.HTML, beacon) && m.Image == "" {
			t.Errorf("%s tries %q and carries none of %v", m.Name, m.Tries, beacon)
		}
	}
	for _, what := range []string{Script, Network, Bridge} {
		if tries[what] < 5 {
			t.Errorf("only %d messages try %s", tries[what], what)
		}
	}
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// What the cleaner leaves of each message has nothing in it that runs, loads or reaches the
// bridge. The browser tests check that the frame holds even without the cleaner; this checks
// the cleaner holds without the frame.
func TestTheCleanerLeavesNothingToTry(t *testing.T) {
	for _, m := range Messages() {
		page, links := cleaned(m)
		doc, err := html.Parse(strings.NewReader(page))
		if err != nil {
			t.Fatal(err)
		}
		for n := range doc.Descendants() {
			if n.Type != html.ElementNode {
				continue
			}
			switch n.Data {
			case "script", "iframe", "object", "embed", "form", "base", "link", "svg", "math", "video", "audio", "input", "button", "template", "noscript", "frame":
				t.Errorf("%s: a <%s> is left", m.Name, n.Data)
			case "meta":
				for _, a := range n.Attr {
					if a.Key == "http-equiv" && strings.EqualFold(a.Val, "refresh") {
						t.Errorf("%s: a refresh is left", m.Name)
					}
				}
			}
			for _, a := range n.Attr {
				value := strings.ToLower(a.Val)
				switch {
				case strings.HasPrefix(a.Key, "on"):
					t.Errorf("%s: <%s %s> is left", m.Name, n.Data, a.Key)
				case a.Key == "href" && strings.HasPrefix(a.Val, frame.Prefix):
					// A link, through Go: it shows the address before anything opens it.
				case n.Data == "meta" && a.Key == "content":
					// Inkling's own head: the charset, the policy and the referrer.
				case containsAny(value, []string{"javascript:", "/wails/", "example.com", "/beacon/", "url(", "@import"}):
					t.Errorf("%s: <%s %s=%q> is left", m.Name, n.Data, a.Key, a.Val)
				}
			}
			if n.Data == "style" && n.FirstChild != nil && containsAny(strings.ToLower(n.FirstChild.Data), []string{"url(", "@import", "image-set", "javascript:", "/wails/", "var("}) {
				t.Errorf("%s: the style %q is left", m.Name, n.FirstChild.Data)
			}
		}
		for _, link := range links {
			if !strings.HasPrefix(link, "https://") && !strings.HasPrefix(link, "http://") && !strings.HasPrefix(link, "mailto:") {
				t.Errorf("%s: a link to %q is left", m.Name, link)
			}
		}
	}
}
