.PHONY: gen-keys api mock seed worker migrate web dev api-gen test test-contract test-integration lint build init docker-up docker-down

gen-keys:
	./scripts/gen-keys.sh

api:
	cd backend && go run ./cmd/api

mock:
	cd backend && go run ./cmd/mock

seed:
	cd backend && go run ./cmd/seed

worker:
	cd backend && go run ./cmd/worker

migrate:
	cd backend && AUTO_MIGRATE=true go run ./cmd/seed

web:
	cd hgunified-web && npm run dev

dev:
	@echo "Run 'make mock' in terminal 1 and 'make web' in terminal 2 (or 'make api' for Postgres mode)."

api-gen:
	cd hgunified-web && npm run api:gen

test:
	cd backend && go test -race ./...
	cd hgunified-web && npm run test

test-contract:
	./scripts/run-contract-tests.sh

test-integration:
	cd backend && go test -tags=integration -v ./internal/repository/postgres

lint:
	cd backend && go vet ./... && (command -v golangci-lint >/dev/null 2>&1 && golangci-lint run || echo "golangci-lint not installed; skipped")
	cd hgunified-web && npm run typecheck && npm run lint && npm run format:check

build:
	cd backend && go build ./cmd/api ./cmd/mock ./cmd/seed ./cmd/worker
	cd hgunified-web && npm run build

init:
	@if [ -z "$(NAME)" ] || [ -z "$(MODULE)" ]; then \
		echo "Usage: make init NAME=my-app MODULE=github.com/org/my-app [DRY_RUN=1]"; \
		exit 1; \
	fi
	@./scripts/init-project.sh --name "$(NAME)" --module "$(MODULE)" $(if $(DRY_RUN),--dry-run,)

docker-up:
	docker compose up --build

docker-down:
	docker compose down
