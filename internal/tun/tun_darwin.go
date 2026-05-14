//go:build darwin

// macOS TUN backend. The kernel exposes a TUN device through the utun
// kernel-control socket family (PF_SYSTEM / SYSPROTO_CONTROL). Every read
// and write is prefixed with a 4-byte big-endian protocol family
// (AF_INET or AF_INET6); the wrapper below shuttles that prefix in and
// out so the rest of GoVPN only ever sees raw IP packets.

package tun

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// macOS kernel-control constants that golang.org/x/sys/unix v0.28.0 does
// not export. Values are fixed by the macOS kernel ABI.
const (
	sysprotoControl = 2                            // SYSPROTO_CONTROL
	utunControlName = "com.apple.net.utun_control" // UTUN_CONTROL_NAME
	utunOptIfname   = 2                            // UTUN_OPT_IFNAME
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

// openDevice ignores the name argument: macOS utun names are assigned by
// the kernel; we connect with Unit=0 to request the next free utun.
func openDevice(_ string) (Device, error) {
	// Step 1: open the kernel-control socket.
	fd, err := unix.Socket(unix.AF_SYSTEM, unix.SOCK_DGRAM, sysprotoControl)
	if err != nil {
		return nil, fmt.Errorf("socket(PF_SYSTEM, SYSPROTO_CONTROL): %w", err)
	}

	// Step 2: look up the utun control id by name.
	var info unix.CtlInfo
	copy(info.Name[:], utunControlName) // "com.apple.net.utun_control"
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
	name, err := unix.GetsockoptString(fd, sysprotoControl, utunOptIfname)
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
		// Defensive: kernel should never deliver < 4 bytes for a utun frame.
		// If the underlying Read also returned an error, surface that; otherwise
		// signal io.ErrShortBuffer so the caller knows the frame was malformed.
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
		if err == nil {
			err = fmt.Errorf("tun: short utun header write (%d bytes)", written)
		}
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
