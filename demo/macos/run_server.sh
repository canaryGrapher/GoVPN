#!/usr/bin/env bash
# Terminal 1 — GoVPN server side, end-to-end in one window.
#
#   sudo ./demo/macos/run_server.sh
#
# Starts govpn server, reads the kernel-assigned utun name out of its
# NDJSON log, configures that interface with 10.8.0.1, and tails the
# log so handshake events appear here as clients connect.

set -euo pipefail

if [[ $EUID -ne 0 ]]; then
  echo "error: this script needs root (utun on macOS requires it)."
  echo "       re-run:  sudo ./demo/macos/run_server.sh"
  exit 1
fi

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "this script is for macOS"
  exit 1
fi

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BIN="$ROOT/bin/govpn"
[[ -x "$BIN" ]] || { echo "build first: cd $ROOT && make build"; exit 1; }

LOG=$(mktemp /tmp/govpn-srv.XXXXXXXX)
GATEWAY=10.8.0.1
PEER=10.8.0.2

cleanup() {
  echo
  echo "[server] shutting down…"
  kill "${SPID:-0}" 2>/dev/null || true
  wait "${SPID:-0}" 2>/dev/null || true
  rm -f "$LOG"
}
trap cleanup EXIT INT TERM

echo "[1/3] starting govpn server on :51820"
"$BIN" server --listen :51820 --subnet 10.8.0.0/24 > "$LOG" 2>&1 &
SPID=$!

# Wait for the "tun up" log line and pull out the utun name.
for _ in $(seq 1 30); do
  grep -q '"msg":"tun up"' "$LOG" 2>/dev/null && break
  sleep 0.1
done

if ! grep -q '"msg":"tun up"' "$LOG"; then
  echo "[error] server did not start; full log below:"
  cat "$LOG"
  exit 1
fi

TUN=$(grep '"msg":"tun up"' "$LOG" | sed -nE 's/.*"tun":"([^"]+)".*/\1/p')
echo "[2/3] tun interface = $TUN  →  $GATEWAY"
ifconfig "$TUN" "$GATEWAY" "$PEER" mtu 1400 up

cat <<EOF

[3/3] SERVER READY
      tunnel IP : $GATEWAY  (this is what the client will ping)
      device    : $TUN
      listening : 0.0.0.0:51820
      log file  : $LOG

Now open a second terminal and run:

      sudo ./demo/macos/run_client.sh

Press Ctrl-C here to stop the server. Live events follow:
─────────────────────────────────────────────────────────────────
EOF

# Foreground tail so the user sees session events as clients connect.
tail -f "$LOG"
