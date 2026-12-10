// Package about says what this program is: its name, its identifier and the version of this
// build.
package about

import "github.com/risadams/inkling/internal/version"

// Name is what the app is called on screen. It is a working name (docs/PLAN.md, House rules).
const Name = "Inkling"

// Identifier names the app to the operating system. The keychain entries, the notifications
// and the data folder all hang off it, so it is hard to change once anyone has run a build.
// build/config.yml carries the same value for the installers and bundles, and a test in
// internal/houserules holds the two together.
const Identifier = "com.risadams.inkling"

// Service is what the page can ask about this build. The shell registers it; nothing here
// knows about the shell.
type Service struct{}

// Version returns the version of this build, such as "0.1.0", or "0.1.0-dev" for a build that
// isn't a release.
func (*Service) Version() string {
	return version.Version
}
