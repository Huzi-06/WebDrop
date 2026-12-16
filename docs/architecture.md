# Architecture and protocols

## Decisions

WebDrop has a two-device topology. The Go server manages only control-plane messages and short-lived state. Browser WebRTC data channels carry all user content. This keeps server bandwidth low and avoids server-side content storage. The trade-off is that transfers fail on networks where direct NAT traversal cannot work without TURN.

Pairings are in-memory and scoped to a single server process. QR tokens contain 192 random bits; codes are six decimal digits, unique among active requests. Both expire after five minutes and are consumed after acceptance or rejection. Codes are subject to per-IP attempt limits and a five-attempt cap per pairing. The owner must approve a named device. Names are display labels only. Server-side session membership controls signaling forwarding. Expired or disconnected sessions are removed. The session ID is a routing identifier, not a credential.

The WebSocket connection uses one reader and one writer goroutine. Outbound messages have a queue of 32; a slow peer is disconnected. Ping/pong and read deadlines detect dead peers. Incoming frames are limited to 64 KiB by default. Connection, per-IP connection, and per-connection message limits bound basic abuse. This is an initial public-facing defense, not a substitute for CDN-level abuse controls.

## Signaling protocol version 1

All messages are JSON objects with `version: 1`, `type`, optional `requestId`, optional `sessionId`, and optional `payload`. The server derives identity from the WebSocket. Client types: `register_device`, `create_pairing`, `join_pairing`, `pairing_accept`, `pairing_reject`, `webrtc_offer`, `webrtc_answer`, `ice_candidate`, `heartbeat`, `disconnect`. Server types: `device_registered`, `pairing_created`, `pairing_request`, `pairing_pending`, `pairing_rejected`, `peer_connected`, `peer_disconnected`, `heartbeat_ack`, `error`. A connected peer receives a session ID and a `polite` flag for the WebRTC perfect-negotiation pattern. SDP and ICE are forwarded only between members of that session.

`create_pairing` returns a token, code, and expiry timestamp. QR URLs put the token in a fragment so normal HTTP requests do not include it. `join_pairing` accepts either a token or code. The owner receives `pairing_request` and must send acceptance with the requester's server-issued device ID. Upon approval, both peers receive `peer_connected`.

## Data channel protocol version 1

The ordered, reliable data channel uses JSON control messages and raw binary chunk frames. Text is a `text` control message (max 64 KiB). A file starts with `transfer_offer` containing UUID, safe file name, byte size, MIME type, chunk size, and total chunk count. The receiver sends `transfer_accept` or `transfer_reject`. The sender then sends binary frames with a four-byte `WD`/version header, a 16-byte UUID, and up to 16,364 content bytes. The total frame is at most 16,384 bytes. Both sides can send concurrently. Flow control pauses while `bufferedAmount` exceeds 512 KiB. At completion, `transfer_complete` carries a SHA-256 checksum; the receiver computes it incrementally before offering a download. `transfer_cancel` and `transfer_error` stop a transfer. Incomplete files are not offered for download.

## Security and browser limits

DTLS encrypts the data channel. Pairing approval and signaling membership establish the intended connection within this server's trust model. A malicious signaling operator could still interfere with peer authentication; a future trusted-device protocol should use independent cryptographic identities. Do not automatically open received links or files. Text is rendered using text nodes. Only HTTP and HTTPS links become clickable. File names are sanitized for downloads.

The browser receiver stores up to 100 MiB in memory. Browser memory pressure can therefore fail a transfer, especially on phones. Safari's data channel message limit motivated the 16 KiB total frame. No cross-browser throughput or connection benchmark has been recorded yet. TURN credentials and relay quotas are intentionally absent from the frontend. The app reports direct connection failure rather than routing content through the signaling server.
