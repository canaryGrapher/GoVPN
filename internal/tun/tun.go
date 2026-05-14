// Package tun is a thin cross-platform interface over a TUN device.
//
// Supported backends:
//   - Linux  (tun_linux.go)   via ioctl(TUNSETIFF) on /dev/net/tun
//   - macOS  (tun_darwin.go)  via the built-in utun kernel control
//
// Both backends present the same Device interface: Read returns a raw
// IPv4 packet, Write expects a raw IPv4 packet. The macOS utun protocol-
// family header is added/stripped internally so callers don't see it.
package tun

import "io"

// Device is the OS-level TUN handle used by GoVPN.
type Device interface {
	io.ReadWriteCloser
	Name() string
	MTU() int
}

// MTU is the inner-packet MTU GoVPN uses by default.
// 1400 leaves room for the outer TCP/IP + AEAD framing overhead
// inside a typical 1500-byte path MTU.
const MTU = 1400

// Open returns a TUN device for the running OS.
func Open(name string) (Device, error) { return openDevice(name) }
