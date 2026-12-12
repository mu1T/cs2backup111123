package main

import (
	"embed"
	"os"
	"strings"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed img/app_icon.ico
var trayIcon []byte

const singleInstanceUniqueID = "cs2backup-config-sync-single-instance"

func hasAutostartArg(args []string) bool {
	for _, arg := range args {
		if strings.EqualFold(strings.TrimSpace(arg), "--autostart") {
			return true
		}
	}
	return false
}

func newAppOptions(app *App) *options.App {
	return &options.App{
		Title:     "CS2个人配置备份工具",
		Width:     1360,
		Height:    850,
		MinWidth:  1080,
		MinHeight: 680,
		StartHidden: app.startHidden,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 32, G: 32, B: 32, A: 255},
		OnStartup:        app.startup,
		OnDomReady:       app.domReady,
		OnBeforeClose:    app.beforeClose,
		OnShutdown:       app.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               singleInstanceUniqueID,
			OnSecondInstanceLaunch: app.onSecondInstanceLaunch,
		},
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
			Theme:                windows.Dark,
		},
	}
}

func main() {
	// Create an instance of the app structure
	app := NewApp()
	app.SetAssets(assets)
	app.setTrayIcon(trayIcon)
	if hasAutostartArg(os.Args[1:]) && app.GetAppSettings().MinimizeToTray {
		app.startHidden = true
	}

	// Create application with options
	err := wails.Run(newAppOptions(app))

	if err != nil {
		println("Error:", err.Error())
	}
}
