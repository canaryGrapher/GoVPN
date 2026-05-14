// Package frame implements the length-prefixed tunnel framing
// described in chapter 6 of the report.
//
// Wire layout:
//
//	+---------+----------+--------------+
//	| Length  | Nonce    | Ciphertext + |
//	| (2 B)   | (12 B)   | Tag  (N B)   |
//	+---------+----------+--------------+
//
// Length is a big-endian uint16 covering ciphertext+tag (not nonce).
package frame

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/yash/govpn/internal/crypto"
)

// MaxPayload caps the largest legal ciphertext+tag size we accept.
// 65535 fits in uint16 and is well above typical MTU + AEAD overhead.
const MaxPayload = 65535

// Frame is the unpacked form of a tunnel frame.
type Frame struct {
	Nonce      [crypto.NonceSize]byte
	Ciphertext []byte // includes the 16-byte Poly1305 tag at the end
}

// Write serialises and writes one frame to w.
func Write(w io.Writer, f Frame) error {
	if len(f.Ciphertext) > MaxPayload {
		return fmt.Errorf("frame: payload %d > max %d", len(f.Ciphertext), MaxPayload)
	}
	hdr := make([]byte, 2+crypto.NonceSize)
	binary.BigEndian.PutUint16(hdr[0:2], uint16(len(f.Ciphertext)))
	copy(hdr[2:], f.Nonce[:])
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	_, err := w.Write(f.Ciphertext)
	return err
}

// Read reads one frame from r.
func Read(r io.Reader) (Frame, error) {
	var hdr [2 + crypto.NonceSize]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return Frame{}, err
	}
	n := binary.BigEndian.Uint16(hdr[0:2])
	if n == 0 {
		return Frame{}, errors.New("frame: zero-length payload")
	}
	var f Frame
	copy(f.Nonce[:], hdr[2:])
	f.Ciphertext = make([]byte, n)
	if _, err := io.ReadFull(r, f.Ciphertext); err != nil {
		return Frame{}, err
	}
	return f, nil
}
