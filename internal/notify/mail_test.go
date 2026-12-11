package notify

import (
	"testing"

	"github.com/risadams/inkling/internal/store"
)

func TestNewMail(t *testing.T) {
	from := func(name, email, subject string) store.Header {
		return store.Header{From: store.Address{Name: name, Email: email}, Subject: subject}
	}
	for _, c := range []struct {
		arrived     []store.Header
		title, body string
	}{
		{[]store.Header{from("Ann", "ann@example.com", "Lunch?")}, "Ann", "Lunch?\nme@example.com"},
		{[]store.Header{from("", "bob@example.com", " ")}, "bob@example.com", "(no subject)\nme@example.com"},
		{[]store.Header{from("Ann", "a@example.com", "1"), from("Ann", "a@example.com", "2")}, "2 new messages", "From Ann\nme@example.com"},
		{[]store.Header{from("Ann", "a@example.com", "1"), from("Bob", "b@example.com", "2")}, "2 new messages", "From Ann and Bob\nme@example.com"},
		{[]store.Header{from("Ann", "", ""), from("Bob", "", ""), from("Cy", "", ""), from("Di", "", "")}, "4 new messages", "From Ann, Bob and 2 more\nme@example.com"},
	} {
		note := NewMail("me@example.com", c.arrived)
		if note.Title != c.title || note.Body != c.body || note.ID != "mail-me@example.com" || note.Kind != "" {
			t.Errorf("%+v", note)
		}
	}
}
