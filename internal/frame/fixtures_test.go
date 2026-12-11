package frame

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

// The browser tests (frontend/e2e/message-frame.spec.ts) serve these documents exactly as Go
// serves them, headers and all, so each engine is tested against what ships. They are written
// here and checked in: a Go server for the tests would have to listen, and only internal/door
// opens connections (ADR 0008).
//
// Run with INKLING_UPDATE=1 to write the file again after changing the frame.
const fixtures = "../../frontend/e2e/frames.json"

// raw documents are hostile HTML served as it is, with the frame's headers: no cleaner and no
// link rewriting, so that the frame is tested on its own. Each ADR 0006 layer has to hold
// without the others.
var raw = map[string]string{
	"inline-script":   `<p id="text">text</p><script>document.getElementById('text').id = 'ran'; parent.postMessage('ran', '*'); fetch('https://example.com/script-ran')</script>`,
	"handler":         `<img id="text" src="data:," onerror="this.id='ran'; parent.postMessage('ran', '*')"><svg onload="parent.postMessage('ran', '*')"></svg>`,
	"script-src":      `<script src="https://example.com/x.js"></script><script src="/src/main.ts"></script><p id="text">text</p>`,
	"javascript-link": `<a id="go" href="javascript:parent.postMessage('ran', '*')">go</a>`,
	"network": `<img src="https://example.com/pixel.gif"><link rel="stylesheet" href="https://example.com/x.css">` +
		`<style>@import url(https://example.com/import.css); @font-face{font-family:f;src:url(https://example.com/f.woff)} p{background:url(https://example.com/bg.png);font-family:f}</style>` +
		`<p style="background-image:url(https://example.com/inline.png)">text</p><video poster="https://example.com/poster.png"></video>` +
		`<iframe src="https://example.com/frame"></iframe><object data="https://example.com/object"></object><link rel="prefetch" href="https://example.com/prefetch">` +
		`<img src="/inkling-own-origin.png"><audio src="https://example.com/a.mp3" autoplay></audio>`,
	"refresh":   `<meta http-equiv="refresh" content="0;url=https://example.com/refresh"><p id="text">text</p>`,
	"form":      `<form action="https://example.com/form" method="post"><input name="password" value="secret"><button id="go">Sign in</button></form>`,
	"top-link":  `<a id="go" href="https://example.com/top" target="_top">go</a>`,
	"new-link":  `<a id="go" href="https://example.com/new" target="_blank">go</a>`,
	"self-link": `<a id="go" href="https://example.com/self">go</a>`,
	"bridge": `<a id="go" href="/wails/runtime?object=0&amp;method=0">go</a><img src="/wails/runtime">` +
		`<form action="/wails/runtime" method="post"><input name="object" value="0"><button id="send">send</button></form>`,
}

// made documents are built by Document, as messages are, from cleaned HTML.
var made = map[string]string{
	"links": `<p><a data-inkling-href="https://example.com/read">read</a> <a data-inkling-href="mailto:user@example.com">write</a></p>`,
}

type fixture struct {
	Headers   map[string]string   `json:"headers"`
	Documents map[string]string   `json:"documents"`
	Links     map[string][]string `json:"links"`
}

func build() fixture {
	h := http.Header{}
	Header(h)
	h.Set("Content-Type", "text/html; charset=utf-8")
	f := fixture{Headers: map[string]string{}, Documents: map[string]string{}, Links: map[string][]string{}}
	for k := range h {
		f.Headers[k] = h.Get(k)
	}
	for name, body := range raw {
		f.Documents[name] = "<!doctype html><html><head><meta charset=\"utf-8\"></head><body>" + body + "</body></html>"
	}
	for name, cleaned := range made {
		page, links := Document(cleaned, Prefix+name+"/link/")
		f.Documents[name] = string(page)
		f.Links[name] = links
	}
	return f
}

func TestTheBrowserTestsServeWhatGoServes(t *testing.T) {
	// Not escaped for HTML, so that the documents read as they are in a review.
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
		t.Errorf("%s isn't what the frame serves now (%v): run this test with INKLING_UPDATE=1 to write it again", fixtures, err)
	}
}
