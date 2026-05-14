package crypto

import (
	"crypto/sha256"
	"io"

	"golang.org/x/crypto/hkdf"
)

// Info string baked into HKDF so derived keys cannot collide
// with other protocols that might share the same shared secret.
const hkdfInfo = "GoVPN v1 keys"

// DeriveKeys runs HKDF-SHA256 on the ECDH shared secret using salt
// (typically the server challenge nonce) and returns two independent
// 32-byte keys: K_enc for ChaCha20-Poly1305 and K_mac for HMAC.
func DeriveKeys(sharedSecret, salt []byte) (kEnc, kMac [32]byte, err error) {
	r := hkdf.New(sha256.New, sharedSecret, salt, []byte(hkdfInfo))
	if _, err = io.ReadFull(r, kEnc[:]); err != nil {
		return
	}
	if _, err = io.ReadFull(r, kMac[:]); err != nil {
		return
	}
	return
}
