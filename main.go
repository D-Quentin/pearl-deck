package main

import (
	"embed"
	"io/fs"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend
var embeddedAssets embed.FS

func main() {
	frontendFS, err := fs.Sub(embeddedAssets, "frontend")
	if err != nil {
		log.Fatalf("load embedded frontend: %v", err)
	}

	app := NewApp()

	err = wails.Run(&options.App{
		Title:            "PearlDeck — Pearl Mining Manager",
		Width:            1280,
		Height:           820,
		MinWidth:         1020,
		MinHeight:        680,
		BackgroundColour: &options.RGBA{R: 10, G: 14, B: 23, A: 255},
		AssetServer: &assetserver.Options{
			Assets: frontendFS,
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                windows.Dark,
			CustomTheme: &windows.ThemeSettings{
				DarkModeTitleBar:         windows.RGB(10, 14, 23),
				DarkModeTitleBarInactive: windows.RGB(14, 19, 31),
				DarkModeTitleText:        windows.RGB(238, 244, 255),
				DarkModeBorder:           windows.RGB(32, 46, 72),
			},
		},
	})
	if err != nil {
		log.Fatalf("wails run error: %v", err)
	}
}
