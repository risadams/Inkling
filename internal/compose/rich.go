package compose

import (
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Plain makes what the composer wrote, or what was pasted into it, the small, plain HTML a
// message from Inkling carries: lines (a div each, as Gmail writes them), paragraphs, line
// breaks, bold, italic, underline, struck
// through, links to the web or to an address, lists, quotes, three sizes of heading, code and
// rules. Everything else is left out, its words kept, and nothing it could fetch stays: no
// images, styles, classes or scripts.
func Plain(page string) string {
	nodes, err := html.ParseFragment(strings.NewReader(strings.ToValidUTF8(page, "\uFFFD")), &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"})
	if err != nil {
		return ""
	}
	out := &html.Node{Type: html.ElementNode, DataAtom: atom.Div, Data: "div"}
	for _, n := range nodes {
		plain(n, out)
	}
	var b strings.Builder
	for c := out.FirstChild; c != nil; c = c.NextSibling {
		_ = html.Render(&b, c)
	}
	return b.String()
}

// kept are the elements a plain message keeps, as what they become.
var kept = map[atom.Atom]atom.Atom{
	atom.P: atom.P, atom.Div: atom.Div, atom.Br: atom.Br,
	atom.Strong: atom.Strong, atom.B: atom.Strong, atom.Em: atom.Em, atom.I: atom.Em, atom.U: atom.U,
	atom.S: atom.S, atom.Strike: atom.S, atom.Del: atom.S,
	atom.A: atom.A, atom.Ul: atom.Ul, atom.Ol: atom.Ol, atom.Li: atom.Li, atom.Blockquote: atom.Blockquote,
	atom.H1: atom.H1, atom.H2: atom.H2, atom.H3: atom.H3, atom.H4: atom.H3, atom.H5: atom.H3, atom.H6: atom.H3,
	atom.Pre: atom.Pre, atom.Code: atom.Code, atom.Hr: atom.Hr,
}

// gone are the elements left out with all they hold.
var gone = map[atom.Atom]bool{
	atom.Script: true, atom.Style: true, atom.Head: true, atom.Title: true, atom.Template: true, atom.Noscript: true,
	atom.Iframe: true, atom.Object: true, atom.Embed: true, atom.Img: true, atom.Svg: true, atom.Math: true,
	atom.Input: true, atom.Button: true, atom.Select: true, atom.Textarea: true, atom.Video: true, atom.Audio: true,
	atom.Picture: true, atom.Canvas: true, atom.Map: true, atom.Link: true, atom.Meta: true,
}

func plain(n *html.Node, into *html.Node) {
	switch n.Type {
	case html.TextNode:
		// The composer holds the caret's place after a mark with a character that isn't seen.
		if text := strings.ReplaceAll(n.Data, "\u200b", ""); text != "" {
			into.AppendChild(&html.Node{Type: html.TextNode, Data: text})
		}
		return
	case html.ElementNode, html.DocumentNode:
	default:
		return // comments and doctypes
	}
	if n.Type == html.ElementNode && (gone[n.DataAtom] || n.Namespace != "") {
		return
	}
	to, ok := kept[n.DataAtom]
	var href string
	if ok && to == atom.A {
		if href, ok = link(attr(n, "href")); !ok {
			to = 0
		}
	}
	if !ok || n.Type != html.ElementNode {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			plain(c, into)
		}
		return
	}
	el := &html.Node{Type: html.ElementNode, DataAtom: to, Data: to.String()}
	if href != "" {
		el.Attr = []html.Attribute{{Key: "href", Val: href}}
	}
	into.AppendChild(el)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		plain(c, el)
	}
}

// link is a link a message may carry: to the web, or to an address to write to.
func link(href string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return "", false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Host == "" {
			return "", false
		}
		return u.String(), true
	case "mailto":
		return u.String(), true
	}
	return "", false
}

// Twin is the plain text sent beside a message's HTML, for those who read mail as text: its
// lines as lines, its paragraphs apart, lists as "- " or "1. ", quotes as "> ", links as their words with the
// address after when that differs, code as written.
func Twin(plainHTML string) string {
	nodes, err := html.ParseFragment(strings.NewReader(plainHTML), &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"})
	if err != nil {
		return ""
	}
	t := &twin{}
	for _, n := range nodes {
		t.node(n, "")
	}
	t.end()
	lines := t.lines
	// Empty lines at the end are left out, quoted ones too.
	for len(lines) > 0 && strings.Trim(lines[len(lines)-1], "> ") == "" {
		lines = lines[:len(lines)-1]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	return strings.Join(lines, "\n")
}

type twin struct {
	lines []string
	line  strings.Builder
	open  bool   // a line is being written
	quote string // the prefix of the line being written
	pre   bool
}

func (t *twin) write(s string, quote string) {
	if !t.open {
		t.open, t.quote = true, quote
	}
	t.line.WriteString(s)
}

func (t *twin) end() {
	if t.open {
		t.lines = append(t.lines, strings.TrimRight(t.quote+t.line.String(), " "))
		t.line.Reset()
		t.open = false
	}
}

// gap ends the line, and leaves an empty one (quoted, inside a quote) before what follows.
func (t *twin) gap(quote string) {
	t.end()
	if n := len(t.lines); n > 0 && strings.TrimSpace(strings.TrimLeft(t.lines[n-1], "> ")) != "" {
		t.lines = append(t.lines, strings.TrimRight(quote, " "))
	}
}

func (t *twin) node(n *html.Node, quote string) {
	switch n.Type {
	case html.TextNode:
		if t.pre {
			for i, l := range strings.Split(n.Data, "\n") {
				if i > 0 {
					t.end()
				}
				t.write(l, quote)
			}
			return
		}
		words := strings.Fields(n.Data)
		if len(words) == 0 {
			if n.Data != "" && t.open && !strings.HasSuffix(t.line.String(), " ") {
				t.line.WriteString(" ")
			}
			return
		}
		s := strings.Join(words, " ")
		if strings.TrimLeft(n.Data, " \t\r\n") != n.Data && t.open && t.line.Len() > 0 && !strings.HasSuffix(t.line.String(), " ") {
			s = " " + s
		}
		if strings.TrimRight(n.Data, " \t\r\n") != n.Data {
			s += " "
		}
		t.write(s, quote)
		return
	case html.ElementNode:
	default:
		return
	}
	children := func(q string) {
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			t.node(c, q)
		}
	}
	switch n.DataAtom {
	case atom.Br:
		if !t.open {
			t.write("", quote)
		}
		t.end()
	case atom.Div:
		t.end()
		children(quote)
		t.end()
	case atom.P, atom.H1, atom.H2, atom.H3:
		t.gap(quote)
		children(quote)
		t.gap(quote)
	case atom.Hr:
		t.gap(quote)
		t.write("---", quote)
		t.gap(quote)
	case atom.Pre:
		t.gap(quote)
		t.pre = true
		children(quote)
		t.pre = false
		t.gap(quote)
	case atom.Blockquote:
		t.gap(quote)
		children(quote + "> ")
		t.gap(quote)
	case atom.Ul, atom.Ol:
		t.gap(quote)
		k := 0
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode || c.DataAtom != atom.Li {
				continue
			}
			k++
			t.end()
			if n.DataAtom == atom.Ol {
				t.write(strconv.Itoa(k)+". ", quote)
			} else {
				t.write("- ", quote)
			}
			for cc := c.FirstChild; cc != nil; cc = cc.NextSibling {
				t.node(cc, quote)
			}
			t.end()
		}
		t.gap(quote)
	case atom.A:
		before := t.line.Len()
		children(quote)
		words := strings.TrimSpace(t.line.String()[min(before, t.line.Len()):])
		href := attr(n, "href")
		if address, ok := strings.CutPrefix(href, "mailto:"); ok {
			href = address
		}
		if href != "" && words != href && words != strings.TrimSuffix(href, "/") {
			t.write(" <"+href+">", quote)
		}
	default:
		children(quote)
	}
}
