.PHONY: gen-keys api mock seed worker migrate web dev test lint build docker-up docker-down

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

test:
	cd backend && go test -race ./...
	cd hgunified-web && npm run test

lint:
	cd backend && go vet ./...
	cd hgunified-web && npm run typecheck

build:
	cd backend && go build ./cmd/api ./cmd/mock ./cmd/seed ./cmd/worker
	cd hgunified-web && npm run build

docker-up:
	docker compose up --build

docker-down:
	docker compose down
