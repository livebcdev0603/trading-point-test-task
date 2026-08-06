APP_NAME := company-service
CONFIG ?= configs/config.yaml
GO ?= go

.PHONY: deps-up deps-down build run test test-integration lint docker-build docker-up docker-down tidy fmt

deps-up:
	docker compose up -d postgres zookeeper kafka
	docker compose up kafka-init

deps-down:
	docker compose stop postgres kafka zookeeper

build:
	$(GO) build -o bin/$(APP_NAME) ./cmd/server

run: build
	./bin/$(APP_NAME) -config $(CONFIG) -migrations migrations

tidy:
	$(GO) mod tidy

fmt:
	$(GO) fmt ./...

test:
	$(GO) test ./...

test-integration: deps-up
	@echo "waiting for postgres..."
	@sleep 5
	$(GO) test -tags=integration ./test/integration/... -count=1 -v

lint:
	golangci-lint run ./...

docker-build:
	docker compose build api

docker-up:
	docker compose up -d --build

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f api
