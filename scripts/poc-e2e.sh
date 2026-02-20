#!/usr/bin/env bash
set -euo pipefail

CONTROL_PLANE_URL="${CONTROL_PLANE_URL:-http://127.0.0.1:8080}"
ACTIVATION_TOKEN="${ACTIVATION_TOKEN:-act_demo_token}"
NFT_MODE="${NFT_MODE:-mock}"

echo "[poc-e2e] starting control-plane..."
go run ./cmd/controlplane > /tmp/netcontrol-controlplane.log 2>&1 &
CP_PID=$!

cleanup() {
  if kill -0 "$CP_PID" >/dev/null 2>&1; then
    kill "$CP_PID" >/dev/null 2>&1 || true
    wait "$CP_PID" 2>/dev/null || true
  fi
}
trap cleanup EXIT

sleep 1

echo "[poc-e2e] running agent (mode=${NFT_MODE})..."
go run ./cmd/agent \
  -control-plane-url "${CONTROL_PLANE_URL}" \
  -activation-token "${ACTIVATION_TOKEN}" \
  -nft-mode "${NFT_MODE}"

echo "[poc-e2e] success"
echo "[poc-e2e] control-plane log: /tmp/netcontrol-controlplane.log"
