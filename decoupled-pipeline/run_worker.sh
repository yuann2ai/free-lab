#!/usr/bin/env bash
set -u

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PY_WORKER="$SCRIPT_DIR/worker-py/main.py"
NODE_WORKER="$SCRIPT_DIR/worker-node/index.js"
PYTHON_BIN="${PYTHON_BIN:-python3}"

if ! command -v "$PYTHON_BIN" >/dev/null 2>&1; then
  PYTHON_BIN="python"
fi

echo "[launcher] Starting Python primary worker..."
"$PYTHON_BIN" "$PY_WORKER"
EXIT_CODE=$?

if [ "$EXIT_CODE" -ne 0 ]; then
  echo "[launcher] Python worker exited with code $EXIT_CODE. Retrying once in 3s..."
  sleep 3
  "$PYTHON_BIN" "$PY_WORKER"
  EXIT_CODE=$?
fi

if [ "$EXIT_CODE" -ne 0 ]; then
  echo "[launcher] Python worker failed consecutively (code=$EXIT_CODE). Failing over to Node.js worker..."
  exec node "$NODE_WORKER"
fi
