# GoVPN — Demo Guide

Step-by-step walkthrough for showing GoVPN. Three demo modes are
available; pick whichever matches the hardware available on the day:

| Mode             | Scripts            | What it uses                              |
|------------------|--------------------|--------------------------------------------|
| Linux, 1 laptop  | `demo/`            | Two `netns` namespaces + a `veth` pair     |
| macOS, 1 laptop  | `demo/macos/`      | Two `utun` interfaces + loopback           |
| **Real LAN**, 2 machines | `demo/lan/` | Server + client on different hosts (Wi-Fi or Ethernet) |

If you are demoing on macOS, jump to **§9 — macOS demo**. For a real
two-machine LAN demo, jump to **§10 — LAN demo**.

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

## 9. macOS demo

macOS has no network namespaces, so the demo runs server and client on the
same machine and uses two `utun` interfaces routed through loopback. The
encrypted bytes are observable on `lo0`.

### Build

    make build      # the same Makefile target; tun_darwin.go is selected automatically

### One-shot demo

    sudo ./demo/macos/run.sh

This orchestrator does everything end-to-end:

1. Starts the server on `127.0.0.1:51820` and reads its NDJSON log to
   discover the kernel-assigned utun name.
2. Configures that interface as `10.8.0.1 → 10.8.0.2`.
3. Starts the client, reads *its* log for its own utun name and assigned
   VPN IP.
4. Configures the client interface as `10.8.0.2 → 10.8.0.1`.
5. Runs `tcpdump -X` on `lo0` filtering port 51820 — captures four
   ciphertext frames so the encrypted bytes are visible.
6. Runs `ping -S 10.8.0.2 10.8.0.1` to push real ICMP through the tunnel.
7. Prints the handshake log lines from both sides as proof both parties
   agreed on the same session keys.

The `-S 10.8.0.2` flag is what makes a single-Mac demo work: it forces
macOS to pick the *client's* utun for egress, so the packet truly travels
client-utun → encrypt → loopback → server-utun → kernel reply, instead of
being short-circuited by local-delivery routing.

### Two-terminal macOS demo (recommended for live invigilator demos)

This is the cleanest setup for a viva: one terminal is "the server",
the other is "the client". Each script is self-contained — starts the
binary, configures the assigned utun, and tails the NDJSON log so the
audience sees handshake events happen in real time.

```
terminal 1 │ sudo ./demo/macos/run_server.sh
terminal 2 │ sudo ./demo/macos/run_client.sh
```

When `run_server.sh` finishes booting it prints something like:

```
[3/3] SERVER READY
      tunnel IP : 10.8.0.1
      device    : utun4
      listening : 0.0.0.0:51820
```

Then in terminal 2, `run_client.sh` automatically:

1. Connects to `127.0.0.1:51820` (or any host you pass as `$1`).
2. Reads its own log for the assigned utun and VPN IP.
3. Brings the interface up with `ifconfig`.
4. Runs `ping -S <client-ip> 10.8.0.1` so you see four ICMP replies
   right there in the window.
5. Tails the log so the audience can watch session traffic.

The server terminal simultaneously shows the matching `session
established` events — same `session_id` on both sides, which is the
visual proof that the handshake worked.

**Optional third terminal** — prove the wire is encrypted:

```
terminal 3 │ sudo ./demo/macos/show_tunnel.sh
```

Runs `tcpdump -X` on `lo0` filtering port 51820. The payload after the
TCP header is the opaque ChaCha20-Poly1305 ciphertext.

### Common pitfall — "operation not permitted"

If you see `tun open: connect(utun): operation not permitted`, you
forgot the `sudo`. Every macOS script now refuses to run without root
and prints a one-line reminder.

### Tear down

    sudo ./demo/macos/teardown.sh

Kills any leftover `govpn` processes; macOS releases the utun devices
automatically when their owning process exits.

### What's different from the Linux demo

| Item                  | Linux                           | macOS                                  |
|-----------------------|---------------------------------|-----------------------------------------|
| Isolation             | Two network namespaces          | Loopback + source-IP binding            |
| Outer link            | `veth-s ↔ veth-c`               | `lo0`                                   |
| Interface naming      | `tun0` (we pick)                | `utunN` (kernel assigns)                |
| Configure command     | `ip addr add ...`               | `ifconfig utunN A B up`                 |
| tcpdump target        | `-i veth-s port 51820`          | `-i lo0 'tcp port 51820'`               |
| Teardown              | Delete namespaces               | Kill processes (utun auto-cleans up)    |

The *application* behaviour is identical on both platforms — the four-
message handshake, the cryptographic stack, the frame format, the
goroutine-per-client server. Only the kernel plumbing differs.

---

## 10. LAN demo (two real machines)

This is the most convincing demo if you can bring two laptops (or a
laptop + a phone-hotspotted Raspberry Pi, or any two Linux/Mac hosts on
the same Wi-Fi/Ethernet). It is the closest thing to a real-world VPN
deployment — the encrypted frames really do cross a real network.

### What you need

- Two machines on the same LAN (Wi-Fi or Ethernet).
- The `govpn` binary built and copied to both. `make build-linux` /
  `make build-darwin` cross-compile if your dev machine is the other OS.
- `sudo` on both. The server's host firewall must allow inbound TCP/51820.
  - macOS: System Settings → Network → Firewall → allow incoming for
    the `govpn` binary, or temporarily disable the firewall.
  - Linux (ufw): `sudo ufw allow 51820/tcp`.

### Step 1 — on the server machine

    sudo ./demo/lan/server.sh

Output shows this machine's LAN IP addresses; copy one of them — that's
what the client will dial. The script then:

1. Starts `govpn server --listen :51820 --subnet 10.8.0.0/24`.
2. Reads its own NDJSON log to find the kernel-assigned TUN/utun name.
3. Brings that interface up with `10.8.0.1`.
4. Tails the log so you can watch handshake events as clients connect.

### Step 2 — on the client machine

    sudo ./demo/lan/client.sh <server-lan-ip>

The script:

1. Connects `govpn client` to `<server-lan-ip>:51820`.
2. Reads its own log to find the kernel-assigned TUN/utun name and the
   VPN IP the server allocated.
3. Brings the interface up.
4. Runs `ping -c 4 10.8.0.1` to prove the tunnel passes real traffic.
5. Tails the log so you can disconnect with Ctrl-C.

### Step 3 — prove the wire is encrypted (optional, on the server)

    sudo ./demo/lan/show_encryption.sh

This runs `tcpdump -X` on the server's default LAN interface, filtering
port 51820, for six frames. The hex dump after the TCP header is the
ChaCha20-Poly1305 ciphertext: no readable IP header, no readable ICMP,
no payload patterns. Compare against a regular unencrypted ping if asked.

### What you are demonstrating

| Claim                                          | Evidence                                                    |
|-------------------------------------------------|--------------------------------------------------------------|
| Two real machines, real network                 | Different `uname -n`, real LAN IPs, the LAN router in between |
| Handshake actually negotiates a session         | `"session established"` on the server, `"tunnel established"` on the client, same `session_id` |
| Tunnel passes real application traffic          | `ping 10.8.0.1` from the client succeeds                     |
| On-wire bytes are opaque ciphertext             | `tcpdump -X` output on the LAN interface                     |
| Server handles concurrent clients               | Start a second `client.sh` from a third machine — it gets `10.8.0.3`, both pings work simultaneously |

### Troubleshooting

| Symptom                              | Likely cause / fix                                              |
|--------------------------------------|------------------------------------------------------------------|
| Client hangs at "connecting"         | Server firewall is blocking TCP/51820                            |
| Handshake fails, `bad magic`         | You connected to a non-GoVPN listener on that port               |
| Tunnel up but ping fails             | One side's TUN interface wasn't brought up — re-run the script   |
| `ip: command not found` on Linux     | Install `iproute2`                                               |
| macOS prompts about accepting incoming connections | Click *Allow*; or pre-authorise the binary in System Settings → Network → Firewall |

### Stretch goal — route the whole internet through the tunnel

The scripts above only route traffic destined for the `10.8.0.0/24`
subnet. To make the client's full internet traffic egress through the
server (the "VPN as a privacy tool" use-case), the server additionally
needs IP forwarding plus a NAT rule on its egress interface. On a Linux
server:

    sudo sysctl -w net.ipv4.ip_forward=1
    sudo iptables -t nat -A POSTROUTING -s 10.8.0.0/24 -o eth0 -j MASQUERADE

and on the client:

    sudo ip route add default via 10.8.0.1 dev <client-tun-name>

This is out of scope for the base demo but is worth mentioning if an
invigilator asks how a real VPN reaches the wider internet.

---

## Quick demo checklist (single page)

**Linux**

- [ ] `go test ./...` — all green
- [ ] `sudo ./demo/setup_netns.sh` — both pings succeed
- [ ] `sudo ./demo/run_server.sh` — log shows `server listening`
- [ ] `sudo ./demo/run_client.sh` — log shows `tunnel established`
- [ ] `sudo ./demo/show_tunnel.sh` — ICMP replies + opaque tcpdump output
- [ ] Walk the source tree against report Figure 3.1
- [ ] `sudo ./demo/teardown.sh`

**macOS**

- [ ] `go test ./...` — all green
- [ ] `make build` — `bin/govpn` produced
- [ ] `sudo ./demo/macos/run.sh` — orchestrator runs end-to-end
- [ ] Verify in its output: 4 ICMP replies + 4 opaque tcpdump frames +
      handshake events from both sides
- [ ] Walk the source tree against report Figure 3.1
- [ ] `sudo ./demo/macos/teardown.sh`

**LAN (two machines)**

- [ ] Host firewalls allow TCP/51820 (or disabled for the demo)
- [ ] `make build` (or `make build-linux` / `make build-darwin`) on both
- [ ] **Server machine:** `sudo ./demo/lan/server.sh` — note the LAN IP
- [ ] **Client machine:** `sudo ./demo/lan/client.sh <server-lan-ip>` —
      ping succeeds
- [ ] **Server machine:** `sudo ./demo/lan/show_encryption.sh` — opaque
      ciphertext visible on the real LAN interface
- [ ] (Optional) plug in a second client laptop; both connect concurrently
