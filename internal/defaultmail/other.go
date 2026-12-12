//go:build !windows && !linux

package defaultmail

// On a Mac, Apple has the user choose in Mail's settings; Inkling says it handles mailto: in
// its Info.plist, so it is offered there.
func here() system {
	return system{how: "On a Mac, choose Inkling in Mail: Mail → Settings → General → Default email reader."}
}
