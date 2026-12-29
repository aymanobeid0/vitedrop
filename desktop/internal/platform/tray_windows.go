package platform

import (
	"runtime"
	"sync"

	"github.com/energye/systray"
)

var (
	trayMu      sync.Mutex
	trayStarted bool
)

// StartTray launches the Windows System Tray icon in its own goroutine.
// Safe to call once per process alongside Wails' main UI loop.
func StartTray(iconBytes []byte, onShow func(), onOpenInbox func(), onQuit func()) {
	trayMu.Lock()
	if trayStarted {
		trayMu.Unlock()
		return
	}
	trayStarted = true
	trayMu.Unlock()

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		systray.Run(func() {
			if len(iconBytes) > 0 {
				systray.SetIcon(iconBytes)
			}
			systray.SetTitle("ViteDrop")
			systray.SetTooltip("ViteDrop — Fast LAN File Sharing")

			systray.SetOnClick(func(menu systray.IMenu) {
				if onShow != nil {
					onShow()
				}
			})
			systray.SetOnRClick(func(menu systray.IMenu) {
				_ = menu.ShowMenu()
			})

			mOpen := systray.AddMenuItem("Open ViteDrop", "Show the ViteDrop window")
			mOpen.Click(func() {
				if onShow != nil {
					onShow()
				}
			})

			mInbox := systray.AddMenuItem("Open Inbox Folder", "Open incoming files folder")
			mInbox.Click(func() {
				if onOpenInbox != nil {
					onOpenInbox()
				}
			})

			systray.AddSeparator()

			mQuit := systray.AddMenuItem("Quit ViteDrop", "Stop ViteDrop background server and exit")
			mQuit.Click(func() {
				if onQuit != nil {
					onQuit()
				}
			})
		}, nil)
	}()
}

// StopTray cleanly removes the System Tray icon on application shutdown.
func StopTray() {
	trayMu.Lock()
	started := trayStarted
	trayStarted = false
	trayMu.Unlock()
	if started {
		systray.Quit()
	}
}
