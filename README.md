# WebDrop

**Anything. Any device. Instantly.** WebDrop connects two browser tabs or devices using a temporary code or QR link. After both devices approve the connection, text and files travel through a WebRTC data channel. The Go server handles pairing and WebRTC signaling; it does not carry file contents.

## Launch video

https://github.com/user-attachments/assets/5547a975-f704-4f72-ac85-2a40010b0c68

## Current features

- QR and six-digit code pairing with five-minute expiry and explicit approval
- Bidirectional text, link, code, and file transfer
- Multiple files, drag and drop, clipboard text and pasted screenshots
- File acceptance, cancellation, progress, SHA-256 integrity verification, and downloads
- Responsive light and dark interface; optional PWA installation
- No account, database, server file storage, or ads

The initial release allows **one peer connection** and **up to three active files** per device, each at most **100 MiB**. It uses direct WebRTC with a public STUN server. Networks that require TURN cannot connect until a TURN service is configured. Transfers are not resumable. Files are buffered in browser memory on receipt, so test large files on your target devices before raising the limit.

## Architecture

```text
Browser A ── WebSocket ── Go signaling server ── WebSocket ── Browser B
    └────────────── encrypted WebRTC data channel ───────────────┘
```

The server keeps pairings, clients, and sessions in memory. A single WebSocket writer goroutine serves each bounded outbound channel. Sessions and pairing requests expire automatically. See [architecture.md](docs/architecture.md) for engineering decisions and protocols.

## Local development

Requires Go 1.26.12+ and Node 22+.

```sh
cd backend
go run ./cmd/server
```

In a second terminal:

```sh
cd frontend
npm ci
npm run dev
```

Open `http://localhost:5173` in two browser windows. To test across devices, use HTTPS for the frontend and WSS for the backend; WebRTC and clipboard APIs need a secure context on non-localhost origins.

### Configuration

| Variable | Purpose | Default |
| --- | --- | --- |
| `PORT` | Server port | `8080` |
| `ALLOWED_ORIGINS` | Comma-separated browser origins permitted for WebSocket upgrades | local dev origins only |
| `MAX_CONNECTIONS` | Approximate server connection cap | `1000` |
| `MAX_MESSAGE_SIZE` | Maximum WebSocket frame bytes | `65536` |
| `PAIRING_TTL` | Pairing credential lifetime | `5m` |
| `SESSION_IDLE_TIMEOUT` | Session idle lifetime | `15m` |
| `VITE_WS_URL` | Browser WebSocket endpoint | Same host `/ws` |
| `VITE_STUN_URLS` | Comma-separated public STUN URLs | `stun:stun.l.google.com:19302` |

Set `ALLOWED_ORIGINS` in production. Do not put TURN secrets in `VITE_` variables.

## Tests

```sh
cd backend && go test ./... && go test -race ./... && go vet ./...
cd frontend && npm test && npm run build
```

With the local servers running, `cd frontend && npm run test:e2e` uses installed Chrome to pair two pages and exchange text and a file. Update the Chrome executable path in the test on other operating systems.

## Deployment

Build `frontend` with `npm run build` and serve `frontend/dist` on Cloudflare Pages. Set `VITE_WS_URL` to the production `wss://` endpoint during the build. Deploy `backend/Dockerfile` on a host that supports WebSockets. Set `ALLOWED_ORIGINS` to the exact Pages/custom-domain origin. Keep the backend on one instance because session state is in memory. Scale only after migrating session and pairing state to a shared store. Hosting free tiers may sleep, causing cold starts and missed 15-second pairing targets.

The current `frontend/.env.production` points to `wss://webdrop-zscz.onrender.com/ws`. This URL is public configuration, not a secret. Edit that file if the backend hostname changes. A Cloudflare Pages `VITE_WS_URL` build variable can override it.

Do not publish a TURN relay without authentication and bandwidth quotas. The signaling server is stateless with respect to file content, but the STUN service and hosting provider can observe network metadata. Review [privacy.html](frontend/public/privacy.html) before public deployment and replace it with operator contact details and hosting-specific retention information.

## Compatibility and limitations

Chrome desktop has an automated two-page test. Safari, iOS, Android, Firefox, and Edge still need real-device testing. WebRTC connection success varies by network. Clipboard reading needs user interaction and browser permission. iOS PWA features differ from Android. Trusted devices, automatic reconnection across page reloads, resumable transfers, TURN relay, analytics, and measured load benchmarks are **not implemented**. No performance claims are made beyond the product targets in the project brief.

## Roadmap

1. Real-device interoperability tests and TURN configuration with quotas.
2. IndexedDB-backed file receiving for larger files and interrupted transfer recovery.
3. Persistent trusted devices with cryptographic challenge-response.
4. Aggregate operational metrics and progressive load testing.
