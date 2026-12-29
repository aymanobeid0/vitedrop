package main

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/gorilla/websocket"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"vitedrop/desktop/internal/config"
	"vitedrop/desktop/internal/history"
	"vitedrop/desktop/internal/server"
)

// AppState is returned to the frontend on load.
type AppState struct {
	Config     config.Config   `json:"config"`
	LocalIP    string          `json:"localIp"`
	AllIPs     []string        `json:"allIps"`
	Peer       server.PeerInfo `json:"peer"`
	History    []history.Entry `json:"history"`
	FirewallOK bool            `json:"firewallOk"`
}

// PairingInfo includes both the QR PNG data URL and raw payload.
type PairingInfo struct {
	Payload server.PairingPayload `json:"payload"`
	QRImage string                `json:"qrImage"`
}

// SettingsPatch updates any subset of user-editable settings.
type SettingsPatch struct {
	InboxDir           *string `json:"inboxDir,omitempty"`
	AutoCopyText       *bool   `json:"autoCopyText,omitempty"`
	StartWithWindows   *bool   `json:"startWithWindows,omitempty"`
	MinimizeToTray     *bool   `json:"minimizeToTray,omitempty"`
	ContextMenuEnabled *bool   `json:"contextMenuEnabled,omitempty"`
	Theme              *string `json:"theme,omitempty"`
	DeviceName         *string `json:"deviceName,omitempty"`
}

// App is the lightweight Wails GUI client connected to the ViteDrop --daemon process.
// Closing the window terminates this process cleanly, releasing 100% of WebView2 RAM.
type App struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	runCtx, cancel := context.WithCancel(ctx)
	a.cancel = cancel
	go a.listenDaemonEvents(runCtx)
}

func (a *App) shutdown(_ context.Context) {
	if a.cancel != nil {
		a.cancel()
	}
}

func (a *App) listenDaemonEvents(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		cfg, err := loadLocalConfig()
		if err != nil {
			time.Sleep(1 * time.Second)
			continue
		}
		wsURL := fmt.Sprintf("ws://127.0.0.1:%d/api/local/events?token=%s", cfg.HTTPPort, cfg.Token)
		conn, _, err := websocket.DefaultDialer.DialContext(ctx, wsURL, nil)
		if err != nil {
			time.Sleep(800 * time.Millisecond)
			continue
		}
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				break
			}
			var evt struct {
				Name string          `json:"name"`
				Data json.RawMessage `json:"data"`
			}
			if json.Unmarshal(raw, &evt) == nil && evt.Name != "" && a.ctx != nil {
				var decoded any
				_ = json.Unmarshal(evt.Data, &decoded)
				wailsruntime.EventsEmit(a.ctx, evt.Name, decoded)
			}
		}
		_ = conn.Close()
		time.Sleep(600 * time.Millisecond)
	}
}

// MinimizeToTray exits the UI process so WebView2 releases all RAM while --daemon stays in Tray.
func (a *App) MinimizeToTray() {
	if a.ctx != nil {
		wailsruntime.Quit(a.ctx)
	}
}

// MinimizeWindow minimizes the frameless window to the taskbar.
func (a *App) MinimizeWindow() {
	if a.ctx != nil {
		wailsruntime.WindowMinimise(a.ctx)
	}
}

// ToggleMaximize toggles between maximized and normal window size.
func (a *App) ToggleMaximize() {
	if a.ctx != nil {
		wailsruntime.WindowToggleMaximise(a.ctx)
	}
}

// QuitApp exits this UI process.
func (a *App) QuitApp() {
	if a.ctx != nil {
		wailsruntime.Quit(a.ctx)
	}
}
