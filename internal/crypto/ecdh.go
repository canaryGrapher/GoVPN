// Package crypto provides the three primitives used by GoVPN:
// Curve25519 ECDH, HKDF-SHA256, and ChaCha20-Poly1305 AEAD.
package crypto

import (
	"crypto/rand"
	"errors"

	"golang.org/x/crypto/curve25519"
)

// KeySize is the byte length of a Curve25519 public or private key.
const KeySize = 32

// KeyPair is an ephemeral Curve25519 key pair.
type KeyPair struct {
	Private [KeySize]byte
	Public  [KeySize]byte
}

// NewKeyPair generates a fresh ephemeral Curve25519 key pair.
func NewKeyPair() (*KeyPair, error) {
	var kp KeyPair
	if _, err := rand.Read(kp.Private[:]); err != nil {
		return nil, err
	}
	// Clamp per RFC 7748.
	kp.Private[0] &= 248
	kp.Private[31] &= 127
	kp.Private[31] |= 64

	pub, err := curve25519.X25519(kp.Private[:], curve25519.Basepoint)
	if err != nil {
		return nil, err
	}
	copy(kp.Public[:], pub)
	return &kp, nil
}

// SharedSecret computes the X25519 shared secret with a peer's public key.
func (kp *KeyPair) SharedSecret(peerPub [KeySize]byte) ([]byte, error) {
	ss, err := curve25519.X25519(kp.Private[:], peerPub[:])
	if err != nil {
		return nil, err
	}
	// X25519 returns an all-zero result on a low-order point.
	all := byte(0)
	for _, b := range ss {
		all |= b
	}
	if all == 0 {
		return nil, errors.New("crypto: invalid peer public key (low-order point)")
	}
	return ss, nil
}
