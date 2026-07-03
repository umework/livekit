#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
FRPC_CONFIG="${FRPC_CONFIG:-$ROOT/frpc.toml}"
LIVEKIT_CONFIG="${LIVEKIT_CONFIG:-$ROOT/config-frp.yaml}"
NODE_IP="${NODE_IP:-}"

if [[ ! -f "$FRPC_CONFIG" ]]; then
  echo "Missing $FRPC_CONFIG — copy frpc.toml.example and edit your frps settings."
  exit 1
fi

if grep -q 'YOUR_FRPS' "$FRPC_CONFIG" "$LIVEKIT_CONFIG" 2>/dev/null; then
  echo "Please replace YOUR_FRPS_* placeholders in frpc.toml and config-frp.yaml first."
  exit 1
fi

if [[ -z "$NODE_IP" ]]; then
  echo "Set NODE_IP to your frps public IP, e.g.:"
  echo "  export NODE_IP=1.2.3.4"
  exit 1
fi

# Patch node_ip at runtime without editing the file
TMP_CONFIG="$(mktemp)"
sed "s/YOUR_FRPS_PUBLIC_IP/$NODE_IP/" "$LIVEKIT_CONFIG" > "$TMP_CONFIG"
trap 'rm -f "$TMP_CONFIG"' EXIT

pkill -x livekit-server 2>/dev/null || true
pkill -x frpc 2>/dev/null || true
sleep 1

echo "Starting LiveKit..."
"$ROOT/bin/livekit-server" --config "$TMP_CONFIG" --dev &
LIVEKIT_PID=$!

sleep 2
if ! kill -0 "$LIVEKIT_PID" 2>/dev/null; then
  echo "LiveKit failed to start"
  exit 1
fi

echo "Starting frpc -> frps..."
frpc -c "$FRPC_CONFIG" &
FRPC_PID=$!

echo "LiveKit PID: $LIVEKIT_PID, frpc PID: $FRPC_PID"
echo "Clients connect to: ws://$NODE_IP:7880 (API Key: devkey / secret)"
wait
