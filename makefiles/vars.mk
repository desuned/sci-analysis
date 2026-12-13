# Бинарник
BINARY_NAME=sci-analysis
VERSION_NAME := $(shell git describe --tags --dirty 2>/dev/null || echo "v0.0.0-dev")

# Локальные базы postgres
COMPOSE=sudo docker compose -f deployments/local/docker-compose.yml
COMPOSE_APP=sudo VERSION_NAME=${VERSION_NAME} BINARY_NAME=${BINARY_NAME} docker compose -f deployments/local/docker-compose.yml


# Миграции
POSTGRES_USER    ?= admin
POSTGRES_PASS    ?= admin
POSTGRES_HOST  := localhost
POSTGRES_PORT := 5432
POSTGRES_DB := sci
MIGRATE    ?= migrate
MIGRATIONS_DIR := migrations/
