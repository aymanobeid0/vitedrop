package server

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"vitedrop/desktop/internal/transfer"
)

type wsClient struct {
	conn *websocket.Conn
	mu   sync.Mutex
	peer PeerInfo
}

func (c *wsClient) writeJSON(v any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return c.conn.WriteJSON(v)
}

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	if !s.isValidToken(s.extractToken(r)) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return
	}
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	remoteIP := r.RemoteAddr
	if host, _, splitErr := net.SplitHostPort(r.RemoteAddr); splitErr == nil {
		remoteIP = host
	}
	name := strings.TrimSpace(r.URL.Query().Get("device"))
	if name == "" {
		name = "Android Device"
	}

	cl := &wsClient{
		conn: conn,
		peer: PeerInfo{
			Connected: true,
			Name:      name,
			IP:        remoteIP,
			Since:     time.Now().UTC().Format(time.RFC3339),
		},
	}

	s.wsMu.Lock()
	// Replace any stale session from the same Android device so offers are never sent twice.
	for existing := range s.clients {
		if existing.peer.IP == cl.peer.IP || existing.peer.Name == cl.peer.Name {
			_ = existing.conn.Close()
			delete(s.clients, existing)
		}
	}
	s.clients[cl] = struct{}{}
	s.wsMu.Unlock()

	if s.hooks.OnPeerChanged != nil {
		s.hooks.OnPeerChanged(cl.peer)
	}

	defer func() {
		s.wsMu.Lock()
		delete(s.clients, cl)
		s.wsMu.Unlock()
		_ = conn.Close()
		if s.hooks.OnPeerChanged != nil {
			s.hooks.OnPeerChanged(s.ConnectedPeer())
		}
	}()

	_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	})
	conn.SetPingHandler(func(appData string) error {
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		cl.mu.Lock()
		defer cl.mu.Unlock()
		return conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(5*time.Second))
	})

	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(25 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				cl.mu.Lock()
				err := conn.WriteControl(websocket.PingMessage, nil, time.Now().Add(5*time.Second))
				cl.mu.Unlock()
				if err != nil {
					_ = conn.Close()
					return
				}
			}
		}
	}()

	for {
		if _, _, readErr := conn.ReadMessage(); readErr != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
	}
}

// ConnectedPeer returns info about the most recently connected Android client.
func (s *Server) ConnectedPeer() PeerInfo {
	s.wsMu.RLock()
	defer s.wsMu.RUnlock()
	for cl := range s.clients {
		return cl.peer
	}
	return PeerInfo{Connected: false}
}

// DisconnectAllPeers closes active WebSocket connections (e.g. after token regeneration).
func (s *Server) DisconnectAllPeers() {
	s.wsMu.Lock()
	for cl := range s.clients {
		_ = cl.conn.Close()
		delete(s.clients, cl)
	}
	s.wsMu.Unlock()
	if s.hooks.OnPeerChanged != nil {
		s.hooks.OnPeerChanged(PeerInfo{Connected: false})
	}
}

// PushText pushes a text/clipboard event to connected Android clients.
func (s *Server) PushText(text string) error {
	return s.broadcastJSON(map[string]any{
		"type": "text",
		"id":   "txt_" + uuid.NewString(),
		"text": text,
	})
}

// PushFileOffer pushes a file offer event to connected Android clients.
func (s *Server) PushFileOffer(offer transfer.OutboundOffer) error {
	return s.broadcastJSON(map[string]any{
		"type":        "file_offer",
		"id":          offer.ID,
		"fileName":    offer.FileName,
		"fileSize":    offer.FileSize,
		"mimeType":    offer.MimeType,
		"downloadUrl": offer.DownloadURL,
	})
}

func (s *Server) broadcastJSON(v any) error {
	s.wsMu.RLock()
	list := make([]*wsClient, 0, len(s.clients))
	for cl := range s.clients {
		list = append(list, cl)
	}
	s.wsMu.RUnlock()

	if len(list) == 0 {
		return fmt.Errorf("no Android device connected")
	}
	var lastErr error
	sent := 0
	for _, cl := range list {
		if err := cl.writeJSON(v); err != nil {
			lastErr = err
		} else {
			sent++
		}
	}
	if sent == 0 {
		return lastErr
	}
	return nil
}
