//go:build linux

package tun

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// ifReq mirrors the kernel's struct ifreq for ioctl(TUNSETIFF).
type ifReq struct {
	name  [16]byte
	flags uint16
	_pad  [22]byte
}

type linuxTUN struct {
	f    *os.File
	name string
}

func openDevice(name string) (Device, error) {
	if name == "" {
		name = "tun0"
	}
	fd, err := unix.Open("/dev/net/tun", unix.O_RDWR, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/net/tun: %w", err)
	}

	var req ifReq
	copy(req.name[:], name)
	req.flags = unix.IFF_TUN | unix.IFF_NO_PI

	_, _, errno := unix.Syscall(
		unix.SYS_IOCTL,
		uintptr(fd),
		uintptr(unix.TUNSETIFF),
		uintptr(unsafe.Pointer(&req)),
	)
	if errno != 0 {
		_ = unix.Close(fd)
		return nil, fmt.Errorf("ioctl(TUNSETIFF): %w", errno)
	}

	// Trim trailing NULs from the kernel-returned name.
	got := string(req.name[:trimNul(req.name[:])])

	return &linuxTUN{
		f:    os.NewFile(uintptr(fd), "/dev/net/tun"),
		name: got,
	}, nil
}

func trimNul(b []byte) int {
	for i, c := range b {
		if c == 0 {
			return i
		}
	}
	return len(b)
}

func (t *linuxTUN) Read(p []byte) (int, error)  { return t.f.Read(p) }
func (t *linuxTUN) Write(p []byte) (int, error) { return t.f.Write(p) }
func (t *linuxTUN) Close() error                { return t.f.Close() }
func (t *linuxTUN) Name() string                { return t.name }
func (t *linuxTUN) MTU() int                    { return MTU }
