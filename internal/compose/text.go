package compose

import (
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// TextOf is what a message written in HTML says, as plain text to quote: paragraphs, line
// breaks and list items kept, scripts, styles and everything unseen left out.
func TextOf(page string) string {
	doc, err := html.Parse(strings.NewReader(page))
	if err != nil {
		return ""
	}
	var b strings.Builder
	space := false // a space is owed before the next word
	newline := func(n int) {
		s := strings.TrimRight(b.String(), " ")
		b.Reset()
		b.WriteString(s)
		for !strings.HasSuffix(b.String(), strings.Repeat("\n", n)) && b.Len() > 0 {
			b.WriteString("\n")
		}
		space = false
	}
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch n.Type {
		case html.TextNode:
			if strings.TrimLeft(n.Data, " \t\r\n") != n.Data {
				space = true
			}
			for i, word := range strings.Fields(n.Data) {
				if (i > 0 || space) && b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
					b.WriteString(" ")
				}
				b.WriteString(word)
				space = false
			}
			if strings.TrimRight(n.Data, " \t\r\n") != n.Data {
				space = true
			}
			return
		case html.ElementNode:
			switch n.DataAtom {
			case atom.Script, atom.Style, atom.Head, atom.Title, atom.Template, atom.Noscript:
				return
			case atom.Br:
				b.WriteString("\n")
				space = false
				return
			case atom.Img:
				if alt := attr(n, "alt"); alt != "" {
					b.WriteString(alt)
				}
				return
			}
		}
		block := n.Type == html.ElementNode && blocks[n.DataAtom]
		if block {
			newline(2)
		}
		if n.Type == html.ElementNode && n.DataAtom == atom.Li {
			newline(1)
			b.WriteString("- ")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
		if n.Type == html.ElementNode && (n.DataAtom == atom.Td || n.DataAtom == atom.Th) {
			space = true
		}
		if block {
			newline(2)
		}
	}
	walk(doc)
	lines := strings.Split(b.String(), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

// blocks are the elements that stand apart from what is around them.
var blocks = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.H1: true, atom.H2: true, atom.H3: true, atom.H4: true, atom.H5: true, atom.H6: true,
	atom.Ul: true, atom.Ol: true, atom.Table: true, atom.Tr: true, atom.Blockquote: true, atom.Pre: true, atom.Hr: true,
	atom.Section: true, atom.Article: true, atom.Header: true, atom.Footer: true,
}

func attr(n *html.Node, name string) string {
	for _, a := range n.Attr {
		if a.Key == name {
			return a.Val
		}
	}
	return ""
}
