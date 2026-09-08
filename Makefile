# DARF Club Platform — developer entrypoints.
# The whole stack runs in Docker; you do not need Go/Node/ffmpeg on the host.

COMPOSE ?= docker compose

.PHONY: help up down logs build migrate seed reset test test-backend test-frontend \
        backend-run backend-test fmt tidy ps

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

up: ## Build and start the full stack (postgres, minio, backend, frontend)
	$(COMPOSE) up -d --build
	@echo ""
	@echo "  Portal:   http://localhost:5173"
	@echo "  API:      http://localhost:8080/api/v1   (health: /healthz)"
	@echo "  MinIO:    http://localhost:9001          (minioadmin / minioadmin)"
	@echo ""
	@echo "  Next: make seed"

down: ## Stop the stack (keep volumes)
	$(COMPOSE) down

reset: ## Stop the stack and delete all data volumes
	$(COMPOSE) down -v

ps: ## Show running services
	$(COMPOSE) ps

logs: ## Tail all service logs
	$(COMPOSE) logs -f

build: ## Build all images
	$(COMPOSE) build

# The backend image's ENTRYPOINT is /app/api, so a trailing argument would be
# passed *to the server* rather than run instead of it. Both targets therefore
# override the entrypoint explicitly.
migrate: ## Apply DB migrations (also runs automatically on API boot)
	$(COMPOSE) run --rm --entrypoint /app/api backend -migrate-only

seed: ## Seed staff, 3 clubs, rosters, codes, the library, ~90 days of training
	$(COMPOSE) run --rm --entrypoint /app/seed backend

test: test-backend test-frontend ## Run all tests

# --build matters: without it `run` reuses a cached test image and silently
# tests whatever source was current when that image was last built.
test-backend: ## Run backend unit tests inside a disposable container
	$(COMPOSE) -f docker-compose.yml -f docker-compose.test.yml run --rm --build backend-test

test-frontend: ## Typecheck the React portal inside a disposable container
	$(COMPOSE) -f docker-compose.yml -f docker-compose.test.yml run --rm --build frontend-test

# ---- Host-side helpers (require a local Go toolchain) -----------------------
backend-run: ## Run the API on the host (needs local Go + reachable Postgres/MinIO)
	cd backend && go run ./cmd/api

backend-test: ## Run backend unit tests on the host
	cd backend && go test ./...

fmt: ## gofmt the backend
	cd backend && gofmt -w .

tidy: ## Tidy Go modules
	cd backend && go mod tidy
