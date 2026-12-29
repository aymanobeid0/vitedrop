package main

import (
	"embed"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/windows/icon.ico
var trayIcon []byte

func main() {
	var mode string
	var pendingSend string

	args := os.Args[1:]
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--daemon":
			mode = "daemon"
		case "--ui":
			mode = "ui"
		case "--minimized":
			mode = "minimized"
		case "--send":
			mode = "send"
			if i+1 < len(args) {
				pendingSend = args[i+1]
				i++
			}
		}
	}

	switch mode {
	case "daemon":
		runDaemon(trayIcon)
		return
	case "minimized":
		_ = ensureDaemonRunning()
		return
	case "send":
		if pendingSend != "" {
			_ = ensureDaemonRunning()
			_ = daemonRequest("POST", "/api/local/send-file", map[string]string{"path": pendingSend}, nil)
		}
		return
	case "ui":
		// Spawned by the running daemon when user clicks System Tray icon.
	default:
		_ = ensureDaemonRunning()
	}

	app := NewApp()
	err := wails.Run(&options.App{
		Title:     "ViteDrop",
		Width:     980,
		Height:    640,
		MinWidth:  780,
		MinHeight: 540,
		Frameless: true,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 23, G: 25, B: 30, A: 1},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		DragAndDrop: &options.DragAndDrop{
			EnableFileDrop:     true,
			DisableWebViewDrop: false,
			CSSDropProperty:    "--wails-drop-target",
			CSSDropValue:       "drop",
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
		},
		Bind: []interface{}{
			app,
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
