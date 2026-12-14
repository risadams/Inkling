// Command inkling is the Inkling desktop mail and calendar client.
//
// This package is the Wails layer. The work lives in plain packages under internal/. Here they
// are registered as services and joined to the window and the tray, and nothing else happens,
// so the shell stays thin and replaceable (ADR 0001).
package main

import (
	"context"
	"embed"
	"log"
	"os"
	"strings"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/risadams/inkling/internal/about"
	"github.com/risadams/inkling/internal/accounts"
	"github.com/risadams/inkling/internal/bridge"
	"github.com/risadams/inkling/internal/defaultmail"
	"github.com/risadams/inkling/internal/door"
	"github.com/risadams/inkling/internal/frame"
	"github.com/risadams/inkling/internal/links"
	"github.com/risadams/inkling/internal/mailto"
	"github.com/risadams/inkling/internal/printing"
	"github.com/risadams/inkling/internal/shell"
	"github.com/risadams/inkling/internal/update"
	"github.com/risadams/inkling/internal/windows"
)

// The built frontend. The folder must exist before this package compiles: `wails3 build`
// makes it, and so does `npm run build` in frontend/.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// The app's options call the shell, and the shell needs the app's window, so the options
	// reach it through this. It is empty for the first moments of a launch, when there is no
	// window yet to open or to keep from closing.
	var started atomic.Pointer[shell.Shell]
	// Writing to a mailto: address a second launch hands over, once there is a window to
	// write in.
	var writing atomic.Pointer[func(string)]

	// Before the app is made: a second launch exits from inside application.New.
	letRunningCopyComeForward()

	notices := newDesktop()

	// Only Inkling's own page may call Go (ADR 0006): every request to Wails' bridge must carry
	// this launch's key, which the page is handed below, each time it loads.
	gate := bridge.New()

	// Messages are shown in frames that Go serves (ADR 0006). A click on a link in one reaches
	// Go, never the page's own address bar, and the page is told which address was asked for.
	// Go keeps the address and the page asks the user before it is opened (internal/links).
	var app *application.App
	clicked := links.New(
		func(address string) error { return app.Browser.OpenURL(address) },
		func(from, address string) {
			if app != nil {
				app.Event.Emit(frame.LinkEvent, frame.Click{Frame: from, Address: address})
			}
		},
	)
	frames := frame.New(func(from, address string) { links.Clicked(clicked, from, address) })

	// Inkling's one way out to the network (ADR 0008), and where it keeps its data.
	way := door.New()
	folder, err := dataFolder()
	if err != nil {
		log.Fatal(err)
	}
	// The browser is opened once the app exists: sign-in can't begin before the page asks.
	accountService := newAccounts(folder, way, frames,
		func(address string) error { return app.Browser.OpenURL(address) },
		func(path string) error { return app.Browser.OpenFile(path) },
		func(name string) (string, error) {
			return app.Dialog.SaveFile().SetFilename(name).CanCreateDirectories(true).PromptForSingleSelection()
		},
		func() (string, error) {
			return app.Dialog.OpenFile().SetTitle("Save the messages in a folder").CanChooseDirectories(true).
				CanChooseFiles(false).CanCreateDirectories(true).PromptForSingleSelection()
		},
		func() ([]string, error) {
			return app.Dialog.OpenFile().SetTitle("Attach files").CanChooseFiles(true).PromptForMultipleSelection()
		},
		func() (string, error) {
			return app.Dialog.OpenFile().SetTitle("Add events from a file").CanChooseFiles(true).
				AddFilter("Calendar files (*.ics)", "*.ics").PromptForSingleSelection()
		},
		func() (string, error) {
			return app.Dialog.OpenFile().SetTitle("Load settings from a file").CanChooseFiles(true).
				AddFilter("Settings files (*.json)", "*.json").PromptForSingleSelection()
		},
		func() (string, error) {
			return app.Dialog.OpenFile().SetTitle("Import an S/MIME certificate").CanChooseFiles(true).
				AddFilter("Certificate and key (*.p12, *.pfx)", "*.p12;*.pfx").PromptForSingleSelection()
		},
		notices)

	// A message being written, or a conversation being read, can have a window of its own
	// (internal/windows): Inkling's own page, handed the key as the main window is. However it
	// closes, the conversation it showed is closed with it.
	var composeWindows *windows.Service
	composeWindows = windows.New(
		func(name, title, path string) {
			width, height := 760, 760
			if strings.HasPrefix(path, "/#read=") {
				width, height = 900, 820
			}
			w := app.Window.NewWithOptions(application.WebviewWindowOptions{Name: name, Title: title, Width: width, Height: height, URL: path, DefaultContextMenuDisabled: true})
			w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
				w.ExecJS(gate.Script())
			})
			w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
				accountService.CloseView(name)
				windows.Closed(composeWindows, name)
			})
		},
		func(name string) {
			if w, ok := app.Window.GetByName(name); ok {
				w.Close()
			}
		},
	)

	app = application.New(application.Options{
		Name:        about.Name,
		Description: "A desktop mail and calendar client that keeps to itself.",
		Icon:        appIcon,
		Services: []application.Service{
			application.NewService(&about.Service{}),
			application.NewService(&notificationsLifecycle{notices}),
			application.NewService(accountService),
			application.NewService(clicked),
			application.NewService(composeWindows),
			application.NewService(defaultmail.New()),
			// The update check: GitHub's latest release, at start-up and when asked (ADR 0008).
			application.NewService(update.New(way.Client(), func(address string) error { return app.Browser.OpenURL(address) })),
			application.NewService(printing.New(
				func(ctx context.Context, account, threadID, messageID string) (string, error) {
					return accounts.Printable(ctx, accountService, account, threadID, messageID)
				},
				func(ctx context.Context, title, from, to, zone string, shown []accounts.Shown) (string, error) {
					return accounts.PrintableCalendar(ctx, accountService, title, from, to, zone, shown)
				},
				openPrint(func() *application.App { return app }, accountService))),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(assets),
			Middleware: application.ChainMiddleware(gate.Middleware, frames.Middleware),
		},
		// One Inkling at a time. A second launch hands over to the one already running, which
		// brings its window back: that is what starting Inkling means while it sits in the tray.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: about.Identifier,
			OnSecondInstanceLaunch: func(second application.SecondInstanceData) {
				if address, ok := mailto.Find(second.Args); ok {
					if write := writing.Load(); write != nil {
						(*write)(address)
						return
					}
				}
				if inkling := started.Load(); inkling != nil {
					inkling.Open()
				}
			},
		},
		// Every quit comes through here, wherever it started: the tray, the app menu, the Dock.
		ShouldQuit: func() bool {
			if inkling := started.Load(); inkling != nil {
				inkling.Quitting()
			}
			return true
		},
		Mac: application.MacOptions{
			// Closing the window leaves Inkling in the menu bar and the Dock.
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
		Linux: application.LinuxOptions{
			// Without this the id would be "org.wails.inkling". Windows and macOS take
			// theirs from the build assets.
			ApplicationID: about.Identifier,
		},
	})

	// Right-click shows Inkling's own menus or nothing: the web view's own menu (Back, Reload,
	// Save as) is off in a release build, in message frames too, which no script of the page
	// reaches. A development build keeps it, for Inspect, on Shift + right click.
	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:                      about.Name,
		Width:                      1280,
		Height:                     800,
		URL:                        "/",
		DefaultContextMenuDisabled: true,
	})

	// The page is handed the key by script run in the window: no frame and no request can
	// intercept that. A reload loses it, and the runtime reports ready again, so it is handed
	// over each time.
	window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		window.ExecJS(gate.Script())
	})

	inkling := shell.New(mainWindow{window}, app.Quit)
	started.Store(inkling)
	window.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
		if !inkling.CloseRequested() {
			event.Cancel()
		}
	})
	// A click on the Dock icon while the window is closed.
	app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
		inkling.Open()
	})
	addNotifications(app, inkling, notices, accountService)
	showUnread, showComing := addTray(app, inkling)

	// A mailto: link Inkling was started for, as the default mail app: by its arguments on
	// Windows and Linux, and by Apple's event on a Mac, once the app runs.
	write := func(address string) { writeTo(address, accountService, composeWindows, inkling) }
	writing.Store(&write)
	if address, ok := mailto.Find(os.Args[1:]); ok {
		app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) { write(address) })
	}
	app.Event.OnApplicationEvent(events.Common.ApplicationLaunchedWithUrl, func(e *application.ApplicationEvent) {
		if address, ok := mailto.Find([]string{e.Context().URL()}); ok {
			write(address)
		}
	})

	startAccounts(accountService)
	go followUnread(accountService, showUnread)
	go followComing(accountService, showComing)
	err = app.Run()
	accounts.Stop(accountService)
	if err != nil {
		log.Fatal(err)
	}
}

// mainWindow is the app's window, as internal/shell asks for it.
type mainWindow struct {
	window *application.WebviewWindow
}

func (m mainWindow) Show() {
	if m.window.IsMinimised() {
		m.window.UnMinimise()
	}
	m.window.Show().Focus()
}

func (m mainWindow) Hide() {
	m.window.Hide()
}
