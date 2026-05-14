# GoVPN — Demo Guide

Step-by-step walkthrough for showing GoVPN to invigilators. Everything runs
on one Linux laptop using two network namespaces, so no second machine is
required.

## 0. Prerequisites

- Linux (kernel ≥ 4.x), with `iproute2`, `tcpdump`, `ping`.
- Go 1.22+ to build the binary.
- `sudo` privileges (needed for TUN and network namespaces).

## 1. Build and run the tests (≈ 30 seconds)

This is the first thing to show: the code compiles cleanly and the
cryptographic primitives plus the handshake state machine pass automated
tests.

```bash
make build       # produces ./bin/govpn — single statically-linked binary
go test ./...    # ECDH agreement, HKDF separation, AEAD round-trip, full handshake
```

What to point at:

- `internal/crypto/aead_test.go` — proves ECDH agrees on both sides, HKDF
  produces independent `K_enc` and `K_mac`, and the AEAD rejects tampered
  ciphertext (drop one bit, decryption fails).
- `internal/handshake/handshake_test.go` — runs the full four-message
  handshake over an in-process pipe and asserts that both sides walk away
  with the same keys, session id, and VPN IP.

## 2. Set up the two-namespace demo network

```bash
sudo ./demo/setup_netns.sh
```

This creates:

- `ns-server` (10.0.0.1) — will run `govpn server`
- `ns-client` (10.0.0.2) — will run `govpn client`
- a `veth` pair connecting them — this is the **outer**, untrusted link

What to say: "On a real deployment this is the public internet between
client and server. tcpdump on this link will show the encrypted ciphertext.
A separate `tun0` device in each namespace will be the **inner**,
plain-text view that the apps see."

## 3. Start the server (terminal 1)

```bash
sudo ./demo/run_server.sh
```

Watch the NDJSON logs as they appear. You will see, in order:

```json
{"level":"info","tun":"tun0","gateway":"10.8.0.1","msg":"tun up"}
{"level":"info","addr":"10.0.0.1:51820","msg":"server listening"}
```

What to point at: structured logging (every event is a single-line JSON
record with `timestamp`, `session_id`, `vpn_ip`, `bytes_tx`, `bytes_rx`),
ready for ingestion by any log pipeline.

## 4. Start the client (terminal 2)

```bash
sudo ./demo/run_client.sh
```

On the server terminal a new log line appears as soon as the handshake
completes:

```json
{"level":"info","session_id":"…hex…","vpn_ip":"10.8.0.2","msg":"session established"}
```

On the client terminal:

```json
{"level":"info","session_id":"…hex…","vpn_ip":"10.8.0.2","server":"10.0.0.1:51820","msg":"tunnel established"}
```

What to say: "MSG 1–4 just ran over TCP/51820. Client and server now hold
the same `K_enc` and `K_mac` that they derived independently from a shared
secret that never left either machine."

## 5. Prove the tunnel works (terminal 3)

```bash
sudo ./demo/show_tunnel.sh
```

The script does two things:

1. `ping 10.8.0.1` from the client side — the server's **inner** tunnel
   IP. ICMP packets enter `tun0` on the client, are encrypted, leave over
   the outer `veth-c → veth-s` link, are decrypted, and arrive at the
   server's `tun0`. Replies travel back the same way.
2. `tcpdump -X` on the outer link, filtering port 51820. The hex dump is
   visibly random — that is the ChaCha20-Poly1305 ciphertext. There is no
   readable ICMP, no readable IP header, no payload patterns. Compare
   against a normal unencrypted ping if asked.

This is the **money shot** of the demo: ping works *and* the wire is
opaque.

## 6. Show the source structure

Open the project in any editor side-by-side with the report's Figure 3.1.
Walk the tree:

```
cmd/govpn/main.go          cobra root — govpn server / govpn client
internal/crypto/           ecdh.go, kdf.go, aead.go
internal/frame/codec.go    2-byte length + 12-byte nonce + ciphertext + 16-byte tag
internal/handshake/        messages.go, client_hs.go, server_hs.go
internal/tun/tun_linux.go  ioctl(TUNSETIFF) — no CGO, ≈40 lines
internal/server/           ippool.go, session.go, server.go
internal/client/           dial.go, client.go
internal/log/logger.go     zerolog NDJSON
```

What to say: each subsystem is a focused package with one job, no
external VPN libraries are imported, and the only cryptographic primitives
come from the audited `golang.org/x/crypto`.

## 7. Anticipated invigilator questions

| Question                                            | Short answer (point to source)                                              |
|-----------------------------------------------------|------------------------------------------------------------------------------|
| "Where is the TUN device created?"                  | `internal/tun/tun_linux.go` — `ioctl(TUNSETIFF, IFF_TUN \| IFF_NO_PI)`        |
| "Where does ECDH happen?"                           | `internal/crypto/ecdh.go` — `curve25519.X25519(priv, peerPub)`               |
| "What stops nonce reuse?"                           | `crypto.RandomNonce()` — fresh 96-bit nonce every frame; see `aead.go`        |
| "Why HKDF and not raw ECDH output?"                 | Raw ECDH is not uniformly random; see `internal/crypto/kdf.go` + report §5.2 |
| "How are multiple clients handled?"                 | One reader + writer goroutine per session; see `internal/server/session.go`  |
| "Show me a captured ciphertext frame."              | `sudo ./demo/show_tunnel.sh` — second half is the tcpdump                    |
| "How is shared state protected?"                    | `IPPool` and the session map both use `sync.Mutex`; see `internal/server/ippool.go` |

## 8. Tear down

```bash
sudo ./demo/teardown.sh
```

## Quick demo checklist (single page)

- [ ] `go test ./...` — all green
- [ ] `sudo ./demo/setup_netns.sh` — both pings succeed
- [ ] `sudo ./demo/run_server.sh` — log shows `server listening`
- [ ] `sudo ./demo/run_client.sh` — log shows `tunnel established`
- [ ] `sudo ./demo/show_tunnel.sh` — ICMP replies + opaque tcpdump output
- [ ] Walk the source tree against report Figure 3.1
- [ ] `sudo ./demo/teardown.sh`