package handshake

import (
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"io"

	"github.com/yash/govpn/internal/crypto"
)

// Result is what both sides walk away from a successful handshake with.
type Result struct {
	KEnc      [32]byte
	KMac      [32]byte
	SessionID [SessionIDSize]byte
	VPNIP     [4]byte
}

// RunClient drives the client-side handshake state machine over rw.
func RunClient(rw io.ReadWriter) (*Result, error) {
	kp, err := crypto.NewKeyPair()
	if err != nil {
		return nil, fmt.Errorf("client keypair: %w", err)
	}

	// MSG 1: ClientHello
	if err := WriteClientHello(rw, ClientHello{
		Magic: Magic, Version: Version, ClientPub: kp.Public,
	}); err != nil {
		return nil, fmt.Errorf("send ClientHello: %w", err)
	}

	// MSG 2: ServerHello
	sh, err := ReadServerHello(rw)
	if err != nil {
		return nil, fmt.Errorf("recv ServerHello: %w", err)
	}

	// Compute shared secret and derive keys.
	ss, err := kp.SharedSecret(sh.ServerPub)
	if err != nil {
		return nil, fmt.Errorf("ecdh: %w", err)
	}
	kEnc, kMac, err := crypto.DeriveKeys(ss, sh.Challenge[:])
	if err != nil {
		return nil, fmt.Errorf("hkdf: %w", err)
	}

	// MSG 3: HMAC-SHA256(K_mac, challenge)
	mac := hmac.New(sha256.New, kMac[:])
	mac.Write(sh.Challenge[:])
	var auth ClientAuth
	copy(auth.HMAC[:], mac.Sum(nil))
	if err := WriteClientAuth(rw, auth); err != nil {
		return nil, fmt.Errorf("send ClientAuth: %w", err)
	}

	// MSG 4: ServerAck
	ack, err := ReadServerAck(rw)
	if err != nil {
		return nil, fmt.Errorf("recv ServerAck: %w", err)
	}

	return &Result{
		KEnc:      kEnc,
		KMac:      kMac,
		SessionID: ack.SessionID,
		VPNIP:     ack.VPNIP,
	}, nil
}
