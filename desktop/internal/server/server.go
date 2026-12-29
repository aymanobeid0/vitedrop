package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"vitedrop/desktop/internal/config"
	"vitedrop/desktop/internal/history"
	"vitedrop/desktop/internal/transfer"
)

// PeerInfo describes the currently connected Android companion over WebSocket.
type PeerInfo struct {
	Connected bool   `json:"connected"`
	Name      string `json:"name,omitempty"`
	IP        string `json:"ip,omitempty"`
	Since     string `json:"since,omitempty"`
}

// Hooks connects server events to the Wails UI and Windows platform layer.
type Hooks struct {
	OnProgress            func(ev transfer.ProgressEvent)
	OnHistoryAdded        func(entry history.Entry)
	OnPeerChanged         func(peer PeerInfo)
	OnTextReceived        func(text, sender string) (copied bool)
	OnFileReceived        func(res transfer.CompletionResult)
	OnLocalSendFile       func(path string) error
	OnLocalSendText       func(text string) error
	OnLocalGetState       func() any
	OnLocalUpdateSettings func(raw json.RawMessage) (any, error)
	OnLocalEnableFirewall func() (bool, error)
}

// Server coordinates the ViteDrop HTTP/WebSocket API and UDP discovery responder.
type Server struct {
	cfg      *config.Store
	history  *history.Store
	transfer *transfer.Manager
	hooks    Hooks

	httpServer *http.Server
	httpAddr   string
	udpMu      sync.Mutex
	udpConn    *net.UDPConn
	udpAddr    string
	udpStopped bool

	wsMu         sync.RWMutex
	clients      map[*wsClient]struct{}
	localMu      sync.RWMutex
	localClients map[*wsClient]struct{}
	upgrader     websocket.Upgrader
}

// New creates a ViteDrop Server instance.
func New(cfg *config.Store, hist *history.Store, mgr *transfer.Manager, hooks Hooks) *Server {
	return &Server{
		cfg:          cfg,
		history:      hist,
		transfer:     mgr,
		hooks:        hooks,
		clients:      make(map[*wsClient]struct{}),
		localClients: make(map[*wsClient]struct{}),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

// Handler returns the configured HTTP ServeMux for serving or testing.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/ping", s.handlePing)
	mux.HandleFunc("GET /api/ws", s.handleWS)
	mux.HandleFunc("POST /api/transfers/init", s.withAuth(s.handleTransferInit))
	mux.HandleFunc("PUT /api/transfers/{id}/chunks/{index}", s.withAuth(s.handleTransferChunk))
	mux.HandleFunc("POST /api/transfers/{id}/complete", s.withAuth(s.handleTransferComplete))
	mux.HandleFunc("POST /api/text", s.withAuth(s.handleText))
	mux.HandleFunc("GET /api/outbound/{id}", s.withAuth(s.handleOutboundDownload))
	mux.HandleFunc("POST /api/outbound/{id}/ack", s.withAuth(s.handleOutboundAck))
	mux.HandleFunc("POST /api/local/send-file", s.withAuth(s.handleLocalSendFile))
	s.registerLocalRoutes(mux)
	return mux
}

// Start binds the TCP HTTP/WS listener and UDP discovery responder.
func (s *Server) Start(ctx context.Context) error {
	c := s.cfg.Get()
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", c.HTTPPort))
	if err != nil {
		return fmt.Errorf("failed to bind HTTP port %d: %w", c.HTTPPort, err)
	}
	s.httpAddr = ln.Addr().String()
	s.httpServer = &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if serveErr := s.httpServer.Serve(ln); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			fmt.Printf("ViteDrop HTTP server error: %v\n", serveErr)
		}
	}()

	if err := s.startUDP(c.UDPPort); err != nil {
		// Non-fatal: Layer 1 (cached IP) and QR pairing still work even if UDP port is busy.
		fmt.Printf("ViteDrop UDP discovery warning: %v\n", err)
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = s.Shutdown(shutdownCtx)
	}()
	return nil
}

// Shutdown gracefully stops HTTP, WebSocket clients, and UDP discovery.
func (s *Server) Shutdown(ctx context.Context) error {
	s.udpMu.Lock()
	s.udpStopped = true
	if s.udpConn != nil {
		_ = s.udpConn.Close()
		s.udpConn = nil
	}
	s.udpMu.Unlock()

	s.wsMu.Lock()
	for cl := range s.clients {
		_ = cl.conn.Close()
		delete(s.clients, cl)
	}
	s.wsMu.Unlock()

	s.localMu.Lock()
	for cl := range s.localClients {
		_ = cl.conn.Close()
		delete(s.localClients, cl)
	}
	s.localMu.Unlock()

	if s.httpServer != nil {
		return s.httpServer.Shutdown(ctx)
	}
	return nil
}

// HTTPAddr returns the bound TCP address (useful when started on port 0 in tests).
func (s *Server) HTTPAddr() string {
	return s.httpAddr
}

// UDPAddr returns the bound UDP address.
func (s *Server) UDPAddr() string {
	s.udpMu.Lock()
	defer s.udpMu.Unlock()
	return s.udpAddr
}

func (s *Server) effectiveHTTPPort() int {
	if s.httpAddr != "" {
		if _, pStr, err := net.SplitHostPort(s.httpAddr); err == nil {
			if p, err := strconv.Atoi(pStr); err == nil && p > 0 {
				return p
			}
		}
	}
	return s.cfg.Get().HTTPPort
}
