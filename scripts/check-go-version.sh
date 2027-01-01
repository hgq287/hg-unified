#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
GO_MOD="$ROOT_DIR/backend/go.mod"
DOCKERFILE="$ROOT_DIR/backend/Dockerfile"
DEVCONTAINER="$ROOT_DIR/.devcontainer/docker-compose.yml"
CI_FILE="$ROOT_DIR/.github/workflows/ci.yml"

GO_VER="$(awk '/^go [0-9]+\.[0-9]+/ {print $2; exit}' "$GO_MOD")"
if [ -z "$GO_VER" ]; then
  echo "Could not read Go version from backend/go.mod" >&2
  exit 1
fi
MAJOR_MINOR="$(echo "$GO_VER" | awk -F. '{print $1 "." $2}')"

fail=0

if ! grep -q "FROM golang:${MAJOR_MINOR}-alpine" "$DOCKERFILE"; then
  echo "Drift: backend/Dockerfile must use FROM golang:${MAJOR_MINOR}-alpine (go.mod has ${GO_VER})" >&2
  fail=1
fi

if ! grep -q "devcontainers/go:1-${MAJOR_MINOR}-bookworm" "$DEVCONTAINER"; then
  echo "Drift: .devcontainer/docker-compose.yml must use devcontainers/go:1-${MAJOR_MINOR}-bookworm (go.mod has ${GO_VER})" >&2
  fail=1
fi

if grep -Eq '^[[:space:]]+go-version:' "$CI_FILE"; then
  echo "Drift: .github/workflows/ci.yml must use go-version-file: backend/go.mod instead of hardcoded go-version" >&2
  fail=1
fi

if ! grep -q 'go-version-file: backend/go.mod' "$CI_FILE"; then
  echo "Drift: .github/workflows/ci.yml is missing go-version-file: backend/go.mod" >&2
  fail=1
fi

if [ "$fail" -ne 0 ]; then
  exit 1
fi

echo "Go version check passed: backend/go.mod (${GO_VER}) matches Dockerfile, devcontainer, and CI."
