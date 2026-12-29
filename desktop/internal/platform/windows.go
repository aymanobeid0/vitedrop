package platform

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"git.sr.ht/~jackmordaunt/go-toast/v2"
	"vitedrop/desktop/internal/netinfo"
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
)

// SetClipboardText writes full UTF-16 text (Arabic, emoji, URLs) to the Windows clipboard without CGO.
func SetClipboardText(text string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	utf16Data, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	byteLen := uintptr(len(utf16Data) * 2)

	// Retry OpenClipboard briefly in case another app holds it momentarily.
	var opened bool
	for i := 0; i < 10; i++ {
		r, _, _ := procOpenClipboard.Call(0)
		if r != 0 {
			opened = true
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if !opened {
		return fmt.Errorf("failed to open Windows clipboard")
	}
	defer procCloseClipboard.Call()

	if r, _, err := procEmptyClipboard.Call(); r == 0 {
		return fmt.Errorf("EmptyClipboard failed: %w", err)
	}

	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc failed: %w", err)
	}

	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("GlobalLock failed: %w", err)
	}

	dst := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(utf16Data))
	copy(dst, utf16Data)
	procGlobalUnlock.Call(hMem)

	if r, _, err := procSetClipboardData.Call(cfUnicodeText, hMem); r == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData failed: %w", err)
	}
	// Ownership of hMem transfers to Windows on success; do not free it.
	return nil
}

// ShowToast displays a native Windows 11 Toast notification asynchronously.
func ShowToast(title, message, filePath, folderPath string) {
	go func() {
		n := toast.Notification{
			AppID: "ViteDrop",
			Title: title,
			Body:  message,
		}
		var actions []toast.Action
		if filePath != "" {
			actions = append(actions, toast.Action{
				Type:      toast.Protocol,
				Content:   "Open File",
				Arguments: "file:///" + filepath.ToSlash(filePath),
			})
		}
		if folderPath != "" {
			actions = append(actions, toast.Action{
				Type:      toast.Protocol,
				Content:   "Open Folder",
				Arguments: "file:///" + filepath.ToSlash(folderPath),
			})
		}
		n.Actions = actions
		_ = n.Push()
	}()
}

// OpenFile opens a file with its default Windows handler.
func OpenFile(path string) error {
	if _, err := os.Stat(path); err != nil {
		return err
	}
	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

// OpenFolder opens Windows Explorer at the folder or highlights the specified file.
func OpenFolder(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	if info.IsDir() {
		cmd = exec.Command("explorer.exe", path)
	} else {
		cmd = exec.Command("explorer.exe", "/select,", path)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

// WatchSleepAndNetwork monitors for Windows Sleep/Wake clock jumps and LAN IP changes.
func WatchSleepAndNetwork(ctx context.Context, onChange func(reason string, newIP string)) {
	const interval = 5 * time.Second
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	lastTick := time.Now()
	lastIP := netinfo.GetBestLocalIP()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			// Strip monotonic reading so wall-clock jump detects Sleep/Wake reliably.
			elapsed := now.Round(0).Sub(lastTick.Round(0))
			lastTick = now
			currentIP := netinfo.GetBestLocalIP()

			if elapsed > 15*time.Second {
				lastIP = currentIP
				if onChange != nil {
					onChange("wake", currentIP)
				}
				continue
			}
			if currentIP != lastIP {
				lastIP = currentIP
				if onChange != nil {
					onChange("ip_changed", currentIP)
				}
			}
		}
	}
}
