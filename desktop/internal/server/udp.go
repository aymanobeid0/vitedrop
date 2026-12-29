package server

import (
	"encoding/json"
	"errors"
	"net"
	"strings"

	"vitedrop/desktop/internal/netinfo"
)

const DiscoverProbe = "VITEDROP_DISCOVER_V1"

func (s *Server) startUDP(port int) error {
	s.udpMu.Lock()
	defer s.udpMu.Unlock()
	if s.udpConn != nil {
		_ = s.udpConn.Close()
		s.udpConn = nil
	}
	addr := &net.UDPAddr{IP: net.IPv4zero, Port: port}
	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return err
	}
	s.udpConn = conn
	s.udpAddr = conn.LocalAddr().String()
	s.udpStopped = false

	go s.udpLoop(conn)
	return nil
}

func (s *Server) udpLoop(conn *net.UDPConn) {
	buf := make([]byte, 1024)
	for {
		n, remote, err := conn.ReadFromUDP(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		if strings.TrimSpace(string(buf[:n])) != DiscoverProbe {
			continue
		}
		c := s.cfg.Get()
		reply := map[string]any{
			"app":        "vitedrop",
			"version":    "1",
			"deviceId":   c.DeviceID,
			"deviceName": c.DeviceName,
			"ip":         netinfo.GetBestLocalIP(),
			"port":       s.effectiveHTTPPort(),
		}
		if data, marshalErr := json.Marshal(reply); marshalErr == nil {
			_, _ = conn.WriteToUDP(data, remote)
		}
	}
}

// RestartUDP rebinds the UDP discovery socket (used after Sleep/Wake or IP changes).
func (s *Server) RestartUDP() error {
	return s.startUDP(s.cfg.Get().UDPPort)
}
