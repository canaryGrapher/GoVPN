package server

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"net"

	"github.com/yash/govpn/internal/crypto"
	"github.com/yash/govpn/internal/frame"
	"github.com/yash/govpn/internal/handshake"
	gologger "github.com/yash/govpn/internal/log"
	"github.com/yash/govpn/internal/tun"
)

// session is a single live tunnel between the server and one client.
// Each session owns a reader and a writer goroutine; channels and
// per-session context.Cancel coordinate shutdown.
type session struct {
	id    string
	vpnIP net.IP
	conn  net.Conn
	aead  *crypto.AEAD
	tun   tun.Device

	// Outbound packets destined for this client. The TUN dispatcher
	// (or, in the minimal single-client demo, the server's own TUN
	// reader) writes inner IP packets here.
	out chan []byte
}

// runSession drives a single client's reader and writer goroutines.
// It returns when either goroutine errors out (typically a disconnect).
func runSession(ctx context.Context, s *session) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	log := gologger.L().With().
		Str("session_id", s.id).
		Str("vpn_ip", s.vpnIP.String()).
		Logger()

	errs := make(chan error, 2)

	// Reader: TCP -> decrypt -> TUN.
	go func() { errs <- s.readLoop(ctx) }()
	// Writer: out chan -> encrypt -> TCP.
	go func() { errs <- s.writeLoop(ctx) }()

	select {
	case <-ctx.Done():
	case err := <-errs:
		if err != nil && err != io.EOF {
			log.Warn().Err(err).Msg("session ended")
		}
	}
}

func (s *session) readLoop(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		fr, err := frame.Read(s.conn)
		if err != nil {
			return fmt.Errorf("frame read: %w", err)
		}
		pkt, err := s.aead.Open(fr.Nonce, fr.Ciphertext)
		if err != nil {
			// Tag failure: drop the frame, keep the session alive.
			gologger.L().Debug().Str("session_id", s.id).Msg("dropped frame (auth fail)")
			continue
		}
		if _, err := s.tun.Write(pkt); err != nil {
			return fmt.Errorf("tun write: %w", err)
		}
	}
}

func (s *session) writeLoop(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case pkt, ok := <-s.out:
			if !ok {
				return nil
			}
			nonce, err := crypto.RandomNonce()
			if err != nil {
				return fmt.Errorf("nonce: %w", err)
			}
			ct := s.aead.Seal(nonce, pkt)
			if err := frame.Write(s.conn, frame.Frame{Nonce: nonce, Ciphertext: ct}); err != nil {
				return fmt.Errorf("frame write: %w", err)
			}
		}
	}
}

func sessionIDString(b [handshake.SessionIDSize]byte) string {
	return hex.EncodeToString(b[:])
}
