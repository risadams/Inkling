package notify

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// fakeDesktop stands in for the system's notifications. It records what it was asked to do, in
// order, and fails where a test tells it to.
type fakeDesktop struct {
	allowed    bool
	allowedErr error
	defineErr  error

	did     []string
	defined []Kind
	shown   []Notification
}

func (d *fakeDesktop) Allowed() (bool, error) {
	d.did = append(d.did, "allowed?")
	return d.allowed, d.allowedErr
}

func (d *fakeDesktop) Define(kind Kind) error {
	d.did = append(d.did, "define")
	if d.defineErr != nil {
		return d.defineErr
	}
	d.defined = append(d.defined, kind)
	return nil
}

func (d *fakeDesktop) Show(note Notification) error {
	d.did = append(d.did, "show")
	d.shown = append(d.shown, note)
	return nil
}

// started returns a test notification on a desktop that allows notifications, and counts the
// times the window is opened. The time is an evening one, so that a twelve-hour clock shows.
func started() (trial *Trial, desktop *fakeDesktop, opened *int) {
	desktop = &fakeDesktop{allowed: true}
	opened = new(int)
	trial = NewTrial(desktop, func() { *opened++ })
	trial.now = func() time.Time { return time.Date(2026, time.March, 4, 21, 5, 3, 0, time.Local) }
	return trial, desktop, opened
}

func TestSendShowsANotificationWithTwoButtons(t *testing.T) {
	trial, desktop, _ := started()

	if err := trial.Send(); err != nil {
		t.Fatalf("Send: %v", err)
	}

	if want := []string{"allowed?", "define", "show"}; !slices.Equal(desktop.did, want) {
		t.Fatalf("the desktop was asked %v, want %v", desktop.did, want)
	}
	kind, note := desktop.defined[0], desktop.shown[0]
	if want := []Button{{ID: "open", Label: "Open Inkling"}, {ID: "answer", Label: "Answer here"}}; !slices.Equal(kind.Buttons, want) {
		t.Errorf("the buttons are %v, want %v", kind.Buttons, want)
	}
	if note.Kind != kind.ID || kind.ID == "" {
		t.Errorf("the notification is of kind %q and the buttons were defined for %q: it would be shown without them", note.Kind, kind.ID)
	}
	if note.ID == "" || note.Title == "" || note.Body == "" {
		t.Errorf("the notification is missing a part: %+v", note)
	}
}

func TestEachTestNotificationHasAnIDOfItsOwn(t *testing.T) {
	trial, desktop, _ := started()
	at := time.Date(2026, time.March, 4, 21, 5, 3, 0, time.Local)
	trial.now = func() time.Time { at = at.Add(time.Millisecond); return at }

	for range 2 {
		if err := trial.Send(); err != nil {
			t.Fatalf("Send: %v", err)
		}
	}

	// Under one ID the second would replace the first, on the systems that can do that.
	if first, second := desktop.shown[0].ID, desktop.shown[1].ID; first == second {
		t.Errorf("both notifications have the ID %q", first)
	}
}

func TestSendSaysSoWhenNotificationsAreTurnedOff(t *testing.T) {
	trial, desktop, _ := started()
	desktop.allowed = false

	err := trial.Send()

	if !errors.Is(err, ErrNotAllowed) {
		t.Errorf("Send returned %v, want ErrNotAllowed", err)
	}
	if want := []string{"allowed?"}; !slices.Equal(desktop.did, want) {
		t.Errorf("the desktop was asked %v, want only %v", desktop.did, want)
	}
}

func TestSendPassesOnWhyTheSystemCannotNotify(t *testing.T) {
	for _, step := range []string{"allowed?", "define"} {
		t.Run(step, func(t *testing.T) {
			trial, desktop, _ := started()
			reason := errors.New("no notification service on this desktop")
			if step == "allowed?" {
				desktop.allowedErr = reason
			} else {
				desktop.defineErr = reason
			}

			err := trial.Send()

			if !errors.Is(err, reason) {
				t.Errorf("Send returned %v, want it to carry %q", err, reason)
			}
			if len(desktop.shown) != 0 {
				t.Errorf("a notification was shown anyway: %+v", desktop.shown)
			}
		})
	}
}

func TestAnswerHereIsAnsweredWithANotificationAndLeavesTheWindowAlone(t *testing.T) {
	trial, desktop, opened := started()

	if err := trial.Pressed(Press{Kind: "trial", Button: "answer"}); err != nil {
		t.Fatalf("Pressed: %v", err)
	}

	if *opened != 0 {
		t.Errorf("the window was opened %d times: this button answers without it", *opened)
	}
	if len(desktop.shown) != 1 {
		t.Fatalf("%d notifications were shown in answer, want one", len(desktop.shown))
	}
	answer := desktop.shown[0]
	if want := "The button reached Inkling at 21:05:03."; answer.Body != want {
		t.Errorf("the answer reads %q, want %q", answer.Body, want)
	}
	if answer.Kind != "" {
		t.Errorf("the answer is of kind %q, want none: it has no buttons", answer.Kind)
	}
	if slices.Contains(desktop.did, "allowed?") {
		t.Error("the answer asked for permission again: the notification it answers was already allowed")
	}
}

func TestEverythingElseBringsTheWindowBack(t *testing.T) {
	presses := map[string]Press{
		"the Open button":                {Kind: "trial", Button: "open"},
		"the test notification itself":   {Kind: "trial"},
		"the answering notification":     {},
		"a button Inkling doesn't know":  {Kind: "trial", Button: "left over from an older Inkling"},
		"a kind Inkling no longer shows": {Kind: "left over from an older Inkling", Button: "answer"},
	}
	for name, press := range presses {
		t.Run(name, func(t *testing.T) {
			trial, desktop, opened := started()

			if err := trial.Pressed(press); err != nil {
				t.Fatalf("Pressed: %v", err)
			}

			if *opened != 1 {
				t.Errorf("the window was opened %d times, want once", *opened)
			}
			if len(desktop.shown) != 0 {
				t.Errorf("a notification was shown: %+v", desktop.shown)
			}
		})
	}
}
