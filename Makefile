.PHONY: gen-keys api mock seed migrate create-admin worker web dev api-gen feature test test-contract test-integration test-generator lint build init docker-up docker-down

gen-keys:
	./scripts/gen-keys.sh

api:
	cd backend && go run ./cmd/api

mock:
	cd backend && go run ./cmd/mock

migrate:
	cd backend && go run ./cmd/migrate

seed:
	cd backend && go run ./cmd/seed

create-admin:
	@if [ -z "$(EMAIL)" ]; then \
		echo "Usage: make create-admin EMAIL=admin@example.com [NAME='Site Admin'] [PROMOTE=1]"; \
		exit 1; \
	fi
	cd backend && go run ./cmd/createadmin --email "$(EMAIL)" $(if $(NAME),--name "$(NAME)",) $(if $(PROMOTE),--promote,)

worker:
	cd backend && go run ./cmd/worker

web:
	cd hgunified-web && npm run dev

dev:
	./scripts/dev.sh

api-gen:
	cd hgunified-web && npm run api:gen

feature:
	@if [ -z "$(NAME)" ]; then \
		echo "Usage: make feature NAME=invoice [DRY_RUN=1]"; \
		exit 1; \
	fi
	@./scripts/gen-feature.sh --name "$(NAME)" $(if $(DRY_RUN),--dry-run,)

test:
	cd backend && go test -race ./...
	cd hgunified-web && npm run test

test-contract:
	./scripts/run-contract-tests.sh

test-integration:
	cd backend && go test -tags=integration -v ./internal/repository/postgres

check-go-version:
	./scripts/check-go-version.sh

test-generator:
	./scripts/test-generator.sh

lint:
	cd backend && go vet ./... && (command -v golangci-lint >/dev/null 2>&1 && golangci-lint run || echo "golangci-lint not installed, skipped")
	cd hgunified-web && npm run typecheck && npm run lint && npm run format:check

build:
	cd backend && go build ./cmd/api ./cmd/mock ./cmd/seed ./cmd/worker ./cmd/migrate ./cmd/createadmin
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
