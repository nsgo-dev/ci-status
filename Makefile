GO ?= go
NPM ?= npm

.PHONY: build test web-install web-build web-test check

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
