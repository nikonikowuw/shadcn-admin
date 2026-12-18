SHELL := /usr/bin/env bash
.DEFAULT_GOAL := help

APP_NAME ?= tianshu
BIN_DIR ?= bin
SERVER_PKG := ./server/cmd/server
CONFIG_FILE ?= server/configs/config.yaml
TEST_DATABASE_URL ?= postgres://tianshu:tianshu@localhost:5432/tianshu_test?sslmode=disable

.PHONY: help init clean-example hooks db-up db-down migrate-up sqlc sqlc-verify fmt lint vuln test-unit test-int test-browser-install check dev-server dev build-server build clean

help: ## Show available make targets
	@grep -E '^[a-zA-Z0-9_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2}'

init: ## Initialize starter for a new project (NAME=myapp MODULE=github.com/org/myapp)
	@./scripts/init.sh "$(NAME)" "$(MODULE)" "$(TITLE)"

clean-example: ## Remove the sample 'item' module while keeping auth, platform, and UI shell
	@./scripts/clean-example.sh

hooks: ## Enable repository git hooks (.githooks) and commit template
	@chmod +x .githooks/pre-commit .githooks/commit-msg
	@git config core.hooksPath .githooks
	@git config commit.template .gitmessage
	@echo "Git hooks enabled at .githooks (commit template: .gitmessage)"

db-up: ## Start local PostgreSQL container (dev + test databases)
	@docker compose up -d postgres
	@until docker compose exec -T -e PGPASSWORD=$${POSTGRES_PASSWORD:-tianshu} postgres psql -h 127.0.0.1 -U $${POSTGRES_USER:-tianshu} -d $${POSTGRES_DB:-tianshu} -c "SELECT 1" >/dev/null 2>&1; do sleep 1; done
	@docker compose exec -T -e PGPASSWORD=$${POSTGRES_PASSWORD:-tianshu} postgres psql -h 127.0.0.1 -U $${POSTGRES_USER:-tianshu} -d $${POSTGRES_DB:-tianshu} -tc "SELECT 1 FROM pg_database WHERE datname = 'tianshu_test'" | grep -q 1 || \
		docker compose exec -T -e PGPASSWORD=$${POSTGRES_PASSWORD:-tianshu} postgres psql -h 127.0.0.1 -U $${POSTGRES_USER:-tianshu} -d $${POSTGRES_DB:-tianshu} -c "CREATE DATABASE tianshu_test" >/dev/null

db-down: ## Stop local PostgreSQL container
	@docker compose down

migrate-up: ## Run embedded goose database migrations against configured database (reads .env + config.yaml)
	@go run $(SERVER_PKG) -config $(CONFIG_FILE) -migrate-only

sqlc: ## Generate per-module typed pgx/v5 queries from server/migrations and module queries.sql
	@sqlc generate

sqlc-verify: ## Verify sqlc schema/queries (sqlc vet) and generated code is up to date (sqlc diff)
	@sqlc vet
	@sqlc diff

fmt: ## Format Go source files with golangci-lint formatters
	@golangci-lint fmt ./...

lint: ## Run Go static analysis, style, and depguard architecture checks
	@golangci-lint run ./...

vuln: ## Scan Go dependencies for known CVEs (requires govulncheck; fails if missing)
	@if ! command -v govulncheck >/dev/null 2>&1; then \
		echo "govulncheck not installed; install with: go install golang.org/x/vuln/cmd/govulncheck@v1.11.0" >&2; \
		exit 1; \
	fi
	@govulncheck ./...

test-unit: ## Run pure unit tests without external dependencies
	@go test -race -count=1 ./...

test-int: ## Run real PostgreSQL integration tests (requires running test database)
	@TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -race -count=1 -tags=integration ./...

test-browser-install: ## Install Playwright Chromium required by frontend Vitest browser mode
	@if [ ! -f web/package.json ]; then echo "web/package.json not found" >&2; exit 1; fi
	@pnpm --dir web run test:browser:install

check: sqlc-verify lint test-unit ## Run full quality gate (sqlc + lint + Go unit tests + frontend check; install Playwright Chromium first)
	@if [ -f web/package.json ]; then \
		pnpm --dir web run check; \
	fi

dev-server: ## Run Go backend server locally
	@go run $(SERVER_PKG) -config $(CONFIG_FILE)

dev: ## Run Go backend (air hot reload when installed) and Vite frontend; start DB and run migrations first (make db-up && make migrate-up)
	@set -euo pipefail; \
	trap 'kill 0' INT TERM EXIT; \
	if command -v air >/dev/null 2>&1; then \
		air & \
	else \
		go run $(SERVER_PKG) -config $(CONFIG_FILE) & \
	fi; \
	pnpm --dir web run dev & \
	wait

build-server: ## Build Go server binary without embedded web assets
	@mkdir -p $(BIN_DIR)
	@CGO_ENABLED=0 go build -trimpath -o $(BIN_DIR)/$(APP_NAME) $(SERVER_PKG)

build: ## Build frontend assets (when present) and single-binary server
	@mkdir -p $(BIN_DIR)
	@if [ -f web/package.json ]; then \
		pnpm --dir web run build && \
		CGO_ENABLED=0 go build -trimpath -tags embed_web -o $(BIN_DIR)/$(APP_NAME) $(SERVER_PKG); \
	else \
		CGO_ENABLED=0 go build -trimpath -o $(BIN_DIR)/$(APP_NAME) $(SERVER_PKG); \
	fi

clean: ## Remove build artifacts
	@rm -rf $(BIN_DIR)
