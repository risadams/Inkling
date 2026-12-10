//go:build !windows

package main

// letRunningCopyComeForward is only needed on Windows. macOS brings a running app forward
// itself, and on Linux the desktop decides.
func letRunningCopyComeForward() {}
