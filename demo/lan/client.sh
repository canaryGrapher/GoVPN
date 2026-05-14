#!/usr/bin/env bash
# Run GoVPN as the client against a server running elsewhere on the LAN.
# Usage: sudo ./demo/lan/client.sh <server-lan-ip> [port]
#
# Works on Linux and macOS — detects OS and configures the assigned TUN
# interface with the VPN IP the server hands out.

set -euo pipefail

SRV_IP="${1:-}"
PORT="${2:-51820}"
if [[ -z "$SRV_IP" ]]; then
  echo "usage: sudo $0 <server-lan-ip> [port]"
  exit 1
fi

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BIN="$ROOT/bin/govpn"
[[ -x "$BIN" ]] || { echo "build first: make build"; exit 1; }

LOG=$(mktemp /tmp/govpn-cli.XXXXXXXX)
GATEWAY=10.8.0.1   # server's tunnel IP (configured by demo/lan/server.sh)

cleanup() { kill "${CPID:-0}" 2>/dev/null || true; rm -f "$LOG"; }
trap cleanup EXIT

echo "[1/3] connecting to $SRV_IP:$PORT"
"$BIN" client --server "$SRV_IP:$PORT" > "$LOG" 2>&1 &
CPID=$!

for _ in $(seq 1 50); do
  grep -q '"msg":"tunnel established"' "$LOG" 2>/dev/null && break
  sleep 0.1
done
TUN=$(grep '"msg":"tunnel established"' "$LOG" | sed -nE 's/.*"tun":"([^"]+)".*/\1/p')
CIP=$(grep '"msg":"tunnel established"' "$LOG" | sed -nE 's/.*"vpn_ip":"([^"]+)".*/\1/p')
if [[ -z "$TUN" || -z "$CIP" ]]; then
  echo "handshake did not complete"; cat "$LOG"; exit 1
fi
echo "[2/3] tunnel up: $TUN -> $CIP  (server gateway $GATEWAY)"

case "$(uname -s)" in
  Linux)
    ip addr replace "$CIP/24" dev "$TUN"
    ip link set "$TUN" up
    ;;
  Darwin)
    ifconfig "$TUN" "$CIP" "$GATEWAY" mtu 1400 up
    ;;
esac

echo "[3/3] pinging the server through the tunnel"
ping -c 4 "$GATEWAY" || true

echo
echo "Tunnel still active. Tail logs (Ctrl-C to disconnect):"
echo "    tail -f $LOG | jq ."
tail -f "$LOG"
