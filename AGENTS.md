# AGENTS.md

Guide for engineers and coding agents working in `hg-unified`.

## Project overview

`hg-unified` is a full-stack starter template with:

- **Backend (`backend/`)**: Go 1.26+ REST and gRPC API, Postgres (`pgx/v5`), background worker, optional Redis, Prometheus metrics, OpenTelemetry tracing, and an in-memory mock server (`cmd/mock`).
- **Web app (`hgunified-web/`)**: Vue 3, Vite, strict TypeScript, Tailwind CSS 4, Pinia, `vue-i18n` (English and Vietnamese), Vitest, and Playwright.
- **Contracts (`contracts/`)**: `openapi.yaml` (source of truth for REST) and `protos/posts.proto` (source of truth for gRPC).
- **Mocks (`mocks/postman/`)**: Postman collection with saved examples and 3 environments, verified by Newman.

## Architecture and layer rules

Backend dependencies flow inward. Never break these rules:

1. `internal/domain`: Pure Go structs and repository interfaces. Only import Go standard library packages like `context` and `time`. Never import HTTP, gRPC, SQL, or external frameworks.
2. `internal/usecase`: Business rules, validation, ownership checks, RBAC, and audit logging. Depend only on `internal/domain` interfaces and shared helpers in `internal/platform`.
3. `internal/repository/postgres` and `internal/repository/memory`: Implement `internal/domain` repository interfaces. Both must behave the same way so `cmd/mock` matches `cmd/api`.
4. `internal/transport/http` and `internal/transport/grpc`: Parse requests, run auth and RBAC middleware, call use cases, and return standard JSON envelopes (`{data}`, `{data, pagination}`, or `{error}`) or gRPC statuses.
5. `cmd/`: Composition roots only (`api`, `mock`, `worker`, `migrate`, `seed`, `createadmin`). Wire dependencies here, not in `internal/`.

Frontend rules:

1. Organize code by feature under `hgunified-web/src/features/<feature>/`. Keep shared HTTP client, generated types, and UI primitives in `hgunified-web/src/shared/`.
2. Derive domain types from `src/shared/api/generated.ts` (generated from `contracts/openapi.yaml`). Never hand-edit `generated.ts`.
3. Keep TypeScript strict. Avoid `any`.

## Key commands

Run from the repo root:

- `make dev`: Start Postgres, Go API with hot reload (`air`), background worker, and Vue dev server in one terminal.
- `make mock`: Run the local stateful fake Go backend on `:8081` (no database or keys needed).
- `make api`: Run the real Go API on `:8080` (auto-loads `backend/.env` outside production).
- `make worker`: Run the background job worker.
- `make migrate`: Apply pending SQL migrations without seeding demo data.
- `make seed`: Seed local dev demo accounts (blocked when `APP_ENV=production`).
- `make create-admin EMAIL=admin@example.com`: Create the first real admin account.
- `make api-gen`: Regenerate `hgunified-web/src/shared/api/generated.ts` from `contracts/openapi.yaml`.
- `make feature NAME=invoice`: Generate a complete CRUD feature across backend, SQL migration, OpenAPI, Postman, and Vue. Add `DRY_RUN=1` to preview.
- `make test`: Run Go unit tests with race detector and Vitest unit tests.
- `make test-contract`: Run Newman contract tests against `cmd/mock`.
- `make test-generator`: Verify the feature generator on a temporary copy of the repo.
- `make lint`: Run `go vet`, `golangci-lint` (when installed), `vue-tsc`, ESLint, and Prettier check.

## How to add a new feature

The fastest way is the built-in generator:

```bash
make feature NAME=invoice DRY_RUN=1
make feature NAME=invoice
make api-gen
```

If you build a feature by hand, follow the `posts` pattern in this order:

1. **Domain**: Add the model, filter struct, and repository interface in `backend/internal/domain/`.
2. **Migration**: Add matching `NNNN_create_<plural>.up.sql` and `.down.sql` files in `backend/migrations/`.
3. **Repositories**: Implement the interface in `backend/internal/repository/postgres/` and `backend/internal/repository/memory/`.
4. **Use case**: Add validation, ownership and admin checks, and audit logging in `backend/internal/usecase/<feature>/`, plus unit tests in `service_test.go`.
5. **HTTP transport**: Add handlers in `backend/internal/transport/http/` and wire routes in `router.go`, `cmd/api/main.go`, and `cmd/mock/main.go`.
6. **Contract and mocks**: Add paths and schemas to `contracts/openapi.yaml`, run `make api-gen`, and add requests to `mocks/postman/hg-unified.postman_collection.json`.
7. **Web app**: Add the API client and Vue page in `hgunified-web/src/features/<plural>/`, then register the route in `src/app/router.ts` and sidebar link in `src/app/AppSidebar.vue`.

## Security and coding style

- Never commit `.env` files, private keys, or hardcoded secrets.
- Public list and read endpoints must not expose private or draft records.
- Admin routes use `RequireRole` with live database role checks so role removal takes effect right away.
- Forwarded IP headers (`X-Forwarded-For`, `X-Real-IP`) are trusted only for proxies listed in `TRUSTED_PROXIES`.
- Write comments, READMEs, and docs in simple, natural English. Avoid em dashes, en dashes as punctuation, and semicolons in prose.

## Testing expectations before finishing changes

1. Backend: `cd backend && go vet ./... && go test -race -count=1 ./...` and verify all binaries in `./cmd/...` build.
2. Contracts: `./scripts/run-contract-tests.sh` passes against `cmd/mock`.
3. Frontend: `cd hgunified-web && npm run api:gen && npm run typecheck && npm run lint && npm run format:check && npm run test && npm run build`.
4. If you changed the generator or wiring markers, run `./scripts/test-generator.sh`.

## Go Version and Auth Rules

- `backend/go.mod` is the single source of truth for the Go version. Run `./scripts/check-go-version.sh` whenever updating Go.
- Auth endpoints use httpOnly `hg_refresh_token` cookies scoped to `/v1/auth` with `X-CSRF-Token` double-submit checks for browsers, and still accept JSON body refresh tokens for non-browser clients.
- Password reset, email verification, and social OAuth providers live in `backend/internal/usecase/auth/` and `backend/internal/platform/mailer/`.

## Multi-tenant team scoping

- Every user gets a personal team on signup (including social sign-in, `cmd/seed`, and `cmd/createadmin`).
- Active team is selected via the `X-Team-ID` HTTP header or `x-team-id` gRPC metadata. When absent, the middleware defaults to the user's personal team.
- Team-scoped repositories require a `domain.TeamScope` value type argument on every query so a handler or use case cannot accidentally skip the `team_id` filter.
- Platform roles (`admin`, `member`) stay separate from team roles (`owner`, `admin`, `member`).
- Generated features from `scripts/gen-feature.sh` are team-scoped by default, with a `team_id` column, `domain.TeamScope` repository methods, `requireTeam` HTTP middleware, and a cross-team isolation unit test.

## File uploads and adding a new upload purpose

- Object storage lives behind `internal/platform/storage.Driver` (`PresignPut`, `PresignGet`, `Head`, `Delete`).
- Production uses S3 or another S3-compatible service configured by `S3_ENDPOINT`, `S3_PUBLIC_ENDPOINT`, `S3_REGION`, `S3_BUCKET`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`, and `S3_USE_PATH_STYLE`.
- `cmd/mock` and tests use `storage.MemoryDriver` mounted at `/mock-storage/` so signed PUT and GET uploads work end to end without RustFS. Local Docker Compose runs RustFS as the `s3` service, and `s3-init` creates the bucket and sets CORS.
- The storage driver uses minio-go as a generic S3 client.
- To add a new upload purpose:
  1. Add a constant and `PurposeRule` entry (allowed MIME types and max byte size) to `DefaultPurposeRules` in `backend/internal/usecase/upload/service.go`.
  2. Add the new purpose value to the `/v1/uploads` enum in `contracts/openapi.yaml` and run `npm run api:gen` in `hgunified-web`.
  3. Reference the uploaded file's ID from your domain table once `POST /v1/uploads/{id}/complete` marks it `ready`.
  4. Stale `pending` uploads older than 24 hours are removed automatically by the `uploads.cleanup` background worker job.
