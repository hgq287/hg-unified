#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
NAME=""
MODULE=""
DRY_RUN=0

usage() {
  cat <<'EOF'
Usage: ./scripts/init-project.sh --name <app-name> --module <go-module-path> [--dry-run]

Example:
  ./scripts/init-project.sh --name acme-portal --module github.com/acme/portal
  ./scripts/init-project.sh --name acme-portal --module github.com/acme/portal --dry-run
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --name)
      NAME="${2:-}"
      shift 2
      ;;
    --module)
      MODULE="${2:-}"
      shift 2
      ;;
    --dry-run)
      DRY_RUN=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      usage >&2
      exit 1
      ;;
  esac
done

if [[ -z "${NAME}" || -z "${MODULE}" ]]; then
  echo "Error: both --name and --module are required." >&2
  usage >&2
  exit 1
fi

if [[ ! "${NAME}" =~ ^[a-z][a-z0-9-]*$ ]]; then
  echo "Error: --name must be a lowercase slug matching ^[a-z][a-z0-9-]*$ (got '${NAME}')." >&2
  exit 1
fi

if [[ ! "${MODULE}" =~ ^[a-zA-Z0-9._-]+(/[a-zA-Z0-9._-]+)+$ ]]; then
  echo "Error: --module must be a valid Go module path like github.com/acme/my-app (got '${MODULE}')." >&2
  exit 1
fi

python3 - "${ROOT_DIR}" "${NAME}" "${MODULE}" "${DRY_RUN}" <<'PY'
import pathlib
import sys

root = pathlib.Path(sys.argv[1])
new_name = sys.argv[2]
new_module = sys.argv[3].rstrip("/")
dry_run = sys.argv[4] == "1"

old_module = "github.com/hgq287/hg-unified/backend"
target_module = f"{new_module}/backend"

changed = []

def apply_replacements(path: pathlib.Path, replacements: list[tuple[str, str]]):
    if not path.is_file():
        return
    original = path.read_text(encoding="utf-8")
    updated = original
    for old, new in replacements:
        updated = updated.replace(old, new)
    if updated != original:
        changed.append(str(path.relative_to(root)))
        if not dry_run:
            path.write_text(updated, encoding="utf-8")

# 1. Go module path in go.mod, all Go files, and proto file
apply_replacements(root / "backend" / "go.mod", [(old_module, target_module)])
for go_file in sorted((root / "backend").rglob("*.go")):
    apply_replacements(go_file, [(old_module, target_module)])
apply_replacements(root / "contracts" / "protos" / "posts.proto", [(old_module, target_module)])

# 2. App name replacements across config, contracts, k8s, compose, web, and docs
name_files = [
    root / "docker-compose.yml",
    root / "contracts" / "openapi.yaml",
    root / "backend" / "internal" / "config" / "config.go",
    root / "backend" / ".env.example",
    root / "hgunified-web" / "index.html",
    root / "hgunified-web" / "src" / "app" / "AppSidebar.vue",
    root / "Makefile",
    root / "README.md",
]
for f in name_files:
    apply_replacements(f, [("hg-unified", new_name)])

for k8s_file in sorted((root / "deploy" / "k8s").glob("*.yaml")):
    apply_replacements(
        k8s_file,
        [
            ("hg-unified", new_name),
            ("hgunified-web", f"{new_name}-web"),
        ],
    )

apply_replacements(
    root / "hgunified-web" / "package.json",
    [('"name": "hgunified-web"', f'"name": "{new_name}-web"')],
)

if dry_run:
    print(f"[dry-run] Would update {len(changed)} file(s) for name='{new_name}', module='{target_module}':")
else:
    print(f"Updated {len(changed)} file(s) for name='{new_name}', module='{target_module}':")
for rel in changed:
    print(f"  - {rel}")
PY
