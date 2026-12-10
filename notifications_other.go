//go:build !windows

package main

// notificationsSwitchedOff is only needed on Windows. On macOS and Linux the notification
// service's own answer is the system's.
func notificationsSwitchedOff(string) bool { return false }
