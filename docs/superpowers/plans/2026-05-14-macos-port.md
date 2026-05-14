# GoVPN macOS Port Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a native macOS `utun` TUN backend to GoVPN so the same binary runs on Linux and macOS, with no changes to handshake, framing, or crypto.

**Architecture:** New file `internal/tun/tun_darwin.go` implements the existing `tun.Device` interface using a `PF_SYSTEM`/`SYSPROTO_CONTROL` kernel-control socket, autoselecting a free `utunN`. The mandatory 4-byte AF_INET/AF_INET6 framing header that macOS utun adds is handled inside the wrapper by two pure helpers (`stripFamily`, `prependFamily`) so the rest of GoVPN keeps seeing raw IP packets. Build tags route Linux to `tun_linux.go`, Darwin to `tun_darwin.go`, and everything else to the unsupported-OS stub.

**Tech Stack:** Go 1.22, `golang.org/x/sys/unix` v0.28.0 (no CGO), build tags for OS dispatch.

**Repo state:** GoVPN is not currently a git repository. The plan below omits `git commit` steps for that reason. If the user runs `git init` first, treat each task's "Verify" step as a natural commit point.

**Reference spec:** [docs/superpowers/specs/2026-05-14-macos-port-design.md](../specs/2026-05-14-macos-port-design.md)

---

## Task 1: Add Darwin to the build-tag exclusion in `tun_other.go`

**Why first:** Without this, the new `tun_darwin.go` file (added in Task 3) and the existing `tun_other.go` both match `GOOS=darwin` and you'd get duplicate-symbol errors. Doing this first means every later task can be verified with `GOOS=darwin go build` cleanly.

**Files:**
- Modify: `internal/tun/tun_other.go`

- [ ] **Step 1: Widen the build tag**

Change the first line of `internal/tun/tun_other.go` from:

```go
//go:build !linux
```

to:

```go
//go:build !linux && !darwin
```

Nothing else in the file changes.

- [ ] **Step 2: Verify Linux build still works**

Run: `GOOS=linux go build ./...`
Expected: exits 0, no output.

- [ ] **Step 3: Verify Darwin build now fails for a known reason**

Run: `GOOS=darwin go build ./...`
Expected: build fails with an error from `internal/tun` saying `openDevice` is undefined on darwin. (Because `tun_other.go` no longer covers darwin, and `tun_darwin.go` doesn't exist yet.) This confirms the build-tag change took effect.

---

## Task 2: Test-drive the family-header helpers

**Why this task is TDD and the next one isn't:** The header logic is pure: input bytes → output bytes. It's the only part of the Darwin backend that doesn't need a real kernel utun device, so it's the only part that's unit-testable. We write tests first, then the helpers. The syscall code in Task 3 is verified by build + manual smoke test instead.

**Files:**
- Test: `internal/tun/tun_darwin_test.go` (new)
- Create: `internal/tun/tun_darwin.go` (new — initially contains only the helpers and constants)

- [ ] **Step 1: Write the failing tests**

Create `internal/tun/tun_darwin_test.go`:

```go
//go:build darwin

package tun

import (
	"bytes"
	"encoding/binary"
	"testing"

	"golang.org/x/sys/unix"
)

func TestPrependFamily_IPv4(t *testing.T) {
	ip := []byte{0x45, 0x00, 0x00, 0x14, 0xde, 0xad, 0xbe, 0xef} // version=4 in top nibble
	dst := make([]byte, 4+len(ip))
	n := prependFamily(dst, ip)

	if n != 4+len(ip) {
		t.Fatalf("prependFamily returned %d, want %d", n, 4+len(ip))
	}
	got := binary.BigEndian.Uint32(dst[:4])
	if got != uint32(unix.AF_INET) {
		t.Fatalf("family = %d, want AF_INET (%d)", got, unix.AF_INET)
	}
	if !bytes.Equal(dst[4:n], ip) {
		t.Fatalf("payload mismatch: got %x want %x", dst[4:n], ip)
	}
}

func TestPrependFamily_IPv6(t *testing.T) {
	ip := []byte{0x60, 0x00, 0x00, 0x00, 0xca, 0xfe} // version=6 in top nibble
	dst := make([]byte, 4+len(ip))
	n := prependFamily(dst, ip)

	if n != 4+len(ip) {
		t.Fatalf("prependFamily returned %d, want %d", n, 4+len(ip))
	}
	got := binary.BigEndian.Uint32(dst[:4])
	if got != uint32(unix.AF_INET6) {
		t.Fatalf("family = %d, want AF_INET6 (%d)", got, unix.AF_INET6)
	}
}

func TestStripFamily_OK(t *testing.T) {
	buf := []byte{0x00, 0x00, 0x00, 0x02, 0x45, 0xaa, 0xbb, 0xcc}
	payload, err := stripFamily(buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []byte{0x45, 0xaa, 0xbb, 0xcc}
	if !bytes.Equal(payload, want) {
		t.Fatalf("got %x, want %x", payload, want)
	}
}

func TestStripFamily_ShortBuffer(t *testing.T) {
	_, err := stripFamily([]byte{0x00, 0x00, 0x00}) // only 3 bytes
	if err == nil {
		t.Fatal("expected error on short buffer, got nil")
	}
}

func TestRoundTrip(t *testing.T) {
	ip := []byte{0x45, 0x10, 0x00, 0x28, 0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc}
	wire := make([]byte, 4+len(ip))
	n := prependFamily(wire, ip)

	back, err := stripFamily(wire[:n])
	if err != nil {
		t.Fatalf("stripFamily after prependFamily failed: %v", err)
	}
	if !bytes.Equal(back, ip) {
		t.Fatalf("round-trip mismatch: got %x want %x", back, ip)
	}
}
```

- [ ] **Step 2: Run tests on Darwin and confirm they fail to compile**

Run: `GOOS=darwin go test ./internal/tun/...`
Expected: build fails — `prependFamily` and `stripFamily` undefined. This is the failing-test state.

> Note: if you are running this plan on a Linux host, the `//go:build darwin` tag means the tests are skipped, not failed. That's fine — they'll execute when the engineer (or CI) runs them on a Mac. The Task 7 cross-build check is what protects Linux builds in the meantime.

- [ ] **Step 3: Create `tun_darwin.go` with just the helpers**

Create `internal/tun/tun_darwin.go`:

```go
//go:build darwin

// Package backend for macOS. The kernel exposes a TUN device through the
// utun kernel-control socket family (PF_SYSTEM / SYSPROTO_CONTROL). Every
// read and write is prefixed with a 4-byte big-endian protocol family
// (AF_INET or AF_INET6); the helpers below shuttle that prefix in and out
// so the rest of GoVPN only ever sees raw IP packets.
package tun

import (
	"encoding/binary"
	"errors"
)

// stripFamily returns the IP-packet portion of a utun frame (everything
// after the 4-byte AF_* prefix). It returns an error if the buffer is too
// short to contain a prefix.
func stripFamily(buf []byte) ([]byte, error) {
	if len(buf) < 4 {
		return nil, errors.New("tun: utun frame shorter than 4 bytes")
	}
	return buf[4:], nil
}

// prependFamily writes a 4-byte big-endian protocol family followed by the
// IP packet into dst, picking AF_INET6 when the top nibble of the first
// byte is 6 and AF_INET otherwise. dst must be at least len(ip)+4 bytes.
// Returns the total number of bytes written.
func prependFamily(dst, ip []byte) int {
	var af uint32 = unixAFInet
	if len(ip) > 0 && ip[0]>>4 == 6 {
		af = unixAFInet6
	}
	binary.BigEndian.PutUint32(dst[:4], af)
	n := copy(dst[4:], ip)
	return 4 + n
}

// Local aliases keep the helpers testable without pulling x/sys/unix into
// every test build path. Values are the macOS protocol family constants.
const (
	unixAFInet  uint32 = 2
	unixAFInet6 uint32 = 30
)
```

- [ ] **Step 4: Run tests on Darwin and confirm they pass**

Run: `GOOS=darwin go test ./internal/tun/...`
Expected: PASS on all 5 tests.

- [ ] **Step 5: Verify Linux build still succeeds**

Run: `GOOS=linux go build ./... && GOOS=linux go vet ./...`
Expected: both exit 0. (The `darwin` build tag keeps the new file out of Linux builds entirely.)

---

## Task 3: Implement `openDevice` and the `darwinTUN` methods

**Why this is not TDD:** `openDevice` makes real syscalls against the macOS kernel control subsystem. There is no way to fake `socket(PF_SYSTEM)` + `connect()` against a fake utun in a unit test without effectively rebuilding the kernel. We verify this code by cross-building and by manual smoke test (Task 7).

**Files:**
- Modify: `internal/tun/tun_darwin.go` (extend the file from Task 2)

- [ ] **Step 1: Replace `unixAFInet*` constants with the real `unix` package values, and add the device type and `openDevice`**

Replace the entire contents of `internal/tun/tun_darwin.go` with:

```go
//go:build darwin

// Package backend for macOS. The kernel exposes a TUN device through the
// utun kernel-control socket family (PF_SYSTEM / SYSPROTO_CONTROL). Every
// read and write is prefixed with a 4-byte big-endian protocol family
// (AF_INET or AF_INET6); the wrapper below shuttles that prefix in and out
// so the rest of GoVPN only ever sees raw IP packets.
package tun

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// darwinTUN holds the open kernel-control socket wrapped in *os.File so the
// Go runtime poller can unblock pending reads when Close is called.
//
// readBuf and writeBuf are per-direction scratch buffers used to add/remove
// the 4-byte utun protocol-family header. They are NOT safe under
// concurrent Read or Write calls from multiple goroutines; the rest of
// GoVPN already uses one goroutine for tun->net and another for net->tun,
// which makes this safe.
type darwinTUN struct {
	f        *os.File
	name     string
	readBuf  []byte
	writeBuf []byte
}

func openDevice(_ string) (Device, error) {
	// Step 1: open the kernel-control socket.
	fd, err := unix.Socket(unix.AF_SYSTEM, unix.SOCK_DGRAM, unix.SYSPROTO_CONTROL)
	if err != nil {
		return nil, fmt.Errorf("socket(PF_SYSTEM, SYSPROTO_CONTROL): %w", err)
	}

	// Step 2: look up the utun control id by name.
	var info unix.CtlInfo
	copy(info.Name[:], unix.UTUN_CONTROL_NAME) // "com.apple.net.utun_control"
	if err := unix.IoctlCtlInfo(fd, &info); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("ioctl(CTLIOCGINFO): %w", err)
	}

	// Step 3: connect with Unit=0 to let the kernel pick a free utun.
	sa := &unix.SockaddrCtl{ID: info.Id, Unit: 0}
	if err := unix.Connect(fd, sa); err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("connect(utun): %w", err)
	}

	// Step 4: read back the assigned interface name (e.g. "utun4").
	name, err := unix.GetsockoptString(fd, unix.SYSPROTO_CONTROL, unix.UTUN_OPT_IFNAME)
	if err != nil {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("getsockopt(UTUN_OPT_IFNAME): %w", err)
	}

	// Step 5: wrap in *os.File so runtime poller manages I/O and Close
	// unblocks pending reads cleanly.
	f := os.NewFile(uintptr(fd), name)
	if f == nil {
		_ = unix.Close(fd)
		return nil, errors.New("os.NewFile returned nil for utun fd")
	}

	return &darwinTUN{
		f:        f,
		name:     name,
		readBuf:  make([]byte, MTU+4+128),
		writeBuf: make([]byte, MTU+4+128),
	}, nil
}

func (t *darwinTUN) Read(p []byte) (int, error) {
	n, err := t.f.Read(t.readBuf)
	if n == 0 {
		return 0, err
	}
	payload, sErr := stripFamily(t.readBuf[:n])
	if sErr != nil {
		// Defensive: kernel should never deliver < 4 bytes. Surface as
		// short buffer so callers can decide.
		if err == nil {
			err = io.ErrShortBuffer
		}
		return 0, err
	}
	return copy(p, payload), err
}

func (t *darwinTUN) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if len(p)+4 > len(t.writeBuf) {
		return 0, fmt.Errorf("tun: packet of %d bytes exceeds write buffer %d", len(p), len(t.writeBuf)-4)
	}
	total := prependFamily(t.writeBuf, p)
	written, err := t.f.Write(t.writeBuf[:total])
	if written < 4 {
		return 0, err
	}
	return written - 4, err
}

func (t *darwinTUN) Close() error { return t.f.Close() }
func (t *darwinTUN) Name() string { return t.name }
func (t *darwinTUN) MTU() int     { return MTU }

// stripFamily returns the IP-packet portion of a utun frame (everything
// after the 4-byte AF_* prefix). Returns an error if the buffer is too
// short to contain a prefix.
func stripFamily(buf []byte) ([]byte, error) {
	if len(buf) < 4 {
		return nil, errors.New("tun: utun frame shorter than 4 bytes")
	}
	return buf[4:], nil
}

// prependFamily writes a 4-byte big-endian protocol family followed by the
// IP packet into dst, picking AF_INET6 when the top nibble of the first
// byte is 6 and AF_INET otherwise. dst must be at least len(ip)+4 bytes.
// Returns the total number of bytes written.
func prependFamily(dst, ip []byte) int {
	af := uint32(unix.AF_INET)
	if len(ip) > 0 && ip[0]>>4 == 6 {
		af = uint32(unix.AF_INET6)
	}
	binary.BigEndian.PutUint32(dst[:4], af)
	n := copy(dst[4:], ip)
	return 4 + n
}
```

Note the helpers `stripFamily` and `prependFamily` now use `unix.AF_INET` / `unix.AF_INET6` directly — the temporary `unixAFInet*` constants from Task 2 are gone. The test file from Task 2 already imports `golang.org/x/sys/unix` and compares against `unix.AF_INET`/`unix.AF_INET6`, so the tests continue to pass unchanged.

- [ ] **Step 2: Run helper tests again to verify the refactored constants still pass**

Run: `GOOS=darwin go test ./internal/tun/...`
Expected: all 5 tests from Task 2 still PASS.

- [ ] **Step 3: Cross-build verification**

Run these two commands:

```
GOOS=darwin go build ./...
GOOS=linux go build ./...
```

Expected: both exit 0 with no output. `go vet` next:

```
GOOS=darwin go vet ./...
GOOS=linux go vet ./...
```

Expected: both exit 0 with no output.

---

## Task 4: Update the package doc comment in `tun.go`

**Files:**
- Modify: `internal/tun/tun.go`

- [ ] **Step 1: Replace the package comment**

In `internal/tun/tun.go`, replace lines 1-3:

```go
// Package tun is a thin cross-platform interface over a TUN device.
// Only the Linux backend (tun_linux.go) is implemented in this release;
// stubs for darwin/windows can be added behind the same interface.
```

with:

```go
// Package tun is a thin cross-platform interface over a TUN device.
// Linux (ioctl TUNSETIFF) and macOS (PF_SYSTEM/utun) backends are
// implemented; other platforms fall through to a stub that returns
// an unsupported-OS error.
```

- [ ] **Step 2: Verify both builds**

Run:

```
GOOS=darwin go build ./...
GOOS=linux go build ./...
```

Expected: both exit 0.

---

## Task 5: Update README, DEMO.md, and run.md

**Why all three:** All three docs currently say "Linux only." Updating one and leaving the others stale would confuse a future reader and contradict the binary's actual capability.

**Files:**
- Modify: `README.md`
- Modify: `DEMO.md`
- Modify: `run.md`

- [ ] **Step 1: README — top-level blurb and run instructions**

In `README.md`, replace line 3:

```
A from-scratch VPN written in Go. Linux only. Educational rather than production-grade — see the technical report for the full design rationale.
```

with:

```
A from-scratch VPN written in Go. Runs on Linux and macOS. Educational rather than production-grade — see the technical report for the full design rationale.
```

- [ ] **Step 2: README — bring-up commands**

In `README.md`, replace lines 17-19:

```
After the tunnel comes up you still need to bring the local `tun0` up and add
routes — out of scope for this binary; use `ip link set tun0 up`, `ip addr
add ...`, and `ip route add ... dev tun0`.
```

with:

```
After the tunnel comes up you still need to bring the local interface up and
add routes — out of scope for this binary.

Linux:

    sudo ip link set tun0 up
    sudo ip addr add 10.8.0.2/24 dev tun0
    sudo ip route add 10.8.0.0/24 dev tun0

macOS (the kernel auto-assigns a `utunN` — check `govpn`'s log output for
the chosen name):

    sudo ifconfig utun4 10.8.0.2 10.8.0.1 up
    sudo route -n add -net 10.8.0.0/24 -interface utun4
```

- [ ] **Step 3: README — layout line**

In `README.md`, change line 27 from:

```
    internal/tun     Linux TUN via ioctl(TUNSETIFF) — no CGO
```

to:

```
    internal/tun     Linux TUN (ioctl TUNSETIFF) + macOS utun (PF_SYSTEM) — no CGO
```

- [ ] **Step 4: DEMO.md — backend description**

In `DEMO.md`, change the line that currently reads:

```
internal/tun/tun_linux.go  ioctl(TUNSETIFF) — no CGO, ≈40 lines
```

to:

```
internal/tun/tun_linux.go   ioctl(TUNSETIFF) — no CGO, ≈40 lines
internal/tun/tun_darwin.go  PF_SYSTEM/utun — no CGO, ≈90 lines
```

- [ ] **Step 5: DEMO.md — Q&A row**

In `DEMO.md`, find the row that currently reads:

```
| "Where is the TUN device created?"                  | `internal/tun/tun_linux.go` — `ioctl(TUNSETIFF, IFF_TUN | IFF_NO_PI)`        |
```

Replace with:

```
| "Where is the TUN device created?"                  | `internal/tun/tun_linux.go` — `ioctl(TUNSETIFF, IFF_TUN \| IFF_NO_PI)` on Linux; `internal/tun/tun_darwin.go` — `connect()` on a PF_SYSTEM utun control socket on macOS |
```

- [ ] **Step 6: run.md — mirror DEMO.md changes**

`run.md` has the same two lines as `DEMO.md` (per the earlier grep). Apply the same two edits (Step 4 and Step 5) to `run.md`.

- [ ] **Step 7: No verification needed**

Docs don't affect the build. Move on.

---

## Task 6: Add a Makefile comment about macOS

**Why minimal:** The Makefile's `build` and `run-*` targets already work on macOS unchanged (`CGO_ENABLED=0 go build` is portable, and `sudo` exists on macOS). The only thing worth doing is a one-line comment so a future reader doesn't wonder.

**Files:**
- Modify: `Makefile`

- [ ] **Step 1: Add a comment at the top of the Makefile**

Insert these two lines at the very top of `Makefile` (before the `BINARY := govpn` line):

```
# Builds and runs on Linux and macOS. CGO is disabled so the same syscall-only
# code works on both; on macOS the binary uses PF_SYSTEM/utun, on Linux ioctl.

```

(Including the trailing blank line.)

- [ ] **Step 2: Verify make still works**

Run: `make build`
Expected: produces `bin/govpn` on whichever platform you're on. Exit 0.

---

## Task 7: End-to-end verification

This task is the gate. Do not declare the port done until every step here passes.

**Files:** none (verification only)

- [ ] **Step 1: Cross-build both platforms**

Run:

```
GOOS=linux  GOARCH=amd64 CGO_ENABLED=0 go build -o /tmp/govpn-linux  ./cmd/govpn
GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -o /tmp/govpn-mac    ./cmd/govpn
```

Expected: both exit 0, both binaries exist.

- [ ] **Step 2: Vet both platforms**

Run:

```
GOOS=linux  go vet ./...
GOOS=darwin go vet ./...
```

Expected: both exit 0 with no output.

- [ ] **Step 3: Run the test suite on the host**

Run: `go test -race ./...`
Expected: all existing tests still pass; on macOS, the 5 new `tun_darwin_test.go` tests also pass.

- [ ] **Step 4: Manual smoke test on macOS**

You need a running GoVPN server reachable from this Mac. Either:
- Run the server on a Linux box at `<server-ip>:51820`, or
- Run the server in another macOS terminal: `sudo make run-server`

Then on the Mac client:

```
make build
sudo ./bin/govpn client --server <server-ip>:51820
```

Check the log output. You should see a message identifying the assigned interface (e.g. `utun4`). In a separate terminal:

```
sudo ifconfig utun4 10.8.0.2 10.8.0.1 up
sudo route -n add -net 10.8.0.0/24 -interface utun4
ping 10.8.0.1
```

Expected: `ping` reaches the server side of the tunnel, ICMP replies return.

- [ ] **Step 5: Manual smoke test on Linux (regression check)**

If a Linux host is available, repeat the original `make run-server` / `make run-client` flow from the README to confirm Linux still works. (If no Linux host is available, the cross-build in Step 1 plus the unchanged `tun_linux.go` is enough evidence.)

- [ ] **Step 6: Final cleanup pass**

Search the tree for any remaining "Linux only" strings:

```
grep -rn "Linux only" .
```

Expected: zero matches. If any turn up, update them.

---

## Self-review checklist (already applied)

- **Spec coverage:** every spec section maps to a task — file layout (Tasks 1, 3, 4), Darwin backend internals (Tasks 2, 3), build-tag dispatch (Task 1), docs (Tasks 4, 5), Makefile (Task 6), testing (Tasks 2, 7).
- **No placeholders:** every code block is complete; every command has expected output.
- **Type consistency:** `stripFamily(buf []byte) ([]byte, error)` and `prependFamily(dst, ip []byte) int` have identical signatures in Tasks 2 and 3. The `darwinTUN` struct fields (`f`, `name`, `readBuf`, `writeBuf`) match across `openDevice` and the method receivers.
- **Order:** Task 1 is first because it's the build-tag gate; everything else depends on it for clean cross-builds.
