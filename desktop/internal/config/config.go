package config

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

const (
	DefaultInboxDir = `D:\ViteDrop-Inbox`
	DefaultHTTPPort = 45870
	DefaultUDPPort  = 45871
)

// Config stores persistent ViteDrop desktop configuration.
type Config struct {
	DeviceID           string `json:"deviceId"`
	DeviceName         string `json:"deviceName"`
	Token              string `json:"token"`
	InboxDir           string `json:"inboxDir"`
	HTTPPort           int    `json:"httpPort"`
	UDPPort            int    `json:"udpPort"`
	AutoCopyText       bool   `json:"autoCopyText"`
	StartWithWindows   bool   `json:"startWithWindows"`
	MinimizeToTray     bool   `json:"minimizeToTray"`
	ContextMenuEnabled bool   `json:"contextMenuEnabled"`
	Theme              string `json:"theme"`
}

// Store provides thread-safe persistence for Config.
type Store struct {
	mu   sync.RWMutex
	path string
	cfg  Config
}

// NewStore loads config from dataDir\config.json or initializes defaults.
func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		path: filepath.Join(dataDir, "config.json"),
	}
	if err := s.load(); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		cfg, genErr := defaultConfig()
		if genErr != nil {
			return nil, genErr
		}
		s.cfg = cfg
		if saveErr := s.saveLocked(); saveErr != nil {
			return nil, saveErr
		}
	}
	// Ensure configured inbox directory exists.
	if err := os.MkdirAll(s.cfg.InboxDir, 0o755); err != nil {
		return nil, err
	}
	return s, nil
}

func defaultConfig() (Config, error) {
	idHex, err := randomHex(8)
	if err != nil {
		return Config{}, err
	}
	tokenHex, err := randomHex(32)
	if err != nil {
		return Config{}, err
	}
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "Windows 11 PC"
	}
	return Config{
		DeviceID:           "pc-" + idHex,
		DeviceName:         hostname,
		Token:              tokenHex,
		InboxDir:           DefaultInboxDir,
		HTTPPort:           DefaultHTTPPort,
		UDPPort:            DefaultUDPPort,
		AutoCopyText:       true,
		StartWithWindows:   false,
		MinimizeToTray:     true,
		ContextMenuEnabled: false,
		Theme:              "dark",
	}, nil
}

func randomHex(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return err
	}
	if cfg.DeviceID == "" {
		idHex, err := randomHex(8)
		if err != nil {
			return err
		}
		cfg.DeviceID = "pc-" + idHex
	}
	if cfg.DeviceName == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			cfg.DeviceName = h
		} else {
			cfg.DeviceName = "Windows 11 PC"
		}
	}
	if cfg.Token == "" {
		tok, err := randomHex(32)
		if err != nil {
			return err
		}
		cfg.Token = tok
	}
	if cfg.InboxDir == "" {
		cfg.InboxDir = DefaultInboxDir
	}
	if cfg.HTTPPort <= 0 {
		cfg.HTTPPort = DefaultHTTPPort
	}
	if cfg.UDPPort <= 0 {
		cfg.UDPPort = DefaultUDPPort
	}
	if cfg.Theme != "light" && cfg.Theme != "dark" {
		cfg.Theme = "dark"
	}
	s.cfg = cfg
	return nil
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s.cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Get returns a copy of the current configuration.
func (s *Store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// Update mutates the config safely and persists it to disk.
func (s *Store) Update(fn func(*Config)) (Config, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.cfg
	fn(&s.cfg)
	if s.cfg.InboxDir == "" {
		s.cfg.InboxDir = DefaultInboxDir
	}
	if s.cfg.HTTPPort < 0 {
		s.cfg.HTTPPort = DefaultHTTPPort
	}
	if s.cfg.UDPPort < 0 {
		s.cfg.UDPPort = DefaultUDPPort
	}
	if s.cfg.Theme != "light" && s.cfg.Theme != "dark" {
		s.cfg.Theme = "dark"
	}
	if err := os.MkdirAll(s.cfg.InboxDir, 0o755); err != nil {
		s.cfg = prev
		return prev, err
	}
	if err := s.saveLocked(); err != nil {
		s.cfg = prev
		return prev, err
	}
	return s.cfg, nil
}

// RegenerateToken generates a fresh 64-hex-char pairing token and persists it.
func (s *Store) RegenerateToken() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tok, err := randomHex(32)
	if err != nil {
		return "", err
	}
	s.cfg.Token = tok
	if err := s.saveLocked(); err != nil {
		return "", err
	}
	return tok, nil
}
