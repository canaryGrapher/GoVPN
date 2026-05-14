#!/usr/bin/env bash
# Run on the SERVER (or any LAN machine that can sniff the link) to prove
# the VPN traffic on TCP/51820 is opaque ciphertext.
#
# Usage: sudo ./demo/lan/show_encryption.sh [interface]
# If no interface is given the script picks the default route's interface.

set -euo pipefail

IFACE="${1:-}"
if [[ -z "$IFACE" ]]; then
  case "$(uname -s)" in
    Linux)  IFACE=$(ip route show default | awk '/default/ {print $5; exit}') ;;
    Darwin) IFACE=$(route -n get default 2>/dev/null | awk '/interface:/ {print $2}') ;;
  esac
fi
[[ -z "$IFACE" ]] && { echo "could not determine interface; pass one as argument"; exit 1; }

echo "=== capturing 6 frames on $IFACE port 51820 ==="
echo "(payload after the TCP header is the encrypted GoVPN frame)"
timeout 8 tcpdump -nn -i "$IFACE" -X -c 6 'tcp port 51820' 2>/dev/null || true
