#!/usr/bin/env bash
# Once server + client are running, this proves the tunnel is up:
#   1. Pings 10.8.0.1 (server's inner tunnel IP) from the client side.
#   2. Captures 5 packets on the OUTER link to show traffic is encrypted.
#
# Run with sudo, in a third terminal.

set -euo pipefail

if [[ "$(uname -s)" != "Linux" ]]; then
  echo "error: this script uses Linux network namespaces."
  echo "       On macOS run: sudo ./demo/macos/show_tunnel.sh"
  exit 1
fi

echo "=== 1. Ping over the tunnel (inner IPs) ==="
ip netns exec ns-client ping -c 4 -W 1 10.8.0.1
echo

echo "=== 2. tcpdump on the OUTER link (veth, port 51820) — payload is ciphertext ==="
ip netns exec ns-server timeout 4 tcpdump -nn -i veth-s -X port 51820 -c 5 2>/dev/null || true
