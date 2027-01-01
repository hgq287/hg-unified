#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP_DIR="$(mktemp -d /tmp/hg-gen-test.XXXXXX)"

cleanup() {
  rm -rf "${TMP_DIR}"
}
trap cleanup EXIT

echo "Copying repo to temporary directory ${TMP_DIR}..."
tar -C "${ROOT_DIR}" --exclude='.git' --exclude='hgunified-web/node_modules' --exclude='hgunified-web/dist' --exclude='backend/tmp' -cf - . | tar -C "${TMP_DIR}" -xf -

if [[ -d "${ROOT_DIR}/hgunified-web/node_modules" ]]; then
  ln -s "${ROOT_DIR}/hgunified-web/node_modules" "${TMP_DIR}/hgunified-web/node_modules"
else
  (cd "${TMP_DIR}/hgunified-web" && npm ci)
fi

echo "Testing --dry-run..."
"${TMP_DIR}/scripts/gen-feature.sh" --name invoice --dry-run
if [[ -f "${TMP_DIR}/backend/internal/domain/invoice.go" ]]; then
  echo "Error: --dry-run created files on disk" >&2
  exit 1
fi

echo "Generating feature invoice..."
"${TMP_DIR}/scripts/gen-feature.sh" --name invoice

echo "Checking idempotency (second run must refuse)..."
if "${TMP_DIR}/scripts/gen-feature.sh" --name invoice >/dev/null 2>&1; then
  echo "Error: generator overwrote an existing feature" >&2
  exit 1
fi

echo "Verifying generated Go backend..."
(cd "${TMP_DIR}/backend" && go vet ./... && go test -race -count=1 ./... && go build -o /dev/null ./cmd/api ./cmd/mock ./cmd/seed ./cmd/worker ./cmd/migrate ./cmd/createadmin)

echo "Verifying generated Postman JSON..."
python3 -c "import json; json.load(open('${TMP_DIR}/mocks/postman/hg-unified.postman_collection.json'))"

echo "Verifying generated Vue web app..."
(cd "${TMP_DIR}/hgunified-web" && npm run api:gen && npm run typecheck && npm run lint && npm run build)

echo "Generator test passed!"
