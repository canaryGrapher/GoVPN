#!/usr/bin/env bash
# Terminal 2 — GoVPN client side, end-to-end in one window.
#
#   sudo ./demo/macos/run_client.sh                # same-Mac demo
#   sudo ./demo/macos/run_client.sh <server-ip>    # against another machine
#
# Connects to the server, reads the kernel-assigned utun name and the
# VPN IP the server allocated, configures the interface, then pings
# 10.8.0.1 (server's tunnel IP) to prove the tunnel passes real traffic.

set -euo pipefail

if [[ $EUID -ne 0 ]]; then
  echo "error: this script needs root (utun on macOS requires it)."
  echo "       re-run:  sudo ./demo/macos/run_client.sh${1:+ $1}"
  exit 1
fi

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "this script is for macOS"
  exit 1
fi

SRV="${1:-127.0.0.1}:51820"

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BIN="$ROOT/bin/govpn"
[[ -x "$BIN" ]] || { echo "build first: cd $ROOT && make build"; exit 1; }

LOG=$(mktemp /tmp/govpn-cli.XXXXXXXX)
GATEWAY=10.8.0.1

cleanup() {
  echo
  echo "[client] disconnecting…"
  kill "${CPID:-0}" 2>/dev/null || true
  wait "${CPID:-0}" 2>/dev/null || true
  rm -f "$LOG"
}
trap cleanup EXIT INT TERM

echo "[1/4] connecting to $SRV"
"$BIN" client --server "$SRV" > "$LOG" 2>&1 &
CPID=$!

# Wait for "tunnel established" and pull out the utun name + assigned VPN IP.
for _ in $(seq 1 50); do
  grep -q '"msg":"tunnel established"' "$LOG" 2>/dev/null && break
  sleep 0.1
done

if ! grep -q '"msg":"tunnel established"' "$LOG"; then
  echo "[error] handshake did not complete; full log below:"
  cat "$LOG"
  exit 1
fi

TUN=$(grep '"msg":"tunnel established"' "$LOG" | sed -nE 's/.*"tun":"([^"]+)".*/\1/p')
CIP=$(grep '"msg":"tunnel established"' "$LOG" | sed -nE 's/.*"vpn_ip":"([^"]+)".*/\1/p')

echo "[2/4] tunnel up: $TUN  →  $CIP   (server is $GATEWAY)"
ifconfig "$TUN" "$CIP" "$GATEWAY" mtu 1400 up

echo "[3/4] pinging server through the tunnel (4 packets)"
# -S binds the source IP, which forces macOS to egress through this utun
# rather than short-circuiting via local delivery on a same-Mac demo.
ping -c 4 -S "$CIP" "$GATEWAY" || true

cat <<EOF

[4/4] TUNNEL ACTIVE
      client IP : $CIP
      server IP : $GATEWAY
      device    : $TUN
      log file  : $LOG

Press Ctrl-C to disconnect. Live events follow:
─────────────────────────────────────────────────────────────────
EOF

tail -f "$LOG"
