#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
FRPC_CONFIG="${FRPC_CONFIG:-$ROOT/frpc-welive.toml}"
LIVEKIT_CONFIG="${LIVEKIT_CONFIG:-$ROOT/config-welive-48443.yaml}"
NODE_IP="${NODE_IP:-106.54.225.113}"
FRPC_BIN="${FRPC_BIN:-frpc}"

if ! command -v "$FRPC_BIN" >/dev/null 2>&1; then
  if [[ -x /tmp/frp_0.61.1_linux_amd64/frpc ]]; then
    FRPC_BIN="/tmp/frp_0.61.1_linux_amd64/frpc"
  else
    echo "frpc not found. Install frp or set FRPC_BIN."
    exit 1
  fi
fi

if [[ ! -f "$FRPC_CONFIG" ]]; then
  if [[ -n "${FRPS_TOKEN:-}" ]]; then
    sed "s/YOUR_FRPS_TOKEN/$FRPS_TOKEN/" "$ROOT/frpc-welive.toml.example" > "$FRPC_CONFIG"
  else
    echo "Missing $FRPC_CONFIG"
    echo "  cp frpc-welive.toml.example frpc-welive.toml"
    echo "  or export FRPS_TOKEN=... and re-run"
    exit 1
  fi
fi

if grep -q 'YOUR_FRPS_TOKEN' "$FRPC_CONFIG" 2>/dev/null; then
  echo "Set auth.token in $FRPC_CONFIG or export FRPS_TOKEN"
  exit 1
fi

export PATH="/home/ubuntu/go/bin:/tmp/go/bin:${PATH}"

echo "Building welive-server..."
(cd "$ROOT" && go build -o bin/welive-server ./examples/welive-server)

pkill -x welive-server 2>/dev/null || true
pkill -f "frpc -c.*welive" 2>/dev/null || true
sleep 1

echo "Starting welive-server (LiveKit embedded, port 48443 merged)..."
cd "$ROOT"
NODE_IP="$NODE_IP" ./bin/welive-server --config "$LIVEKIT_CONFIG" &
WELIVE_PID=$!

for i in $(seq 1 20); do
  if curl -sf "http://127.0.0.1:48443/welive" >/dev/null 2>&1 \
    && curl -sf "http://127.0.0.1:48443/" >/dev/null 2>&1; then
    break
  fi
  if ! kill -0 "$WELIVE_PID" 2>/dev/null; then
    echo "welive-server exited unexpectedly"
    exit 1
  fi
  sleep 0.5
done

echo "Local checks:"
curl -s "http://127.0.0.1:48443/welive" | head -c 200; echo
curl -s "http://127.0.0.1:48443/" ; echo

echo "Starting frpc -> frps ($NODE_IP:17000, remote :48443/tcp+udp)..."
"$FRPC_BIN" -c "$FRPC_CONFIG" &
FRPC_PID=$!

sleep 2
if ! kill -0 "$FRPC_PID" 2>/dev/null; then
  echo "frpc failed to start — check token and frps connectivity"
  kill "$WELIVE_PID" 2>/dev/null || true
  exit 1
fi

echo ""
echo "=== welive-server running ==="
echo "  welive PID:  $WELIVE_PID"
echo "  frpc PID:    $FRPC_PID"
echo "  local welive:  http://127.0.0.1:48443/welive"
echo "  local livekit: http://127.0.0.1:48443/"
echo "  public:        http://$NODE_IP:48443/welive"
echo "  public livekit http://$NODE_IP:48443/"
echo "  API Key: devkey / secret"
echo ""
wait
