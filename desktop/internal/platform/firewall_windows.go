package platform

import (
	"fmt"
	"os/exec"
	"syscall"
	"unsafe"
)

var (
	shell32           = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW = shell32.NewProc("ShellExecuteW")
)

const swHide = 0

func tcpRuleName(port int) string {
	return fmt.Sprintf("ViteDrop LAN TCP (%d)", port)
}

func udpRuleName(port int) string {
	return fmt.Sprintf("ViteDrop LAN UDP (%d)", port)
}

func ruleExists(name string) bool {
	cmd := exec.Command("netsh", "advfirewall", "firewall", "show", "rule", fmt.Sprintf("name=%s", name))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run() == nil
}

// HasFirewallRules reports whether both ViteDrop inbound LAN firewall rules exist.
func HasFirewallRules(httpPort, udpPort int) bool {
	return ruleExists(tcpRuleName(httpPort)) && ruleExists(udpRuleName(udpPort))
}

// EnsureFirewallRules checks for ViteDrop's TCP/UDP inbound rules and, if missing,
// invokes a single elevated UAC prompt via ShellExecuteW ("runas") to add them silently.
func EnsureFirewallRules(httpPort, udpPort int) error {
	if HasFirewallRules(httpPort, udpPort) {
		return nil
	}

	tcpName := tcpRuleName(httpPort)
	udpName := udpRuleName(udpPort)
	args := fmt.Sprintf(
		`/c netsh advfirewall firewall add rule name="%s" dir=in action=allow protocol=TCP localport=%d profile=private,domain >nul 2>&1 & netsh advfirewall firewall add rule name="%s" dir=in action=allow protocol=UDP localport=%d profile=private,domain >nul 2>&1`,
		tcpName, httpPort, udpName, udpPort,
	)

	verbPtr, err := syscall.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	filePtr, err := syscall.UTF16PtrFromString("cmd.exe")
	if err != nil {
		return err
	}
	argsPtr, err := syscall.UTF16PtrFromString(args)
	if err != nil {
		return err
	}

	r, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		uintptr(unsafe.Pointer(argsPtr)),
		0,
		swHide,
	)
	// ShellExecuteW returns a value > 32 on success.
	if r <= 32 {
		if callErr != nil && callErr != syscall.Errno(0) {
			return fmt.Errorf("firewall elevation failed (code %d): %w", r, callErr)
		}
		return fmt.Errorf("firewall elevation cancelled or failed (code %d)", r)
	}
	return nil
}
