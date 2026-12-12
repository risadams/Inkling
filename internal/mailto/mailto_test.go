package mailto

import (
	"reflect"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/store"
)

func TestFindingTheAddressAmongArguments(t *testing.T) {
	if a, ok := Find([]string{"--quiet", "MAILTO:sam@example.org"}); !ok || a != "MAILTO:sam@example.org" {
		t.Errorf("found %q, %v", a, ok)
	}
	for _, args := range [][]string{nil, {"mailto:"}, {"https://example.org"}, {"notmailto:sam@example.org"}} {
		if a, ok := Find(args); ok {
			t.Errorf("%q: found %q", args, a)
		}
	}
}

func TestReadingAnAddress(t *testing.T) {
	d, err := Parse("mailto:sam@example.org,Kim%20Lee%20%3Ckim@example.org%3E?CC=lou@example.org&bcc=pat@example.org&subject=Lunch%20on%0D%0AFriday&body=Twelve%3F%0D%0AOr%20one.&in-reply-to=%3Cx@example.org%3E&to=jo@example.org")
	if err != nil {
		t.Fatal(err)
	}
	want := []store.Address{{Email: "sam@example.org"}, {Name: "Kim Lee", Email: "kim@example.org"}, {Email: "jo@example.org"}}
	if !reflect.DeepEqual(d.To, want) {
		t.Errorf("to %+v", d.To)
	}
	if !reflect.DeepEqual(d.Cc, []store.Address{{Email: "lou@example.org"}}) || !reflect.DeepEqual(d.Bcc, []store.Address{{Email: "pat@example.org"}}) {
		t.Errorf("cc %+v, bcc %+v", d.Cc, d.Bcc)
	}
	if d.Subject != "Lunch on Friday" {
		t.Errorf("subject %q: one line", d.Subject)
	}
	if d.Text != "Twelve?\nOr one." {
		t.Errorf("text %q", d.Text)
	}
	if d.InReplyTo != "" || len(d.References) > 0 || len(d.Files) > 0 {
		t.Errorf("took more than it may: %+v", d)
	}

	// Nobody to write to is a blank message; nobody readable is none at all.
	if d, err := Parse("mailto:?subject=Hi"); err != nil || len(d.To) != 0 || d.Subject != "Hi" {
		t.Errorf("%+v, %v", d, err)
	}
	for _, bad := range []string{
		"https://example.org",
		"mailto:not an address",
		"mailto:sam@example.org?cc=%",
		"mailto:" + strings.Repeat("a", longest),
		"mailto:" + strings.Repeat("a@example.org,", mostPeople+1),
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q read", clip(bad))
		}
	}
}
