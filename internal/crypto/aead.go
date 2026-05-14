package crypto

import (
	"crypto/cipher"
	"crypto/rand"
	"errors"

	"golang.org/x/crypto/chacha20poly1305"
)

// NonceSize is the byte length of a ChaCha20-Poly1305 nonce.
const NonceSize = chacha20poly1305.NonceSize

// TagSize is the byte length of the Poly1305 authentication tag.
const TagSize = 16

// AEAD wraps a ChaCha20-Poly1305 instance with helpers that take an
// externally-managed per-frame nonce.
type AEAD struct{ aead cipher.AEAD }

// NewAEAD constructs a ChaCha20-Poly1305 AEAD from a 32-byte key.
func NewAEAD(key [32]byte) (*AEAD, error) {
	a, err := chacha20poly1305.New(key[:])
	if err != nil {
		return nil, err
	}
	return &AEAD{aead: a}, nil
}

// RandomNonce returns a fresh cryptographically-random nonce.
func RandomNonce() ([NonceSize]byte, error) {
	var n [NonceSize]byte
	_, err := rand.Read(n[:])
	return n, err
}

// Seal encrypts plaintext and returns ciphertext||tag.
func (a *AEAD) Seal(nonce [NonceSize]byte, plaintext []byte) []byte {
	return a.aead.Seal(nil, nonce[:], plaintext, nil)
}

// Open verifies and decrypts ciphertext||tag.
func (a *AEAD) Open(nonce [NonceSize]byte, ciphertext []byte) ([]byte, error) {
	if len(ciphertext) < TagSize {
		return nil, errors.New("crypto: ciphertext too short")
	}
	return a.aead.Open(nil, nonce[:], ciphertext, nil)
}
