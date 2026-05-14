package server

import (
	"context"
	"fmt"
	"net"
	"sync"

	"github.com/yash/govpn/internal/crypto"
	"github.com/yash/govpn/internal/handshake"
	gologger "github.com/yash/govpn/internal/log"
	"github.com/yash/govpn/internal/tun"
)

// Config is the server's startup configuration.
type Config struct {
	Listen  string // TCP listen address, e.g. ":51820"
	Subnet  string // VPN subnet, e.g. "10.8.0.0/24"
	TunName string // TUN device name, e.g. "tun0"
}

// Run starts the listener and blocks until ctx is cancelled.
//
// The server creates one TUN device for itself and one goroutine
// pair per connected client. A single dispatcher goroutine reads
// inner IP packets out of the TUN device and forwards each to the
// correct session based on the inner destination IP.
func Run(ctx context.Context, cfg Config) error {
	log := gologger.L()

	pool, err := NewIPPool(cfg.Subnet)
	if err != nil {
		return fmt.Errorf("ippool: %w", err)
	}

	dev, err := tun.Open(cfg.TunName)
	if err != nil {
		return fmt.Errorf("tun open: %w", err)
	}
	defer dev.Close()
	log.Info().Str("tun", dev.Name()).Str("gateway", pool.Gateway().String()).Msg("tun up")

	listener, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	defer listener.Close()
	log.Info().Str("addr", listener.Addr().String()).Msg("server listening")

	// Live sessions map, keyed by 4-byte VPN IP.
	var mu sync.RWMutex
	sessions := make(map[[4]byte]*session)

	// Inner-packet dispatcher: reads TUN -> routes to correct session.out.
	go dispatchTUN(ctx, dev, &mu, sessions)

	// Accept loop.
	go func() {
		<-ctx.Done()
		_ = listener.Close()
	}()

	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			log.Warn().Err(err).Msg("accept")
			continue
		}
		go acceptOne(ctx, conn, pool, dev, &mu, sessions)
	}
}

func acceptOne(
	ctx context.Context,
	conn net.Conn,
	pool *IPPool,
	dev tun.Device,
	mu *sync.RWMutex,
	sessions map[[4]byte]*session,
) {
	defer conn.Close()
	log := gologger.L()

	res, err := handshake.RunServer(conn, pool)
	if err != nil {
		log.Warn().Err(err).Str("remote", conn.RemoteAddr().String()).Msg("handshake failed")
		return
	}

	aead, err := crypto.NewAEAD(res.KEnc)
	if err != nil {
		log.Error().Err(err).Msg("aead init")
		return
	}

	s := &session{
		id:    sessionIDString(res.SessionID),
		vpnIP: net.IP(res.VPNIP[:]),
		conn:  conn,
		aead:  aead,
		tun:   dev,
		out:   make(chan []byte, 64),
	}

	mu.Lock()
	sessions[res.VPNIP] = s
	mu.Unlock()

	log.Info().Str("session_id", s.id).Str("vpn_ip", s.vpnIP.String()).Msg("session established")

	runSession(ctx, s)

	mu.Lock()
	delete(sessions, res.VPNIP)
	mu.Unlock()
	pool.Release(res.VPNIP)
	log.Info().Str("session_id", s.id).Msg("session closed")
}

// dispatchTUN reads inner IP packets off the server's TUN device and
// pushes each to the session whose VPN IP matches the destination.
func dispatchTUN(
	ctx context.Context,
	dev tun.Device,
	mu *sync.RWMutex,
	sessions map[[4]byte]*session,
) {
	buf := make([]byte, tun.MTU+128)
	for {
		if ctx.Err() != nil {
			return
		}
		n, err := dev.Read(buf)
		if err != nil {
			return
		}
		if n < 20 {
			continue // not an IPv4 header
		}
		var dst [4]byte
		copy(dst[:], buf[16:20]) // IPv4 destination address

		mu.RLock()
		s, ok := sessions[dst]
		mu.RUnlock()
		if !ok {
			continue
		}
		// Copy out — buf is reused on the next read.
		pkt := make([]byte, n)
		copy(pkt, buf[:n])
		select {
		case s.out <- pkt:
		default: // drop if the session is full
		}
	}
}
