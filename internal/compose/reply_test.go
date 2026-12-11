package compose

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/risadams/inkling/internal/store"
)

var original = store.Header{
	ID: "m1", ThreadID: "t1",
	Received:   time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC),
	From:       store.Address{Name: "Ada", Email: "ada@example.com"},
	To:         []store.Address{{Email: "me@example.com"}, {Name: "Bob", Email: "bob@example.org"}},
	Cc:         []store.Address{{Email: "ME@example.com"}, {Email: "carol@example.net"}, {Email: "ada@example.com"}},
	Subject:    "Plans",
	MessageID:  "<m1@example.com>",
	References: []string{"<m0@example.com>"},
}

var mine = []string{"me@example.com", "alias@example.com"}

func emails(list []store.Address) []string {
	var out []string
	for _, a := range list {
		out = append(out, strings.ToLower(a.Email))
	}
	return out
}

func TestReplyGoesToWhoeverWrote(t *testing.T) {
	d := Reply(original, "First line\n> earlier quote\n", mine, false)
	if got := emails(d.To); !slices.Equal(got, []string{"ada@example.com"}) || len(d.Cc) != 0 {
		t.Errorf("to %v, cc %v", got, d.Cc)
	}
	if d.Subject != "Re: Plans" || d.ThreadID != "t1" || d.InReplyTo != "<m1@example.com>" ||
		!slices.Equal(d.References, []string{"<m0@example.com>", "<m1@example.com>"}) {
		t.Errorf("%+v", d)
	}
	if !strings.Contains(d.Text, "On Wed, 2 Dec 2026 at 09:30, Ada <ada@example.com> wrote:\n> First line\n>> earlier quote\n") || !strings.HasPrefix(d.Text, "\n\n") {
		t.Errorf("text %q", d.Text)
	}
	if again := Reply(store.Header{Subject: "RE: Plans", From: original.From}, "", mine, false); again.Subject != "RE: Plans" {
		t.Errorf("subject %q", again.Subject)
	}
}

func TestReplyAllLeavesTheUserOut(t *testing.T) {
	d := Reply(original, "", mine, true)
	if got := emails(d.To); !slices.Equal(got, []string{"ada@example.com"}) {
		t.Errorf("to %v", got)
	}
	if got := emails(d.Cc); !slices.Equal(got, []string{"bob@example.org", "carol@example.net"}) {
		t.Errorf("cc %v", got)
	}
}

func TestReplyToWhatTheUserSent(t *testing.T) {
	sent := original
	sent.From = store.Address{Email: "alias@example.com"}
	sent.To = []store.Address{{Email: "ada@example.com"}}
	sent.Cc = nil
	if got := emails(Reply(sent, "", mine, false).To); !slices.Equal(got, []string{"ada@example.com"}) {
		t.Errorf("to %v", got)
	}
}

func TestReplyGoesWhereTheSenderAsks(t *testing.T) {
	listed := original
	listed.ReplyTo = []store.Address{{Name: "The list", Email: "list@example.org"}}
	d := Reply(listed, "", mine, true)
	if got := emails(d.To); !slices.Equal(got, []string{"list@example.org"}) {
		t.Errorf("to %v", got)
	}
	// Reply all still copies everyone else.
	if got := emails(d.Cc); !slices.Contains(got, "bob@example.org") {
		t.Errorf("cc %v", got)
	}
}

func TestForwardSaysWhatItPassesOn(t *testing.T) {
	d := Forward(original, "The plan.\nMore below.")
	if d.Subject != "Fwd: "+original.Subject || len(d.To)+len(d.Cc) != 0 || d.ThreadID != "" || d.InReplyTo != "" {
		t.Errorf("%+v", d)
	}
	for _, want := range []string{
		"---------- Forwarded message ---------",
		"From: " + original.From.Name + " <" + original.From.Email + ">",
		"Subject: " + original.Subject,
		"To: ",
		"\nThe plan.\nMore below.\n",
	} {
		if !strings.Contains(d.Text, want) {
			t.Errorf("no %q in\n%s", want, d.Text)
		}
	}
	again := original
	again.Subject = "FW: something"
	if d := Forward(again, ""); d.Subject != "FW: something" {
		t.Errorf("forwarded again: %q", d.Subject)
	}
}
