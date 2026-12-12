package links

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/risadams/inkling/internal/frame"
)

func TestOnlyTheClickedLinkOpens(t *testing.T) {
	var opened, told []string
	s := New(func(a string) error { opened = append(opened, a); return nil }, func(_, a string) { told = append(told, a) })

	if err := s.Open("https://example.com/"); !errors.Is(err, ErrNotClicked) {
		t.Errorf("nothing was clicked, and Open said %v", err)
	}
	Clicked(s, "/inkling/frame/f", "https://example.com/a")
	Clicked(s, "/inkling/frame/f", "https://example.com/b")
	if err := s.Open("https://example.com/a"); !errors.Is(err, ErrNotClicked) {
		t.Errorf("an earlier click opened: %v", err)
	}
	if err := s.Open("https://example.com/b"); err != nil {
		t.Fatal(err)
	}
	if err := s.Open("https://example.com/b"); !errors.Is(err, ErrNotClicked) {
		t.Errorf("a click opened twice: %v", err)
	}
	Clicked(s, "/inkling/frame/f", "https://example.com/c")
	s.Forget()
	if err := s.Open("https://example.com/c"); !errors.Is(err, ErrNotClicked) {
		t.Errorf("a forgotten click opened: %v", err)
	}
	if strings.Join(opened, " ") != "https://example.com/b" {
		t.Errorf("opened %v", opened)
	}
	if len(told) != 3 {
		t.Errorf("the page was told of %v", told)
	}
}

func TestOnlyWebPagesAndMailOpen(t *testing.T) {
	var opened []string
	s := New(func(a string) error { opened = append(opened, a); return nil }, nil)
	for _, address := range []string{
		"javascript:alert(1)", "file:///C:/Windows/System32/calc.exe", "ms-settings:", "data:text/html,x",
		"https://user:pass@example.com/", "http:///nohost", "mailto:", "",
	} {
		Clicked(s, "/inkling/frame/f", address)
		if err := s.Open(address); err == nil {
			t.Errorf("%q opened", address)
		}
	}
	for _, address := range []string{"https://example.com/a?b=c", "http://example.com", "mailto:someone@example.com"} {
		Clicked(s, "/inkling/frame/f", address)
		if err := s.Open(address); err != nil {
			t.Errorf("%q: %v", address, err)
		}
	}
	if len(opened) != 3 {
		t.Errorf("opened %v", opened)
	}
}

// The page listens for the event the frames send, by the same name.
func TestThePageListensForTheFramesEvent(t *testing.T) {
	ts, err := os.ReadFile("../../frontend/src/lib/messageFrame.ts")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ts), "LINK_EVENT = '"+frame.LinkEvent+"'") {
		t.Errorf("messageFrame.ts doesn't name the event %q", frame.LinkEvent)
	}
}
