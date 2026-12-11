package clean

import (
	"slices"
	"strconv"
	"strings"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
	"golang.org/x/net/html"
)

// properties are the CSS properties a message may set. Anything that can reach the network
// other than through an image, run code, or reach outside the message's own box is left off:
// positioning, content, cursors, filters, fonts loaded from elsewhere.
var properties = map[string]bool{}

func init() {
	for _, p := range strings.Fields(`
		color background background-color background-image background-position background-repeat background-size
		border border-top border-right border-bottom border-left border-color border-style border-width
		border-top-color border-right-color border-bottom-color border-left-color
		border-top-style border-right-style border-bottom-style border-left-style
		border-top-width border-right-width border-bottom-width border-left-width
		border-radius border-top-left-radius border-top-right-radius border-bottom-left-radius border-bottom-right-radius
		border-collapse border-spacing caption-side empty-cells table-layout
		margin margin-top margin-right margin-bottom margin-left
		padding padding-top padding-right padding-bottom padding-left
		width min-width max-width height min-height max-height box-sizing
		display float clear overflow overflow-x overflow-y visibility opacity vertical-align
		font font-family font-size font-style font-variant font-weight line-height letter-spacing word-spacing
		text-align text-decoration text-decoration-color text-decoration-line text-decoration-style
		text-indent text-transform text-overflow white-space word-break word-wrap overflow-wrap direction
		list-style list-style-type list-style-position list-style-image
		outline outline-color outline-style outline-width`) {
		properties[p] = true
	}
}

// functions are the CSS functions a value may use. url() is a token of its own, handled apart.
var functions = map[string]bool{"rgb(": true, "rgba(": true, "hsl(": true, "hsla(": true, "calc(": true}

// imageProperties may hold an image's address.
var imageProperties = map[string]bool{"background": true, "background-image": true, "list-style": true, "list-style-image": true}

// delims are the lone characters a value or selector may hold. '<' is not one, so a style
// element's text can never close it.
var delims = map[string]bool{".": true, ">": true, "+": true, "~": true, "*": true, "/": true, "!": true, "-": true, "=": true, "%": true}

// inline cleans a style attribute.
func (c *cleaner) inline(raw string) string {
	p := css.NewParser(parse.NewInputString(raw), true)
	var out []string
	for range len(raw) + 1 {
		g, _, data := p.Next()
		if g == css.ErrorGrammar {
			if p.Err() != nil {
				break
			}
			continue
		}
		if g == css.DeclarationGrammar {
			if d, ok := c.declaration(string(data), p.Values()); ok {
				out = append(out, d)
			}
		}
	}
	return strings.Join(out, ";")
}

// sheet cleans a style element's text. Rules and @media blocks stay; every other at-rule goes,
// @import and @font-face among them.
func (c *cleaner) sheet(raw string) string {
	p := css.NewParser(parse.NewInputString(raw), false)
	var b strings.Builder
	skip := 0       // how deep inside something dropped
	inRule := false // inside a kept rule's braces
	open := 0       // kept @media blocks open
	for range len(raw) + 1 {
		g, _, data := p.Next()
		switch g {
		case css.ErrorGrammar:
			if p.Err() != nil {
				// The text may end inside a block: close what is open.
				if inRule {
					b.WriteString("}")
				}
				b.WriteString(strings.Repeat("}", open))
				return b.String()
			}
		case css.BeginAtRuleGrammar:
			if skip == 0 && !inRule && strings.EqualFold(string(data), "@media") && media(p.Values()) {
				b.WriteString("@media" + tokens(p.Values()) + "{")
				open++
			} else {
				skip++
			}
		case css.EndAtRuleGrammar:
			if skip > 0 {
				skip--
			} else if !inRule && open > 0 {
				b.WriteString("}")
				open--
			}
		case css.BeginRulesetGrammar:
			if skip == 0 && !inRule && selector(p.Values()) {
				b.WriteString(tokens(p.Values()) + "{")
				inRule = true
			} else {
				skip++
			}
		case css.EndRulesetGrammar:
			if skip > 0 {
				skip--
			} else if inRule {
				b.WriteString("}")
				inRule = false
			}
		case css.DeclarationGrammar:
			if skip == 0 && inRule {
				if d, ok := c.declaration(string(data), p.Values()); ok {
					b.WriteString(d + ";")
				}
			}
		}
		// At-rules without a block, comments, custom properties and stray tokens go.
	}
	return ""
}

// bodyStyle turns the body's own colours and background into a rule for the body, since the
// body element itself isn't kept.
func (c *cleaner) bodyStyle(body *html.Node) string {
	var declared []string
	for _, a := range body.Attr {
		switch a.Key {
		case "bgcolor":
			declared = append(declared, c.inline("background-color:"+a.Val))
		case "text":
			declared = append(declared, c.inline("color:"+a.Val))
		case "background":
			if address, ok := c.image(a.Val, false); ok {
				declared = append(declared, `background-image:url("`+address+`")`)
			}
		}
	}
	declared = slices.DeleteFunc(declared, func(d string) bool { return d == "" })
	if len(declared) == 0 {
		return ""
	}
	return "body{" + strings.Join(declared, ";") + ";}"
}

// hidden says whether a style attribute hides what it is on, or makes it a pixel or less.
func hidden(raw string) bool {
	p := css.NewParser(parse.NewInputString(raw), true)
	for range len(raw) + 1 {
		g, _, data := p.Next()
		if g == css.ErrorGrammar {
			if p.Err() != nil {
				return false
			}
			continue
		}
		if g != css.DeclarationGrammar {
			continue
		}
		value := strings.ToLower(strings.TrimSpace(tokens(p.Values())))
		switch strings.ToLower(string(data)) {
		case "display":
			if value == "none" {
				return true
			}
		case "visibility":
			if value == "hidden" {
				return true
			}
		case "opacity":
			if f, err := strconv.ParseFloat(value, 64); err == nil && f == 0 {
				return true
			}
		case "width", "height", "max-width", "max-height":
			if f, err := strconv.ParseFloat(strings.TrimSuffix(value, "px"), 64); err == nil && f <= 1 {
				return true
			}
		}
	}
	return false
}

// declaration cleans one property and its value, or drops it.
func (c *cleaner) declaration(property string, values []css.Token) (string, bool) {
	property = strings.ToLower(property)
	if !properties[property] {
		return "", false
	}
	var b strings.Builder
	depth := 0
	for _, v := range values {
		data := string(v.Data)
		switch v.TokenType {
		case css.IdentToken, css.NumberToken, css.PercentageToken, css.DimensionToken,
			css.HashToken, css.WhitespaceToken, css.CommaToken:
			if strings.ContainsAny(data, `\<>`) {
				return "", false
			}
		case css.StringToken:
			if !plainString(data) {
				return "", false
			}
		case css.DelimToken:
			if !delims[data] {
				return "", false
			}
		case css.FunctionToken:
			if !functions[strings.ToLower(data)] {
				return "", false
			}
			depth++
			data = strings.ToLower(data)
		case css.LeftParenthesisToken:
			depth++
		case css.RightParenthesisToken:
			if depth == 0 {
				return "", false
			}
			depth--
		case css.URLToken:
			if !imageProperties[property] {
				return "", false
			}
			address, ok := c.image(urlOf(data), false)
			if !ok {
				return "", false
			}
			data = `url("` + address + `")`
		default:
			return "", false
		}
		b.WriteString(data)
	}
	value := strings.TrimSpace(b.String())
	if depth != 0 || value == "" {
		return "", false
	}
	return property + ":" + value, true
}

// selector says whether a rule's selector is plain enough to keep.
func selector(values []css.Token) bool {
	if len(values) == 0 {
		return false
	}
	for _, v := range values {
		data := string(v.Data)
		switch v.TokenType {
		case css.IdentToken, css.HashToken, css.WhitespaceToken, css.CommaToken, css.ColonToken,
			css.LeftBracketToken, css.RightBracketToken, css.IncludeMatchToken, css.DashMatchToken,
			css.PrefixMatchToken, css.SuffixMatchToken, css.SubstringMatchToken, css.NumberToken,
			css.DimensionToken:
			if strings.ContainsAny(data, `\<>`) {
				return false
			}
		case css.StringToken:
			if !plainString(data) {
				return false
			}
		case css.DelimToken:
			if !delims[data] {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// media says whether an @media rule's condition is plain enough to keep.
func media(values []css.Token) bool {
	for _, v := range values {
		switch v.TokenType {
		case css.IdentToken, css.WhitespaceToken, css.ColonToken, css.NumberToken, css.DimensionToken,
			css.LeftParenthesisToken, css.RightParenthesisToken, css.CommaToken:
			if strings.ContainsAny(string(v.Data), `\<>`) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// plainString says whether a CSS string can be kept as it is: no escapes, which a browser would
// decode into something the cleaner didn't see, and nothing that could close a style element.
func plainString(data string) bool {
	return len(data) >= 2 && (data[0] == '"' || data[0] == '\'') && data[len(data)-1] == data[0] &&
		!strings.ContainsAny(data[1:len(data)-1], "\\<>\"'\n\r\f")
}

// urlOf is the address inside a url() token. Escapes are refused: a browser would decode them.
func urlOf(token string) string {
	// A url( the text ends inside has no closing bracket.
	if len(token) < len("url()") || !strings.EqualFold(token[:4], "url(") || token[len(token)-1] != ')' {
		return ""
	}
	inner := strings.TrimSpace(token[len("url(") : len(token)-1])
	if len(inner) >= 2 && (inner[0] == '"' || inner[0] == '\'') && inner[len(inner)-1] == inner[0] {
		inner = inner[1 : len(inner)-1]
	}
	if strings.ContainsAny(inner, "\\\"'()<> \t\n") {
		return ""
	}
	return inner
}

func tokens(values []css.Token) string {
	var b strings.Builder
	for _, v := range values {
		b.Write(v.Data)
	}
	return b.String()
}
