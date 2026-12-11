package compose

import "testing"

func TestTextOfHTML(t *testing.T) {
	for page, want := range map[string]string{
		`<p>Hello <b>there</b>,</p><p>See you<br>soon.</p>`:                           "Hello there,\n\nSee you\nsoon.",
		`<html><head><title>x</title><style>p{}</style></head><body>Hi</body></html>`: "Hi",
		`<div>one</div><div>two</div>`:                                                "one\n\ntwo",
		`<ul><li>milk</li><li>eggs</li></ul>`:                                         "- milk\n- eggs",
		`<script>alert(1)</script>Just this`:                                          "Just this",
		`a<span> b </span>c`:                                                          "a b c",
		`<img alt="Logo"> Welcome`:                                                    "Logo Welcome",
		`<table><tr><td>Total</td><td>£3</td></tr></table>`:                           "Total £3",
		``: "",
	} {
		if got := TextOf(page); got != want {
			t.Errorf("TextOf(%q) = %q, want %q", page, got, want)
		}
	}
}
