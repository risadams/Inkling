package main

import "syscall"

// letRunningCopyComeForward lets an Inkling that is already running bring its window to the
// front. Windows keeps that right for the program the user has just started, and on a second
// launch that is this one, which is about to hand over to the first and exit (SingleInstance
// in main.go). Without it the first copy's window comes back behind whatever is on screen,
// with its taskbar button flashing.
//
// On a first launch it changes nothing that matters: the right goes back at the next key
// press or click.
func letRunningCopyComeForward() {
	const anyProcess = 0xFFFFFFFF // ASFW_ANY
	// Nothing to do if this fails. Then Inkling wasn't allowed the front either.
	_, _, _ = syscall.NewLazyDLL("user32.dll").NewProc("AllowSetForegroundWindow").Call(anyProcess)
}
