SHELL := /usr/bin/env bash
.DEFAULT_GOAL := help

APP_NAME ?= tianshu
BIN_DIR ?= bin
SERVER_PKG := ./server/cmd/server
CONFIG_FILE ?= server/configs/config.yaml
TEST_DATABASE_URL ?= postgres://tianshu:tianshu@localhost:5432/tianshu_test?sslmode=disable

.PHONY: help hooks db-up db-down migrate-up sqlc sqlc-verify fmt lint vuln test-unit test-int check dev-server build-server build clean

help: ## Show available make targets
	@grep -E '^[a-zA-Z0-9_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

hooks: ## Enable repository git hooks (.githooks)
	@chmod +x .githooks/pre-commit .githooks/commit-msg
	@git config core.hooksPath .githooks
	@echo "Git hooks enabled at .githooks"

db-up: ## Start local PostgreSQL container (dev + test databases)
	@docker compose up -d postgres
	@until docker compose exec -T -e PGPASSWORD=$${POSTGRES_PASSWORD:-tianshu} postgres psql -h 127.0.0.1 -U $${POSTGRES_USER:-tianshu} -d $${POSTGRES_DB:-tianshu} -c "SELECT 1" >/dev/null 2>&1; do sleep 1; done
	@docker compose exec -T -e PGPASSWORD=$${POSTGRES_PASSWORD:-tianshu} postgres psql -h 127.0.0.1 -U $${POSTGRES_USER:-tianshu} -d $${POSTGRES_DB:-tianshu} -tc "SELECT 1 FROM pg_database WHERE datname = 'tianshu_test'" | grep -q 1 || \
		docker compose exec -T -e PGPASSWORD=$${POSTGRES_PASSWORD:-tianshu} postgres psql -h 127.0.0.1 -U $${POSTGRES_USER:-tianshu} -d $${POSTGRES_DB:-tianshu} -c "CREATE DATABASE tianshu_test" >/dev/null

db-down: ## Stop local PostgreSQL container
	@docker compose down

migrate-up: ## Run embedded goose database migrations against configured database
	@go run $(SERVER_PKG) -config $(CONFIG_FILE) -migrate-only

sqlc: ## Generate typed pgx/v5 queries from server/migrations and queries
	@if [ -d server/internal/db/queries ] && [ -n "$$(find server/internal/db/queries -name '*.sql' -print -quit)" ]; then \
		sqlc generate; \
	else \
		echo "No SQL query files yet under server/internal/db/queries; skipping sqlc generate."; \
	fi

sqlc-verify: ## Verify sqlc schema and queries compile cleanly
	@if [ -d server/internal/db/queries ] && [ -n "$$(find server/internal/db/queries -name '*.sql' -print -quit)" ]; then \
		sqlc vet; \
	else \
		echo "No SQL query files yet under server/internal/db/queries; skipping sqlc vet."; \
	fi

fmt: ## Format Go source files with golangci-lint formatters
	@golangci-lint fmt ./...

lint: ## Run Go static analysis, style, and depguard architecture checks
	@golangci-lint run ./...

vuln: ## Scan Go dependencies for known CVEs (requires govulncheck)
	@if command -v govulncheck >/dev/null 2>&1; then \
		govulncheck ./...; \
	else \
		echo "govulncheck not installed; install with: go install golang.org/x/vuln/cmd/govulncheck@latest"; \
	fi

test-unit: ## Run pure unit tests without external dependencies
	@go test -race -count=1 ./...

test-int: ## Run real PostgreSQL integration tests (requires running test database)
	@TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test -race -count=1 -tags=integration ./...

check: sqlc-verify lint test-unit ## Run full quality gate (backend + frontend once present)
	@if [ -f web/package.json ]; then \
		pnpm --dir web run check; \
	fi

dev-server: ## Run Go backend server locally
	@go run $(SERVER_PKG) -config $(CONFIG_FILE)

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
