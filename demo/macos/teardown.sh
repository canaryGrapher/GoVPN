#!/usr/bin/env bash
# Kill any leftover govpn processes. macOS releases the utun device
# automatically when the owning process exits — no extra cleanup needed.
set -e
pkill -f "govpn server" 2>/dev/null || true
pkill -f "govpn client" 2>/dev/null || true
echo "[ok] govpn processes terminated; utun devices released"
