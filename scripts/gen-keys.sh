#!/usr/bin/env bash
set -euo pipefail

# Generate a local RS256 key pair for signing JWT access tokens in development.
# These files are gitignored and should never be committed.
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
KEY_DIR="${1:-${ROOT_DIR}/backend/keys}"

mkdir -p "${KEY_DIR}"

PRIVATE_KEY="${KEY_DIR}/private.pem"
PUBLIC_KEY="${KEY_DIR}/public.pem"

if [[ -f "${PRIVATE_KEY}" && -f "${PUBLIC_KEY}" ]]; then
  echo "Keys already exist in ${KEY_DIR}. Delete them first if you want new ones."
  exit 0
fi

openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "${PRIVATE_KEY}"
openssl rsa -pubout -in "${PRIVATE_KEY}" -out "${PUBLIC_KEY}"
chmod 600 "${PRIVATE_KEY}"
chmod 644 "${PUBLIC_KEY}"

echo "Created dev JWT keys:"
echo "  Private key: ${PRIVATE_KEY}"
echo "  Public key:  ${PUBLIC_KEY}"
