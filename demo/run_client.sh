#!/usr/bin/env bash
# Starts the GoVPN client inside ns-client, brings up the tunnel
# interface with the assigned VPN IP, and adds a route through it.
# Run with sudo, in a second terminal.

set -euo pipefail

if [[ "$(uname -s)" != "Linux" ]]; then
  echo "error: this script uses Linux network namespaces."
  echo "       On macOS run: sudo ./demo/macos/run_client.sh"
  exit 1
fi

BIN="$(dirname "$0")/../bin/govpn"

ip netns exec ns-client bash -c '
  ip tuntap add dev tun0 mode tun 2>/dev/null || true
  ip addr add 10.8.0.2/24 dev tun0 2>/dev/null || true
  ip link set tun0 up
  # Route the server-side gateway through the tunnel.
  ip route replace 10.8.0.0/24 dev tun0
'

echo "[client] connecting to 10.0.0.1:51820 from ns-client"
exec ip netns exec ns-client "$BIN" client \
  --server 10.0.0.1:51820 \
  --tun tun0 \
  --log-level info
