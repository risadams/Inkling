package main

import (
	"log"

	"github.com/risadams/inkling/internal/accounts"
	"github.com/risadams/inkling/internal/mailto"
	"github.com/risadams/inkling/internal/shell"
	"github.com/risadams/inkling/internal/windows"
)

// writeTo opens a window to write the message a mailto: address asks for, from the first
// account. With no account yet, or an address that can't be read, the main window opens
// instead: there is nothing to write from, or nothing safe to write.
func writeTo(address string, a *accounts.Service, w *windows.Service, inkling *shell.Shell) {
	d, err := mailto.Parse(address)
	if err != nil {
		log.Print(err)
		inkling.Open()
		return
	}
	list := a.State().Accounts
	if len(list) == 0 {
		inkling.Open()
		return
	}
	if err := w.Compose(list[0].Name, d); err != nil {
		log.Print(err)
		inkling.Open()
	}
}
