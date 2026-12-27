# hg-unified

A clean, production-ready starter project with a **Go backend** (REST + gRPC + Postgres + background worker + RBAC + audit logs + metrics/tracing + optional Redis + live `/docs`), a **Vue 3 + TypeScript web app** (dark mode, English/Vietnamese i18n, toasts, 404 page, ESLint + Prettier, Playwright E2E), an **OpenAPI 3.1 contract** with generated TypeScript types, and **Postman + local Go mocks**.

## Folder map

```text
hg-unified/
├── backend/              # Clean-architecture Go backend (REST + gRPC + worker + stateful mock)
├── hgunified-web/        # Vue 3 + Vite + TypeScript + Tailwind 4 + Pinia + vue-i18n web app
├── contracts/
│   ├── openapi.yaml      # Single source of truth for REST endpoints
│   └── protos/posts.proto# Shared gRPC contract for PostService
├── mocks/postman/        # Postman collection, saved mock examples, and 3 environments
├── deploy/k8s/           # Kubernetes manifests for backend and web
├── scripts/
│   ├── gen-keys.sh       # Generates local RS256 keys for JWT signing
│   ├── init-project.sh   # Renames this template for a new project
│   └── run-contract-tests.sh # Runs Newman contract tests against cmd/mock
├── docker-compose.yml    # Postgres + Go API + worker + optional Redis/mock + web app
└── Makefile              # Common dev, test, lint, contract, init, and build commands
```

## Quick start (no database needed)

Start the local fake Go backend and the web app in two terminals:

```bash
# Terminal 1: starts fake Go backend on http://localhost:8081 (remembers changes while running)
make mock

# Terminal 2: starts Vue web app on http://localhost:5173
cd hgunified-web && cp .env.example .env.local && npm install && npm run dev
```

Sign in with one of the demo accounts:
- **Admin:** `admin@example.com` / `Password123!`
- **Member:** `demo@example.com` / `DemoPass123!`

Open interactive API docs at `http://localhost:8081/docs` (or `http://localhost:8080/docs` when running `make api`).

## Full local dev (with Postgres)

1. Generate local RS256 JWT keys (saved in gitignored `backend/keys/`):
   ```bash
   make gen-keys
   ```
2. Copy `backend/.env.example` to `backend/.env` and start Postgres (or run `docker compose up postgres`).
3. Start the real Go API (migrations run automatically on startup):
   ```bash
   make api
   ```
4. Start the background worker (handles welcome emails, webhooks, and expired token cleanup):
   ```bash
   make worker
   ```
5. Optional: seed admin + member demo accounts, a sample post, and an OAuth client:
   ```bash
   make seed
   ```
6. Point `hgunified-web/.env.local` at the real API:
   ```env
   VITE_API_MODE=real
   VITE_API_BASE_URL=http://localhost:8080
   ```

## Contract sync, docs, and testing

- **Interactive API docs:** `GET /docs` serves Scalar API Reference from `GET /openapi.yaml` when `ENABLE_DOCS=true` (enabled by default outside production).
- **Generate frontend TypeScript types from OpenAPI:**
  ```bash
  make api-gen
  ```
  This updates `hgunified-web/src/shared/api/generated.ts`, which powers the core domain types in `hgunified-web/src/shared/types/api.ts`.
- **Run unit tests (Go + Vitest):**
  ```bash
  make test
  ```
- **Run Postman/Newman contract tests against the local fake backend:**
  ```bash
  make test-contract
  ```
- **Run real Postgres integration tests:**
  ```bash
  TEST_DATABASE_URL="postgres://app:app@127.0.0.1:5432/app_test?sslmode=disable" make test-integration
  ```
- **Lint and format checks (Go vet + golangci-lint + Vue ESLint + Prettier):**
  ```bash
  make lint
  ```
- **Starter Playwright E2E test:**
  ```bash
  cd hgunified-web && npm run test:e2e
  ```

## Production features included

- **RBAC (roles & permissions):** `admin` and `member` roles in Postgres and JWT claims, with admin-only routes (`/v1/admin/users`, `/v1/admin/users/{id}/role`, `/v1/admin/audit-logs`).
- **Audit logs:** Automatic activity records for sign-up, sign-in, sign-out, role changes, and post create/update/delete.
- **Metrics & tracing:** Prometheus `GET /metrics` plus OpenTelemetry tracing with `X-Trace-Id` headers and `trace_id` structured logs (set `OTEL_EXPORTER_OTLP_ENDPOINT` to export spans).
- **Background worker (`cmd/worker`):** Postgres-backed job queue with retries, backoff, and built-in handlers for `email.welcome`, `webhook.dispatch`, and `token.cleanup`.
- **Optional Redis:** Set `REDIS_URL` to share rate limits and short-lived post caches across multiple API instances (falls back to in-memory automatically when empty).
- **Web app polish:** Global toast notifications, dark mode toggle, English and Vietnamese i18n switcher, and a 404 page.

## Start a new project from this template

Preview what will change with `DRY_RUN=1`, then rename the Go module, app name, and deployment files in one command:

```bash
make init NAME=my-app MODULE=github.com/my-org/my-app DRY_RUN=1
make init NAME=my-app MODULE=github.com/my-org/my-app
```

## Docker Compose

```bash
make gen-keys
make docker-up
```

To also start Redis for shared rate limiting and caching:
```bash
REDIS_URL=redis://redis:6379/0 docker compose --profile redis up --build
```
