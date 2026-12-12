// Package notify shows desktop notifications and acts on the buttons pressed on them.
//
// It knows nothing of the toolkit or of the operating system. The Wails layer hands it the
// system's notifications as a Desktop, and passes on what the user pressed (ADR 0001).
package notify

// Desktop is as much of the operating system's notifications as Inkling needs.
type Desktop interface {
	// Allowed reports whether Inkling may show notifications. Where the system leaves that to
	// the user, they are asked the first time and the answer is remembered.
	Allowed() (bool, error)
	// Define tells the system which buttons a kind of notification carries. Defining a kind
	// again replaces it.
	Define(kind Kind) error
	// Show puts a notification on screen. Its kind, if it has one, must have been defined.
	Show(note Notification) error
}

// Kind is a sort of notification. The ones of a kind carry the same buttons.
type Kind struct {
	ID      string
	Buttons []Button
}

// Button is a button on a notification.
type Button struct {
	ID    string
	Label string
}

// Notification is one notification.
type Notification struct {
	// ID tells notifications apart. Where the system can, showing a second one under the same
	// ID replaces the first.
	ID string
	// Kind names the buttons it carries. A notification of no kind has none.
	Kind  string
	Title string
	Body  string
}

// Press is what the user did with a notification.
type Press struct {
	// ID is the notification's, as it was shown.
	ID string
	// Kind is the kind of the notification, as it was shown.
	Kind string
	// Button is the ID of the button pressed. It is empty when the notification itself was
	// clicked.
	Button string
}
