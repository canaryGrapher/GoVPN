package handshake

import (
	"crypto/hmac"
	cryptorand "crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"github.com/yash/govpn/internal/crypto"
)

// Allocator hands out a unique session id and VPN IP for a new client.
// The server package implements this on top of its IP pool.
type Allocator interface {
	Allocate() (sessionID [SessionIDSize]byte, vpnIP [4]byte, err error)
}

// RunServer drives the server-side handshake state machine over rw.
func RunServer(rw io.ReadWriter, alloc Allocator) (*Result, error) {
	// MSG 1: ClientHello
	ch, err := ReadClientHello(rw)
	if err != nil {
		return nil, fmt.Errorf("recv ClientHello: %w", err)
	}

	// Server ephemeral keypair + random challenge.
	kp, err := crypto.NewKeyPair()
	if err != nil {
		return nil, fmt.Errorf("server keypair: %w", err)
	}
	var challenge [ChallengeSize]byte
	if _, err := cryptorand.Read(challenge[:]); err != nil {
		return nil, fmt.Errorf("challenge: %w", err)
	}

	// MSG 2: ServerHello
	if err := WriteServerHello(rw, ServerHello{
		ServerPub: kp.Public, Challenge: challenge,
	}); err != nil {
		return nil, fmt.Errorf("send ServerHello: %w", err)
	}

	// Derive keys.
	ss, err := kp.SharedSecret(ch.ClientPub)
	if err != nil {
		return nil, fmt.Errorf("ecdh: %w", err)
	}
	kEnc, kMac, err := crypto.DeriveKeys(ss, challenge[:])
	if err != nil {
		return nil, fmt.Errorf("hkdf: %w", err)
	}

	// MSG 3: verify client's HMAC.
	auth, err := ReadClientAuth(rw)
	if err != nil {
		return nil, fmt.Errorf("recv ClientAuth: %w", err)
	}
	mac := hmac.New(sha256.New, kMac[:])
	mac.Write(challenge[:])
	expected := mac.Sum(nil)
	if !hmac.Equal(expected, auth.HMAC[:]) {
		return nil, errors.New("handshake: HMAC verification failed")
	}

	// Allocate session + IP, send MSG 4.
	sid, ip, err := alloc.Allocate()
	if err != nil {
		return nil, fmt.Errorf("allocate session: %w", err)
	}
	if err := WriteServerAck(rw, ServerAck{SessionID: sid, VPNIP: ip}); err != nil {
		return nil, fmt.Errorf("send ServerAck: %w", err)
	}

	return &Result{
		KEnc:      kEnc,
		KMac:      kMac,
		SessionID: sid,
		VPNIP:     ip,
	}, nil
}
