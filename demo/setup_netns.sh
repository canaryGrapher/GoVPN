#!/usr/bin/env bash
# Build two Linux network namespaces on one laptop so the GoVPN client
# and server can be demoed end-to-end without a second machine.
#
#   ns-server (10.0.0.1) <--- veth ---> (10.0.0.2) ns-client
#
# Run with sudo.

set -euo pipefail

if [[ "$(uname -s)" != "Linux" ]]; then
  echo "error: this script uses Linux network namespaces."
  echo "       On macOS run: sudo ./demo/macos/run.sh"
  exit 1
fi

ip netns add ns-server 2>/dev/null || true
ip netns add ns-client 2>/dev/null || true

# Outer link between the two namespaces.
ip link add veth-s type veth peer name veth-c 2>/dev/null || true
ip link set veth-s netns ns-server
ip link set veth-c netns ns-client

ip -n ns-server addr add 10.0.0.1/24 dev veth-s
ip -n ns-client addr add 10.0.0.2/24 dev veth-c
ip -n ns-server link set veth-s up
ip -n ns-client link set veth-c up
ip -n ns-server link set lo up
ip -n ns-client link set lo up

echo "[ok] ns-server  10.0.0.1"
echo "[ok] ns-client  10.0.0.2"
echo
echo "Sanity check (should reply):"
ip netns exec ns-client ping -c 1 -W 1 10.0.0.1
