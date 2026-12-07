GO ?= go
NPM ?= npm
DEMO_ORG ?= nsgo-dev

-include .env
export

.PHONY: build test web-install web-build web-test check migrate dev sync-demo sync-project

build:
	$(GO) build ./...

test:
	$(GO) test ./...

web-install:
	cd web && $(NPM) ci

web-build:
	cd web && $(NPM) run build

web-test:
	cd web && $(NPM) test

check: build test web-build web-test

migrate:
	$(GO) run ./cmd/sync -migrate-only

dev: web-build
	$(GO) run ./cmd/server

sync-demo:
	$(GO) run ./cmd/sync -org $(DEMO_ORG) -all -max-pages 10 -timeout 5m

sync-project:
	$(GO) run ./cmd/sync -project $(PROJECT) -max-pages 10 -timeout 5m
