package main

import (
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/risadams/inkling/internal/accounts"
)

// openPrint opens a window on a document to print (internal/printing). It isn't Inkling's
// page, so it is never handed the bridge's key, and the document allows no script. Once it
// has loaded, the system's print dialog opens over it; once it closes, the document is
// forgotten. Each system says it has loaded by an event of its own.
func openPrint(app func() *application.App, a *accounts.Service) func(address, title string) {
	return func(address, title string) {
		w := app().Window.NewWithOptions(application.WebviewWindowOptions{Title: title, Width: 820, Height: 900, URL: address, DefaultContextMenuDisabled: true})
		var once sync.Once
		printIt := func(*application.WindowEvent) {
			once.Do(func() { go func() { _ = w.Print() }() })
		}
		for _, loaded := range []events.WindowEventType{events.Windows.WebViewNavigationCompleted, events.Mac.WebViewDidFinishNavigation, events.Linux.WindowLoadFinished} {
			w.OnWindowEvent(loaded, printIt)
		}
		w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
			accounts.Forget(a, address)
		})
	}
}
