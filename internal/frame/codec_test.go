package frame

import (
	"bytes"
	"testing"

	"github.com/yash/govpn/internal/crypto"
)

func TestFrame_RoundTrip(t *testing.T) {
	var nonce [crypto.NonceSize]byte
	for i := range nonce {
		nonce[i] = byte(i + 1)
	}
	payload := []byte("an encrypted IP packet would sit here")

	var buf bytes.Buffer
	if err := Write(&buf, Frame{Nonce: nonce, Ciphertext: payload}); err != nil {
		t.Fatal(err)
	}
	got, err := Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if got.Nonce != nonce {
		t.Fatal("nonce changed on the wire")
	}
	if !bytes.Equal(got.Ciphertext, payload) {
		t.Fatal("ciphertext changed on the wire")
	}
}
