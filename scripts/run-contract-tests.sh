#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PORT="${CONTRACT_TEST_PORT:-18081}"
GRPC_PORT="${CONTRACT_TEST_GRPC_PORT:-50152}"
LOG_FILE="$(mktemp /tmp/hg-mock-contract.XXXXXX.log)"
MOCK_BIN="$(mktemp /tmp/hg-mock-bin.XXXXXX)"
MOCK_PID=""

cleanup() {
  if [[ -n "${MOCK_PID}" ]] && kill -0 "${MOCK_PID}" 2>/dev/null; then
    kill "${MOCK_PID}" 2>/dev/null || true
    wait "${MOCK_PID}" 2>/dev/null || true
  fi
  rm -f "${LOG_FILE}" "${MOCK_BIN}"
}
trap cleanup EXIT

echo "Building local fake Go backend..."
(cd "${ROOT_DIR}/backend" && go build -o "${MOCK_BIN}" ./cmd/mock)

echo "Starting local fake Go backend on port ${PORT}..."
PORT="${PORT}" GRPC_PORT="${GRPC_PORT}" ENABLE_DOCS=true OPENAPI_SPEC_PATH="${ROOT_DIR}/contracts/openapi.yaml" "${MOCK_BIN}" >"${LOG_FILE}" 2>&1 &
MOCK_PID=$!

# Wait for /healthz to respond
READY=0
for _ in $(seq 1 40); do
  if curl -fsS "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1; then
    READY=1
    break
  fi
  sleep 0.25
done

if [[ "${READY}" -ne 1 ]]; then
  echo "Mock server did not become ready in time. Server log:"
  cat "${LOG_FILE}"
  exit 1
fi

echo "Running Newman contract tests against http://127.0.0.1:${PORT}..."
npx --yes newman run "${ROOT_DIR}/mocks/postman/hg-unified.postman_collection.json" \
  -e "${ROOT_DIR}/mocks/postman/environments/local-mock.postman_environment.json" \
  --env-var "base_url=http://127.0.0.1:${PORT}"
