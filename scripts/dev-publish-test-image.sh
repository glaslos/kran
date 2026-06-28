#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

VERSION="${1:-dev}"
IMAGE="localhost:5000/kran-test:dev"

docker build \
  --build-arg "VERSION=${VERSION}" \
  -t "$IMAGE" \
  -f dev/testapp/Dockerfile \
  dev/testapp

docker push "$IMAGE"

echo "Published ${IMAGE} (APP_VERSION=${VERSION})"
