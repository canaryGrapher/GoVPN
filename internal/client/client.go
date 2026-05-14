package client

import (
	"context"
	"encoding/hex"
	"fmt"
	"net"

	"github.com/yash/govpn/internal/crypto"
	"github.com/yash/govpn/internal/frame"
	gologger "github.com/yash/govpn/internal/log"
	"github.com/yash/govpn/internal/tun"
)

// Config is the client's startup configuration.
type Config struct {
	Server  string // host:port of the GoVPN server
	TunName string // local TUN device name
}

// Run connects to the server, runs the handshake, and pumps packets
// between the local TUN device and the encrypted TCP socket until ctx
// is cancelled or the connection drops.
func Run(ctx context.Context, cfg Config) error {
	log := gologger.L()

	conn, res, err := dial(cfg.Server)
	if err != nil {
		return err
	}
	defer conn.Close()

	aead, err := crypto.NewAEAD(res.KEnc)
	if err != nil {
		return fmt.Errorf("aead init: %w", err)
	}

	dev, err := tun.Open(cfg.TunName)
	if err != nil {
		return fmt.Errorf("tun open: %w", err)
	}
	defer dev.Close()

	log.Info().
		Str("session_id", hex.EncodeToString(res.SessionID[:])).
		Str("vpn_ip", net.IP(res.VPNIP[:]).String()).
		Str("server", cfg.Server).
		Str("tun", dev.Name()).
		Msg("tunnel established")

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	errs := make(chan error, 2)

	// TUN -> encrypt -> TCP.
	go func() { errs <- tunToConn(ctx, dev, conn, aead) }()
	// TCP -> decrypt -> TUN.
	go func() { errs <- connToTun(ctx, conn, dev, aead) }()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-errs:
		return err
	}
}

func tunToConn(ctx context.Context, dev tun.Device, conn net.Conn, aead *crypto.AEAD) error {
	buf := make([]byte, tun.MTU+128)
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n, err := dev.Read(buf)
		if err != nil {
			return fmt.Errorf("tun read: %w", err)
		}
		nonce, err := crypto.RandomNonce()
		if err != nil {
			return fmt.Errorf("nonce: %w", err)
		}
		ct := aead.Seal(nonce, buf[:n])
		if err := frame.Write(conn, frame.Frame{Nonce: nonce, Ciphertext: ct}); err != nil {
			return fmt.Errorf("frame write: %w", err)
		}
	}
}

func connToTun(ctx context.Context, conn net.Conn, dev tun.Device, aead *crypto.AEAD) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		fr, err := frame.Read(conn)
		if err != nil {
			return fmt.Errorf("frame read: %w", err)
		}
		pkt, err := aead.Open(fr.Nonce, fr.Ciphertext)
		if err != nil {
			gologger.L().Debug().Msg("dropped frame (auth fail)")
			continue
		}
		if _, err := dev.Write(pkt); err != nil {
			return fmt.Errorf("tun write: %w", err)
		}
	}
}
