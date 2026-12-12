package compose

import "testing"

func TestPlain(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"kept as it is", `<p>Hello <strong>you</strong>, <em>see</em> <a href="https://example.org/x">this</a></p>`,
			`<p>Hello <strong>you</strong>, <em>see</em> <a href="https://example.org/x">this</a></p>`},
		{"made plain", `<div class="x" style="color:red"><b>bold</b> <i>it</i> <span style="font-size:40px">big</span></div>`,
			`<div><strong>bold</strong> <em>it</em> big</div>`},
		{"nothing to fetch", `<p>A<img src="https://tracker.example/p.gif">B<style>p{}</style><script>alert(1)</script></p>`, `<p>AB</p>`},
		{"links only to the web or an address", `<a href="javascript:alert(1)">x</a> <a href="mailto:ann@example.com">Ann</a> <a href="/rel">rel</a>`,
			`x <a href="mailto:ann@example.com">Ann</a> rel`},
		{"lists, quotes and headings", `<h5>Small</h5><ul><li>one</li></ul><ol><li>two</li></ol><blockquote><p>said</p></blockquote>`,
			`<h3>Small</h3><ul><li>one</li></ul><ol><li>two</li></ol><blockquote><p>said</p></blockquote>`},
		{"forms and frames gone", `<p>x</p><form><input value="secret"><button>Go</button></form><iframe src="https://example.org"></iframe>`, `<p>x</p>`},
		{"comments gone, text escaped", `<!-- hidden --><p>1 &lt; 2 &amp; 3</p>`, `<p>1 &lt; 2 &amp; 3</p>`},
		{"svg gone", `<p>a<svg><text>drawn</text></svg>b</p>`, `<p>ab</p>`},
	} {
		if got := Plain(c.in); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, c.want)
		}
	}
}

func TestTwin(t *testing.T) {
	for _, c := range []struct{ name, in, want string }{
		{"paragraphs apart", `<p>One</p><p>Two<br>lines</p>`, "One\n\nTwo\nlines"},
		{"lines as lines", `<div>One</div><div><br></div><div>Two</div><div><div>Three</div></div>`, "One\n\nTwo\nThree"},
		{"an empty paragraph kept", `<p>One</p><p><br></p><p>Two</p>`, "One\n\n\nTwo"},
		{"lists", `<p>Do:</p><ul><li>this</li><li>that</li></ul><ol><li>first</li><li>second</li></ol>`, "Do:\n\n- this\n- that\n\n1. first\n2. second"},
		{"quotes", `<p>On Monday Ann wrote:</p><blockquote><p>Plans</p><p>More</p><blockquote><p>Older</p></blockquote></blockquote>`,
			"On Monday Ann wrote:\n\n> Plans\n>\n> More\n>\n> > Older"},
		{"links", `<p>See <a href="https://example.org/a">the plan</a>, <a href="https://example.org/">https://example.org</a> and <a href="mailto:ann@example.com">ann@example.com</a></p>`,
			"See the plan <https://example.org/a>, https://example.org and ann@example.com"},
		{"inline marks are words", `<p><strong>bold</strong> and <em>it</em> and <code>x()</code></p>`, "bold and it and x()"},
		{"code as written", "<pre>a\n  b</pre>", "a\n  b"},
		{"a rule", `<p>a</p><hr><p>b</p>`, "a\n\n---\n\nb"},
		{"text without a paragraph", `Hello <strong>there</strong>`, "Hello there"},
	} {
		if got := Twin(c.in); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}
