# hg-unified

A clean starter project with a **Go backend** (REST + gRPC + Postgres), a **Vue 3 + TypeScript web app**, an **OpenAPI 3.1 contract**, and **Postman + local Go mocks**.

## Folder map

```text
hg-unified/
├── backend/              # Clean-architecture Go backend (REST + gRPC + stateful mock)
├── hgunified-web/        # Vue 3 + Vite + TypeScript + Tailwind 4 + Pinia web app
├── contracts/
│   ├── openapi.yaml      # Single source of truth for REST endpoints
│   └── protos/posts.proto# Shared gRPC contract for PostService
├── mocks/postman/        # Postman collection, saved mock examples, and 3 environments
├── deploy/k8s/           # Kubernetes manifests for backend and web
├── scripts/gen-keys.sh   # Generates local RS256 keys for JWT signing
├── docker-compose.yml    # Postgres + Go API + optional mock + web app
└── Makefile              # Common dev, test, lint, and build commands
```

## Quick start (no database needed)

Start the local fake Go backend and the web app in two terminals:

```bash
# Terminal 1: starts fake Go backend on http://localhost:8081 (remembers changes while running)
make mock

# Terminal 2: starts Vue web app on http://localhost:5173
cd hgunified-web && cp .env.example .env.local && npm install && npm run dev
```

Sign in with the demo account:
- Email: `demo@example.com`
- Password: `DemoPass123!`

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
4. Optional: seed a demo user, sample post, and OAuth client:
   ```bash
   make seed
   ```
5. Point `hgunified-web/.env.local` at the real API:
   ```env
   VITE_API_MODE=real
   VITE_API_BASE_URL=http://localhost:8080
   ```

## Docker Compose

```bash
make gen-keys
make docker-up
```

To run only the mock backend in Docker:
```bash
docker compose --profile mock up mock
```

## Postman & mocks

See `mocks/postman/README.md` for how to import the Postman collection, start a Postman Cloud Mock Server, simulate error/delay headers (`X-Mock-Status`, `X-Mock-Delay-Ms`), and run Newman contract checks.

## gRPC

`contracts/protos/posts.proto` defines `PostService` (`CreatePost`, `UpdatePost`, and server-streaming `GetPosts`). The Go gRPC server listens on `:50051` (or `:50052` in mock mode), checks RS256 Bearer tokens via interceptors, and shares the exact same post use case as REST.

## Checks

```bash
make lint
make test
make build
```

## Start a new project from this base

1. Clone this repo and rename the Go module in `backend/go.mod` and imports.
2. Update app names in `hgunified-web/package.json`, `hgunified-web/index.html`, and `docker-compose.yml`.
3. Add new tables in `backend/migrations/`, domain models in `backend/internal/domain/`, use cases in `backend/internal/usecase/`, and handlers in `backend/internal/transport/`.
4. Update `contracts/openapi.yaml` and `mocks/postman/` to match your new endpoints.
