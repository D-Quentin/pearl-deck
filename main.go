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
		BackgroundColour: &options.RGBA{R: 10, G: 11, B: 14, A: 255},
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
				DarkModeTitleBar:         windows.RGB(10, 11, 14),
				DarkModeTitleBarInactive: windows.RGB(14, 16, 21),
				DarkModeTitleText:        windows.RGB(243, 245, 248),
				DarkModeBorder:           windows.RGB(28, 32, 42),
			},
		},
	})
	if err != nil {
		log.Fatalf("wails run error: %v", err)
	}
}
