# GoVPN

A from-scratch VPN written in Go. Linux and macOS. Educational rather than
production-grade — see the technical report for the full design rationale.

## Build

    make build         # native build for the host OS (CGO_ENABLED=0)
    make build-linux   # cross-compile a Linux binary
    make build-darwin  # cross-compile a macOS binary

## Run

The server and client both need elevated privileges to create the virtual
network interface (`CAP_NET_ADMIN` on Linux, root on macOS). The Makefile
targets use `sudo`:

    make run-server    # govpn server --listen :51820 --subnet 10.8.0.0/24
    make run-client    # govpn client --server 127.0.0.1:51820

After the tunnel comes up you still need to assign an inner IP and add
routes — out of scope for this binary.

**Linux:**

    sudo ip link set tun0 up
    sudo ip addr add 10.8.0.2/24 dev tun0
    sudo ip route add 10.8.0.0/24 dev tun0

**macOS** — the kernel assigns the next free `utunN`; check the server's
NDJSON log for the actual name, then:

    sudo ifconfig utun4 10.8.0.2 10.8.0.1 up
    sudo route -n add -net 10.8.0.0/24 -interface utun4

(Substitute the assigned `utunN` for `utun4`.)

## Layout

    cmd/govpn           cobra entrypoint (govpn server / govpn client)
    internal/crypto     Curve25519 ECDH, HKDF-SHA256, ChaCha20-Poly1305
    internal/frame      length-prefixed wire framing
    internal/handshake  four-message authenticated key exchange
    internal/tun        TUN backends: Linux ioctl(TUNSETIFF), macOS utun control
    internal/server     listener + IP pool + per-client goroutines
    internal/client     dial + session loop
    internal/log        zerolog NDJSON setup

## Wire format

    +---------+----------+------------------------+
    | Length  | Nonce    | Ciphertext + Poly1305  |
    | 2 B BE  | 12 B     | N B (Length = N)       |
    +---------+----------+------------------------+
