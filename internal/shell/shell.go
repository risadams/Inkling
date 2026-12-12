// Package shell decides what Inkling's window and its tray icon do. Closing the window keeps
// Inkling running, and the tray icon brings the window back or quits.
//
// It knows nothing of the toolkit that draws the window and the tray. The Wails layer hands it
// the window and the way to quit, and calls it when something happens (ADR 0001).
package shell

import (
	"fmt"
	"strconv"
	"sync/atomic"

	"github.com/risadams/inkling/internal/about"
)

// Window is as much of the main window as the shell needs.
type Window interface {
	// Show puts the window on screen, restored if it was minimised, and gives it the focus.
	Show()
	// Hide takes the window off the screen and out of the taskbar. It stays loaded.
	Hide()
}

// Shell keeps Inkling running in the tray while its window is closed.
type Shell struct {
	window   Window
	quit     func()
	quitting atomic.Bool
	// Lines other parts of Inkling have added to the tray menu.
	added []MenuItem
}

// New returns the shell for window. quit asks the toolkit to end the app.
func New(window Window, quit func()) *Shell {
	return &Shell{window: window, quit: quit}
}

// CloseRequested is called when the user closes the window, and reports whether the window
// should really close. Until Inkling is quitting it shouldn't. It is hidden instead, and
// Inkling stays in the tray: reminders fire from the local copy, so they only fire while
// Inkling runs (docs/PLAN.md, How the calendar behaves).
func (s *Shell) CloseRequested() bool {
	if s.quitting.Load() {
		return true
	}
	s.window.Hide()
	return false
}

// Open brings the window back. The tray icon, the Dock, a second launch and a notification
// all come through here.
func (s *Shell) Open() {
	s.window.Show()
}

// Quit ends Inkling, whether its window is on screen or hidden.
func (s *Shell) Quit() {
	s.Quitting()
	s.quit()
}

// Quitting records that Inkling is on its way out, so closing the window is no longer turned
// into hiding it. The toolkit calls it for a quit that starts somewhere else: the app menu,
// the Dock, or the system shutting down.
func (s *Shell) Quitting() {
	s.quitting.Store(true)
}

// MenuItem is one line of the tray icon's menu.
type MenuItem struct {
	Label string
	// Do runs when the line is chosen. A dividing line has no label and nothing to do; a
	// line with a label and nothing to do is a heading, shown dimmed.
	Do func()
}

// Divider reports whether the item is a dividing line.
func (item MenuItem) Divider() bool {
	return item.Do == nil && item.Label == ""
}

// Heading reports whether the item is a line that says what follows, and does nothing.
func (item MenuItem) Heading() bool {
	return item.Do == nil && item.Label != ""
}

// AddToTray gives the tray menu lines besides the shell's own. They go between Open and Quit,
// in the order they were added. Add them before the tray icon is made.
func (s *Shell) AddToTray(items ...MenuItem) {
	s.added = append(s.added, items...)
}

// TrayMenu is what the tray icon offers, top to bottom, with the events coming up as Upcoming
// words them: each opens Inkling.
func (s *Shell) TrayMenu(coming []string) []MenuItem {
	menu := []MenuItem{{Label: "Open " + about.Name, Do: s.Open}}
	if len(coming) > 0 {
		menu = append(menu, MenuItem{}, MenuItem{Label: "Coming up"})
		for _, line := range coming {
			menu = append(menu, MenuItem{Label: line, Do: s.Open})
		}
	}
	if len(s.added) > 0 {
		menu = append(menu, MenuItem{})
		menu = append(menu, s.added...)
	}
	return append(menu, MenuItem{}, MenuItem{Label: "Quit " + about.Name, Do: s.Quit})
}

// TrayTip is what the tray icon says when the pointer rests on it: Inkling's name, and how
// many conversations in its inboxes are unread.
func TrayTip(unread int) string {
	switch {
	case unread <= 0:
		return about.Name
	case unread == 1:
		return about.Name + " · 1 unread conversation"
	default:
		return fmt.Sprintf("%s · %d unread conversations", about.Name, unread)
	}
}

// TrayCount is the count beside the macOS menu-bar icon: empty with nothing unread, and
// capped at 999+ so it never crowds the menu bar.
func TrayCount(unread int) string {
	switch {
	case unread <= 0:
		return ""
	case unread > 999:
		return "999+"
	default:
		return strconv.Itoa(unread)
	}
}
