# HookRelay — local dev. migrate runs in Docker (compose `tools` profile),
# so psql/migrate need not be installed on the host.
DATABASE_URL ?= postgres://hookrelay:hookrelay@127.0.0.1:5432/hookrelay?sslmode=disable

.PHONY: up down nuke migrate-up migrate-down psql sql-smoke help

up: ## Start Postgres (loopback-only) and wait until healthy
	docker compose up -d --wait postgres

down: ## Stop containers, keep the data volume
	docker compose down

nuke: ## Stop containers AND delete the data volume
	docker compose down -v

migrate-up: ## Apply all migrations (idempotent: prints "no change" when current)
	docker compose run --rm migrate up

migrate-down: ## Roll back the most recent migration
	docker compose run --rm migrate down 1

psql: ## Open a psql shell in the Postgres container
	docker compose exec postgres psql -U hookrelay -d hookrelay

sql-smoke: ## Run the constraint guard checks (rolls back; leaves no data)
	docker compose exec -T postgres psql -v ON_ERROR_STOP=1 -U hookrelay -d hookrelay < test/sql/constraints.sql

help: ## List targets
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'
