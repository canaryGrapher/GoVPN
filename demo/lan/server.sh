#!/usr/bin/env bash
# Run GoVPN on one machine of your LAN as the server.
# Run with: sudo ./demo/lan/server.sh
#
# Works on Linux and macOS — the script detects the OS and configures
# the assigned TUN interface (10.8.0.1) so the client can ping it.
#
# Make sure the host firewall allows inbound TCP/51820 from the LAN.

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
BIN="$ROOT/bin/govpn"
[[ -x "$BIN" ]] || { echo "build first: make build"; exit 1; }

PORT=51820
SUBNET=10.8.0.0/24
GATEWAY=10.8.0.1
PEER=10.8.0.2   # macOS ifconfig needs a peer address on the link
LOG=$(mktemp /tmp/govpn-srv.XXXXXXXX)

# Show the LAN IPs the client can dial.
echo "[lan] this machine's LAN addresses:"
case "$(uname -s)" in
  Linux)  ip -o -4 addr show scope global | awk '{print "       "$2": "$4}' ;;
  Darwin) ifconfig | awk '/^[a-z]/{i=$1} /inet /{if($2!="127.0.0.1") print "       "i": "$2}' ;;
esac
echo "       (client should run: sudo ./demo/lan/client.sh <one-of-these>)"
echo

cleanup() { kill "${SPID:-0}" 2>/dev/null || true; rm -f "$LOG"; }
trap cleanup EXIT

echo "[1/2] starting server on :$PORT"
"$BIN" server --listen ":$PORT" --subnet "$SUBNET" > "$LOG" 2>&1 &
SPID=$!

# Wait for "tun up" and discover the assigned interface name.
for _ in $(seq 1 30); do
  grep -q '"msg":"tun up"' "$LOG" 2>/dev/null && break
  sleep 0.1
done
TUN=$(grep '"msg":"tun up"' "$LOG" | sed -nE 's/.*"tun":"([^"]+)".*/\1/p')
[[ -z "$TUN" ]] && { echo "server failed to create TUN"; cat "$LOG"; exit 1; }
echo "[2/2] tun interface = $TUN  -> $GATEWAY"

case "$(uname -s)" in
  Linux)
    ip addr replace "$GATEWAY/24" dev "$TUN"
    ip link set "$TUN" up
    ;;
  Darwin)
    ifconfig "$TUN" "$GATEWAY" "$PEER" mtu 1400 up
    ;;
esac

echo
echo "Server is up. Tail logs:"
echo "    tail -f $LOG | jq ."
echo
echo "Press Ctrl-C to stop."
tail -f "$LOG"
