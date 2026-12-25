.PHONY: help all build build-backend build-frontend run run-backend run-frontend test test-backend test-backend-coverage test-frontend install-frontend lint lint-backend fmt fmt-backend docker-up docker-down docker-logs clean

# Variables
BACKEND_DIR := backend
FRONTEND_DIR := frontend
BINARY := server

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

all: build ## Build everything

# --- Backend ---

build-backend: ## Build Go backend
	cd $(BACKEND_DIR) && go build -o bin/$(BINARY) ./cmd/server

run-backend: ## Run Go backend locally
	cd $(BACKEND_DIR) && go run ./cmd/server

test-backend: ## Run backend tests
	cd $(BACKEND_DIR) && go test -v -race ./...

test-backend-coverage: ## Run backend tests with coverage
	cd $(BACKEND_DIR) && go test -v -race -coverprofile=coverage.out ./... && go tool cover -html=coverage.out -o coverage.html

lint-backend: ## Lint Go code
	cd $(BACKEND_DIR) && go vet ./...

fmt-backend: ## Format Go code
	cd $(BACKEND_DIR) && gofmt -w .

# --- Frontend ---

install-frontend: ## Install frontend dependencies
	cd $(FRONTEND_DIR) && npm ci

build-frontend: ## Build Vue frontend
	cd $(FRONTEND_DIR) && npm run build

run-frontend: ## Run frontend dev server
	cd $(FRONTEND_DIR) && npm run dev

test-frontend: ## Run frontend tests
	cd $(FRONTEND_DIR) && npm test

# --- Combined ---

build: build-backend build-frontend ## Build both backend and frontend

test: test-backend test-frontend ## Run all tests

lint: lint-backend ## Run all linters

fmt: fmt-backend ## Format all code

run: ## Show how to run both services
	@echo "Run 'make run-backend' and 'make run-frontend' in separate terminals"
	@echo "Or use 'make docker-up' for the full stack"

# --- Docker ---

docker-up: ## Start all services with Docker Compose
	docker compose -f deployments/docker-compose.yml up --build -d

docker-down: ## Stop all Docker services
	docker compose -f deployments/docker-compose.yml down

docker-logs: ## Tail Docker logs
	docker compose -f deployments/docker-compose.yml logs -f

# --- Utilities ---

clean: ## Clean build artifacts
	rm -rf $(BACKEND_DIR)/bin $(FRONTEND_DIR)/dist $(BACKEND_DIR)/coverage.*
