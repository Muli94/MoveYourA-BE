# Every tool is pinned in tools.mod and runs through `go tool`, so nothing needs installing besides Go and Docker.
TOOL     := go tool -modfile=tools.mod
LOAD_ENV := set -a; [ -f .env ] && . ./.env; set +a;
COMPOSE  := docker compose -f deploy/docker-compose.yml
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS  := -s -w -X main.version=$(VERSION)

.PHONY: run build test test-integration lint fmt fmt-check generate generate-check \
        migrate-up migrate-down migrate-status vuln check db up down image contract

run: ## run the server with .env (needs the database: make db migrate-up)
	@$(LOAD_ENV) go run -ldflags "$(LDFLAGS)" ./cmd/api

build: ## build bin/api
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/api ./cmd/api

test: ## unit tests with the race detector
	go test -race ./...

test-integration: ## tests against a real PostgreSQL in Docker (testcontainers)
	go test -race -tags integration ./...

lint:
	$(TOOL) golangci-lint run ./...

fmt: ## gofumpt + goimports
	$(TOOL) golangci-lint fmt

fmt-check:
	$(TOOL) golangci-lint fmt --diff

generate: ## sqlc code from sql/queries and migrations
	$(TOOL) sqlc generate

generate-check: ## fails when the generated code is out of date
	$(TOOL) sqlc diff

migrate-up:
	@$(LOAD_ENV) $(TOOL) goose -dir migrations postgres "$$DATABASE_URL" up

migrate-down: ## rolls back the last migration
	@$(LOAD_ENV) $(TOOL) goose -dir migrations postgres "$$DATABASE_URL" down

migrate-status:
	@$(LOAD_ENV) $(TOOL) goose -dir migrations postgres "$$DATABASE_URL" status

vuln:
	$(TOOL) govulncheck ./...

check: fmt-check generate-check lint test vuln ## the gate every change passes

db: ## only PostgreSQL, for make run
	$(COMPOSE) up -d --wait db

up: ## PostgreSQL, migrations and the server in Docker
	$(COMPOSE) up --build -d --wait

down:
	$(COMPOSE) down

image:
	docker build -f deploy/Dockerfile --build-arg VERSION=$(VERSION) -t moveyoura-api:$(VERSION) .

contract: ## rewrite the contract/*-response.json files after an intended change
	go test ./internal/adapter/http -run 'MatchesContract' -update
