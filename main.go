package main

import (
	"embed"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

	"github.com/zantsun/rbb/internal/config"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()

	// Closing the window hides it to the tray unless the user turned that off.
	hideOnClose := true
	if cfg, err := config.Load(); err == nil {
		hideOnClose = cfg.MinimizeToTrayEnabled()
	}

	err := wails.Run(&options.App{
		Title:             "Rust Big Brother",
		Width:             1100,
		Height:            720,
		MinWidth:          800,
		MinHeight:         500,
		HideWindowOnClose: hideOnClose,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind:       []any{app},
	})
	if err != nil {
		panic(err)
	}
}
