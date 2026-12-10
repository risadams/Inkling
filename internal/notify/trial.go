package notify

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/risadams/inkling/internal/about"
)

// ErrNotAllowed says the system won't let Inkling show notifications. The user turned them off,
// or said no when asked.
var ErrNotAllowed = errors.New("notifications are turned off for " + about.Name + " in the system's settings")

const (
	trialKind = "trial"
	// Brings the window back, as a click on the notification itself does.
	openButton = "open"
	// Answers with a second notification and leaves the window where it is, closed or not.
	answerButton = "answer"
)

// Trial is the test notification: one a person sends themselves, to see that notifications
// arrive and that their buttons reach Inkling. It is what the shell proof is tried with
// (docs/PLAN.md, The five proofs).
type Trial struct {
	desktop Desktop
	open    func()
	now     func() time.Time
}

// NewTrial returns the test notification for desktop. open brings Inkling's window back.
func NewTrial(desktop Desktop, open func()) *Trial {
	return &Trial{desktop: desktop, open: open, now: time.Now}
}

// Send shows the test notification.
func (t *Trial) Send() error {
	allowed, err := t.desktop.Allowed()
	if err != nil {
		return fmt.Errorf("asking the system whether %s may show notifications: %w", about.Name, err)
	}
	if !allowed {
		return ErrNotAllowed
	}
	kind := Kind{ID: trialKind, Buttons: []Button{
		{ID: openButton, Label: "Open " + about.Name},
		{ID: answerButton, Label: "Answer here"},
	}}
	if err := t.desktop.Define(kind); err != nil {
		return fmt.Errorf("telling the system about the notification's buttons: %w", err)
	}
	return t.desktop.Show(Notification{
		ID:    t.id("trial"),
		Kind:  trialKind,
		Title: "A test notification",
		Body:  "Press a button to check that it reaches " + about.Name + ".",
	})
}

// Pressed acts on what the user did with a notification. Answer here is answered where the
// user is, with a second notification, and the window is left alone: that is the button that
// shows a press reaching Inkling while its window is closed. Anything else brings the window
// back, which is what a click on a notification is for.
func (t *Trial) Pressed(press Press) error {
	if press.Kind == trialKind && press.Button == answerButton {
		return t.desktop.Show(Notification{
			ID:    t.id("heard"),
			Title: about.Name + " heard that",
			Body:  "The button reached " + about.Name + " at " + t.now().Format("15:04:05") + ".",
		})
	}
	t.open()
	return nil
}

// id returns an ID that no earlier notification of this sort has.
func (t *Trial) id(sort string) string {
	return sort + "-" + strconv.FormatInt(t.now().UnixNano(), 36)
}
