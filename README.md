# ViteDrop

Fast, reliable LAN file and clipboard sharing between **Windows 11 (Go + Wails)** and **Android (Kotlin Native)** — built to eliminate discovery drops, Sleep/Wake socket hangs, and failed transfers.

## Project Layout

- `desktop/` — Windows 11 desktop application (Go backend + Wails v2 WebView2 GUI + System Tray)
- `android/` — Android native application (Kotlin + Share Sheet + Foreground Service)
- `docs/PROTOCOL.md` — Shared ViteDrop Zero-Glitch LAN Protocol v1 specification
- `.cache/` — Project-local caches (`GRADLE_USER_HOME`, npm cache) kept off `C:`

Default incoming folder on Windows: `D:\ViteDrop-Inbox`

## Environment & Caches (Kept on `D:`)

Global Go caches are configured persistently on `D:\.go-cache`:
- `GOPATH=D:\.go-cache\gopath`
- `GOMODCACHE=D:\.go-cache\gomodcache`
- `GOCACHE=D:\.go-cache\gocache`

Android / Gradle cache:
- `GRADLE_USER_HOME=D:\vitedrop\.cache\gradle`

## Build Commands

### Windows 11 Desktop (Wails)
```powershell
$env:PATH = "C:\Program Files\Go\bin;D:\.go-cache\gopath\bin;" + $env:PATH
cd D:\vitedrop\desktop
wails build
```
Output: `D:\vitedrop\desktop\build\bin\ViteDrop.exe`

## Phases

1. **Phase 1 (Current):** Install Go & Wails, configure `D:` caches, create monorepo, scaffold Wails desktop app.
2. **Phase 2:** Go core server (HTTP/WS `:45870`, UDP discovery `:45871`, chunked resumable uploads, QR pairing, auto-copy clipboard, Windows Toast, Firewall setup).
3. **Phase 3:** Full Wails desktop UI matching the approved design, System Tray minimization, and Windows 11 context menu.
4. **Phase 4:** Android native app (Share Sheet, 3-layer discovery, Foreground Service, incoming receiver, `ViteDrop.apk`).
5. **Phase 5:** Real-device testing on Wi-Fi including Sleep/Wake recovery.
