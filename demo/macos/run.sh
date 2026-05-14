#!/usr/bin/env bash
# One-shot macOS demo. Starts the server + client on the same Mac, reads
# the kernel-assigned utun names out of their NDJSON logs, configures the
# inner-tunnel IPs, runs a ping over the tunnel, and captures four frames
# on lo0 so the encrypted bytes are visible.
#
# Run with: sudo ./demo/macos/run.sh
#
# Why this works on one Mac: server's utun gets 10.8.0.1 and client's
# utun gets 10.8.0.2. `ping -S 10.8.0.2 10.8.0.1` forces the source
# address, which forces macOS to pick the client's utun for egress.

set -euo pipefail

if [[ $EUID -ne 0 ]]; then
  echo "error: this script needs root (utun on macOS requires it)."
  echo "       re-run:  sudo ./demo/macos/run.sh"
  exit 1
fi

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "this script is for macOS — use demo/ scripts on Linux"
  exit 1
fi

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BIN="$ROOT/bin/govpn"
[[ -x "$BIN" ]] || { echo "build first: make build"; exit 1; }

SLOG=$(mktemp /tmp/govpn-srv.XXXXXXXX)
CLOG=$(mktemp /tmp/govpn-cli.XXXXXXXX)

cleanup() {
  kill "${SPID:-0}" "${CPID:-0}" 2>/dev/null || true
  wait "${SPID:-0}" "${CPID:-0}" 2>/dev/null || true
  rm -f "$SLOG" "$CLOG"
}
trap cleanup EXIT

wait_for_log() { # $1=file $2=msg $3=timeout-deciseconds
  for _ in $(seq 1 "$3"); do
    grep -q "\"msg\":\"$2\"" "$1" 2>/dev/null && return 0
    sleep 0.1
  done
  echo "timed out waiting for: $2"
  cat "$1"
  return 1
}

read_field() { # $1=file $2=msg $3=field
  grep "\"msg\":\"$2\"" "$1" | tail -1 | sed -nE "s/.*\"$3\":\"([^\"]+)\".*/\\1/p"
}

echo "[1/5] starting server"
"$BIN" server --listen 127.0.0.1:51820 --subnet 10.8.0.0/24 > "$SLOG" 2>&1 &
SPID=$!
wait_for_log "$SLOG" "server listening" 30
STUN=$(read_field "$SLOG" "tun up" "tun")
echo "      server utun = $STUN"
ifconfig "$STUN" 10.8.0.1 10.8.0.2 mtu 1400 up

echo "[2/5] starting client"
"$BIN" client --server 127.0.0.1:51820 > "$CLOG" 2>&1 &
CPID=$!
wait_for_log "$CLOG" "tunnel established" 50
CTUN=$(read_field "$CLOG" "tunnel established" "tun")
CIP=$(read_field "$CLOG" "tunnel established" "vpn_ip")
echo "      client utun = $CTUN  ip = $CIP"
ifconfig "$CTUN" "$CIP" 10.8.0.1 mtu 1400 up

echo "[3/5] capturing 4 encrypted frames on lo0:51820"
tcpdump -nn -i lo0 -X -c 4 'tcp port 51820' &
TPID=$!
sleep 0.3

echo "[4/5] ping over the tunnel"
ping -c 4 -S "$CIP" 10.8.0.1 || true

wait "$TPID" 2>/dev/null || true

echo
echo "[5/5] handshake events (proof both sides agreed on keys)"
grep -E '"msg":"(server listening|session established|tunnel established)"' "$SLOG" "$CLOG" || true
