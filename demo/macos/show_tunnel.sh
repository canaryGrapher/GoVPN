#!/usr/bin/env bash
# Manual macOS demo — terminal 3: ping + tcpdump on the encrypted channel.
# Assumes the server is configured as 10.8.0.1 and the client as 10.8.0.2.

set -euo pipefail

if [[ $EUID -ne 0 ]]; then
  echo "error: tcpdump needs root."
  echo "       re-run:  sudo ./demo/macos/show_tunnel.sh"
  exit 1
fi

echo "=== 1. Ping over the tunnel (10.8.0.2 -> 10.8.0.1) ==="
ping -c 4 -S 10.8.0.2 10.8.0.1
echo

echo "=== 2. tcpdump on lo0:51820 — payload is opaque ciphertext ==="
timeout 5 tcpdump -nn -i lo0 -X -c 5 'tcp port 51820' 2>/dev/null || true
