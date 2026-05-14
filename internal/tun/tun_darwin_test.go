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
