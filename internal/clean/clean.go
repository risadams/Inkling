// Package clean makes message HTML safe to show (ADR 0006). The HTML is written by whoever sent
// the message, so it passes an allow-list: what isn't on the list is dropped. Scripts, event
// handlers, forms, frames, embedded objects, redirects and external stylesheets go. Images
// attached to the message are inlined, remote images are removed and listed, and links are kept
// as data, not as live links.
//
// The cleaner is the first of four layers, and the others don't trust it: the result is shown in
// a frame where scripts are off and no network request is allowed (ADR 0006).
//
// Everything that arrives as HTML passes it: message bodies, content pasted into the composer,
// quoted originals in a reply and the notes on calendar events.
package clean

import (
	"bytes"
	"encoding/base64"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/risadams/inkling/internal/trackers"
)

// Image is an image's bytes and its type, such as image/png.
type Image struct {
	Type string
	Data []byte
}

// Options says where images come from.
type Options struct {
	// Attached finds an image attached to the message by its Content-ID, without the angle
	// brackets. Nil means none can be found.
	Attached func(contentID string) (Image, bool)
	// Remote returns a remote image the user has allowed, already fetched by Go (ADR 0007).
	// Nil, or false, means the image stays blocked. It is never asked for a tracker.
	Remote func(address string) (Image, bool)
}

// Remote is a remote image the message asked for, which the cleaner removed.
type Remote struct {
	Address string
	// Tracker is set when the image looks like a tracking pixel, one pixel square or hidden,
	// or its address is a known tracker's (internal/trackers). Trackers stay blocked even for
	// a sender whose images are allowed.
	Tracker bool
}

// Result is a cleaned message.
type Result struct {
	// HTML is a fragment: one style element first, if the message had any styles, then the body.
	HTML string
	// Blocked lists the remote images removed, each once, in the order they appeared.
	Blocked []Remote
}

// HTML cleans a message's HTML.
func HTML(message string, options Options) Result {
	doc, err := html.Parse(strings.NewReader(strings.ToValidUTF8(message, "\uFFFD")))
	if err != nil {
		// The parser reads anything a browser would, so this is an error reading a string.
		return Result{}
	}
	c := &cleaner{options: options, blocked: map[string]int{}}
	body := &html.Node{Type: html.ElementNode, DataAtom: atom.Div, Data: "div"}
	var styles []string
	for n := range doc.Descendants() {
		if n.Type == html.ElementNode && n.DataAtom == atom.Style && n.Namespace == "" {
			if css := c.sheet(text(n)); css != "" {
				styles = append(styles, css)
			}
		}
		if n.Type == html.ElementNode && n.DataAtom == atom.Body {
			if css := c.bodyStyle(n); css != "" {
				styles = append(styles, css)
			}
			c.children(n, body)
		}
	}
	// Whitespace before the first thing in the body isn't shown, and a browser drops it when
	// it reads the result as a document.
	for body.FirstChild != nil && body.FirstChild.Type == html.TextNode {
		first := body.FirstChild
		first.Data = strings.TrimLeft(first.Data, " \t\n\f\r")
		if first.Data != "" {
			break
		}
		body.RemoveChild(first)
	}
	var out bytes.Buffer
	if css := strings.Join(styles, ""); css != "" && !strings.Contains(css, "<") {
		out.WriteString("<style>")
		out.WriteString(css)
		out.WriteString("</style>")
	}
	for n := range body.ChildNodes() {
		if err := html.Render(&out, n); err != nil {
			return Result{}
		}
	}
	return Result{HTML: out.String(), Blocked: c.list}
}

type cleaner struct {
	options Options
	blocked map[string]int // index into list, by address
	list    []Remote
}

// dropped are elements whose content goes with them: what is inside is code, or something
// other than the message's text, or is parsed differently with scripts off.
var dropped = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Template: true, atom.Noscript: true, atom.Noembed: true,
	atom.Noframes: true, atom.Iframe: true, atom.Frame: true, atom.Frameset: true, atom.Object: true,
	atom.Embed: true, atom.Applet: true, atom.Param: true, atom.Svg: true, atom.Math: true,
	atom.Select: true, atom.Textarea: true, atom.Option: true, atom.Optgroup: true, atom.Datalist: true,
	atom.Input: true, atom.Button: true, atom.Title: true, atom.Head: true, atom.Meta: true,
	atom.Link: true, atom.Base: true, atom.Audio: true, atom.Video: true, atom.Source: true,
	atom.Track: true, atom.Canvas: true, atom.Map: true, atom.Area: true, atom.Xmp: true,
	atom.Plaintext: true, atom.Dialog: true, atom.Slot: true,
}

// kept are the elements that stay, and what each may carry beyond the attributes every element
// may. Any other element is unwrapped: it goes, and its content stays.
var kept = map[atom.Atom][]string{
	atom.A: nil, atom.Abbr: nil, atom.Address: nil, atom.Article: nil, atom.Aside: nil, atom.B: nil,
	atom.Bdi: nil, atom.Bdo: nil, atom.Big: nil, atom.Blockquote: nil, atom.Br: {"clear"},
	atom.Caption: nil, atom.Center: nil, atom.Cite: nil, atom.Code: nil, atom.Col: {"span"},
	atom.Colgroup: {"span"}, atom.Dd: nil, atom.Del: {"datetime"}, atom.Details: {"open"},
	atom.Dfn: nil, atom.Div: nil, atom.Dl: nil, atom.Dt: nil, atom.Em: nil, atom.Figcaption: nil,
	atom.Figure: nil, atom.Font: {"color", "face", "size"}, atom.Footer: nil, atom.H1: nil,
	atom.H2: nil, atom.H3: nil, atom.H4: nil, atom.H5: nil, atom.H6: nil, atom.Header: nil,
	atom.Hr: {"noshade", "size"}, atom.I: nil, atom.Img: {"alt", "hspace", "vspace"},
	atom.Ins: {"datetime"}, atom.Kbd: nil, atom.Li: {"type", "value"}, atom.Main: nil,
	atom.Mark: nil, atom.Nav: nil, atom.Ol: {"type", "start", "reversed"}, atom.P: nil,
	atom.Pre: nil, atom.Q: nil, atom.Rp: nil, atom.Rt: nil, atom.Ruby: nil, atom.S: nil,
	atom.Samp: nil, atom.Section: nil, atom.Small: nil, atom.Span: nil, atom.Strike: nil,
	atom.Strong: nil, atom.Sub: nil, atom.Summary: nil, atom.Sup: nil,
	atom.Table: {"cellpadding", "cellspacing", "frame", "rules", "summary"}, atom.Tbody: nil,
	atom.Td: {"colspan", "rowspan", "headers", "abbr", "nowrap", "scope"}, atom.Tfoot: nil,
	atom.Th: {"colspan", "rowspan", "headers", "abbr", "nowrap", "scope"}, atom.Thead: nil,
	atom.Time: {"datetime"}, atom.Tr: nil, atom.Tt: nil, atom.U: nil, atom.Ul: {"type"},
	atom.Var: nil, atom.Wbr: nil,
}

// everywhere are the attributes any kept element may carry, as they are. style, background,
// src and href are allowed too, but are rewritten.
var everywhere = []string{"align", "valign", "bgcolor", "border", "width", "height", "dir", "lang", "title", "class"}

// children cleans from's children into to.
func (c *cleaner) children(from, to *html.Node) {
	for n := range from.ChildNodes() {
		c.node(n, to)
	}
}

func (c *cleaner) node(n, to *html.Node) {
	switch n.Type {
	case html.TextNode:
		to.AppendChild(&html.Node{Type: html.TextNode, Data: n.Data})
	case html.ElementNode:
		if n.Namespace != "" || dropped[n.DataAtom] {
			return
		}
		extra, ok := kept[n.DataAtom]
		if !ok {
			c.children(n, to)
			return
		}
		e := &html.Node{Type: html.ElementNode, DataAtom: n.DataAtom, Data: n.DataAtom.String()}
		c.attributes(n, e, extra)
		to.AppendChild(e)
		c.children(n, e)
	}
	// Comments, doctypes and anything else go.
}

func (c *cleaner) attributes(n, e *html.Node, extra []string) {
	for _, a := range n.Attr {
		if a.Namespace != "" {
			continue
		}
		key := a.Key
		switch {
		case slices.Contains(everywhere, key) || slices.Contains(extra, key):
			e.Attr = append(e.Attr, html.Attribute{Key: key, Val: a.Val})
		case key == "style":
			if css := c.inline(a.Val); css != "" {
				e.Attr = append(e.Attr, html.Attribute{Key: key, Val: css})
			}
		case key == "background":
			if address, ok := c.image(a.Val, false); ok {
				e.Attr = append(e.Attr, html.Attribute{Key: key, Val: address})
			}
		case key == "src" && n.DataAtom == atom.Img:
			if address, ok := c.image(a.Val, pixel(n)); ok {
				e.Attr = append(e.Attr, html.Attribute{Key: key, Val: address})
			}
		}
	}
	if n.DataAtom == atom.A {
		// data-inkling-href is what href becomes, so that HTML cleaned before, such as a quoted
		// original, keeps its links when it is cleaned again. href wins when there are both.
		raw, ok := attribute(n, "href")
		if !ok {
			raw, ok = attribute(n, "data-inkling-href")
		}
		if address, valid := link(raw); ok && valid {
			e.Attr = append(e.Attr, html.Attribute{Key: "data-inkling-href", Val: address})
		}
	}
}

func attribute(n *html.Node, key string) (string, bool) {
	for _, a := range n.Attr {
		if a.Key == key && a.Namespace == "" {
			return a.Val, true
		}
	}
	return "", false
}

// link is a link's address if it is one a link may have: http, https or mailto. It is kept as
// data. Following it is Inkling's choice, after showing the user where it goes.
func link(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Host == "" {
			return "", false
		}
	case "mailto":
	default:
		return "", false
	}
	u.Scheme = strings.ToLower(u.Scheme)
	return u.String(), true
}

// image is what an image's address becomes: the image itself, as data, or nothing. Remote
// images that stay blocked are listed.
func (c *cleaner) image(raw string, isPixel bool) (string, bool) {
	raw = strings.TrimSpace(raw)
	scheme, rest, _ := strings.Cut(raw, ":")
	switch strings.ToLower(scheme) {
	case "cid":
		id, err := url.PathUnescape(rest)
		if err != nil || c.options.Attached == nil {
			return "", false
		}
		if img, ok := c.options.Attached(strings.Trim(id, "<>")); ok {
			return dataAddress(img)
		}
	case "data":
		if img, ok := parseData(rest); ok {
			return dataAddress(img)
		}
	case "http", "https":
		u, err := url.Parse(raw)
		if err != nil || u.Host == "" {
			return "", false
		}
		address := u.String()
		tracker := isPixel || trackers.Is(address)
		if !tracker && c.options.Remote != nil {
			if img, ok := c.options.Remote(address); ok {
				return dataAddress(img)
			}
		}
		c.block(address, tracker)
	}
	return "", false
}

func (c *cleaner) block(address string, tracker bool) {
	if i, ok := c.blocked[address]; ok {
		c.list[i].Tracker = c.list[i].Tracker || tracker
		return
	}
	c.blocked[address] = len(c.list)
	c.list = append(c.list, Remote{Address: address, Tracker: tracker})
}

// imageTypes are the images that may be shown. SVG is not one: it can carry script.
var imageTypes = []string{"image/png", "image/gif", "image/jpeg", "image/webp"}

// Shows says whether an image of this type may be shown, such as image/png.
func Shows(kind string) bool { return slices.Contains(imageTypes, strings.ToLower(kind)) }

func dataAddress(img Image) (string, bool) {
	kind := strings.ToLower(img.Type)
	if !Shows(kind) || len(img.Data) == 0 {
		return "", false
	}
	return "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString(img.Data), true
}

// parseData reads a data: address's image, so that it can be written out again in a form the
// cleaner chose. Only base64 is read.
func parseData(rest string) (Image, bool) {
	header, payload, ok := strings.Cut(rest, ",")
	kind, encoding, _ := strings.Cut(header, ";")
	if !ok || !strings.EqualFold(encoding, "base64") {
		return Image{}, false
	}
	data, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(payload), ""))
	if err != nil {
		return Image{}, false
	}
	return Image{Type: kind, Data: data}, true
}

// pixel says whether an image looks like a tracking pixel, from what the message itself shows:
// one pixel square or smaller, or hidden.
func pixel(n *html.Node) bool {
	for _, a := range n.Attr {
		switch a.Key {
		case "width", "height":
			if size, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(a.Val), "px"), 64); err == nil && size <= 1 {
				return true
			}
		case "style":
			if hidden(a.Val) {
				return true
			}
		}
	}
	return false
}

func text(n *html.Node) string {
	var b strings.Builder
	for t := range n.ChildNodes() {
		if t.Type == html.TextNode {
			b.WriteString(t.Data)
		}
	}
	return b.String()
}
