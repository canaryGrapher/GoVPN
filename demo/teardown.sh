#!/usr/bin/env bash
# Removes the demo namespaces and veth pair. Run with sudo.
set -e

if [[ "$(uname -s)" != "Linux" ]]; then
  echo "error: this script uses Linux network namespaces."
  echo "       On macOS run: sudo ./demo/macos/teardown.sh"
  exit 1
fi

ip netns del ns-server 2>/dev/null || true
ip netns del ns-client 2>/dev/null || true
echo "[ok] demo namespaces removed"
