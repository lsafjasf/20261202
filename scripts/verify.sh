#!/usr/bin/env bash
# Build GoalFlow and run the full HTTP end-to-end verification loop.
# Usage: bash scripts/verify.sh
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

BIN="$(mktemp /tmp/goalflow-bin.XXXXXX)"
DATA="$(mktemp -d /tmp/goalflow-verify.XXXXXX)"
PORT="$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1]);s.close()')"

echo "[verify] building..."
go build -o "$BIN" .

echo "[verify] starting server on 127.0.0.1:$PORT (data=$DATA)"
"$BIN" -addr ":$PORT" -data "$DATA" >"$DATA/server.log" 2>&1 &
SRV_PID=$!
cleanup() {
  kill "$SRV_PID" 2>/dev/null || true
  wait "$SRV_PID" 2>/dev/null || true
  rm -f "$BIN"
}
trap cleanup EXIT

for _ in $(seq 1 60); do
  if curl -s --noproxy '*' "http://127.0.0.1:$PORT/api/state" >/dev/null 2>&1; then
    break
  fi
  sleep 0.2
done

BASE_URL="http://127.0.0.1:$PORT" DATA_DIR="$DATA" \
  python3 "$ROOT/scripts/verify_e2e.py"
