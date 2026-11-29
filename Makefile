export GOWORK ?= off

.PHONY: build web run test check import-legacy clean

build: web ## Build the SPA and the server binary
	go build -o bin/beerme ./cmd/beerme

web:
	cd web && npm ci --no-audit --no-fund && npm run build

run: build ## Build and serve on LISTEN_ADDR (see .env)
	./bin/beerme

test: ## Go tests (needs PostgreSQL; see TEST_DATABASE_URL) and web tests
	go test ./...
	cd web && npm test

check: ## vet, staticcheck, svelte-check
	go vet ./...
	staticcheck ./...
	cd web && npm run check

import-legacy: ## Import the old static site: make import-legacy OLD=../beerbeerbeer.me
	go run ./cmd/beerme import-legacy $(OLD)

clean:
	rm -rf bin web/dist/assets web/dist/index.html web/dist/images web/dist/favicon.ico
