package transfer

import (
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

// OutboundOffer represents a PC -> Android file offer awaiting download.
type OutboundOffer struct {
	ID          string `json:"id"`
	FileName    string `json:"fileName"`
	FilePath    string `json:"-"`
	FileSize    int64  `json:"fileSize"`
	MimeType    string `json:"mimeType"`
	DownloadURL string `json:"downloadUrl"`
	CreatedAt   string `json:"createdAt"`
}

// RegisterOutbound creates an outbound download offer for a local file.
func (m *Manager) RegisterOutbound(filePath string) (OutboundOffer, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return OutboundOffer{}, err
	}
	if info.IsDir() {
		return OutboundOffer{}, fmt.Errorf("cannot send directory directly: %s", filePath)
	}
	id := "out_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	name := filepath.Base(filePath)
	mimeType := mime.TypeByExtension(strings.ToLower(filepath.Ext(name)))
	if idx := strings.Index(mimeType, ";"); idx >= 0 {
		mimeType = strings.TrimSpace(mimeType[:idx])
	}
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	offer := OutboundOffer{
		ID:          id,
		FileName:    name,
		FilePath:    filePath,
		FileSize:    info.Size(),
		MimeType:    mimeType,
		DownloadURL: "/api/outbound/" + id,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
	}

	m.mu.Lock()
	m.outbound[id] = offer
	m.mu.Unlock()
	return offer, nil
}

// GetOutbound retrieves an outbound offer by ID.
func (m *Manager) GetOutbound(id string) (OutboundOffer, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	o, ok := m.outbound[id]
	return o, ok
}

// AckOutbound removes an acknowledged outbound offer from memory.
func (m *Manager) AckOutbound(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.outbound, id)
}
