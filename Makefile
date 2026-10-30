# Tailbee build tasks.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all build web go dev test test-go test-web test-integration e2e openapi lint docker loadtest clean

all: build

build: web go ## Build UI and the single binary into bin/tailbee

web: web/node_modules
	cd web && npm run build

web/node_modules: web/package-lock.json
	cd web && npm ci --no-audit --no-fund
	@touch $@

go:
	CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o bin/tailbee ./cmd/hub

dev: ## Run the backend in demo mode; run `npm run dev` in web/ for the UI with hot reload
	TAILBEE_DEMO=1 go run ./cmd/hub

openapi: ## Regenerate the OpenAPI spec and the TypeScript client types
	go run ./cmd/hub openapi > api/openapi.json
	cp api/openapi.json frontend/content/openapi.json
	cd web && npm run gen:api

test: test-go test-web

test-go:
	go vet ./...
	go test ./...

test-integration: ## Needs a Docker daemon
	go test -tags integration ./internal/docker/

test-web: web/node_modules
	cd web && npx tsc -b && npx vitest run

e2e: build ## Playwright flows against the real binary
	cd web && npx playwright test

docker:
	docker build -f deploy/Dockerfile --build-arg VERSION=$(VERSION) -t tailbee:$(VERSION) -t tailbee:latest .

loadtest: ## Ingest throughput benchmark (see scripts/loadtest)
	go run ./scripts/loadtest -rate 10000 -duration 30s

clean:
	rm -rf bin internal/web/dist/assets internal/web/dist/index.html internal/web/dist/favicon.svg
