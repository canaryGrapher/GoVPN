package client

import (
	"fmt"
	"net"

	"github.com/yash/govpn/internal/handshake"
)

// dial opens a TCP connection to addr and runs the client-side handshake.
// On success it returns the open connection plus the negotiated handshake
// result (keys, session id, assigned VPN IP).
func dial(addr string) (net.Conn, *handshake.Result, error) {
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		return nil, nil, fmt.Errorf("dial: %w", err)
	}
	res, err := handshake.RunClient(conn)
	if err != nil {
		_ = conn.Close()
		return nil, nil, fmt.Errorf("handshake: %w", err)
	}
	return conn, res, nil
}
