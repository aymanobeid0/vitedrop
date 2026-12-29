package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"vitedrop/desktop/internal/config"
	"vitedrop/desktop/internal/history"
	"vitedrop/desktop/internal/transfer"
)

func newTestEnv(t *testing.T) (*Server, *config.Store, *history.Store, *transfer.Manager, string, func()) {
	t.Helper()
	tmpDir := t.TempDir()
	dataDir := filepath.Join(tmpDir, "data")
	inboxDir := filepath.Join(tmpDir, "inbox")

	cfgStore, err := config.NewStore(dataDir)
	if err != nil {
		t.Fatalf("config.NewStore: %v", err)
	}
	if _, err := cfgStore.Update(func(c *config.Config) {
		c.InboxDir = inboxDir
		c.HTTPPort = 0
		c.UDPPort = 0
	}); err != nil {
		t.Fatalf("cfgStore.Update: %v", err)
	}

	histStore, err := history.NewStore(dataDir)
	if err != nil {
		t.Fatalf("history.NewStore: %v", err)
	}

	mgr, err := transfer.NewManager(inboxDir)
	if err != nil {
		t.Fatalf("transfer.NewManager: %v", err)
	}

	srv := New(cfgStore, histStore, mgr, Hooks{
		OnTextReceived: func(text, sender string) bool { return true },
	})

	ctx, cancel := context.WithCancel(context.Background())
	if err := srv.Start(ctx); err != nil {
		cancel()
		t.Fatalf("srv.Start: %v", err)
	}

	cleanup := func() {
		cancel()
		shCtx, shCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer shCancel()
		_ = srv.Shutdown(shCtx)
	}
	return srv, cfgStore, histStore, mgr, inboxDir, cleanup
}

func TestPingAndTextAuth(t *testing.T) {
	srv, cfgStore, histStore, _, _, cleanup := newTestEnv(t)
	defer cleanup()

	baseURL := "http://" + srv.HTTPAddr()
	var progressMu sync.Mutex
	var outboundEvents []transfer.ProgressEvent
	srv.hooks.OnProgress = func(ev transfer.ProgressEvent) {
		progressMu.Lock()
		if ev.Direction == "out" {
			outboundEvents = append(outboundEvents, ev)
		}
		progressMu.Unlock()
	}

	token := cfgStore.Get().Token

	// 1. /api/ping works without auth.
	resp, err := http.Get(baseURL + "/api/ping")
	if err != nil {
		t.Fatalf("GET /api/ping: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on ping, got %d", resp.StatusCode)
	}
	var ping map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&ping); err != nil {
		t.Fatalf("decode ping: %v", err)
	}
	if ping["app"] != "vitedrop" {
		t.Fatalf("unexpected app field: %v", ping["app"])
	}

	// 2. /api/text rejects unauthenticated request.
	reqBody := `{"text":"hello vitedrop","sender":"Galaxy S24"}`
	resp2, err := http.Post(baseURL+"/api/text", "application/json", strings.NewReader(reqBody))
	if err != nil {
		t.Fatalf("POST /api/text unauth: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", resp2.StatusCode)
	}

	// 3. /api/text succeeds with Bearer token and records history.
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/text", strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp3, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /api/text auth: %v", err)
	}
	defer resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 with token, got %d", resp3.StatusCode)
	}

	items := histStore.List()
	if len(items) != 1 || items[0].Text != "hello vitedrop" || items[0].Status != "copied" {
		t.Fatalf("unexpected history entries: %+v", items)
	}
}

func TestChunkedResumableUploadWithSHA256(t *testing.T) {
	srv, cfgStore, _, _, inboxDir, cleanup := newTestEnv(t)
	defer cleanup()

	baseURL := "http://" + srv.HTTPAddr()
	var progressMu sync.Mutex
	var outboundEvents []transfer.ProgressEvent
	srv.hooks.OnProgress = func(ev transfer.ProgressEvent) {
		progressMu.Lock()
		if ev.Direction == "out" {
			outboundEvents = append(outboundEvents, ev)
		}
		progressMu.Unlock()
	}

	token := cfgStore.Get().Token

	// Build a deterministic 2-chunk payload (chunkSize = 1024).
	chunkSize := int64(1024)
	payload := bytes.Repeat([]byte("ViteDropChunk!"), 120) // 1680 bytes (2 chunks)
	sum := sha256.Sum256(payload)
	hexSum := hex.EncodeToString(sum[:])

	doJSON := func(method, url string, body any, out any) {
		t.Helper()
		var reader io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			reader = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, url, reader)
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, url, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			raw, _ := io.ReadAll(resp.Body)
			t.Fatalf("%s %s returned %d: %s", method, url, resp.StatusCode, string(raw))
		}
		if out != nil {
			if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
				t.Fatalf("decode %s: %v", url, err)
			}
		}
	}

	// Step 1: Init upload
	var initResp transfer.InitResponse
	doJSON(http.MethodPost, baseURL+"/api/transfers/init", transfer.InitRequest{
		FileName:  "sample.bin",
		FileSize:  int64(len(payload)),
		SHA256:    hexSum,
		ChunkSize: chunkSize,
		Sender:    "Galaxy S24",
	}, &initResp)
	if initResp.TransferID == "" || len(initResp.ReceivedChunks) != 0 {
		t.Fatalf("unexpected initResp: %+v", initResp)
	}

	// Step 2: Upload chunk 0
	putChunk := func(idx int, data []byte) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPut, baseURL+"/api/transfers/"+initResp.TransferID+"/chunks/"+string(rune('0'+idx)), bytes.NewReader(data))
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("PUT chunk %d: %v", idx, err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			raw, _ := io.ReadAll(resp.Body)
			t.Fatalf("PUT chunk %d returned %d: %s", idx, resp.StatusCode, string(raw))
		}
	}
	putChunk(0, payload[:chunkSize])

	// Step 3: Resume init should report chunk 0 already received!
	var resumeResp transfer.InitResponse
	doJSON(http.MethodPost, baseURL+"/api/transfers/init", transfer.InitRequest{
		TransferID: initResp.TransferID,
		FileName:   "sample.bin",
		FileSize:   int64(len(payload)),
		SHA256:     hexSum,
		ChunkSize:  chunkSize,
	}, &resumeResp)
	if len(resumeResp.ReceivedChunks) != 1 || resumeResp.ReceivedChunks[0] != 0 {
		t.Fatalf("expected receivedChunks=[0], got %+v", resumeResp.ReceivedChunks)
	}

	// Step 4: Upload chunk 1
	putChunk(1, payload[chunkSize:])

	// Step 5: Complete & verify SHA-256 + disk contents
	var completeResp struct {
		OK        bool   `json:"ok"`
		SavedPath string `json:"savedPath"`
	}
	doJSON(http.MethodPost, baseURL+"/api/transfers/"+initResp.TransferID+"/complete", nil, &completeResp)
	if !completeResp.OK || !strings.HasPrefix(completeResp.SavedPath, inboxDir) {
		t.Fatalf("unexpected completeResp: %+v", completeResp)
	}
	gotBytes, err := os.ReadFile(completeResp.SavedPath)
	if err != nil {
		t.Fatalf("read saved file: %v", err)
	}
	if !bytes.Equal(gotBytes, payload) {
		t.Fatalf("saved file content mismatch")
	}
}

func TestWebSocketPushAndOutboundRangeDownload(t *testing.T) {
	srv, cfgStore, _, mgr, _, cleanup := newTestEnv(t)
	defer cleanup()

	var progressMu sync.Mutex
	var outboundEvents []transfer.ProgressEvent
	srv.hooks.OnProgress = func(ev transfer.ProgressEvent) {
		progressMu.Lock()
		if ev.Direction == "out" {
			outboundEvents = append(outboundEvents, ev)
		}
		progressMu.Unlock()
	}

	token := cfgStore.Get().Token
	baseHTTP := "http://" + srv.HTTPAddr()
	wsURL := "ws://" + srv.HTTPAddr() + "/api/ws?token=" + token + "&device=PixelTest"

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WS dial: %v", err)
	}
	defer conn.Close()

	// Wait briefly for server goroutine to register the upgraded WebSocket peer.
	deadline := time.Now().Add(500 * time.Millisecond)
	for !srv.ConnectedPeer().Connected && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	// Push text event.
	if err := srv.PushText("ping-to-phone"); err != nil {
		t.Fatalf("PushText: %v", err)
	}
	var txtEvent map[string]any
	if err := conn.ReadJSON(&txtEvent); err != nil {
		t.Fatalf("ReadJSON text: %v", err)
	}
	if txtEvent["type"] != "text" || txtEvent["text"] != "ping-to-phone" {
		t.Fatalf("unexpected text event: %+v", txtEvent)
	}

	// Create outbound file and push offer.
	srcFile := filepath.Join(t.TempDir(), "outbound.txt")
	content := []byte("0123456789ABCDEF-ViteDrop-Outbound")
	if err := os.WriteFile(srcFile, content, 0o644); err != nil {
		t.Fatalf("write outbound src: %v", err)
	}
	offer, err := mgr.RegisterOutbound(srcFile)
	if err != nil {
		t.Fatalf("RegisterOutbound: %v", err)
	}
	if offer.MimeType != "text/plain" {
		t.Fatalf("expected clean mimeType text/plain, got %q", offer.MimeType)
	}
	if err := srv.PushFileOffer(offer); err != nil {
		t.Fatalf("PushFileOffer: %v", err)
	}

	var fileEvent map[string]any
	if err := conn.ReadJSON(&fileEvent); err != nil {
		t.Fatalf("ReadJSON file_offer: %v", err)
	}
	if fileEvent["type"] != "file_offer" || fileEvent["id"] != offer.ID {
		t.Fatalf("unexpected file offer: %+v", fileEvent)
	}

	// Download with HTTP Range header.
	req, _ := http.NewRequest(http.MethodGet, baseHTTP+offer.DownloadURL, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Range", "bytes=10-15")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Range GET: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content, got %d", resp.StatusCode)
	}
	part, _ := io.ReadAll(resp.Body)
	if string(part) != "ABCDEF" {
		t.Fatalf("expected ABCDEF, got %q", string(part))
	}

	progressMu.Lock()
	gotOut := len(outboundEvents)
	progressMu.Unlock()
	if gotOut == 0 {
		t.Fatalf("expected outbound progress event during download")
	}

	// Ack outbound offer.
	ackReq, _ := http.NewRequest(http.MethodPost, baseHTTP+"/api/outbound/"+offer.ID+"/ack", nil)
	ackReq.Header.Set("Authorization", "Bearer "+token)
	ackResp, err := http.DefaultClient.Do(ackReq)
	if err != nil {
		t.Fatalf("POST ack: %v", err)
	}
	ackResp.Body.Close()
	if ackResp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on ack, got %d", ackResp.StatusCode)
	}
	if _, ok := mgr.GetOutbound(offer.ID); ok {
		t.Fatalf("expected outbound offer to be removed after ack")
	}
}

func TestUDPDiscoveryResponder(t *testing.T) {
	srv, cfgStore, _, _, _, cleanup := newTestEnv(t)
	defer cleanup()

	udpAddrStr := srv.UDPAddr()
	if udpAddrStr == "" {
		t.Fatalf("UDP listener did not bind")
	}
	_, portStr, err := net.SplitHostPort(udpAddrStr)
	if err != nil {
		t.Fatalf("SplitHostPort(%q): %v", udpAddrStr, err)
	}
	targetAddr, err := net.ResolveUDPAddr("udp4", "127.0.0.1:"+portStr)
	if err != nil {
		t.Fatalf("ResolveUDPAddr: %v", err)
	}

	conn, err := net.DialUDP("udp4", nil, targetAddr)
	if err != nil {
		t.Fatalf("DialUDP: %v", err)
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte(DiscoverProbe)); err != nil {
		t.Fatalf("Write probe: %v", err)
	}

	buf := make([]byte, 2048)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("Read UDP reply: %v", err)
	}

	var reply map[string]any
	if err := json.Unmarshal(buf[:n], &reply); err != nil {
		t.Fatalf("Unmarshal UDP reply: %v", err)
	}
	if reply["app"] != "vitedrop" || reply["deviceId"] != cfgStore.Get().DeviceID {
		t.Fatalf("unexpected UDP reply: %+v", reply)
	}
}

func TestLocalEventsWebSocketAndAuth(t *testing.T) {
	srv, cfgStore, _, _, _, cleanup := newTestEnv(t)
	defer cleanup()

	wsBase := "ws://" + srv.HTTPAddr() + "/api/local/events"
	if _, _, err := websocket.DefaultDialer.Dial(wsBase, nil); err == nil {
		t.Fatalf("expected unauthenticated /api/local/events dial to fail")
	}

	token := cfgStore.Get().Token
	conn, _, err := websocket.DefaultDialer.Dial(wsBase+"?token="+token, nil)
	if err != nil {
		t.Fatalf("authenticated /api/local/events dial failed: %v", err)
	}
	defer conn.Close()

	time.Sleep(30 * time.Millisecond)
	srv.EmitLocalEvent("peer:changed", map[string]any{"connected": true})

	var evt map[string]any
	if err := conn.ReadJSON(&evt); err != nil {
		t.Fatalf("ReadJSON local event: %v", err)
	}
	if evt["name"] != "peer:changed" {
		t.Fatalf("unexpected event name: %v", evt["name"])
	}
}
