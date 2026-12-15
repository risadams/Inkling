package clean

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/css"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// png is the smallest image anyone needs: the bytes don't have to make a picture.
var png = Image{Type: "image/png", Data: []byte("\x89PNG\r\n\x1a\nfake")}

const pngAddress = "data:image/png;base64,iVBORw0KGgpmYWtl"

// attached has one image, under the Content-ID logo@example.com.
func attached(id string) (Image, bool) {
	if id == "logo@example.com" {
		return png, true
	}
	return Image{}, false
}

// safe reparses what the cleaner wrote, as the frame will, and fails on anything the allow-list
// doesn't allow. Every test's output passes through it, and so does every fuzzed input's.
func safe(t testing.TB, cleaned string) {
	t.Helper()
	context := &html.Node{Type: html.ElementNode, DataAtom: atom.Body, Data: "body"}
	nodes, err := html.ParseFragment(strings.NewReader(cleaned), context)
	if err != nil {
		t.Fatalf("the cleaned HTML doesn't parse: %v\n%s", err, cleaned)
	}
	for i, top := range nodes {
		for n := range top.Descendants() {
			unsafe(t, n, i == 0 && n == top, cleaned)
		}
		unsafe(t, top, i == 0, cleaned)
	}
}

func unsafe(t testing.TB, n *html.Node, first bool, cleaned string) {
	t.Helper()
	switch n.Type {
	case html.TextNode, html.DocumentNode:
		return
	case html.ElementNode:
	default:
		t.Fatalf("the cleaned HTML holds a node of type %d\n%s", n.Type, cleaned)
	}
	if n.Namespace != "" {
		t.Fatalf("the cleaned HTML holds a %s element in %s\n%s", n.Data, n.Namespace, cleaned)
	}
	if n.DataAtom == atom.Style {
		if !first || n.Parent != nil {
			t.Fatalf("a style element is somewhere other than first\n%s", cleaned)
		}
		safeCSS(t, text(n), false, cleaned)
		return
	}
	extra, ok := kept[n.DataAtom]
	if !ok {
		t.Fatalf("the cleaned HTML holds a %s element\n%s", n.Data, cleaned)
	}
	for _, a := range n.Attr {
		switch {
		case a.Namespace != "":
			t.Fatalf("an attribute in a namespace: %s:%s\n%s", a.Namespace, a.Key, cleaned)
		case slices.Contains(everywhere, a.Key), slices.Contains(extra, a.Key):
		case a.Key == "style":
			safeCSS(t, a.Val, true, cleaned)
		case a.Key == "src" && n.DataAtom == atom.Img, a.Key == "background":
			safeImage(t, a.Val, cleaned)
		case a.Key == "data-inkling-href" && n.DataAtom == atom.A:
			if _, ok := link(a.Val); !ok {
				t.Fatalf("a link to %q\n%s", a.Val, cleaned)
			}
		default:
			t.Fatalf("a %s element carries %s=%q\n%s", n.Data, a.Key, a.Val, cleaned)
		}
	}
}

func safeImage(t testing.TB, address, cleaned string) {
	t.Helper()
	for _, kind := range imageTypes {
		if rest, ok := strings.CutPrefix(address, "data:"+kind+";base64,"); ok && !strings.ContainsAny(rest, `"'()\ <>`) {
			return
		}
	}
	t.Fatalf("an image at %q\n%s", address, cleaned)
}

// safeCSS tokenizes CSS as a browser would and fails on any address but an inlined image, any
// function but the allowed ones, any at-rule but @media, any escape, and anything that could
// close a style element.
func safeCSS(t testing.TB, text string, inline bool, cleaned string) {
	t.Helper()
	if strings.ContainsAny(text, `<\`) {
		t.Fatalf("CSS holding < or \\: %q\n%s", text, cleaned)
	}
	l := css.NewLexer(parse.NewInputString(text))
	for {
		tt, data := l.Next()
		if tt == css.ErrorToken {
			return
		}
		value := strings.ToLower(string(data))
		switch tt {
		case css.URLToken:
			safeImage(t, urlOf(string(data)), cleaned)
		case css.FunctionToken:
			if !functions[value] {
				t.Fatalf("CSS calling %s\n%s", value, cleaned)
			}
		case css.AtKeywordToken:
			if inline || value != "@media" {
				t.Fatalf("CSS with %s\n%s", value, cleaned)
			}
		case css.BadURLToken, css.BadStringToken, css.CustomPropertyNameToken, css.CDOToken, css.CDCToken:
			t.Fatalf("CSS with %q\n%s", data, cleaned)
		}
	}
}

// clean cleans, checks the result is safe, and checks that cleaning it again changes nothing.
func clean(t testing.TB, message string, options Options) Result {
	t.Helper()
	r := HTML(message, options)
	safe(t, r.HTML)
	if again := HTML(r.HTML, options); again.HTML != r.HTML {
		t.Fatalf("cleaning twice changed the result:\n once %s\ntwice %s", r.HTML, again.HTML)
	}
	return r
}

// Each of these tries to run script, reach the network, leave the message's box or hide
// something from the cleaner. None of what follows "gone" may survive.
func TestWhatCouldRunOrReachOutIsGone(t *testing.T) {
	for _, c := range []struct{ message, gone string }{
		{`<script>alert(1)</script><p>hi</p>`, "alert"},
		{`<p>hi</p><script>alert(1)</script><p>there</p>`, "alert"},
		{`<p>hi<script>alert(1)</script></p>`, "alert"},
		{`<p style="color: r\65 d">x</p>`, `\`},
		{`<style>p{color:r\65 d}</style>`, `\`},
		{`<style>p:nth-child(2){color:red}</style>`, "nth-child"},
		{`<style>a,url(https://evil.example/x){color:red}</style>`, "evil"},
		{`<style>a,@import url(https://evil.example/x){color:red}</style>`, "evil"},
		{`<p style="color:url(cid:logo@example.com)">x</p>`, "data:"},
		{`<p style="background:url(https\3a //evil.example/x.png)">x</p>`, "evil"},
		{`<SCRIPT SRC=https://evil.example/x.js></SCRIPT>`, "evil"},
		{`<img src=x onerror=alert(1)>`, "alert"},
		{`<body onload=alert(1)><p>hi</p></body>`, "alert"},
		{`<p onclick="alert(1)" onmouseover=alert(2)>hi</p>`, "alert"},
		{`<a href="javascript:alert(1)">x</a>`, "javascript"},
		{`<a href=" JaVaScRiPt:alert(1)">x</a>`, "alert"},
		{"<a href=\"java\tscript:alert(1)\">x</a>", "alert"},
		{`<a href="&#106;avascript:alert(1)">x</a>`, "alert"},
		{`<a href="vbscript:msgbox(1)">x</a>`, "msgbox"},
		{`<a href="data:text/html,<script>alert(1)</script>">x</a>`, "alert"},
		{`<a href="file:///etc/passwd">x</a>`, "passwd"},
		{`<iframe src="https://evil.example/"></iframe>`, "evil"},
		{`<iframe srcdoc="<script>alert(1)</script>"></iframe>`, "alert"},
		{`<frameset><frame src="https://evil.example/"></frameset>`, "evil"},
		{`<object data="https://evil.example/x.swf"></object>`, "evil"},
		{`<embed src="https://evil.example/x.swf">`, "evil"},
		{`<applet code="X" codebase="https://evil.example/"></applet>`, "evil"},
		{`<form action="https://evil.example/steal"><input name=password><button>Sign in</button></form>`, "evil"},
		{`<form><input type=image src="https://evil.example/x.png"></form>`, "evil"},
		{`<meta http-equiv="refresh" content="0;url=https://evil.example/">`, "evil"},
		{`<base href="https://evil.example/"><a href="/x">x</a>`, "evil"},
		{`<link rel=stylesheet href="https://evil.example/x.css">`, "evil"},
		{`<link rel=prefetch href="https://evil.example/">`, "evil"},
		{`<style>@import url(https://evil.example/x.css);</style>`, "evil"},
		{`<style>@import "https://evil.example/x.css";</style>`, "evil"},
		{`<style>@font-face{font-family:x;src:url(https://evil.example/f.woff)}</style>`, "evil"},
		{`<style>p{background:url(https://evil.example/track.png)}</style>`, "evil"},
		{`<style>p{background:URL(https://evil.example/track.png)}</style>`, "evil"},
		{`<style>p{background:u\72l(https://evil.example/track.png)}</style>`, "evil"},
		{`<style>p{background:\75rl(https://evil.example/track.png)}</style>`, "evil"},
		{`<style>p{background-image:image-set("https://evil.example/a.png" 1x)}</style>`, "evil"},
		{`<style>p{--x:url(https://evil.example/a.png);background:var(--x)}</style>`, "evil"},
		{`<style>p{width:expression(alert(1))}</style>`, "alert"},
		{`<style>p{behavior:url(x.htc);-moz-binding:url(https://evil.example/x.xml#x)}</style>`, "evil"},
		{`<style>p{position:fixed;top:0;left:0;z-index:999}</style>`, "fixed"},
		{`<style>p{content:"evil"}</style>`, "evil"},
		{`<style>p{font-family:"x</style><script>alert(1)</script>"}</style>`, "alert"},
		{`<style>p{font-family:"x\"}</style><script>alert(1)</script>"}</style>`, "alert"},
		{`<style>p{color:red}</style><style>a[href^="https://evil.example"]{color:red}</style>`, ""},
		{`<p style="background:url(https://evil.example/t.png)">x</p>`, "evil"},
		{`<p style="background-image:url('https://evil.example/t.png')">x</p>`, "evil"},
		{`<p style="color:red;background:url(&quot;https://evil.example/t.png&quot;)">x</p>`, "evil"},
		{`<p style="list-style:url(https://evil.example/t.png)">x</p>`, "evil"},
		{`<p style="width:expression(alert(1))">x</p>`, "alert"},
		{`<table background="https://evil.example/t.png"><tr><td background="https://evil.example/u.png">x</td></tr></table>`, "evil"},
		{`<body background="https://evil.example/t.png"><p>x</p></body>`, "evil"},
		{`<img src="https://evil.example/t.png">`, "evil"},
		{`<img srcset="https://evil.example/t.png 1x">`, "evil"},
		{`<img src="data:image/svg+xml;base64,PHN2ZyBvbmxvYWQ9YWxlcnQoMSk+">`, "svg"},
		{`<img src="data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==">`, "text/html"},
		{`<svg><script>alert(1)</script></svg>`, "alert"},
		{`<svg><a xlink:href="javascript:alert(1)"><text>x</text></a></svg>`, "alert"},
		{`<svg><image href="https://evil.example/t.png"/></svg>`, "evil"},
		{`<math><mtext><table><mglyph><style><img src=x onerror=alert(1)>`, "alert"},
		{`<noscript><p title="</noscript><img src=x onerror=alert(1)>"></noscript>`, "alert"},
		{`<template><script>alert(1)</script></template>`, "alert"},
		{`<!--<img src=x onerror=alert(1)>-->`, "alert"},
		{`<!--[if mso]><script>alert(1)</script><![endif]-->`, "alert"},
		{`<xmp><script>alert(1)</script></xmp>`, "alert"},
		{`<audio src="https://evil.example/a.mp3"></audio><video poster="https://evil.example/p.png"></video>`, "evil"},
		{`<video><source src="https://evil.example/v.mp4"></video>`, "evil"},
		{`<map><area href="javascript:alert(1)"></map>`, "alert"},
		{`<details open ontoggle=alert(1)>x</details>`, "alert"},
		{`<a href="https://example.com/" target="_top" ping="https://evil.example/">x</a>`, "evil"},
		{`<p id="x" name="y" xmlns="z" data-x="evil">x</p>`, "evil"},
		{`<blockquote cite="https://evil.example/">x</blockquote>`, "evil"},
		{`<portal src="https://evil.example/"></portal>`, "evil"},
		{`<p style="color:red;">x</p>` + strings.Repeat("<div>", 5000) + "deep", "never-there"},
	} {
		r := clean(t, c.message, Options{Attached: attached})
		if c.gone != "" && strings.Contains(strings.ToLower(r.HTML), c.gone) {
			t.Errorf("%q is still in the cleaned\n  %s\nas\n  %s", c.gone, c.message, r.HTML)
		}
	}
}

func TestOrdinaryMailLooksAsItShould(t *testing.T) {
	for _, c := range []struct{ message, want string }{
		{`<p>Hello <b>there</b> &amp; <i>welcome</i>.</p>`, `<p>Hello <b>there</b> &amp; <i>welcome</i>.</p>`},
		{`<table width="100%" cellpadding="0" bgcolor="#ffffff"><tr><td align="center" valign="top" style="padding: 10px 0; color: #333">Hi</td></tr></table>`,
			`<table width="100%" cellpadding="0" bgcolor="#ffffff"><tbody><tr><td align="center" valign="top" style="padding:10px 0;color:#333">Hi</td></tr></tbody></table>`},
		{`<font face="Arial" color="red" size="2">old</font>`, `<font color="red" face="Arial" size="2">old</font>`},
		{`<a href="https://example.com/" data-inkling-href="https://evil.example/">x</a>`, `<a data-inkling-href="https://example.com/">x</a>`},
		{`<a data-inkling-href="javascript:alert(1)">x</a>`, `<a>x</a>`},
		{`<a href="https://example.com/a?b=c&amp;d=e#f">read</a>`, `<a data-inkling-href="https://example.com/a?b=c&amp;d=e#f">read</a>`},
		{`<a href="HTTPS://Example.com/">x</a>`, `<a data-inkling-href="https://Example.com/">x</a>`},
		{`<a href="mailto:user@example.com?subject=Hi">write</a>`, `<a data-inkling-href="mailto:user@example.com?subject=Hi">write</a>`},
		{`<a name="top">no address</a>`, `<a>no address</a>`},
		{`<custom-tag>kept text</custom-tag><center>c</center>`, `kept text<center>c</center>`},
		{`<form>Sign up: <input name=x> below</form>`, `Sign up:  below`},
		{`<p style="color: red !important; font: bold 12px/1.5 Arial, sans-serif">x</p>`, `<p style="color:red!important;font:bold 12px/1.5 Arial,sans-serif">x</p>`},
		{`<p style="color: rgb(10, 20, 30); width: calc(100% - 20px)">x</p>`, `<p style="color:rgb(10,20,30);width:calc(100% - 20px)">x</p>`},
		{`<p style="font-family: 'Helvetica Neue', Arial">x</p>`, `<p style="font-family:&#39;Helvetica Neue&#39;,Arial">x</p>`},
		{`<style>@media screen and (max-width: 600px) { .col { width: 100% !important } } p { margin: 0 }</style><p class="col">x</p>`,
			`<style>@media screen and (max-width:600px){.col{width:100%!important;}}p{margin:0;}</style><p class="col">x</p>`},
		{`<body bgcolor="#eeeeee" text="black"><p>x</p></body>`, `<style>body{background-color:#eeeeee;color:black;}</style><p>x</p>`},
		{"<pre>  two  spaces\n  kept</pre>", "<pre>  two  spaces\n  kept</pre>"},
	} {
		if r := clean(t, c.message, Options{}); r.HTML != c.want {
			t.Errorf("cleaned\n  %s\nas\n  %s\nwant\n  %s", c.message, r.HTML, c.want)
		}
	}
}

func TestAttachedImagesAreInlined(t *testing.T) {
	for _, c := range []struct{ message, want string }{
		{`<img src="cid:logo@example.com" alt="Logo">`, `<img src="` + pngAddress + `" alt="Logo"/>`},
		{`<img src="CID:%3Clogo@example.com%3E">`, `<img src="` + pngAddress + `"/>`},
		{`<img src="cid:missing@example.com" alt="gone">`, `<img alt="gone"/>`},
		{`<p style="background-image: url(cid:logo@example.com)">x</p>`, `<p style="background-image:url(&#34;` + pngAddress + `&#34;)">x</p>`},
		{`<td background="cid:logo@example.com">x</td>`, `x`},
		{`<table><tr><td background="cid:logo@example.com">x</td></tr></table>`, `<table><tbody><tr><td background="` + pngAddress + `">x</td></tr></tbody></table>`},
		{`<img src="data:image/png;base64,iVBORw0K GgpmYWtl">`, `<img src="` + pngAddress + `"/>`},
		{`<img src="data:image/gif,notbase64">`, `<img/>`},
	} {
		if r := clean(t, c.message, Options{Attached: attached}); r.HTML != c.want {
			t.Errorf("cleaned\n  %s\nas\n  %s\nwant\n  %s", c.message, r.HTML, c.want)
		}
	}
	notAnImage := func(string) (Image, bool) { return Image{Type: "image/svg+xml", Data: []byte("<svg/>")}, true }
	if r := clean(t, `<img src="cid:x">`, Options{Attached: notAnImage}); r.HTML != `<img/>` {
		t.Errorf("an attached SVG was shown: %s", r.HTML)
	}
}

func TestRemoteImagesAreBlockedAndListed(t *testing.T) {
	message := `<img src="https://news.example/hero.png" alt="Hero" width="600">
		<img src="https://track.example/open.gif?u=1" width="1" height="1">
		<img src="https://track.example/b.gif" style="display:none">
		<img src="https://news.example/hero.png">
		<p style="background: url(https://news.example/bg.png) no-repeat">x</p>
		<img src="http://plain.example/x.png" style="width: 0px">`
	r := clean(t, message, Options{})
	want := []Remote{
		{"https://news.example/hero.png", false},
		{"https://track.example/open.gif?u=1", true},
		{"https://track.example/b.gif", true},
		{"https://news.example/bg.png", false},
		{"http://plain.example/x.png", true},
	}
	if !slices.Equal(r.Blocked, want) {
		t.Errorf("blocked\n  %v\nwant\n  %v", r.Blocked, want)
	}
	if strings.Contains(r.HTML, "example/") {
		t.Errorf("a remote address is still in %s", r.HTML)
	}
	if !strings.Contains(r.HTML, `<img alt="Hero" width="600"/>`) {
		t.Errorf("a blocked image lost its place: %s", r.HTML)
	}

	// Allowed: Go fetched them. Pixels are still not asked for.
	var asked []string
	allowed := func(address string) (Image, bool) {
		asked = append(asked, address)
		return png, true
	}
	r = clean(t, message, Options{Remote: allowed})
	if got := slices.Compact(slices.Sorted(slices.Values(asked))); !slices.Equal(got, []string{"https://news.example/bg.png", "https://news.example/hero.png"}) {
		t.Errorf("asked for %v", got)
	}
	if strings.Count(r.HTML, pngAddress) != 3 {
		t.Errorf("allowed images aren't all shown: %s", r.HTML)
	}
	if len(r.Blocked) != 3 || !r.Blocked[0].Tracker {
		t.Errorf("with images allowed, blocked %v: want the three pixels", r.Blocked)
	}
}

func TestKnownTrackersStayBlockedWhateverTheirSize(t *testing.T) {
	message := `<img src="https://news.example/hero.png" width="600">
		<img src="https://us1.list-manage.com/track/open.php?u=1" width="600" height="300">
		<table background="https://r.us-east-1.awstrack.me/I0/abc"><tr><td>x</td></tr></table>
		<p style="background-image: url(https://pstmrk.it/open?m=1)">y</p>`
	var asked []string
	r := clean(t, message, Options{Remote: func(address string) (Image, bool) {
		asked = append(asked, address)
		return png, true
	}})
	if !slices.Equal(asked, []string{"https://news.example/hero.png"}) {
		t.Errorf("asked for %v: want the picture alone, and no tracker", asked)
	}
	want := []Remote{
		{"https://us1.list-manage.com/track/open.php?u=1", true},
		{"https://r.us-east-1.awstrack.me/I0/abc", true},
		{"https://pstmrk.it/open?m=1", true},
	}
	if !slices.Equal(r.Blocked, want) {
		t.Errorf("blocked\n  %v\nwant\n  %v", r.Blocked, want)
	}
	if strings.Count(r.HTML, pngAddress) != 1 {
		t.Errorf("want the one picture shown: %s", r.HTML)
	}
}

func TestBrokenInputIsStillCleaned(t *testing.T) {
	for _, message := range []string{
		"", "plain text", "<", "<p", "<p <a>", "</p></div></body></html>", "\xff\xfe<p>bad utf-8\xc3</p>",
		"<style>", "<style>p{", "<style>p{color:", `<style>@media{`, `<p style="color:">x</p>`, `<p style=";;;">x</p>`,
		`<table><td><table><td>x`, `<a><a><a>x</a>`, "<p>\x00null</p>",
	} {
		clean(t, message, Options{Attached: attached})
	}
}

func FuzzClean(f *testing.F) {
	for _, seed := range []string{
		`<p style="color:red">x</p><img src="cid:logo@example.com"><a href="https://example.com/">y</a>`,
		`<style>@media screen{p{background:url(cid:logo@example.com)}}</style><img src="https://example.com/a.png" width=1>`,
		`<svg><style><img src=x onerror=alert(1)></style></svg><math><mi><style>p{}</style></mi></math>`,
		`<table background="cid:logo@example.com"><tr><td style="font-family:'A'">x</td></tr></table>`,
		`<noscript><style></noscript><img src=x></style></noscript><select><style></select><img></style>`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, message string) {
		r := HTML(message, Options{Attached: attached, Remote: func(string) (Image, bool) { return png, true }})
		safe(t, r.HTML)
		if again := HTML(r.HTML, Options{Attached: attached}); again.HTML != r.HTML {
			t.Fatalf("cleaning twice changed the result:\n once %s\ntwice %s", r.HTML, again.HTML)
		}
	})
}

// newsletter is a heavy marketing message: a stylesheet, and many styled rows of images and links.
func newsletter() string {
	var b strings.Builder
	b.WriteString(`<html><head><style>@media screen and (max-width:600px){.col{width:100%!important}} td{font-family:Arial,sans-serif}</style></head><body bgcolor="#f4f4f4"><table width="600" align="center">`)
	for i := range 400 {
		fmt.Fprintf(&b, `<tr><td class="col" style="padding:10px 20px;color:#333;font-size:14px;line-height:1.5"><a href="https://news.example/item/%d?utm_source=mail&amp;utm_medium=email"><img src="https://img.news.example/%d.jpg" width="560" alt="Item %d" style="display:block;border:0"></a><p style="margin:0 0 10px">Item %d: some words about it, <b>bold</b> and <i>slanted</i>.</p></td></tr>`, i, i, i, i)
	}
	b.WriteString(`</table><img src="https://track.example/open.gif" width="1" height="1"></body></html>`)
	return b.String()
}

func BenchmarkClean(b *testing.B) {
	message := newsletter()
	b.SetBytes(int64(len(message)))
	for b.Loop() {
		HTML(message, Options{})
	}
}
