.PHONY: run test test-integration loadgen migrate migrate-down down build dev demo setup lint

# Load environment variables from .env if present
ifneq (,$(wildcard .env))
    include .env
    export
endif

run: ## Start postgres + migrate + API via docker-compose
	docker compose up --build

down: ## Stop and remove containers and volumes
	docker compose down -v

setup: ## Copy .env.example to .env for first-time setup
	@test -f .env || cp .env.example .env
	@echo "Created .env — edit POSTGRES_PASSWORD and other secrets before running."

build: ## Build all binaries
	go build -o bin/server ./cmd/server
	go build -o bin/migrate ./cmd/migrate
	go build -o bin/loadgen ./cmd/loadgen

test: ## Run unit tests
	go test ./internal/... -v -count=1

test-integration: ## Run integration tests (requires running postgres + migrations)
	go test ./test/integration/... -v -count=1 -tags=integration

migrate: ## Apply all pending migrations
	go run ./cmd/migrate up

migrate-down: ## Roll back the last migration
	go run ./cmd/migrate down

migrate-version: ## Show current migration version
	go run ./cmd/migrate version

dev: ## Run API locally (postgres + migrations must be running)
	go run ./cmd/server

demo: ## Create, publish, and submit a demo form
	@./scripts/demo.sh

loadgen: ## Run burst load test (requires FORM_ID env var)
	go run ./cmd/loadgen -form "$(FORM_ID)" -n 1000 -c 50

lint: ## Run go vet and static analysis
	go vet ./...
	go fmt ./...

.DEFAULT_GOAL := help
help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'
