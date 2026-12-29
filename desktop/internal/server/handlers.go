package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"vitedrop/desktop/internal/history"
	"vitedrop/desktop/internal/transfer"
)

func (s *Server) extractToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if q := strings.TrimSpace(r.URL.Query().Get("token")); q != "" {
		return q
	}
	return ""
}

func (s *Server) isValidToken(got string) bool {
	expected := s.cfg.Get().Token
	if expected == "" || got == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isValidToken(s.extractToken(r)) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handlePing(w http.ResponseWriter, _ *http.Request) {
	c := s.cfg.Get()
	writeJSON(w, http.StatusOK, map[string]any{
		"app":        "vitedrop",
		"version":    "1",
		"deviceId":   c.DeviceID,
		"deviceName": c.DeviceName,
		"port":       s.effectiveHTTPPort(),
	})
}

func (s *Server) handleTransferInit(w http.ResponseWriter, r *http.Request) {
	var req transfer.InitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	resp, err := s.transfer.Init(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleTransferChunk(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	idx, err := strconv.Atoi(r.PathValue("index"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid chunk index"})
		return
	}
	ev, err := s.transfer.WriteChunk(id, idx, r.Body)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, transfer.ErrTransferNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	if s.hooks.OnProgress != nil {
		s.hooks.OnProgress(ev)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "index": idx})
}

func (s *Server) handleTransferComplete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	res, err := s.transfer.Complete(id)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, transfer.ErrTransferNotFound) {
			status = http.StatusNotFound
		}
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}

	kind := classifyTransferKind(res.MimeType, res.FileName)
	if entry, err := s.history.Add(history.Entry{
		Kind:      kind,
		Direction: "in",
		Title:     res.FileName,
		FilePath:  res.SavedPath,
		SizeBytes: res.SizeBytes,
		SpeedMBs:  res.SpeedMBs,
		Chunks:    res.TotalChunks,
		Sender:    res.Sender,
		Status:    "received",
	}); err == nil && s.hooks.OnHistoryAdded != nil {
		s.hooks.OnHistoryAdded(entry)
	}

	if s.hooks.OnFileReceived != nil {
		s.hooks.OnFileReceived(res)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "savedPath": res.SavedPath})
}

func classifyTransferKind(mimeType, fileName string) string {
	if strings.HasPrefix(mimeType, "image/") || strings.HasPrefix(mimeType, "video/") {
		return "media"
	}
	switch strings.ToLower(filepath.Ext(fileName)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif", ".heic", ".mp4", ".mov", ".mkv", ".avi", ".webm":
		return "media"
	default:
		return "file"
	}
}

func (s *Server) handleText(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text   string `json:"text"`
		Sender string `json:"sender"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if strings.TrimSpace(body.Text) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "text is required"})
		return
	}

	copied := false
	if s.hooks.OnTextReceived != nil {
		copied = s.hooks.OnTextReceived(body.Text, body.Sender)
	}
	status := "received"
	if copied {
		status = "copied"
	}
	if entry, err := s.history.Add(history.Entry{
		Kind:      "text",
		Direction: "in",
		Title:     body.Text,
		Text:      body.Text,
		Sender:    body.Sender,
		Status:    status,
	}); err == nil && s.hooks.OnHistoryAdded != nil {
		s.hooks.OnHistoryAdded(entry)
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "copied": copied})
}

type progressResponseWriter struct {
	http.ResponseWriter
	written   int64
	total     int64
	startedAt time.Time
	lastEmit  time.Time
	onEmit    func(written int64, speedMBs float64, percent int)
}

func (p *progressResponseWriter) Write(b []byte) (int, error) {
	n, err := p.ResponseWriter.Write(b)
	p.written += int64(n)
	if p.onEmit != nil {
		now := time.Now()
		if now.Sub(p.lastEmit) >= 120*time.Millisecond || (p.total > 0 && p.written >= p.total) {
			p.lastEmit = now
			p.emit()
		}
	}
	return n, err
}

func (p *progressResponseWriter) emit() {
	elapsed := time.Since(p.startedAt).Seconds()
	var speed float64
	if elapsed > 0.001 {
		speed = (float64(p.written) / (1024 * 1024)) / elapsed
	}
	pct := 100
	if p.total > 0 {
		pct = int((p.written * 100) / p.total)
		if pct > 100 {
			pct = 100
		}
	}
	p.onEmit(p.written, speed, pct)
}

func (s *Server) handleOutboundDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	offer, ok := s.transfer.GetOutbound(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "outbound offer not found"})
		return
	}
	f, err := os.Open(offer.FilePath)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "file unavailable"})
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", offer.MimeType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, offer.FileName))

	pw := &progressResponseWriter{
		ResponseWriter: w,
		total:          offer.FileSize,
		startedAt:      time.Now(),
	}
	if s.hooks.OnProgress != nil {
		pw.onEmit = func(written int64, speedMBs float64, percent int) {
			s.hooks.OnProgress(transfer.ProgressEvent{
				TransferID:    offer.ID,
				FileName:      offer.FileName,
				Direction:     "out",
				BytesReceived: written,
				TotalBytes:    offer.FileSize,
				Percent:       percent,
				SpeedMBs:      speedMBs,
			})
		}
	}
	http.ServeContent(pw, r, offer.FileName, info.ModTime(), f)
	if pw.onEmit != nil && pw.written > 0 {
		pw.emit()
	}
}

func (s *Server) handleOutboundAck(w http.ResponseWriter, r *http.Request) {
	s.transfer.AckOutbound(r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLocalSendFile(w http.ResponseWriter, r *http.Request) {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "loopback only"})
		return
	}
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if strings.TrimSpace(body.Path) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path is required"})
		return
	}
	if s.hooks.OnLocalSendFile == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "local send unavailable"})
		return
	}
	if err := s.hooks.OnLocalSendFile(body.Path); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
