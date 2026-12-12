package main

import (
	"context"
	_ "embed"
	"runtime"
	"slices"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/risadams/inkling/internal/about"
	"github.com/risadams/inkling/internal/accounts"
	"github.com/risadams/inkling/internal/shell"
)

// The sealed drop, drawn by frontend/scripts/icons.mjs from build/icons: on its paper tile for
// Windows and Linux, and in one colour for the macOS menu bar, which tints it to suit.
var (
	//go:embed build/icons/tray.png
	trayIcon []byte
	//go:embed build/icons/tray-unread.png
	trayUnread []byte
	//go:embed build/icons/tray-template.png
	trayTemplate []byte
	//go:embed build/appicon.png
	appIcon []byte
)

// addTray puts Inkling's icon in the tray, which on macOS is the menu bar, with the menu the
// shell asks for. It returns how to show the inboxes' unread count there: in the tooltip
// everywhere; as a rose dot on the icon on Windows and Linux; as a number beside the icon in
// the macOS menu bar.
func addTray(app *application.App, inkling *shell.Shell) (showUnread func(int), showComing func([]string)) {
	tray := app.SystemTray.New()
	tray.SetTooltip(about.Name)
	if runtime.GOOS == "darwin" {
		// A template icon takes the menu bar's own colour, light or dark.
		tray.SetTemplateIcon(trayTemplate)
	} else {
		tray.SetIcon(trayIcon)
	}

	// The menu is made again when the events coming up change.
	makeMenu := func(coming []string) *application.Menu {
		menu := app.NewMenu()
		for _, item := range inkling.TrayMenu(coming) {
			switch {
			case item.Divider():
				menu.AddSeparator()
			case item.Heading():
				menu.Add(item.Label).SetEnabled(false)
			default:
				menu.Add(item.Label).OnClick(func(*application.Context) { item.Do() })
			}
		}
		return menu
	}
	tray.SetMenu(makeMenu(nil))
	var shown []string
	showComing = func(coming []string) {
		if slices.Equal(coming, shown) {
			return
		}
		shown = coming
		tray.SetMenu(makeMenu(coming))
	}

	// On Windows and Linux a click on the icon opens the app and a right-click opens the menu.
	// On macOS a click on a menu-bar icon opens its menu, which is what Wails does when it is
	// given no click handler.
	if runtime.GOOS != "darwin" {
		tray.OnClick(inkling.Open)
	}

	showUnread = func(unread int) {
		tray.SetTooltip(shell.TrayTip(unread))
		switch {
		case runtime.GOOS == "darwin":
			tray.SetLabel(shell.TrayCount(unread))
		case unread > 0:
			tray.SetIcon(trayUnread)
		default:
			tray.SetIcon(trayIcon)
		}
	}
	return showUnread, showComing
}

// followComing keeps the events coming up in the tray menu, from the calendars kept here,
// looking each minute.
func followComing(service *accounts.Service, show func([]string)) {
	for {
		now := time.Now()
		due := accounts.Upcoming(context.Background(), service, now, now.Add(24*time.Hour))
		events := make([]shell.Event, 0, len(due))
		for _, d := range due {
			events = append(events, shell.Event{Summary: d.Summary, Starts: d.Starts, Ends: d.Ends, AllDay: d.AllDay})
		}
		show(shell.Upcoming(events, now))
		time.Sleep(time.Minute)
	}
}
