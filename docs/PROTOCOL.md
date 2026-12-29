# ViteDrop Zero-Glitch LAN Protocol v1

## Ports

| Service | Transport | Port | Purpose |
| --- | --- | --- | --- |
| Core API & WebSocket | TCP | `45870` | Pairing check, chunked transfers, text/clipboard, live PC → Android push |
| Discovery Responder | UDP | `45871` | Broadcast fallback when cached IP changes |

---

## 1. Three-Layer Discovery

1. **Cached Direct IP (Layer 1 — Instant):**
   Android pings the last known PC IP with a `300ms` timeout:
   - `GET /api/ping` (no auth required)
   - Response `200 OK`:
     ```json
     {
       "app": "vitedrop",
       "version": "1",
       "deviceId": "pc-...",
       "deviceName": "Windows 11 PC",
       "port": 45870
     }
     ```

2. **UDP Broadcast Fallback (Layer 2 — Self-Healing):**
   If Layer 1 fails (e.g., DHCP reassigned IP or PC woke from sleep), Android sends UDP datagram `VITEDROP_DISCOVER_V1` to `255.255.255.255:45871`.
   Windows replies directly with:
   ```json
   {
     "app": "vitedrop",
     "version": "1",
     "deviceId": "pc-...",
     "deviceName": "Windows 11 PC",
     "ip": "192.168.1.24",
     "port": 45870
   }
   ```
   Android updates its cached IP automatically and retries the transfer.

3. **One-Time QR Pairing (Layer 3 — Trust Bootstrap):**
   Desktop displays a QR code containing:
   ```json
   {
     "app": "vitedrop",
     "v": 1,
     "ip": "192.168.1.24",
     "port": 45870,
     "token": "<64-hex-chars>",
     "deviceId": "pc-...",
     "deviceName": "Windows 11 PC"
   }
   ```
   Once paired, no repeated Accept/Decline prompts are required.

---

## 2. Authentication

Every `/api/*` endpoint except `GET /api/ping` requires:
```
Authorization: Bearer <token>
```
For WebSocket upgrades where custom headers may be restricted:
```
GET /api/ws?token=<token>
```
Requests with missing/invalid tokens return `401 Unauthorized`.

---

## 3. Chunked Resumable File Transfer

Default chunk size: **4 MB** (`4194304` bytes).

### Step A — Initialize or Resume
`POST /api/transfers/init`
```json
{
  "transferId": "optional-existing-id-for-resume",
  "fileName": "VID_20261229_4K.mp4",
  "fileSize": 222298112,
  "mimeType": "video/mp4",
  "sha256": "optional-hex-digest",
  "chunkSize": 4194304,
  "sender": "Galaxy S24"
}
```
Response `200 OK`:
```json
{
  "transferId": "tr_01j...",
  "chunkSize": 4194304,
  "receivedChunks": [0, 1, 2]
}
```
The sender skips indices already present in `receivedChunks`.

### Step B — Upload Chunk
`PUT /api/transfers/{transferId}/chunks/{index}`
- Body: raw binary bytes for chunk `index`.
- Server writes bytes at offset `index * chunkSize` into the `.part` file and persists received chunk state.
- Response `200 OK`:
  ```json
  { "ok": true, "index": 3 }
  ```

### Step C — Complete & Verify
`POST /api/transfers/{transferId}/complete`
- Server verifies total bytes written match `fileSize` (and `sha256` if provided).
- Atomically moves `.part` file into the configured Inbox folder (default `D:\ViteDrop-Inbox`), appending a collision suffix (`name (1).ext`) if needed.
- Records entry in transfer history and triggers a Windows Toast notification.
- Response `200 OK`:
  ```json
  { "ok": true, "savedPath": "D:\\ViteDrop-Inbox\\VID_20261229_4K.mp4" }
  ```

---

## 4. Instant Text & Clipboard

`POST /api/text`
```json
{
  "text": "https://example.com",
  "sender": "Galaxy S24"
}
```
- If Auto-Copy is enabled on Windows, copies `text` directly to the system clipboard.
- Records entry in transfer history and fires a Windows Toast notification.
- Response `200 OK`:
  ```json
  { "ok": true, "copied": true }
  ```

---

## 5. Bidirectional Push (PC → Android)

Android connects to `GET /api/ws?token=<token>` for live events.

### File Offer Event
```json
{
  "type": "file_offer",
  "id": "out_01j...",
  "fileName": "Project_Brief.pdf",
  "fileSize": 3984588,
  "mimeType": "application/pdf",
  "downloadUrl": "/api/outbound/out_01j..."
}
```
Android downloads via HTTP Range-capable `GET /api/outbound/{id}` (supporting `Range: bytes=...` for resume) and confirms receipt via `POST /api/outbound/{id}/ack`.

### Text Push Event
```json
{
  "type": "text",
  "id": "txt_01j...",
  "text": "Copied text from Windows 11"
}
```
Android saves to clipboard (when allowed by OS state) or displays a one-tap copy notification.
