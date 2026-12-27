# Backend (Go)

Clean-architecture Go backend with REST and gRPC APIs, role-based access control (RBAC), audit logs, Prometheus metrics, OpenTelemetry tracing, a background worker, optional Redis caching/rate limiting, and a stateful local mock server.

## Folder layout

- `cmd/api` — Real server backed by Postgres (REST on `:8080`, gRPC on `:50051`).
- `cmd/mock` — Local fake server backed by an in-memory store (REST on `:8081`, gRPC on `:50052`). Remembers all changes while running.
- `cmd/seed` — Seeds Postgres with admin and member demo accounts, a sample post, and an OAuth client.
- `cmd/worker` — Background job worker for welcome emails, webhooks, and cleaning up expired tokens.
- `internal/config` — Environment variable loader with startup validation.
- `internal/domain` — Pure data models and repository interfaces (no framework imports).
- `internal/usecase` — Business rules for `auth`, `user`, `post`, and `audit`.
- `internal/repository/postgres` — Postgres repositories using `pgx/v5` (including `FOR UPDATE SKIP LOCKED` job claiming).
- `internal/repository/memory` — Thread-safe in-memory repositories for `cmd/mock` and tests.
- `internal/transport/http` — HTTP router, RBAC/tracing/metrics/rate-limit middleware, and JSON handlers.
- `internal/transport/grpc` — `PostService` gRPC server with RS256 auth and tracing interceptors.
- `internal/worker` — Background job runner with retries, exponential backoff, and built-in handlers.
- `internal/platform` — Shared helpers (logging, errors, Postgres pool/migrations, JWT, bcrypt, cache/Redis, telemetry).
- `migrations` — Embedded SQL migrations tracked in `schema_migrations`.

## Quick start (no database needed)

```bash
go run ./cmd/mock
```

Demo accounts:
- Admin: `admin@example.com` / `Password123!`
- Member: `demo@example.com` / `DemoPass123!`

## Production features

- **Roles & permissions (RBAC):** Users have a `role` (`admin` or `member`, stored in the database and inside RS256 access tokens). Admins can access `GET /v1/admin/users`, `PATCH /v1/admin/users/{id}/role`, and `GET /v1/admin/audit-logs`, and can edit or delete any post. Members can only edit or delete their own posts.
- **Audit logs:** Important events (`auth.signup`, `auth.signin`, `auth.signout`, `user.role_updated`, `post.created`, `post.updated`, `post.deleted`) are recorded automatically with actor ID, target, request ID, and client IP.
- **Metrics & tracing:** Prometheus metrics are exposed at `GET /metrics` (`http_requests_total`, `http_request_duration_seconds`, `http_requests_in_flight`, `background_jobs_total`, and Go runtime stats). OpenTelemetry tracing attaches an `X-Trace-Id` response header and `trace_id` log field to every request. Set `OTEL_EXPORTER_OTLP_ENDPOINT` to export spans to an OTLP collector.
- **Background worker (`cmd/worker`):** Polls `background_jobs` safely across multiple worker instances, retries failed jobs with exponential backoff, and runs built-in handlers for `email.welcome`, `webhook.dispatch`, and periodic `token.cleanup`.
- **Optional Redis:** Leave `REDIS_URL` empty to use the built-in in-memory cache and rate limiter. Set `REDIS_URL` (for example `redis://localhost:6379/0`) to share rate limits and short-lived post caches across multiple API instances.

## Running with Postgres

1. Generate local RS256 keys from the repo root:
   ```bash
   ./scripts/gen-keys.sh
   ```
2. Copy `.env.example` to `.env` and make sure Postgres is running.
3. Start the API server (migrations run automatically when `AUTO_MIGRATE=true`):
   ```bash
   go run ./cmd/api
   ```
4. Start the background worker in another terminal:
   ```bash
   go run ./cmd/worker
   ```
5. Optional: seed demo data:
   ```bash
   go run ./cmd/seed
   ```

## Tests

```bash
go vet ./...
go test -race ./...
```

## Interactive API docs, linting, and Postgres integration tests

- **Interactive docs (`/docs`):** Both `cmd/api` and `cmd/mock` serve Scalar API Reference at `GET /docs` and the spec at `GET /openapi.yaml` when `ENABLE_DOCS=true` (default outside production). Set `ENABLE_DOCS=false` in production to return `404`.
- **Go linting:** Configured in `.golangci.yml` (`govet`, `errcheck`, `staticcheck`, `ineffassign`, `unused`, `misspell`). Run `go vet ./...` or `golangci-lint run`.
- **Real Postgres integration tests:** Tagged with `//go:build integration` in `internal/repository/postgres/integration_test.go`. Run with:

```bash
TEST_DATABASE_URL="postgres://app:app@127.0.0.1:5432/app_test?sslmode=disable" go test -tags=integration -v ./internal/repository/postgres
```
