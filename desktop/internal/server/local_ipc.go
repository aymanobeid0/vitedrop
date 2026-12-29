package server

import (
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"
)

func (s *Server) withLocalAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "loopback only"})
			return
		}
		if !s.isValidToken(s.extractToken(r)) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func (s *Server) registerLocalRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/local/state", s.withLocalAuth(s.handleLocalState))
	mux.HandleFunc("GET /api/local/pairing", s.withLocalAuth(s.handleLocalPairing))
	mux.HandleFunc("POST /api/local/regenerate-token", s.withLocalAuth(s.handleLocalRegenerateToken))
	mux.HandleFunc("POST /api/local/settings", s.withLocalAuth(s.handleLocalSettings))
	mux.HandleFunc("POST /api/local/send-text", s.withLocalAuth(s.handleLocalSendText))
	mux.HandleFunc("POST /api/local/clear-history", s.withLocalAuth(s.handleLocalClearHistory))
	mux.HandleFunc("POST /api/local/firewall", s.withLocalAuth(s.handleLocalFirewall))
	mux.HandleFunc("GET /api/local/events", s.withLocalAuth(s.handleLocalEvents))
}

// EmitLocalEvent broadcasts a live event to any open ViteDrop --ui window.
func (s *Server) EmitLocalEvent(name string, data any) {
	payload := map[string]any{
		"name": name,
		"data": data,
	}
	s.localMu.RLock()
	list := make([]*wsClient, 0, len(s.localClients))
	for cl := range s.localClients {
		list = append(list, cl)
	}
	s.localMu.RUnlock()

	for _, cl := range list {
		_ = cl.writeJSON(payload)
	}
}

func (s *Server) handleLocalEvents(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	cl := &wsClient{conn: conn}
	s.localMu.Lock()
	s.localClients[cl] = struct{}{}
	s.localMu.Unlock()

	defer func() {
		s.localMu.Lock()
		delete(s.localClients, cl)
		s.localMu.Unlock()
		_ = conn.Close()
	}()

	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(120 * time.Second))
	}
}

func (s *Server) handleLocalState(w http.ResponseWriter, _ *http.Request) {
	if s.hooks.OnLocalGetState == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, s.hooks.OnLocalGetState())
}

func (s *Server) handleLocalPairing(w http.ResponseWriter, _ *http.Request) {
	qr, err := s.PairingQRDataURL()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"payload": s.PairingPayload(),
		"qrImage": qr,
	})
}

func (s *Server) handleLocalRegenerateToken(w http.ResponseWriter, _ *http.Request) {
	if _, err := s.cfg.RegenerateToken(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.DisconnectAllPeers()
	s.handleLocalPairing(w, nil)
}

func (s *Server) handleLocalSettings(w http.ResponseWriter, r *http.Request) {
	if s.hooks.OnLocalUpdateSettings == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unavailable"})
		return
	}
	var raw json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	updated, err := s.hooks.OnLocalUpdateSettings(raw)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleLocalSendText(w http.ResponseWriter, r *http.Request) {
	if s.hooks.OnLocalSendText == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unavailable"})
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if strings.TrimSpace(body.Text) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "text is required"})
		return
	}
	if err := s.hooks.OnLocalSendText(body.Text); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLocalClearHistory(w http.ResponseWriter, _ *http.Request) {
	if err := s.history.Clear(); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleLocalFirewall(w http.ResponseWriter, _ *http.Request) {
	if s.hooks.OnLocalEnableFirewall == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "unavailable"})
		return
	}
	ok, err := s.hooks.OnLocalEnableFirewall()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok})
}
