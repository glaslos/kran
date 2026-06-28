#!/usr/bin/env bash
set -euo pipefail

curl -sf -X POST \
  -H 'X-API-Key: dev' \
  http://localhost:9090/webhook/update

echo "Triggered kran update tick (202 Accepted expected)."
