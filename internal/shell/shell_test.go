package shell

import (
	"slices"
	"testing"
)

// fakeWindow records what the shell did to the window, in order.
type fakeWindow struct {
	did []string
}

func (w *fakeWindow) Show() { w.did = append(w.did, "show") }
func (w *fakeWindow) Hide() { w.did = append(w.did, "hide") }

// started returns a shell with a window on screen, and counts the times it asks to quit.
func started() (s *Shell, window *fakeWindow, quits *int) {
	window = &fakeWindow{}
	quits = new(int)
	return New(window, func() { *quits++ }), window, quits
}

func TestClosingTheWindowHidesItAndKeepsInklingRunning(t *testing.T) {
	s, window, quits := started()

	if s.CloseRequested() {
		t.Error("closing the window let it close: Inkling should stay in the tray")
	}
	if !slices.Equal(window.did, []string{"hide"}) {
		t.Errorf("closing the window did %v to it, want it hidden", window.did)
	}
	if *quits != 0 {
		t.Errorf("closing the window asked to quit %d times", *quits)
	}
}

func TestOpenBringsTheWindowBack(t *testing.T) {
	s, window, _ := started()
	s.CloseRequested()

	s.Open()

	if !slices.Equal(window.did, []string{"hide", "show"}) {
		t.Errorf("the window was told %v, want it hidden and then shown", window.did)
	}
}

func TestQuitEndsInklingEvenWhileTheWindowIsHidden(t *testing.T) {
	s, window, quits := started()
	s.CloseRequested()

	s.Quit()

	if *quits != 1 {
		t.Fatalf("Quit asked to quit %d times, want once", *quits)
	}
	// The toolkit closes the window on the way out, and that close must go through.
	if !s.CloseRequested() {
		t.Error("the window wasn't allowed to close while quitting")
	}
	if !slices.Equal(window.did, []string{"hide"}) {
		t.Errorf("the window was told %v: quitting shouldn't hide or show it again", window.did)
	}
}

func TestAQuitFromElsewhereLetsTheWindowClose(t *testing.T) {
	s, window, quits := started()

	// The app menu, the Dock or a shutdown: the toolkit is already quitting and says so.
	s.Quitting()

	if !s.CloseRequested() {
		t.Error("the window wasn't allowed to close while quitting")
	}
	if len(window.did) != 0 {
		t.Errorf("the window was told %v, want it left alone", window.did)
	}
	if *quits != 0 {
		t.Errorf("Quitting asked to quit %d times: the toolkit is already doing it", *quits)
	}
}

func TestTheTrayMenuOpensAndQuits(t *testing.T) {
	s, window, quits := started()
	menu := s.TrayMenu(nil)

	var labels []string
	for _, item := range menu {
		labels = append(labels, item.Label)
		if item.Divider() != (item.Label == "") {
			t.Errorf("%q: a dividing line is the item with no label and nothing to do", item.Label)
		}
	}
	if want := []string{"Open Inkling", "", "Quit Inkling"}; !slices.Equal(labels, want) {
		t.Fatalf("the tray menu reads %q, want %q", labels, want)
	}

	menu[0].Do()
	if !slices.Equal(window.did, []string{"show"}) {
		t.Errorf("%q did %v to the window, want it shown", menu[0].Label, window.did)
	}

	menu[2].Do()
	if *quits != 1 {
		t.Errorf("%q asked to quit %d times, want once", menu[2].Label, *quits)
	}
}

func TestLinesAddedToTheTrayMenuGoBetweenOpenAndQuit(t *testing.T) {
	s, _, _ := started()
	var chosen []string
	s.AddToTray(MenuItem{Label: "First", Do: func() { chosen = append(chosen, "first") }})
	s.AddToTray(MenuItem{Label: "Second", Do: func() { chosen = append(chosen, "second") }})

	menu := s.TrayMenu(nil)

	var labels []string
	for _, item := range menu {
		labels = append(labels, item.Label)
	}
	if want := []string{"Open Inkling", "", "First", "Second", "", "Quit Inkling"}; !slices.Equal(labels, want) {
		t.Fatalf("the tray menu reads %q, want %q", labels, want)
	}
	menu[2].Do()
	menu[3].Do()
	if want := []string{"first", "second"}; !slices.Equal(chosen, want) {
		t.Errorf("choosing the added lines did %v, want %v", chosen, want)
	}
}

func TestTheTraySaysHowMuchIsUnread(t *testing.T) {
	for _, c := range []struct {
		unread       int
		tip, counted string
	}{
		{0, "Inkling", ""},
		{-1, "Inkling", ""},
		{1, "Inkling · 1 unread conversation", "1"},
		{12, "Inkling · 12 unread conversations", "12"},
		{999, "Inkling · 999 unread conversations", "999"},
		{1000, "Inkling · 1000 unread conversations", "999+"},
	} {
		if got := TrayTip(c.unread); got != c.tip {
			t.Errorf("TrayTip(%d) = %q, want %q", c.unread, got, c.tip)
		}
		if got := TrayCount(c.unread); got != c.counted {
			t.Errorf("TrayCount(%d) = %q, want %q", c.unread, got, c.counted)
		}
	}
}
