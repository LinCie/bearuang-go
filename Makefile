.PHONY: dev start build postgres-up postgres-down migrate-up migrate-down migrate-status migrate-version migrate-reset migration

-include .env

DATABASE_URL ?= postgres://bearuang:bearuang1234@localhost:5432/bearuang?sslmode=disable
MIGRATIONS_DIR ?= migrations
.EXPORT_ALL_VARIABLES:
CONTAINER_ENGINE ?= docker
COMPOSE ?= $(CONTAINER_ENGINE) compose
GOOSE := go run github.com/pressly/goose/v3/cmd/goose@v3.30.2

dev:
	@command -v air >/dev/null || { echo "air not found"; exit 1; }
	air

start:
	go run ./cmd/api

build:
	go build -o ./bin/api ./cmd/api

postgres-up:
	$(COMPOSE) up -d postgres

postgres-down:
	$(COMPOSE) down

migrate-up:
	DATABASE_URL="$(DATABASE_URL)" go run ./cmd/migrate up

migrate-down:
	DATABASE_URL="$(DATABASE_URL)" go run ./cmd/migrate down

migrate-status:
	DATABASE_URL="$(DATABASE_URL)" go run ./cmd/migrate status

migrate-version:
	DATABASE_URL="$(DATABASE_URL)" go run ./cmd/migrate version

migrate-reset:
	DATABASE_URL="$(DATABASE_URL)" go run ./cmd/migrate reset

migration:
	@test -n "$(name)" || (echo "usage: make migration name=create_users" && exit 1)
	$(GOOSE) -dir "$(MIGRATIONS_DIR)" postgres "$(DATABASE_URL)" create "$(name)" sql
