//go:build production

package main

import "github.com/risadams/inkling/internal/door"

// A release build shuts the client that every Go program is given, before anything else
// runs, so that nothing Inkling is built from makes a request on the quiet (ADR 0008). What
// Inkling itself asks for goes through a Door.
//
// A development build leaves that client open: Wails uses it to wait for the page's
// development server.
func init() { door.ShutDefault() }
