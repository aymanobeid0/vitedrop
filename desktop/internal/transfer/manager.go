package transfer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

const DefaultChunkSize int64 = 4 * 1024 * 1024 // 4 MB

var ErrTransferNotFound = errors.New("transfer not found")

// InitRequest matches POST /api/transfers/init in PROTOCOL.md.
type InitRequest struct {
	TransferID string `json:"transferId,omitempty"`
	FileName   string `json:"fileName"`
	FileSize   int64  `json:"fileSize"`
	MimeType   string `json:"mimeType,omitempty"`
	SHA256     string `json:"sha256,omitempty"`
	ChunkSize  int64  `json:"chunkSize,omitempty"`
	Sender     string `json:"sender,omitempty"`
}

// InitResponse is returned from POST /api/transfers/init.
type InitResponse struct {
	TransferID     string `json:"transferId"`
	ChunkSize      int64  `json:"chunkSize"`
	ReceivedChunks []int  `json:"receivedChunks"`
}

// ProgressEvent is emitted after each chunk upload for live UI updates.
type ProgressEvent struct {
	TransferID    string  `json:"transferId"`
	FileName      string  `json:"fileName"`
	Direction     string  `json:"direction"` // "in" | "out"
	BytesReceived int64   `json:"bytesReceived"`
	TotalBytes    int64   `json:"totalBytes"`
	Percent       int     `json:"percent"`
	SpeedMBs      float64 `json:"speedMBs"`
	ChunksDone    int     `json:"chunksDone"`
	TotalChunks   int     `json:"totalChunks"`
	Sender        string  `json:"sender,omitempty"`
}

// CompletionResult contains final metadata after verifying and committing a file.
type CompletionResult struct {
	TransferID  string
	FileName    string
	SavedPath   string
	SizeBytes   int64
	SpeedMBs    float64
	TotalChunks int
	MimeType    string
	Sender      string
}

type transferMeta struct {
	TransferID  string        `json:"transferId"`
	FileName    string        `json:"fileName"`
	FileSize    int64         `json:"fileSize"`
	MimeType    string        `json:"mimeType"`
	SHA256      string        `json:"sha256,omitempty"`
	ChunkSize   int64         `json:"chunkSize"`
	TotalChunks int           `json:"totalChunks"`
	Sender      string        `json:"sender,omitempty"`
	Chunks      map[int]int64 `json:"chunks"`
	StartedAt   time.Time     `json:"startedAt"`
}

// Manager handles resumable chunked incoming transfers and outbound file offers.
type Manager struct {
	mu       sync.Mutex
	inboxDir string
	partsDir string
	active   map[string]*transferMeta
	outbound map[string]OutboundOffer
}

// NewManager creates a transfer manager rooted at inboxDir.
func NewManager(inboxDir string) (*Manager, error) {
	partsDir := filepath.Join(inboxDir, ".vitedrop", "parts")
	if err := os.MkdirAll(inboxDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(partsDir, 0o755); err != nil {
		return nil, err
	}
	return &Manager{
		inboxDir: inboxDir,
		partsDir: partsDir,
		active:   make(map[string]*transferMeta),
		outbound: make(map[string]OutboundOffer),
	}, nil
}

// SetInboxDir updates the destination directory for completed incoming files.
func (m *Manager) SetInboxDir(dir string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	partsDir := filepath.Join(dir, ".vitedrop", "parts")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(partsDir, 0o755); err != nil {
		return err
	}
	m.inboxDir = dir
	m.partsDir = partsDir
	return nil
}

// InboxDir returns the current destination directory.
func (m *Manager) InboxDir() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.inboxDir
}

func (m *Manager) metaPath(id string) string { return filepath.Join(m.partsDir, id+".meta.json") }
func (m *Manager) partPath(id string) string { return filepath.Join(m.partsDir, id+".part") }

func (m *Manager) loadMetaLocked(id string) (*transferMeta, error) {
	if meta, ok := m.active[id]; ok {
		return meta, nil
	}
	data, err := os.ReadFile(m.metaPath(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrTransferNotFound
		}
		return nil, err
	}
	var meta transferMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, err
	}
	if meta.Chunks == nil {
		meta.Chunks = make(map[int]int64)
	}
	m.active[id] = &meta
	return &meta, nil
}

func (m *Manager) saveMetaLocked(meta *transferMeta) error {
	data, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	tmp := m.metaPath(meta.TransferID) + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, m.metaPath(meta.TransferID))
}

func receivedChunkIndices(chunks map[int]int64) []int {
	indices := make([]int, 0, len(chunks))
	for idx := range chunks {
		indices = append(indices, idx)
	}
	sort.Ints(indices)
	return indices
}

func sumBytes(chunks map[int]int64) int64 {
	var total int64
	for _, n := range chunks {
		total += n
	}
	return total
}

// Init creates a new resumable upload or returns existing received chunks for resume.
func (m *Manager) Init(req InitRequest) (InitResponse, error) {
	if req.FileSize < 0 {
		return InitResponse{}, fmt.Errorf("invalid fileSize: %d", req.FileSize)
	}
	chunkSize := req.ChunkSize
	if chunkSize <= 0 {
		chunkSize = DefaultChunkSize
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if req.TransferID != "" {
		safeID := sanitizeFileName(req.TransferID)
		if meta, err := m.loadMetaLocked(safeID); err == nil {
			if meta.FileSize == req.FileSize && meta.ChunkSize == chunkSize {
				if _, statErr := os.Stat(m.partPath(safeID)); statErr == nil {
					return InitResponse{
						TransferID:     meta.TransferID,
						ChunkSize:      meta.ChunkSize,
						ReceivedChunks: receivedChunkIndices(meta.Chunks),
					}, nil
				}
			}
		}
	}

	id := "tr_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	safeName := sanitizeFileName(req.FileName)
	mimeType := req.MimeType
	if mimeType == "" {
		mimeType = mime.TypeByExtension(strings.ToLower(filepath.Ext(safeName)))
		if mimeType == "" {
			mimeType = "application/octet-stream"
		}
	}

	partFile, err := os.OpenFile(m.partPath(id), os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o644)
	if err != nil {
		return InitResponse{}, err
	}
	if err := partFile.Close(); err != nil {
		return InitResponse{}, err
	}

	meta := &transferMeta{
		TransferID:  id,
		FileName:    safeName,
		FileSize:    req.FileSize,
		MimeType:    mimeType,
		SHA256:      strings.ToLower(strings.TrimSpace(req.SHA256)),
		ChunkSize:   chunkSize,
		TotalChunks: totalChunksFor(req.FileSize, chunkSize),
		Sender:      req.Sender,
		Chunks:      make(map[int]int64),
		StartedAt:   time.Now(),
	}
	m.active[id] = meta
	if err := m.saveMetaLocked(meta); err != nil {
		return InitResponse{}, err
	}

	return InitResponse{
		TransferID:     id,
		ChunkSize:      chunkSize,
		ReceivedChunks: []int{},
	}, nil
}

// WriteChunk persists chunk index at its exact byte offset inside the .part file.
func (m *Manager) WriteChunk(transferID string, index int, r io.Reader) (ProgressEvent, error) {
	safeID := sanitizeFileName(transferID)

	m.mu.Lock()
	meta, err := m.loadMetaLocked(safeID)
	if err != nil {
		m.mu.Unlock()
		return ProgressEvent{}, err
	}
	if index < 0 || index >= meta.TotalChunks {
		m.mu.Unlock()
		return ProgressEvent{}, fmt.Errorf("chunk index %d out of range [0, %d)", index, meta.TotalChunks)
	}
	chunkSize := meta.ChunkSize
	partPath := m.partPath(safeID)
	m.mu.Unlock()

	data, err := io.ReadAll(io.LimitReader(r, chunkSize+1))
	if err != nil {
		return ProgressEvent{}, err
	}
	if int64(len(data)) > chunkSize {
		return ProgressEvent{}, fmt.Errorf("chunk payload exceeds chunkSize %d", chunkSize)
	}

	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return ProgressEvent{}, err
	}
	n, writeErr := f.WriteAt(data, int64(index)*chunkSize)
	closeErr := f.Close()
	if writeErr != nil {
		return ProgressEvent{}, writeErr
	}
	if closeErr != nil {
		return ProgressEvent{}, closeErr
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	meta, err = m.loadMetaLocked(safeID)
	if err != nil {
		return ProgressEvent{}, err
	}
	meta.Chunks[index] = int64(n)
	if err := m.saveMetaLocked(meta); err != nil {
		return ProgressEvent{}, err
	}

	received := sumBytes(meta.Chunks)
	pct := 100
	if meta.FileSize > 0 {
		pct = int((received * 100) / meta.FileSize)
		if pct > 100 {
			pct = 100
		}
	}
	elapsed := time.Since(meta.StartedAt).Seconds()
	var speedMBs float64
	if elapsed > 0.001 {
		speedMBs = (float64(received) / (1024 * 1024)) / elapsed
	}

	return ProgressEvent{
		TransferID:    meta.TransferID,
		FileName:      meta.FileName,
		Direction:     "in",
		BytesReceived: received,
		TotalBytes:    meta.FileSize,
		Percent:       pct,
		SpeedMBs:      speedMBs,
		ChunksDone:    len(meta.Chunks),
		TotalChunks:   meta.TotalChunks,
		Sender:        meta.Sender,
	}, nil
}

// Complete verifies completeness, size, and optional SHA-256, then moves the file into Inbox.
func (m *Manager) Complete(transferID string) (CompletionResult, error) {
	safeID := sanitizeFileName(transferID)

	m.mu.Lock()
	defer m.mu.Unlock()

	meta, err := m.loadMetaLocked(safeID)
	if err != nil {
		return CompletionResult{}, err
	}
	if len(meta.Chunks) != meta.TotalChunks {
		return CompletionResult{}, fmt.Errorf("incomplete transfer: got %d of %d chunks", len(meta.Chunks), meta.TotalChunks)
	}

	partPath := m.partPath(safeID)
	stat, err := os.Stat(partPath)
	if err != nil {
		return CompletionResult{}, err
	}
	if stat.Size() != meta.FileSize {
		return CompletionResult{}, fmt.Errorf("size mismatch: got %d bytes, expected %d", stat.Size(), meta.FileSize)
	}

	if meta.SHA256 != "" {
		sum, hashErr := computeSHA256(partPath)
		if hashErr != nil {
			return CompletionResult{}, hashErr
		}
		if sum != meta.SHA256 {
			return CompletionResult{}, fmt.Errorf("sha256 mismatch: got %s, expected %s", sum, meta.SHA256)
		}
	}

	destPath := uniqueDestPath(m.inboxDir, meta.FileName)
	if err := moveFile(partPath, destPath); err != nil {
		return CompletionResult{}, err
	}

	elapsed := time.Since(meta.StartedAt).Seconds()
	var speedMBs float64
	if elapsed > 0.001 {
		speedMBs = (float64(meta.FileSize) / (1024 * 1024)) / elapsed
	}

	res := CompletionResult{
		TransferID:  meta.TransferID,
		FileName:    filepath.Base(destPath),
		SavedPath:   destPath,
		SizeBytes:   meta.FileSize,
		SpeedMBs:    speedMBs,
		TotalChunks: meta.TotalChunks,
		MimeType:    meta.MimeType,
		Sender:      meta.Sender,
	}

	delete(m.active, safeID)
	_ = os.Remove(m.metaPath(safeID))
	return res, nil
}
