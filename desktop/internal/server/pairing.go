package server

import (
	"encoding/base64"
	"encoding/json"

	qrcode "github.com/skip2/go-qrcode"

	"vitedrop/desktop/internal/netinfo"
)

// PairingPayload matches the QR JSON payload documented in PROTOCOL.md.
type PairingPayload struct {
	App        string `json:"app"`
	V          int    `json:"v"`
	IP         string `json:"ip"`
	Port       int    `json:"port"`
	Token      string `json:"token"`
	DeviceID   string `json:"deviceId"`
	DeviceName string `json:"deviceName"`
}

// PairingPayload returns the current QR pairing JSON struct.
func (s *Server) PairingPayload() PairingPayload {
	c := s.cfg.Get()
	return PairingPayload{
		App:        "vitedrop",
		V:          1,
		IP:         netinfo.GetBestLocalIP(),
		Port:       s.effectiveHTTPPort(),
		Token:      c.Token,
		DeviceID:   c.DeviceID,
		DeviceName: c.DeviceName,
	}
}

// PairingQRDataURL renders the PairingPayload as a 256px PNG data URL.
func (s *Server) PairingQRDataURL() (string, error) {
	raw, err := json.Marshal(s.PairingPayload())
	if err != nil {
		return "", err
	}
	png, err := qrcode.Encode(string(raw), qrcode.Medium, 256)
	if err != nil {
		return "", err
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(png), nil
}
