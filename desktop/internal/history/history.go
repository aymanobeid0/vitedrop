package history

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
)

const maxHistoryItems = 200

// Entry represents a completed or failed transfer in the history feed.
type Entry struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`      // "media" | "file" | "text"
	Direction string  `json:"direction"` // "in" | "out"
	Title     string  `json:"title"`
	FilePath  string  `json:"filePath,omitempty"`
	Text      string  `json:"text,omitempty"`
	SizeBytes int64   `json:"sizeBytes,omitempty"`
	SpeedMBs  float64 `json:"speedMBs,omitempty"`
	Chunks    int     `json:"chunks,omitempty"`
	Sender    string  `json:"sender,omitempty"`
	Status    string  `json:"status"` // "received" | "sent" | "copied" | "failed"
	CreatedAt string  `json:"createdAt"`
}

// Store persists transfer history as JSON (newest first, capped at 200 items).
type Store struct {
	mu      sync.RWMutex
	path    string
	entries []Entry
}

// NewStore loads history from dataDir\history.json or starts empty.
func NewStore(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{
		path:    filepath.Join(dataDir, "history.json"),
		entries: []Entry{},
	}
	if err := s.load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return s, nil
}

func (s *Store) load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	var entries []Entry
	if err := json.Unmarshal(data, &entries); err != nil {
		return err
	}
	if entries == nil {
		entries = []Entry{}
	}
	s.entries = entries
	return nil
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(s.entries, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Add prepends an entry (filling ID/CreatedAt if empty) and persists to disk.
func (s *Store) Add(e Entry) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	if e.CreatedAt == "" {
		e.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}
	s.entries = append([]Entry{e}, s.entries...)
	if len(s.entries) > maxHistoryItems {
		s.entries = s.entries[:maxHistoryItems]
	}
	if err := s.saveLocked(); err != nil {
		return e, err
	}
	return e, nil
}

// List returns a copy of history entries (newest first).
func (s *Store) List() []Entry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Entry, len(s.entries))
	copy(out, s.entries)
	return out
}

// Clear removes all history entries and persists the empty slice.
func (s *Store) Clear() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = []Entry{}
	return s.saveLocked()
}
