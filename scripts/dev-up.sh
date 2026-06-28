#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

COMPOSE=(docker compose -f docker-compose.dev.yaml)

echo "Starting local registry..."
"${COMPOSE[@]}" up -d registry

echo "Waiting for registry at localhost:5000..."
for _ in $(seq 1 30); do
  if curl -sf http://localhost:5000/v2/ >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
if ! curl -sf http://localhost:5000/v2/ >/dev/null 2>&1; then
  echo "Registry did not become ready in time." >&2
  exit 1
fi

echo "Publishing initial test image..."
"$ROOT/scripts/dev-publish-test-image.sh" v1

echo "Starting kran and test-app..."
"${COMPOSE[@]}" up -d --build

echo
echo "Dev stack is up."
echo "  Health:  curl -sf http://localhost:9090/healthz"
echo "  Logs:    ./scripts/dev-logs.sh"
echo "  Update:  ./scripts/dev-publish-test-image.sh v2 && ./scripts/dev-trigger-tick.sh"
