package main

import (
	_ "embed"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/risadams/inkling/internal/about"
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
func addTray(app *application.App, inkling *shell.Shell) (showUnread func(int)) {
	tray := app.SystemTray.New()
	tray.SetTooltip(about.Name)
	if runtime.GOOS == "darwin" {
		// A template icon takes the menu bar's own colour, light or dark.
		tray.SetTemplateIcon(trayTemplate)
	} else {
		tray.SetIcon(trayIcon)
	}

	menu := app.NewMenu()
	for _, item := range inkling.TrayMenu() {
		if item.Divider() {
			menu.AddSeparator()
			continue
		}
		menu.Add(item.Label).OnClick(func(*application.Context) { item.Do() })
	}
	tray.SetMenu(menu)

	// On Windows and Linux a click on the icon opens the app and a right-click opens the menu.
	// On macOS a click on a menu-bar icon opens its menu, which is what Wails does when it is
	// given no click handler.
	if runtime.GOOS != "darwin" {
		tray.OnClick(inkling.Open)
	}

	return func(unread int) {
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
}
