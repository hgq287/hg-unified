#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PIDS=()

cleanup() {
  local code=$?
  echo ""
  echo "Stopping local dev services..."
  for pid in "${PIDS[@]:-}"; do
    if [[ -n "${pid}" ]] && kill -0 "${pid}" 2>/dev/null; then
      kill -TERM "${pid}" 2>/dev/null || true
    fi
  done
  wait 2>/dev/null || true
  exit "${code}"
}
trap cleanup INT TERM EXIT

if [[ ! -f "${ROOT_DIR}/backend/keys/private.pem" || ! -f "${ROOT_DIR}/backend/keys/public.pem" ]]; then
  echo "Generating local dev JWT keys..."
  "${ROOT_DIR}/scripts/gen-keys.sh"
fi

if [[ ! -f "${ROOT_DIR}/backend/.env" ]]; then
  echo "Creating backend/.env from backend/.env.example..."
  cp "${ROOT_DIR}/backend/.env.example" "${ROOT_DIR}/backend/.env"
fi

if [[ ! -f "${ROOT_DIR}/hgunified-web/.env.local" ]]; then
  echo "Creating hgunified-web/.env.local for real API mode..."
  cat > "${ROOT_DIR}/hgunified-web/.env.local" <<'ENVEOF'
VITE_API_MODE=real
VITE_API_BASE_URL=http://localhost:8080
ENVEOF
fi

if ! command -v docker >/dev/null 2>&1; then
  echo "Error: docker is required for 'make dev'. Use 'make mock' if you want to run without Postgres." >&2
  exit 1
fi

echo "Starting Postgres via docker compose..."
(cd "${ROOT_DIR}" && docker compose up -d postgres)

echo "Waiting for Postgres to be ready..."
READY=0
for _ in $(seq 1 30); do
  if (cd "${ROOT_DIR}" && docker compose exec -T postgres pg_isready -U "${POSTGRES_USER:-postgres}" -d "${POSTGRES_DB:-hg_unified}" >/dev/null 2>&1); then
    READY=1
    break
  fi
  sleep 1
done
if [[ "${READY}" -ne 1 ]]; then
  echo "Error: Postgres did not become ready in time." >&2
  exit 1
fi

if [[ ! -d "${ROOT_DIR}/hgunified-web/node_modules" ]]; then
  echo "Installing web dependencies..."
  (cd "${ROOT_DIR}/hgunified-web" && npm ci)
fi

echo "Starting Go API..."
if command -v air >/dev/null 2>&1; then
  (cd "${ROOT_DIR}/backend" && air -c .air.toml) &
else
  echo "Note: 'air' is not installed, falling back to 'go run ./cmd/api'. Install hot reload with: go install github.com/air-verse/air@latest"
  (cd "${ROOT_DIR}/backend" && go run ./cmd/api) &
fi
PIDS+=($!)

echo "Starting background worker..."
(cd "${ROOT_DIR}/backend" && go run ./cmd/worker) &
PIDS+=($!)

echo "Starting Vue web dev server..."
(cd "${ROOT_DIR}/hgunified-web" && npm run dev) &
PIDS+=($!)

echo ""
echo "All dev services are starting:"
echo "  Web:  http://localhost:5173"
echo "  API:  http://localhost:8080 (docs at /docs)"
echo "  gRPC: localhost:50051"
echo "Press Ctrl+C to stop all services."
echo ""

wait
