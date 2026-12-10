// Command inkling is the Inkling desktop mail and calendar client.
//
// This file is the Wails layer. The work lives in plain packages under internal/; here they
// are registered as services and nothing else happens, so the shell stays thin and replaceable
// (ADR 0001).
package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/risadams/inkling/internal/about"
)

// The built frontend. The folder must exist before this package compiles: `wails3 build`
// makes it, and so does `npm run build` in frontend/.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := application.New(application.Options{
		Name:        about.Name,
		Description: "A desktop mail and calendar client that keeps to itself.",
		Services: []application.Service{
			application.NewService(&about.Service{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			// Closing the window quits, as it does on Windows and Linux. That changes when
			// there is a tray to keep running in (#10).
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		Linux: application.LinuxOptions{
			// Without this the id would be "org.wails.inkling". Windows and macOS take
			// theirs from the build assets.
			ApplicationID: about.Identifier,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  about.Name,
		Width:  1280,
		Height: 800,
		URL:    "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
