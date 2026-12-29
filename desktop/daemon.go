package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"

	"vitedrop/desktop/internal/config"
	"vitedrop/desktop/internal/history"
	"vitedrop/desktop/internal/netinfo"
	"vitedrop/desktop/internal/platform"
	"vitedrop/desktop/internal/server"
	"vitedrop/desktop/internal/transfer"
)

const createNoWindow = 0x08000000

func runDaemon(iconBytes []byte) {
	dataDir := filepath.Join(config.DefaultInboxDir, ".vitedrop")
	cfgStore, err := config.NewStore(dataDir)
	if err != nil {
		fmt.Printf("ViteDrop daemon config error: %v\n", err)
		return
	}
	if isDaemonAlive(cfgStore.Get().HTTPPort) {
		return
	}

	histStore, err := history.NewStore(dataDir)
	if err != nil {
		fmt.Printf("ViteDrop daemon history error: %v\n", err)
		return
	}
	mgr, err := transfer.NewManager(cfgStore.Get().InboxDir)
	if err != nil {
		fmt.Printf("ViteDrop daemon transfer error: %v\n", err)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var srv *server.Server
	sendText := func(text string) error {
		trimmed := strings.TrimSpace(text)
		if trimmed == "" {
			return fmt.Errorf("text cannot be empty")
		}
		err := srv.PushText(trimmed)
		status := "sent"
		if err != nil {
			status = "failed"
		}
		if entry, hErr := histStore.Add(history.Entry{
			Kind: "text", Direction: "out", Title: trimmed, Text: trimmed,
			Sender: cfgStore.Get().DeviceName, Status: status,
		}); hErr == nil {
			srv.EmitLocalEvent("history:added", entry)
		}
		return err
	}

	sendFile := func(filePath string) error {
		offer, err := mgr.RegisterOutbound(filePath)
		if err != nil {
			return err
		}
		pushErr := srv.PushFileOffer(offer)
		status := "sent"
		if pushErr != nil {
			status = "failed"
		}
		kind := "file"
		if strings.HasPrefix(offer.MimeType, "image/") || strings.HasPrefix(offer.MimeType, "video/") {
			kind = "media"
		}
		if entry, hErr := histStore.Add(history.Entry{
			Kind: kind, Direction: "out", Title: offer.FileName, FilePath: offer.FilePath,
			SizeBytes: offer.FileSize, Sender: cfgStore.Get().DeviceName, Status: status,
		}); hErr == nil {
			srv.EmitLocalEvent("history:added", entry)
		}
		return pushErr
	}

	enableFirewall := func() (bool, error) {
		c := cfgStore.Get()
		if platform.HasFirewallRules(c.HTTPPort, c.UDPPort) {
			return true, nil
		}
		if err := platform.EnsureFirewallRules(c.HTTPPort, c.UDPPort); err != nil {
			return false, err
		}
		for i := 0; i < 10; i++ {
			time.Sleep(500 * time.Millisecond)
			if platform.HasFirewallRules(c.HTTPPort, c.UDPPort) {
				srv.EmitLocalEvent("firewall:changed", true)
				return true, nil
			}
		}
		ok := platform.HasFirewallRules(c.HTTPPort, c.UDPPort)
		srv.EmitLocalEvent("firewall:changed", ok)
		return ok, nil
	}

	updateSettings := func(raw json.RawMessage) (any, error) {
		var patch SettingsPatch
		if err := json.Unmarshal(raw, &patch); err != nil {
			return nil, err
		}
		updated, err := cfgStore.Update(func(c *config.Config) {
			if patch.InboxDir != nil && strings.TrimSpace(*patch.InboxDir) != "" {
				c.InboxDir = strings.TrimSpace(*patch.InboxDir)
			}
			if patch.AutoCopyText != nil {
				c.AutoCopyText = *patch.AutoCopyText
			}
			if patch.StartWithWindows != nil {
				c.StartWithWindows = *patch.StartWithWindows
			}
			if patch.MinimizeToTray != nil {
				c.MinimizeToTray = *patch.MinimizeToTray
			}
			if patch.ContextMenuEnabled != nil {
				c.ContextMenuEnabled = *patch.ContextMenuEnabled
			}
			if patch.Theme != nil && (*patch.Theme == "dark" || *patch.Theme == "light") {
				c.Theme = *patch.Theme
			}
			if patch.DeviceName != nil && strings.TrimSpace(*patch.DeviceName) != "" {
				c.DeviceName = strings.TrimSpace(*patch.DeviceName)
			}
		})
		if err != nil {
			return updated, err
		}
		if patch.InboxDir != nil {
			if err := mgr.SetInboxDir(updated.InboxDir); err != nil {
				return updated, err
			}
		}
		if exePath, exeErr := os.Executable(); exeErr == nil {
			if patch.StartWithWindows != nil {
				_ = platform.SetStartWithWindows(updated.StartWithWindows, exePath)
			}
			if patch.ContextMenuEnabled != nil {
				_ = platform.SetContextMenu(updated.ContextMenuEnabled, exePath)
			}
		}
		return updated, nil
	}

	srv = server.New(cfgStore, histStore, mgr, server.Hooks{
		OnProgress: func(ev transfer.ProgressEvent) {
			srv.EmitLocalEvent("transfer:progress", ev)
		},
		OnHistoryAdded: func(entry history.Entry) {
			srv.EmitLocalEvent("history:added", entry)
		},
		OnPeerChanged: func(peer server.PeerInfo) {
			srv.EmitLocalEvent("peer:changed", peer)
		},
		OnTextReceived: func(text, sender string) bool {
			copied := false
			if cfgStore.Get().AutoCopyText && platform.SetClipboardText(text) == nil {
				copied = true
			}
			title := "Text received"
			if sender != "" {
				title = "Text from " + sender
			}
			if copied {
				title += " (copied)"
			}
			preview := text
			if len(preview) > 120 {
				preview = preview[:117] + "..."
			}
			platform.ShowToast(title, preview, "", "")
			return copied
		},
		OnFileReceived: func(res transfer.CompletionResult) {
			title := "Received " + res.FileName
			if res.Sender != "" {
				title = fmt.Sprintf("From %s: %s", res.Sender, res.FileName)
			}
			msg := fmt.Sprintf("Saved to %s (%.1f MB/s)", filepath.Dir(res.SavedPath), res.SpeedMBs)
			platform.ShowToast(title, msg, res.SavedPath, filepath.Dir(res.SavedPath))
		},
		OnLocalSendFile: sendFile,
		OnLocalSendText: sendText,
		OnLocalGetState: func() any {
			c := cfgStore.Get()
			return AppState{
				Config:     c,
				LocalIP:    netinfo.GetBestLocalIP(),
				AllIPs:     netinfo.GetAllLocalIPs(),
				Peer:       srv.ConnectedPeer(),
				History:    histStore.List(),
				FirewallOK: platform.HasFirewallRules(c.HTTPPort, c.UDPPort),
			}
		},
		OnLocalUpdateSettings: updateSettings,
		OnLocalEnableFirewall: enableFirewall,
	})

	if err := srv.Start(ctx); err != nil {
		fmt.Printf("ViteDrop daemon start error: %v\n", err)
		return
	}

	var uiMu sync.Mutex
	var uiRunning bool
	launchUI := func() {
		uiMu.Lock()
		if uiRunning {
			uiMu.Unlock()
			return
		}
		exePath, err := os.Executable()
		if err != nil {
			uiMu.Unlock()
			return
		}
		cmd := exec.Command(exePath, "--ui")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
		if err := cmd.Start(); err != nil {
			uiMu.Unlock()
			return
		}
		uiRunning = true
		uiMu.Unlock()

		go func() {
			_ = cmd.Wait()
			uiMu.Lock()
			uiRunning = false
			uiMu.Unlock()
			debug.FreeOSMemory()
		}()
	}

	platform.StartTray(
		iconBytes,
		launchUI,
		func() { _ = platform.OpenFolder(cfgStore.Get().InboxDir) },
		func() { cancel() },
	)

	go platform.WatchSleepAndNetwork(ctx, func(reason, newIP string) {
		_ = srv.RestartUDP()
		srv.EmitLocalEvent("network:changed", map[string]string{"reason": reason, "ip": newIP})
	})

	go func() {
		c := cfgStore.Get()
		if !platform.HasFirewallRules(c.HTTPPort, c.UDPPort) {
			_, _ = enableFirewall()
		}
	}()

	debug.FreeOSMemory()
	<-ctx.Done()
	platform.StopTray()
	shCtx, shCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer shCancel()
	_ = srv.Shutdown(shCtx)
}
