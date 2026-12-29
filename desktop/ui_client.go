package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"vitedrop/desktop/internal/config"
)

func localDataDir() string {
	return filepath.Join(config.DefaultInboxDir, ".vitedrop")
}

func loadLocalConfig() (config.Config, error) {
	store, err := config.NewStore(localDataDir())
	if err != nil {
		return config.Config{}, err
	}
	return store.Get(), nil
}

func isDaemonAlive(httpPort int) bool {
	client := &http.Client{Timeout: 300 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/ping", httpPort))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func ensureDaemonRunning() error {
	cfg, err := loadLocalConfig()
	if err != nil {
		return err
	}
	if isDaemonAlive(cfg.HTTPPort) {
		return nil
	}
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exePath, "--daemon")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	if err := cmd.Start(); err != nil {
		return err
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if isDaemonAlive(cfg.HTTPPort) {
			return nil
		}
		time.Sleep(60 * time.Millisecond)
	}
	return fmt.Errorf("daemon did not start in time")
}

func daemonRequest(method, path string, body any, out any) error {
	cfg, err := loadLocalConfig()
	if err != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(b)
	}
	url := fmt.Sprintf("http://127.0.0.1:%d%s", cfg.HTTPPort, path)
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Token)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		var errObj struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &errObj) == nil && errObj.Error != "" {
			return fmt.Errorf("%s", errObj.Error)
		}
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}
