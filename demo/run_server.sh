#!/usr/bin/env bash
# Starts the GoVPN server inside ns-server, brings up the tunnel
# interface with the gateway IP (10.8.0.1), and tails NDJSON logs.
# Run with sudo, in its own terminal.

set -euo pipefail

if [[ "$(uname -s)" != "Linux" ]]; then
  echo "error: this script uses Linux network namespaces."
  echo "       On macOS run: sudo ./demo/macos/run_server.sh"
  exit 1
fi

BIN="$(dirname "$0")/../bin/govpn"

# Configure the TUN device the server will create (10.8.0.1/24).
ip netns exec ns-server bash -c '
  ip tuntap add dev tun0 mode tun 2>/dev/null || true
  ip addr add 10.8.0.1/24 dev tun0 2>/dev/null || true
  ip link set tun0 up
'

echo "[server] starting on ns-server, listening on 10.0.0.1:51820"
exec ip netns exec ns-server "$BIN" server \
  --listen 10.0.0.1:51820 \
  --subnet 10.8.0.0/24 \
  --tun tun0 \
  --log-level info
