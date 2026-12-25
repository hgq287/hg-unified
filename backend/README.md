# Backend (Go)

Clean-architecture Go backend providing both REST and gRPC APIs, plus a stateful local mock server that runs without a database.

## Folder layout

- `cmd/api` — Real server backed by Postgres (REST on `:8080`, gRPC on `:50051`).
- `cmd/mock` — Local fake server backed by an in-memory store (REST on `:8081`, gRPC on `:50052`). Remembers all changes while running.
- `cmd/seed` — Seeds Postgres with a demo user, sample post, and OAuth client.
- `internal/config` — Environment variable loader with startup validation.
- `internal/domain` — Pure data models and repository interfaces (no framework imports).
- `internal/usecase` — Business rules for `auth`, `user`, and `post`.
- `internal/repository/postgres` — Postgres repositories using `pgx/v5`.
- `internal/repository/memory` — Thread-safe in-memory repositories for `cmd/mock` and tests.
- `internal/transport/http` — HTTP router, middleware, and JSON handlers.
- `internal/transport/grpc` — `PostService` gRPC server and RS256 auth interceptors.
- `internal/platform` — Shared helpers (logging, errors, Postgres pool/migrations, JWT, bcrypt).
- `migrations` — Embedded SQL migrations.

## Quick start (no database needed)

```bash
go run ./cmd/mock
```

Demo login: `demo@example.com` / `DemoPass123!`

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
4. Optional: seed demo data:
   ```bash
   go run ./cmd/seed
   ```

## Tests

```bash
go vet ./...
go test -race ./...
```
