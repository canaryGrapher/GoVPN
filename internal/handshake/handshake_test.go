package handshake

import (
	"io"
	"net"
	"testing"
	"time"
)

// fakeAlloc is a deterministic Allocator for the test.
type fakeAlloc struct{}

func (fakeAlloc) Allocate() (sid [SessionIDSize]byte, ip [4]byte, err error) {
	copy(sid[:], []byte{0xDE, 0xAD, 0xBE, 0xEF, 0x01, 0x02, 0x03, 0x04})
	ip = [4]byte{10, 8, 0, 2}
	return
}

func TestHandshake_EndToEnd(t *testing.T) {
	// In-process duplex stream via net.Pipe.
	c, s := net.Pipe()
	t.Cleanup(func() { _ = c.Close(); _ = s.Close() })

	done := make(chan error, 2)
	var clientRes, serverRes *Result

	go func() {
		r, err := RunServer(s, fakeAlloc{})
		serverRes = r
		done <- err
	}()
	go func() {
		r, err := RunClient(c)
		clientRes = r
		done <- err
	}()

	for i := 0; i < 2; i++ {
		select {
		case err := <-done:
			if err != nil && err != io.EOF {
				t.Fatalf("handshake error: %v", err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("handshake timed out")
		}
	}

	if clientRes == nil || serverRes == nil {
		t.Fatal("missing result")
	}
	if clientRes.KEnc != serverRes.KEnc {
		t.Fatal("K_enc disagrees between sides")
	}
	if clientRes.KMac != serverRes.KMac {
		t.Fatal("K_mac disagrees between sides")
	}
	if clientRes.SessionID != serverRes.SessionID {
		t.Fatal("session id mismatch")
	}
	if clientRes.VPNIP != [4]byte{10, 8, 0, 2} {
		t.Fatalf("unexpected VPN IP: %v", clientRes.VPNIP)
	}
}
