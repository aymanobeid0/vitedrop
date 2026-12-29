package platform

import (
	"errors"
	"fmt"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	runRegPath         = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName       = "ViteDrop"
	contextMenuKeyPath = `Software\Classes\*\shell\ViteDropSend`
	contextMenuCmdPath = `Software\Classes\*\shell\ViteDropSend\command`
)

// SetStartWithWindows registers or removes ViteDrop from current-user Windows startup.
func SetStartWithWindows(enabled bool, exePath string) error {
	if enabled {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, runRegPath, registry.SET_VALUE)
		if err != nil {
			return fmt.Errorf("open Run key: %w", err)
		}
		defer k.Close()
		cmd := fmt.Sprintf(`"%s" --minimized`, strings.Trim(exePath, `"`))
		return k.SetStringValue(runValueName, cmd)
	}

	k, err := registry.OpenKey(registry.CURRENT_USER, runRegPath, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return err
	}
	defer k.Close()
	if err := k.DeleteValue(runValueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}

// SetContextMenu adds or removes "Send with ViteDrop" in the Windows right-click menu for all files.
func SetContextMenu(enabled bool, exePath string) error {
	cleanExe := strings.Trim(exePath, `"`)
	if enabled {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, contextMenuKeyPath, registry.SET_VALUE)
		if err != nil {
			return fmt.Errorf("create context menu key: %w", err)
		}
		if err := k.SetStringValue("", "Send with ViteDrop"); err != nil {
			k.Close()
			return err
		}
		if err := k.SetStringValue("Icon", fmt.Sprintf(`"%s",0`, cleanExe)); err != nil {
			k.Close()
			return err
		}
		k.Close()

		ck, _, err := registry.CreateKey(registry.CURRENT_USER, contextMenuCmdPath, registry.SET_VALUE)
		if err != nil {
			return fmt.Errorf("create context menu command key: %w", err)
		}
		defer ck.Close()
		return ck.SetStringValue("", fmt.Sprintf(`"%s" --send "%%1"`, cleanExe))
	}

	// Remove subkey first, then parent key.
	if err := registry.DeleteKey(registry.CURRENT_USER, contextMenuCmdPath); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, contextMenuKeyPath); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
