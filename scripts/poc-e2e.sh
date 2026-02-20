#!/usr/bin/env bash
set -euo pipefail

CONTROL_PLANE_URL="${CONTROL_PLANE_URL:-${NETCONTROL_CONTROL_PLANE_URL:-http://127.0.0.1:8080}}"
ACTIVATION_TOKEN="${ACTIVATION_TOKEN:-${NETCONTROL_ACTIVATION_TOKEN:-act_demo_token}}"
NFT_MODE="${NFT_MODE:-${NETCONTROL_NFT_MODE:-mock}}"
RUN_ONCE="${RUN_ONCE:-true}"

BIN_DIR="/tmp/netcontrol-poc-bin"
mkdir -p "${BIN_DIR}"

echo "[poc-e2e] building binaries..."
go build -o "${BIN_DIR}/controlplane" ./cmd/controlplane
go build -o "${BIN_DIR}/agent" ./cmd/agent

echo "[poc-e2e] starting control-plane..."
"${BIN_DIR}/controlplane" > /tmp/netcontrol-controlplane.log 2>&1 &
CP_PID=$!

cleanup() {
  if kill -0 "$CP_PID" >/dev/null 2>&1; then
    kill "$CP_PID" >/dev/null 2>&1 || true
    wait "$CP_PID" 2>/dev/null || true
  fi
}
trap cleanup EXIT

sleep 1
if ! kill -0 "$CP_PID" >/dev/null 2>&1; then
  echo "[poc-e2e] control-plane failed to start. See /tmp/netcontrol-controlplane.log"
  exit 1
fi

echo "[poc-e2e] running agent (mode=${NFT_MODE})..."
"${BIN_DIR}/agent" \
  -control-plane-url "${CONTROL_PLANE_URL}" \
  -activation-token "${ACTIVATION_TOKEN}" \
  -nft-mode "${NFT_MODE}" \
  -once="${RUN_ONCE}"

echo "[poc-e2e] success"
echo "[poc-e2e] control-plane log: /tmp/netcontrol-controlplane.log"
