package server

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"sync"

	"github.com/yash/govpn/internal/handshake"
)

// IPPool hands out unique VPN IPs from a configured subnet, plus a
// random session id. Shared state is guarded by sync.Mutex.
type IPPool struct {
	mu       sync.Mutex
	subnet   *net.IPNet
	gateway  net.IP // .1 — reserved for the server itself
	next     uint32 // next candidate as uint32, host order
	last     uint32
	inUse    map[uint32]struct{}
}

// NewIPPool builds an allocator over cidr (e.g. "10.8.0.0/24").
// The .1 host is reserved as the server's tunnel IP.
func NewIPPool(cidr string) (*IPPool, error) {
	_, n, err := net.ParseCIDR(cidr)
	if err != nil {
		return nil, err
	}
	first := binary.BigEndian.Uint32(n.IP.To4())
	mask := binary.BigEndian.Uint32(net.IP(n.Mask).To4())
	last := first | ^mask

	return &IPPool{
		subnet:  n,
		gateway: ipFromU32(first + 1),
		next:    first + 2, // skip network + gateway
		last:    last - 1,  // skip broadcast
		inUse:   make(map[uint32]struct{}),
	}, nil
}

// Gateway returns the server's own tunnel IP (the .1).
func (p *IPPool) Gateway() net.IP { return p.gateway }

// Allocate implements handshake.Allocator. It returns a fresh
// 8-byte session id and the next free VPN IP in the pool.
func (p *IPPool) Allocate() (sid [handshake.SessionIDSize]byte, ip [4]byte, err error) {
	if _, err = rand.Read(sid[:]); err != nil {
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	for cur := p.next; cur <= p.last; cur++ {
		if _, taken := p.inUse[cur]; taken {
			continue
		}
		p.inUse[cur] = struct{}{}
		p.next = cur + 1
		binary.BigEndian.PutUint32(ip[:], cur)
		return
	}
	err = errors.New("ippool: subnet exhausted")
	return
}

// Release puts a previously-allocated IP back into the free pool.
func (p *IPPool) Release(ip [4]byte) {
	u := binary.BigEndian.Uint32(ip[:])
	p.mu.Lock()
	delete(p.inUse, u)
	p.mu.Unlock()
}

func ipFromU32(u uint32) net.IP {
	out := make(net.IP, 4)
	binary.BigEndian.PutUint32(out, u)
	return out
}
