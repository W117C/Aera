package main

import (
	"context"
	"embed"
	"runtime/debug"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// Keep Go runtime heap compact and return freed pages promptly to macOS.
	debug.SetGCPercent(35)
	debug.SetMemoryLimit(28 << 20)

	app := NewApp()

	err := wails.Run(&options.App{
		Title:            "Aera",
		Width:            1080,
		Height:           740,
		MinWidth:         840,
		MinHeight:        580,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 19, G: 26, B: 43, A: 0},
		OnStartup:        app.startup,
		OnDomReady:       app.domReady,
		OnBeforeClose: func(ctx context.Context) (prevent bool) {
			// True quit-on-close: NEVER call wailsRuntime.Quit(ctx) inside OnBeforeClose because Wails'
			// Quit() invokes OnBeforeClose again (causing an infinite recursion hang on Cmd+Q / close).
			// Returning false lets Wails terminate the window & process cleanly once.
			app.beginShutdown()
			return false
		},
		OnShutdown:       app.shutdown,
		Bind: []any{
			app,
		},
		Mac: &mac.Options{
			TitleBar:             mac.TitleBarHiddenInset(),
			Appearance:           mac.NSAppearanceNameDarkAqua,
			WebviewIsTransparent: true,
			WindowIsTranslucent:  true,
			About: &mac.AboutInfo{
				Title: "Aera",
				Message: "Open-source macOS cleaner, disk lens, deep auditor & live hardware monitor.\n" +
					"Copyright © 2026 W117C & Upstream Mole Contributors (tw93/Mole).\n" +
					"Licensed under GNU GPL-3.0. Distributed WITHOUT ANY WARRANTY.\n" +
					"Independent community project; not affiliated with Mole / mole.fit.\n" +
					"Source: https://github.com/W117C/Aera",
			},
		},
	})

	if err != nil {
		println("Error:", err.Error())
	}
}
