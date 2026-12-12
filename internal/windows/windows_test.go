package windows_test

import (
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/compose"
	"github.com/risadams/inkling/internal/windows"
)

type opened struct{ name, title, path string }

func TestAComposeWindowGetsItsMessageOnce(t *testing.T) {
	var windowsOpened []opened
	var closed []string
	s := windows.New(
		func(name, title, path string) { windowsOpened = append(windowsOpened, opened{name, title, path}) },
		func(name string) { closed = append(closed, name) },
	)
	d := compose.Draft{Subject: "Plans", Text: "Hello", DraftID: "r-1"}
	if err := s.Compose("Work", d); err != nil {
		t.Fatal(err)
	}
	if len(windowsOpened) != 1 {
		t.Fatalf("opened %v, want one window", windowsOpened)
	}
	w := windowsOpened[0]
	token, ok := strings.CutPrefix(w.path, "/#compose=")
	if !ok || token == "" || w.name != "compose-"+token || w.title != "Plans" {
		t.Fatalf("opened %+v: want Inkling's page with a token, named for it, titled with the subject", w)
	}

	c, err := s.Composing(token)
	if err != nil || c.Account != "Work" || c.Draft.Text != "Hello" || c.Draft.DraftID != "r-1" {
		t.Fatalf("Composing = %+v, %v", c, err)
	}
	if _, err := s.Composing(token); err == nil {
		t.Error("the message was given twice")
	}
	if _, err := s.Composing("made-up"); err == nil {
		t.Error("a made-up token was given a message")
	}

	s.Done("made-up")
	if len(closed) != 0 {
		t.Errorf("closed %v for a window it didn't open", closed)
	}
	s.Done(token)
	s.Done(token)
	if len(closed) != 1 || closed[0] != w.name {
		t.Errorf("closed %v, want %s once", closed, w.name)
	}

	if err := s.Compose("", d); err == nil {
		t.Error("opened a window for no account")
	}
	if got := windows.Title(compose.Draft{}); got != "New message" {
		t.Errorf("Title of no subject = %q", got)
	}
}
