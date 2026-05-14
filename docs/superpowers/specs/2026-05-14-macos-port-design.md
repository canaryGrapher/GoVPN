# GoVPN macOS port — design

**Date:** 2026-05-14
**Status:** approved (design phase)
**Scope:** Add a Darwin TUN backend to GoVPN. Keep Linux working. Same binary builds on both via Go build tags. No CGO.

## Goal

Run `govpn server` and `govpn client` on macOS using the native `utun` kernel-control interface, with no changes to the rest of the codebase. The wire format, handshake, framing, and crypto stay identical so a macOS peer can talk to a Linux peer.

## Non-goals

- Windows support.
- IPv6 inside the tunnel (the existing code is IPv4-only; we only detect AF_INET6 on Write defensively).
- Auto-configuring the TUN interface (address, routes, MTU on the host side) — same as Linux, this stays out-of-scope and the user runs `ifconfig`/`route` themselves.
- A new external dependency. `golang.org/x/sys/unix` already exports every constant and helper we need.

## Architecture

The existing platform abstraction stays unchanged:

    internal/tun/
        tun.go          // Device interface + MTU const  (unchanged behavior)
        tun_linux.go    // Linux ioctl(TUNSETIFF) backend (unchanged)
        tun_darwin.go   // NEW: macOS utun backend
        tun_other.go    // stub for unsupported OSes      (build tag widened)

`Device` is the only contract the rest of the VPN depends on:

```go
type Device interface {
    io.ReadWriteCloser
    Name() string
    MTU() int
}
```

The Darwin backend implements this interface so `cmd/govpn`, `internal/server`, and `internal/client` need zero changes.

## The Darwin backend

### Opening the device

macOS exposes utun via a kernel-control socket, not a `/dev/*` file:

1. `fd, _ := unix.Socket(unix.AF_SYSTEM, unix.SOCK_DGRAM, unix.SYSPROTO_CONTROL)` — open the control socket.
2. `info := unix.CtlInfo{}; copy(info.Name[:], unix.UTUN_CONTROL_NAME)` then `unix.IoctlCtlInfo(fd, &info)` — resolve the utun control's numeric id. (`unix.UTUN_CONTROL_NAME == "com.apple.net.utun_control"`.)
3. `sa := &unix.SockaddrCtl{ID: info.Id, Unit: 0}` then `unix.Connect(fd, sa)` — `Unit: 0` asks the kernel to pick the next free utun number. (Per the auto-pick decision.)
4. Read back the assigned name via `unix.GetsockoptString(fd, unix.SYSPROTO_CONTROL, unix.UTUN_OPT_IFNAME)` → e.g. `"utun4"`.
5. Wrap in `os.NewFile(uintptr(fd), name)` so Go's runtime poller manages it and a pending `Read` unblocks on `Close`.

Any failure between steps 1 and 4 closes the fd before returning a wrapped error (`fmt.Errorf("socket(PF_SYSTEM): %w", err)` style, matching `tun_linux.go`).

### The 4-byte family header

Unlike Linux (where `IFF_NO_PI` strips the header), macOS utun always prepends a 4-byte big-endian protocol family on every read and expects one on every write — `AF_INET = 2` for IPv4, `AF_INET6 = 30` for IPv6. The rest of GoVPN handles raw IP packets, so the Darwin wrapper strips on Read and prepends on Write.

```go
type darwinTUN struct {
    f        *os.File
    name     string
    readBuf  []byte // tun.MTU + 4 + slack
    writeBuf []byte // tun.MTU + 4 + slack
}

func (t *darwinTUN) Read(p []byte) (int, error) {
    n, err := t.f.Read(t.readBuf)
    if n < 4 {
        if err == nil { err = io.ErrShortBuffer }
        return 0, err
    }
    return copy(p, t.readBuf[4:n]), err
}

func (t *darwinTUN) Write(p []byte) (int, error) {
    if len(p) == 0 { return 0, nil }
    af := uint32(unix.AF_INET)
    if p[0]>>4 == 6 { af = unix.AF_INET6 }
    binary.BigEndian.PutUint32(t.writeBuf[:4], af)
    n := copy(t.writeBuf[4:], p)
    written, err := t.f.Write(t.writeBuf[:4+n])
    if written < 4 { return 0, err }
    return written - 4, err
}

func (t *darwinTUN) Close() error  { return t.f.Close() }
func (t *darwinTUN) Name() string  { return t.name }
func (t *darwinTUN) MTU() int      { return MTU }
```

### Concurrency contract

`readBuf` and `writeBuf` are per-direction; they are safe because the rest of GoVPN already runs one goroutine per direction:

- `internal/client/client.go` `tunToConn` only calls `dev.Read`.
- `internal/client/client.go` `connToTun` only calls `dev.Write`.
- `internal/server/session.go` and `server.go` follow the same split.

The same invariant already implicitly holds for the Linux backend's `*os.File`. We add a one-line comment on the Darwin struct documenting this expectation.

### Header logic as a testable helper

To allow unit testing without root or a real utun, the family-header logic is extracted into two pure helpers:

```go
func stripFamily(buf []byte) ([]byte, error) // returns buf[4:] or error if len < 4
func prependFamily(dst, ip []byte) int        // writes BE family + ip into dst, returns total length
```

`Read` and `Write` become thin wrappers over `f.Read`/`f.Write` plus these helpers.

## Other file changes

### `internal/tun/tun_other.go`

Build tag widens from `!linux` to `!linux && !darwin`. Body unchanged.

### `internal/tun/tun.go`

Package comment updated: drop "Only the Linux backend (tun_linux.go) is implemented in this release" and replace with a one-line note that Linux and Darwin are supported.

### `Makefile`

No functional change required — `CGO_ENABLED=0 go build` works on Darwin, and `sudo ./bin/govpn ...` works identically. We add a comment noting the `make run-*` targets work on both Linux and macOS.

### `README.md`

- Remove "Linux only" from the top blurb.
- Add a short "Bringing up the interface on macOS" example next to the existing Linux example:

  ```
  # Linux
  sudo ip link set tun0 up
  sudo ip addr add 10.8.0.2/24 dev tun0
  sudo ip route add 10.8.0.0/24 dev tun0

  # macOS
  sudo ifconfig utun4 10.8.0.2 10.8.0.1 up
  sudo route -n add -net 10.8.0.0/24 -interface utun4
  ```

- Update the "Layout" line: `internal/tun  Linux TUN (ioctl) + macOS utun (PF_SYSTEM) — no CGO`.

### `DEMO.md` and `run.md`

Minor: update the lines that say "Linux TUN via ioctl(TUNSETIFF) — no CGO" to mention both backends. The Q&A line about "Where is the TUN device created?" gets a Darwin entry.

## What stays untouched

- Wire format (length-prefixed nonce + ciphertext + Poly1305).
- Handshake (four-message Curve25519 + HKDF-SHA256).
- Framing, crypto, IP pool, session lifecycle.
- The `tun.Device` interface and the `tun.MTU = 1400` constant. (utun supports larger MTUs but matching Linux keeps cross-peer behavior identical.)
- Build flags: `CGO_ENABLED=0`, `-trimpath`, `-ldflags="-s -w"`.

## Testing

### Automated

- **New: `internal/tun/tun_darwin_test.go`** (build-tagged `darwin`) — exercises `stripFamily` and `prependFamily` directly. Round-trip random IPv4 payloads, verify AF_INET vs AF_INET6 detection by IP-version nibble, verify short-buffer error path. No root, no real utun.
- **Cross-build sanity:** `GOOS=darwin go build ./...` and `GOOS=linux go build ./...` both succeed; `go vet ./...` clean on both.
- **Existing tests** (`go test -race ./...`) continue to pass on Linux unchanged.

### Manual

On the user's Mac, after building:

1. `sudo ./bin/govpn client --server <linux-server>:51820`
2. In another shell, bring up the assigned `utunN` per the README block.
3. `ping 10.8.0.1` across the tunnel.

If the user wants to run server-mode on Mac too, the same binary supports it — but the typical setup is Mac client / Linux server.

## Risks and edge cases

- **`Unit: 0` semantics.** macOS interprets `sc_unit = 0` as "any free unit"; the kernel writes the chosen unit back into the sockaddr on connect. We rely on `getsockopt(UTUN_OPT_IFNAME)` afterward rather than reading back the sockaddr — simpler and gives us the string name directly.
- **Short read.** If the kernel ever delivers fewer than 4 bytes (shouldn't happen in practice), we return `io.ErrShortBuffer` rather than silently dropping. Matches what a careful Linux backend would do for a malformed `IFF_TUN` packet.
- **Caller buffer too small.** If `len(p) < n - 4`, `copy` truncates and we return the truncated count, same as `*os.File.Read` would. The rest of GoVPN sizes its buffers at `tun.MTU + 128`, so this is not reached in practice.
- **IPv6 detection.** We pick `AF_INET6` purely from the first nibble of the IP packet. The rest of GoVPN is IPv4-only today; the AF_INET6 path is defensive and zero-cost.
- **Concurrency.** The shared `readBuf`/`writeBuf` are safe under the existing one-goroutine-per-direction usage. A future change that calls `Read` from two goroutines would race — documented in a comment on the struct.

## Open questions

None at design time. The single decision points (scope = "add Mac, keep Linux"; naming = "auto-pick") were resolved during brainstorming.
