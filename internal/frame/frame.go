// Package frame shows a cleaned message in a frame of its own (ADR 0006). Go serves each
// message as a document at the app's own address, under a random token. The document's
// policy allows no network request and no script, and its sandbox gives it an origin of its
// own, so nothing in it can reach Inkling's page or the bridge.
//
// Links are the one way out, and they go to Go: each becomes a link to an address of the
// frame's own, which Go answers with "no content", so the frame stays where it is. Go then
// shows the real address and opens the browser. The message never names where its links go to
// the page.
package frame

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Prefix is where documents are served, on the app's own origin.
const Prefix = "/inkling/frame/"

// LinkEvent is the event the page is sent when a link in a message is clicked, as a Click.
// The page shows the link's real address, and the browser opens it only if the user goes on.
const LinkEvent = "inkling:link"

// Click is a link clicked in a message: the address of the frame it was clicked in, which
// says which of the app's windows is showing the message, and the link's real address.
type Click struct {
	Frame   string `json:"frame"`
	Address string `json:"address"`
}

// Policy is a message document's content policy. Nothing may be fetched: images arrive inlined
// by the cleaner, as data. Styles may be inline, since that is how mail is styled, and with
// every other source closed a style can't fetch anything. The sandbox, which the frame element
// also sets, turns off script, forms, pop-ups and navigating any other window, and gives the
// document an origin of its own.
const Policy = "default-src 'none'; img-src data:; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'; sandbox"

// Frames holds the documents being shown.
type Frames struct {
	onLink func(frame, address string)

	mu   sync.Mutex
	docs map[string]*document
}

type document struct {
	html  []byte
	links []string
}

// New makes a holder for documents. onLink is called with the frame's address and a link's
// real address when one is clicked in a message.
func New(onLink func(frame, address string)) *Frames {
	return &Frames{onLink: onLink, docs: map[string]*document{}}
}

// Show makes a document of a cleaned message and returns the address to frame it from.
func (f *Frames) Show(cleaned string) string {
	token := newToken()
	page, links := Document(cleaned, Prefix+token+"/link/")
	f.mu.Lock()
	f.docs[token] = &document{html: page, links: links}
	f.mu.Unlock()
	return Prefix + token
}

// Close forgets a document, once its message is no longer shown.
func (f *Frames) Close(address string) {
	token := strings.TrimPrefix(address, Prefix)
	f.mu.Lock()
	delete(f.docs, token)
	f.mu.Unlock()
}

func newToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand never fails
	return hex.EncodeToString(b)
}

// Middleware serves documents and answers their links, and passes every other request on.
func (f *Frames) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest, ok := strings.CutPrefix(r.URL.Path, Prefix)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}
		f.serve(w, r, rest)
	})
}

func (f *Frames) serve(w http.ResponseWriter, r *http.Request, rest string) {
	Header(w.Header())
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	token, link, isLink := strings.Cut(rest, "/link/")
	f.mu.Lock()
	doc := f.docs[token]
	f.mu.Unlock()
	if doc == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if !isLink {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(sized(doc.html, r.URL.Query().Get("text")))
		return
	}
	n, err := strconv.Atoi(link)
	if err != nil || n < 0 || n >= len(doc.links) || strconv.Itoa(n) != link {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if f.onLink != nil {
		f.onLink(Prefix+token, doc.links[n])
	}
	// No content: the frame stays on the message.
	w.WriteHeader(http.StatusNoContent)
}

// Header sets the headers every answer under Prefix carries.
func Header(h http.Header) {
	h.Set("Content-Security-Policy", Policy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
}

// Document wraps a cleaned message in a page of its own, and turns each link's address into a
// link to linkBase followed by its number. It returns the page and the addresses, numbered.
//
// The policy is repeated in the page, so that it holds even where a platform's web view drops
// the headers of the app's own answers.
func Document(cleaned, linkBase string) ([]byte, []string) {
	body := &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"}
	nodes, err := html.ParseFragment(strings.NewReader(cleaned), body)
	if err != nil {
		nodes = nil
	}
	var links []string
	var out bytes.Buffer
	out.WriteString(`<!doctype html><html><head><meta charset="utf-8">`)
	out.WriteString(`<meta http-equiv="Content-Security-Policy" content="` + html.EscapeString(metaPolicy) + `">`)
	out.WriteString(`<meta name="referrer" content="no-referrer">`)
	out.WriteString(`<style>body{margin:0;padding:16px;overflow-wrap:break-word}img{max-width:100%;height:auto}</style>`)
	out.WriteString(`</head><body>`)
	for _, n := range nodes {
		for d := range n.Descendants() {
			linkTo(d, linkBase, &links)
		}
		linkTo(n, linkBase, &links)
		if err := html.Render(&out, n); err != nil {
			break
		}
	}
	out.WriteString(`</body></html>`)
	return out.Bytes(), links
}

// Message text: the size a message's own text is shown at, as the page asks for it in the
// frame's address (?text=17). A message that sets its own sizes keeps them; this sets only the
// size its unsized text starts from.
const (
	SmallestText = 10
	LargestText  = 32
)

// sized gives a page the text size asked for, if it is one Inkling offers. Anything else
// leaves the page as it is.
func sized(page []byte, text string) []byte {
	px, err := strconv.Atoi(text)
	if err != nil || px < SmallestText || px > LargestText || strconv.Itoa(px) != text {
		return page
	}
	// The page's own head comes first, before anything of the message's.
	at := bytes.Index(page, []byte("</head>"))
	if at < 0 {
		return page
	}
	out := make([]byte, 0, len(page)+48)
	out = append(out, page[:at]...)
	out = append(out, "<style>body{font-size:"+text+"px}</style>"...)
	return append(out, page[at:]...)
}

// metaPolicy is Policy as a <meta> tag can carry it: sandbox and frame-ancestors are for
// headers only, and the frame element sets the sandbox itself.
var metaPolicy = strings.TrimSuffix(strings.Replace(Policy, " frame-ancestors 'self';", "", 1), "; sandbox")

// followable says whether an address is one Inkling will open in the browser. The cleaner
// already allows no other, but a click opens a program, so this is checked again here.
func followable(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https":
		return u.Host != ""
	case "mailto":
		return true
	}
	return false
}

func linkTo(n *html.Node, linkBase string, links *[]string) {
	if n.Type != html.ElementNode || n.DataAtom != atom.A {
		return
	}
	kept := n.Attr[:0]
	var address string
	for _, a := range n.Attr {
		switch a.Key {
		case "data-inkling-href":
			address = a.Val
		case "href", "target", "ping", "download", "rel":
			// Only the cleaner's address says where a link goes.
		default:
			kept = append(kept, a)
		}
	}
	n.Attr = kept
	if !followable(address) {
		return
	}
	n.Attr = append(n.Attr, html.Attribute{Key: "href", Val: linkBase + strconv.Itoa(len(*links))})
	*links = append(*links, address)
}
