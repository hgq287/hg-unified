# hg-unified

A clean full-stack starter template with a **Go backend** (REST, gRPC, Postgres, background worker, RBAC, audit logs, metrics, tracing, optional Redis, live `/docs`), a **Vue 3 + TypeScript web app** (dark mode, English and Vietnamese i18n, toasts, 404 page, ESLint, Prettier, Playwright E2E), an **OpenAPI 3.1 contract** with generated TypeScript types, **Postman and local Go mocks**, **AI-ready docs**, and a **full-stack feature generator**.

Created by [Hg Q](https://hgq287.github.io).

## Folder map

```text
hg-unified/
├── backend/              # Clean-architecture Go backend (api, mock, worker, migrate, seed, createadmin)
├── hgunified-web/        # Vue 3 + Vite + TypeScript + Tailwind 4 + Pinia + vue-i18n web app
├── contracts/
│   ├── openapi.yaml      # Single source of truth for REST endpoints
│   └── protos/posts.proto# Shared gRPC contract for PostService
├── mocks/postman/        # Postman collection, saved mock examples, and 3 environments
├── deploy/k8s/           # Kubernetes manifests for backend and web
├── .devcontainer/        # Ready-to-use VS Code and Cursor dev container with Go, Node 22, and Postgres
├── .cursor/rules/        # Scoped Cursor rules pointing to AGENTS.md
├── AGENTS.md             # Architecture, commands, and feature guide for engineers and AI agents
├── CLAUDE.md             # Short pointer to AGENTS.md
├── scripts/
│   ├── dev.sh            # One-command local dev (Postgres + hot-reload API + worker + web)
│   ├── gen-feature.sh    # Scaffolds a full-stack CRUD feature across backend, SQL, OpenAPI, Postman, and Vue
│   ├── gen-keys.sh       # Generates local RS256 keys for JWT signing
│   ├── init-project.sh   # Renames this template for a new project
│   ├── run-contract-tests.sh # Runs Newman contract tests against cmd/mock
│   └── test-generator.sh # Verifies the feature generator on a temp copy
├── docker-compose.yml    # Postgres + Go API + worker + optional Redis and mock + web app
└── Makefile              # Common dev, test, lint, contract, feature, init, and build commands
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
- **Second member (mock only):** `alex@example.com` / `AlexPass123!`

Open interactive API docs at `http://localhost:8081/docs` (or `http://localhost:8080/docs` when running `make api`).

## One-command full local dev (with Postgres)

Run everything together in one terminal with clean Ctrl+C shutdown:

```bash
make dev
```

This generates local JWT keys and `.env` files if missing, starts Postgres via Docker Compose, launches the Go API with `air` hot reload (when installed) or `go run`, starts the background worker, and starts the Vite dev server.

To run individual backend commands instead, `backend/.env` is loaded automatically outside production:

```bash
make gen-keys
cp backend/.env.example backend/.env
docker compose up -d postgres
make migrate
make seed
make api
make worker
```

To create a real admin account (works in production too, where `make seed` is blocked):

```bash
ADMIN_PASSWORD='YourStrongPassword123!' make create-admin EMAIL=admin@mycompany.com NAME="Site Admin"
```

If `ADMIN_PASSWORD` is not set, the command prompts for a password.

## Add a new CRUD feature in one command

Generate a complete working feature (domain model, use case + test, Postgres + memory repos, REST handlers, SQL migration, OpenAPI paths/schemas, Postman requests, typed Vue API client + page + route):

```bash
make feature NAME=invoice DRY_RUN=1
make feature NAME=invoice
make api-gen
```

Verify the generator at any time with `make test-generator`.

## Contract sync, docs, and testing

- **Interactive API docs:** `GET /docs` serves Scalar API Reference from `GET /openapi.yaml` when `ENABLE_DOCS=true` (enabled by default outside production).
- **Generate frontend TypeScript types from OpenAPI:** `make api-gen`
- **Run unit tests (Go + Vitest):** `make test`
- **Run Postman/Newman contract tests against the local fake backend:** `make test-contract`
- **Run feature generator check:** `make test-generator`
- **Run real Postgres integration tests:**
  ```bash
  TEST_DATABASE_URL="postgres://app:app@127.0.0.1:5432/app_test?sslmode=disable" make test-integration
  ```
- **Lint and format checks (Go vet + golangci-lint + Vue ESLint + Prettier):** `make lint`
- **Starter Playwright E2E test:** `cd hgunified-web && npm run test:e2e`

## Security and production features included

- **Draft privacy:** Public `GET /v1/posts`, `GET /v1/posts/{id}`, and gRPC `GetPosts` return only published posts. Authors and admins read drafts through authenticated `GET /v1/posts/mine` or `GET /v1/posts/{id}` with a Bearer token.
- **RBAC with live role checks:** `admin` and `member` roles in Postgres and RS256 JWT claims. Admin endpoints (`/v1/admin/users`, `/v1/admin/users/{id}/role`, `/v1/admin/audit-logs`) check the live role in the database so role removal takes effect right away.
- **Trusted proxies and rate limiting:** `X-Forwarded-For` and `X-Real-IP` are trusted only for IPs or CIDRs in `TRUSTED_PROXIES` (empty by default). The in-memory cache cleans up expired entries automatically.
- **Strict config validation:** Unknown `APP_ENV` values, invalid booleans/numbers/durations, and unsafe or wildcard CORS origins in production fail fast at startup.
- **Audit logs, metrics, and tracing:** Automatic audit records, Prometheus `GET /metrics`, and OpenTelemetry tracing with `X-Trace-Id` headers.
- **Background worker (`cmd/worker`):** Postgres-backed job queue with retries, backoff, and starter handlers for `email.welcome`, `webhook.dispatch`, and `token.cleanup`.
- **Optional Redis:** Set `REDIS_URL` to share rate limits and short-lived post caches across multiple API instances.
- **AI-ready docs:** See [AGENTS.md](./AGENTS.md), [CLAUDE.md](./CLAUDE.md), and `.cursor/rules/`.

## Start a new project from this template

Preview what will change with `DRY_RUN=1`, then rename the Go module, app name, and deployment files in one command:

```bash
make init NAME=my-app MODULE=github.com/my-org/my-app DRY_RUN=1
make init NAME=my-app MODULE=github.com/my-org/my-app
```

## Docker Compose and Dev Container

```bash
make gen-keys
make docker-up
```

To also start Redis for shared rate limiting and caching:

```bash
REDIS_URL=redis://redis:6379/0 docker compose --profile redis up --build
```

To open the repo in a preconfigured dev container (Go, Node 22, Postgres, and Air), use **Reopen in Container** in VS Code or Cursor with `.devcontainer/devcontainer.json`.

## Full Auth, Mailer, and Sessions

- Password reset: `POST /v1/auth/password/forgot` (always 202 with the same body) and `POST /v1/auth/password/reset` (single-use hashed token, 30 minute expiry, revokes all active sessions).
- Email verification: verification token on signup, `POST /v1/auth/email/verify`, `POST /v1/auth/email/resend`, and `REQUIRE_EMAIL_VERIFICATION` (default false).
- Social sign-in: Google and GitHub OAuth2 with PKCE and state cookie (`GET /v1/auth/providers`, `GET /v1/auth/oauth/{provider}/start`, `GET /v1/auth/oauth/{provider}/callback`). Enabled only when client ID and secret are set, and faked automatically in `cmd/mock`.
- Sessions: `GET /v1/auth/sessions`, `DELETE /v1/auth/sessions/{id}`, and `POST /v1/auth/sessions/revoke-others`, backed by a Security page in the web app.
- Mailer: dev log mailer by default, SMTP mailer via worker jobs, and Mailpit included in `docker-compose.yml` (SMTP on port 1025, web UI on port 8025).

## Teams and File Uploads

- **Multi-tenant teams**: Every account gets a personal team on signup. Users can create shared teams, invite teammates by email with single-use 7-day tokens, manage `owner`, `admin`, and `member` roles, and switch teams via the sidebar or `X-Team-ID` header (`x-team-id` in gRPC). Team-scoped repositories require a `domain.TeamScope` value to prevent cross-team leaks.
- **S3 file uploads and avatars**: Clients request a 5-minute signed PUT URL from `POST /v1/uploads`, upload directly to S3 or another S3-compatible service (or `/mock-storage/` on `cmd/mock`), verify via `POST /v1/uploads/{id}/complete`, and attach avatars via `PATCH /v1/users/me/avatar`. Local Docker Compose includes RustFS on ports 9000 (API) and 9001 (console), with automatic bucket setup and CORS by the one-shot `s3-init` service.
