package netinfo

import (
	"net"
	"strings"
)

var virtualAdapterKeywords = []string{
	"vethernet",
	"docker",
	"wsl",
	"vmware",
	"virtualbox",
	"hyper-v",
	"tailscale",
	"zerotier",
	"loopback",
	"tunnel",
	"tap-",
	"tun",
}

func isVirtualName(name string) bool {
	lower := strings.ToLower(name)
	for _, kw := range virtualAdapterKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func isPrivateIPv4(ip net.IP) bool {
	v4 := ip.To4()
	if v4 == nil {
		return false
	}
	switch {
	case v4[0] == 192 && v4[1] == 168:
		return true
	case v4[0] == 10:
		return true
	case v4[0] == 172 && v4[1] >= 16 && v4[1] <= 31:
		return true
	default:
		return false
	}
}

func ipPriority(ip net.IP) int {
	v4 := ip.To4()
	if v4 == nil {
		return 0
	}
	switch {
	case v4[0] == 192 && v4[1] == 168:
		return 4
	case v4[0] == 10:
		return 3
	case v4[0] == 172 && v4[1] >= 16 && v4[1] <= 31:
		return 2
	case !v4.IsLinkLocalUnicast():
		return 1
	default:
		return 0
	}
}

// GetAllLocalIPs returns non-virtual, non-loopback IPv4 addresses sorted by LAN likelihood.
func GetAllLocalIPs() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	var preferred, secondary, fallback []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if isVirtualName(iface.Name) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.IsLoopback() {
				continue
			}
			v4 := ip.To4()
			if v4 == nil || v4.IsLinkLocalUnicast() {
				continue
			}
			switch ipPriority(v4) {
			case 4:
				preferred = append(preferred, v4.String())
			case 3, 2:
				secondary = append(secondary, v4.String())
			default:
				fallback = append(fallback, v4.String())
			}
		}
	}

	out := make([]string, 0, len(preferred)+len(secondary)+len(fallback))
	out = append(out, preferred...)
	out = append(out, secondary...)
	out = append(out, fallback...)
	return out
}

// GetBestLocalIP returns the most likely LAN IPv4 address for Windows 11, or 127.0.0.1 if offline.
func GetBestLocalIP() string {
	ips := GetAllLocalIPs()
	if len(ips) > 0 {
		return ips[0]
	}

	// Fallback: any non-loopback private IPv4 even if adapter name matched a keyword.
	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				continue
			}
			for _, addr := range addrs {
				var ip net.IP
				switch v := addr.(type) {
				case *net.IPNet:
					ip = v.IP
				case *net.IPAddr:
					ip = v.IP
				}
				if ip != nil && !ip.IsLoopback() && isPrivateIPv4(ip) {
					return ip.To4().String()
				}
			}
		}
	}
	return "127.0.0.1"
}
