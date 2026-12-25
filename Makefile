# Homelander build targets. Run `make help` for the list.
SHELL := /bin/bash
BINARY := homelander
# The version stamped into the binary: the tag when HEAD is exactly on one.
VERSION ?= $(shell git describe --tags --exact-match 2>/dev/null)
COMMIT ?= $(shell git rev-parse HEAD 2>/dev/null)
PKG := github.com/igorrius/homelander-bot/internal/buildinfo
LDFLAGS := -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT)

.PHONY: help web build test lint run docker docs docs-dev screenshots layout back kep-engine clean

help: ## List targets
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-8s %s\n", $$1, $$2}'

web/node_modules: web/package-lock.json
	cd web && npm ci
	@touch web/node_modules

web: web/node_modules ## Build the web app into web/dist
	cd web && npm run build

build: web ## Build the binary with the web app embedded
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o $(BINARY) ./cmd/homelander

test: web/node_modules ## Run Go and web tests
	go test -race -timeout 20m ./...
	cd web && npm test

lint: web/node_modules ## Run linters and the type check
	go vet ./...
	golangci-lint run
	cd web && npm run lint && npm run typecheck

run: build ## Build and run with variables from .env
	set -a; [ -f .env ] && . ./.env; set +a; ./$(BINARY)

docker: ## Build the container image
	docker build -t homelander:dev .

node_modules: package-lock.json
	npm ci
	@touch node_modules

docs: node_modules ## Build the docs site into docs/.vitepress/dist
	npm run docs:build

docs-dev: node_modules ## Serve the docs site with live reload
	npm run docs:dev

screenshots: build node_modules ## Retake the docs and README screenshots from the demo
	PW_CHANNEL=$${PW_CHANNEL-chrome} node scripts/screenshots.mjs

layout: build node_modules ## Check the housing stock pages at 1280 and 375 px on the demo (screenshots in layout-check/)
	node scripts/layout-check.mjs

back: build node_modules ## Check the phone's back button on the demo in a real browser
	node scripts/back-check.mjs

kep-engine: ## Copy the signing engine of uapki-go for the browser (after updating uapki-go)
	install -m 644 "$$(go list -m -f '{{.Dir}}' github.com/igorrius/uapki-go)/uapki.wasm" web/src/lib/kep/uapki.wasm

clean: ## Remove build output
	rm -f $(BINARY)
	find web/dist -mindepth 1 ! -name .gitkeep -delete
