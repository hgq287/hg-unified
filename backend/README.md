# Backend (Go)

Clean-architecture Go backend with REST and gRPC APIs, role-based access control (RBAC), audit logs, Prometheus metrics, OpenTelemetry tracing, a background worker, optional Redis caching and rate limiting, and a stateful local mock server.

## Folder layout

- `cmd/api`: Real server backed by Postgres (REST on `:8080`, gRPC on `:50051`).
- `cmd/mock`: Local fake server backed by an in-memory store (REST on `:8081`, gRPC on `:50052`). Remembers all changes while running.
- `cmd/migrate`: Runs pending SQL migrations without inserting demo data.
- `cmd/seed`: Seeds Postgres with local dev demo accounts, a sample post, and an OAuth client. Blocked when `APP_ENV=production`.
- `cmd/createadmin`: Creates the first real admin account (or promotes an existing user with `--promote`).
- `cmd/worker`: Background job worker for welcome emails, webhooks, and cleaning up expired tokens.
- `internal/config`: Environment variable loader (with local `.env` support outside production) and strict startup validation.
- `internal/domain`: Pure data models and repository interfaces (no framework imports).
- `internal/usecase`: Business rules for `auth`, `user`, `post`, and `audit`.
- `internal/repository/postgres`: Postgres repositories using `pgx/v5` (including `FOR UPDATE SKIP LOCKED` job claiming).
- `internal/repository/memory`: Thread-safe in-memory repositories for `cmd/mock` and tests.
- `internal/transport/http`: HTTP router, live RBAC, trusted-proxy rate limiting, tracing, metrics, and JSON handlers.
- `internal/transport/grpc`: `PostService` gRPC server with RS256 auth and tracing interceptors.
- `internal/worker`: Background job runner with retries, exponential backoff, and starter handlers.
- `internal/platform`: Shared helpers (logging, errors, Postgres pool and migrations, JWT, bcrypt, cache/Redis, telemetry).
- `migrations`: Embedded SQL migrations tracked in `schema_migrations`.

## Quick start (no database needed)

```bash
go run ./cmd/mock
```

Demo accounts:
- Admin: `admin@example.com` / `Password123!`
- Member: `demo@example.com` / `DemoPass123!`
- Second member: `alex@example.com` / `AlexPass123!`

## Security and production features

- **Draft privacy:** Public `GET /v1/posts`, `GET /v1/posts/{id}`, and gRPC `GetPosts` return only published posts. Authenticated authors and admins read drafts through `GET /v1/posts/mine` or `GET /v1/posts/{id}` with a Bearer token.
- **Roles and permissions (RBAC):** Users have a `role` (`admin` or `member`). Admin routes (`GET /v1/admin/users`, `PATCH /v1/admin/users/{id}/role`, `GET /v1/admin/audit-logs`) check the live database role on every request.
- **Trusted proxies:** Set `TRUSTED_PROXIES` to a comma-separated list of proxy IPs or CIDRs. When empty, `X-Forwarded-For` and `X-Real-IP` are ignored.
- **JWT checks:** RS256 access tokens verify signature, issuer (`JWT_ISSUER`), and required expiration (`exp`). Startup checks that the private and public keys match.
- **Audit logs:** Security and data events (`auth.signup`, `auth.signin`, `auth.signout`, `user.role_updated`, `post.created`, `post.updated`, `post.deleted`) are recorded with actor ID, target, request ID, and client IP.
- **Metrics and tracing:** Prometheus metrics are served at `GET /metrics`. OpenTelemetry tracing adds `X-Trace-Id` response headers and `trace_id` log fields when tracing is enabled.
- **Background worker (`cmd/worker`):** Polls `background_jobs` safely across multiple worker instances, retries failed jobs with exponential backoff, and runs starter handlers for `email.welcome` (logs as a drop-in hook for SMTP/Resend/SES), `webhook.dispatch`, and periodic `token.cleanup`.
- **Optional Redis:** Leave `REDIS_URL` empty to use the built-in in-memory cache (with automatic expired entry cleanup). Set `REDIS_URL` to share rate limits and short-lived post caches across API instances.

## Running with Postgres

1. Generate local RS256 keys from the repo root:
   ```bash
   ./scripts/gen-keys.sh
   ```
2. Copy `.env.example` to `.env` and make sure Postgres is running. Local commands load `backend/.env` automatically when `APP_ENV` is not `production`.
3. Run migrations (optional when `AUTO_MIGRATE=true`):
   ```bash
   go run ./cmd/migrate
   ```
4. Start the API server (or use `air -c .air.toml` for hot reload):
   ```bash
   go run ./cmd/api
   ```
5. Start the background worker in another terminal:
   ```bash
   go run ./cmd/worker
   ```
6. Optional: seed local demo data or create a real admin:
   ```bash
   go run ./cmd/seed
   ADMIN_PASSWORD='StrongPassword123!' go run ./cmd/createadmin --email admin@mycompany.com --name "Site Admin"
   ```

## Tests, docs, and linting

- **Unit tests:** `go vet ./...` and `go test -race ./...`
- **Interactive docs (`/docs`):** Both `cmd/api` and `cmd/mock` serve Scalar API Reference at `GET /docs` and the spec at `GET /openapi.yaml` when `ENABLE_DOCS=true` (default outside production).
- **Go linting:** Configured in `.golangci.yml`. Run `go vet ./...` or `golangci-lint run`.
- **Real Postgres integration tests:**
  ```bash
  TEST_DATABASE_URL="postgres://app:app@127.0.0.1:5432/app_test?sslmode=disable" go test -tags=integration -v ./internal/repository/postgres
  ```

## Worker Leases and Migration Safety

- Background jobs use a lease (`locked_until` and `worker_id`). Running workers renew the lease on a heartbeat, a reaper requeues jobs with expired leases, graceful shutdown releases in-flight jobs back to `pending`, and jobs past `max_attempts` move to `dead`.
- `MigrateUp` holds a Postgres advisory lock (`pg_advisory_lock`) so concurrent startups wait safely. `AUTO_MIGRATE` defaults to `false` in production and `true` in local development.

## Teams, Invites, and Storage

- **Migrations**: `0005_teams_and_files.up.sql` adds `teams`, `team_members`, `team_invites`, `files`, `posts.team_id`, and `users.avatar_file_id`.
- **Team scoping**: Pass `X-Team-ID` (REST) or `x-team-id` (gRPC). Without the header, requests default to the signed-in user's personal team.
- **S3-compatible storage**: Local Docker Compose uses RustFS (`s3`) and a one-shot bucket setup service (`s3-init`). The backend uses minio-go as a generic S3 client. Set `S3_ENDPOINT`, `S3_PUBLIC_ENDPOINT`, `S3_REGION`, `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`, and `S3_USE_PATH_STYLE`. When `S3_ENDPOINT` is empty or on `cmd/mock`, the in-memory storage driver serves signed URLs under `/mock-storage/`.
- **Worker jobs**: `email.team_invite` sends invite emails and `uploads.cleanup` deletes stale pending uploads older than 24 hours.
