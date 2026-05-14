package crypto

import (
	"bytes"
	"testing"
)

func TestECDH_Agreement(t *testing.T) {
	a, err := NewKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewKeyPair()
	if err != nil {
		t.Fatal(err)
	}

	ssA, err := a.SharedSecret(b.Public)
	if err != nil {
		t.Fatal(err)
	}
	ssB, err := b.SharedSecret(a.Public)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ssA, ssB) {
		t.Fatal("ECDH shared secrets disagree")
	}
}

func TestHKDF_KeySeparation(t *testing.T) {
	kEnc, kMac, err := DeriveKeys([]byte("shared-secret"), []byte("salt"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(kEnc[:], kMac[:]) {
		t.Fatal("HKDF returned identical K_enc and K_mac")
	}
}

func TestAEAD_RoundTrip(t *testing.T) {
	var key [32]byte
	for i := range key {
		key[i] = byte(i)
	}
	a, err := NewAEAD(key)
	if err != nil {
		t.Fatal(err)
	}

	plaintext := []byte("hello GoVPN tunnel")
	nonce, _ := RandomNonce()
	ct := a.Seal(nonce, plaintext)
	pt, err := a.Open(nonce, ct)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pt, plaintext) {
		t.Fatal("AEAD round-trip altered the plaintext")
	}

	// Tampered ciphertext must be rejected.
	ct[0] ^= 0x01
	if _, err := a.Open(nonce, ct); err == nil {
		t.Fatal("AEAD accepted a tampered ciphertext")
	}
}
