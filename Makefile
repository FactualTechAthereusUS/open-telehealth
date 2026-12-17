# open-telehealth — common commands

.PHONY: help up down logs db-up db-down tidy run build test sqlc-gen migrate-up migrate-down migrate-create

help:
	@echo "Available targets:"
	@echo "  up             - start API + Postgres with docker compose (easiest)"
	@echo "  down           - stop everything (add WIPE=1 to also delete data)"
	@echo "  logs           - follow the API logs"
	@echo "  db-up          - start ONLY Postgres, for running the API on the host"
	@echo "  db-down        - stop Postgres"
	@echo "  tidy           - go mod tidy"
	@echo "  run            - run server locally (loads .env)"
	@echo "  build          - build server binary into bin/server"
	@echo "  test           - run all tests"
	@echo "  sqlc-gen       - regenerate internal/db/* from sql files"
	@echo "  migrate-up     - run all pending migrations"
	@echo "  migrate-down   - roll back last migration"
	@echo "  migrate-create - scaffold new migration files (NAME=add_foo)"

up:
	docker compose up

down:
	docker compose down $(if $(WIPE),-v,)

logs:
	docker compose logs -f api

db-up:
	docker compose up -d db

db-down:
	docker compose stop db

tidy:
	go mod tidy

run:
	go run ./cmd/server

build:
	CGO_ENABLED=0 go build -ldflags="-s -w" -o bin/server ./cmd/server

test:
	go test ./...

sqlc-gen:
	sqlc generate

# Loads DB_* from .env if present, falls back to defaults
DB_URL ?= postgres://postgres:postgres@localhost:5432/telehealth_db?sslmode=disable

migrate-up:
	migrate -database "$(DB_URL)" -path db/migrations up

migrate-down:
	migrate -database "$(DB_URL)" -path db/migrations down 1

migrate-create:
	@if [ -z "$(NAME)" ]; then echo "Usage: make migrate-create NAME=add_something"; exit 1; fi
	migrate create -ext sql -dir db/migrations -seq $(NAME)
