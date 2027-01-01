# CLAUDE.md

Read [AGENTS.md](./AGENTS.md) before making changes in this repository. It holds the full architecture rules, folder map, feature workflow, and verification steps.

Quick commands from the repo root:

- `make dev` to start Postgres, API (hot reload), worker, and web together
- `make mock` to run the local in-memory backend without Postgres
- `make feature NAME=invoice` to scaffold a full-stack CRUD feature
- `make test`, `make test-contract`, and `make lint` to verify changes
