package main

import (
	"fmt"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"vitedrop/desktop/internal/config"
	"vitedrop/desktop/internal/history"
	"vitedrop/desktop/internal/platform"
)

func (a *App) GetAppState() AppState {
	var state AppState
	state.History = []history.Entry{}
	_ = daemonRequest("GET", "/api/local/state", nil, &state)
	return state
}

func (a *App) EnableFirewall() (bool, error) {
	var resp struct {
		OK bool `json:"ok"`
	}
	err := daemonRequest("POST", "/api/local/firewall", nil, &resp)
	return resp.OK, err
}

func (a *App) GetPairingInfo() (PairingInfo, error) {
	var info PairingInfo
	err := daemonRequest("GET", "/api/local/pairing", nil, &info)
	return info, err
}

func (a *App) RegenerateToken() (PairingInfo, error) {
	var info PairingInfo
	err := daemonRequest("POST", "/api/local/regenerate-token", nil, &info)
	return info, err
}

func (a *App) UpdateSettings(patch SettingsPatch) (config.Config, error) {
	var updated config.Config
	err := daemonRequest("POST", "/api/local/settings", patch, &updated)
	return updated, err
}

func (a *App) PickInboxFolder() (string, error) {
	if a.ctx == nil {
		return "", fmt.Errorf("app context unavailable")
	}
	state := a.GetAppState()
	dir, err := wailsruntime.OpenDirectoryDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title:            "Select ViteDrop Inbox Folder",
		DefaultDirectory: state.Config.InboxDir,
	})
	if err != nil || dir == "" {
		return "", err
	}
	if _, err := a.UpdateSettings(SettingsPatch{InboxDir: &dir}); err != nil {
		return "", err
	}
	return dir, nil
}

func (a *App) SendTextToPhone(text string) error {
	return daemonRequest("POST", "/api/local/send-text", map[string]string{"text": text}, nil)
}

func (a *App) SendFilesToPhone(paths []string) error {
	var firstErr error
	for _, p := range paths {
		if err := daemonRequest("POST", "/api/local/send-file", map[string]string{"path": p}, nil); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (a *App) PickAndSendFiles() error {
	if a.ctx == nil {
		return fmt.Errorf("app context unavailable")
	}
	files, err := wailsruntime.OpenMultipleFilesDialog(a.ctx, wailsruntime.OpenDialogOptions{
		Title: "Select files to send with ViteDrop",
	})
	if err != nil || len(files) == 0 {
		return err
	}
	return a.SendFilesToPhone(files)
}

func (a *App) OpenFile(path string) error   { return platform.OpenFile(path) }
func (a *App) OpenFolder(path string) error { return platform.OpenFolder(path) }
func (a *App) CopyText(text string) error   { return platform.SetClipboardText(text) }

func (a *App) ClearHistory() error {
	return daemonRequest("POST", "/api/local/clear-history", nil, nil)
}
