# Uses go from PATH, or a copy unpacked in ~/.local/go.
GO ?= $(shell command -v go || echo $(HOME)/.local/go/bin/go)

# Shown by --version and in the log.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

.PHONY: build web demo check e2e beszel beszel-check generate art

build: web
	$(GO) build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o bin/daemonvillage ./cmd/daemonvillage

web: web/node_modules
	cd web && npm run --silent build

web/node_modules: web/package-lock.json
	cd web && npm ci && touch node_modules

# Containers in each demo system: make demo DEMO=15,6
DEMO ?= 15
LISTEN ?= 127.0.0.1:8390

demo: build
	./bin/daemonvillage --dev --demo $(DEMO) --listen $(LISTEN)

check: web/node_modules
	$(GO) vet ./...
	$(GO) test ./...
	cd web && npm run --silent check

# Tries the page in real browsers. The first run downloads them, and leaves the browsers
# of other projects alone.
BROWSERS ?= chromium firefox
e2e: build e2e/node_modules
	cd e2e && npx playwright test $(foreach b,$(BROWSERS),--project=$(b))

e2e/node_modules: e2e/package-lock.json
	cd e2e && npm ci && PLAYWRIGHT_SKIP_BROWSER_GC=1 npx playwright install $(BROWSERS) && touch node_modules

# Shows what your Beszel user can see. Reads credentials from .env.
beszel-check: build
	@test -f .env || { echo "Copy .env.example to .env and fill it in first."; exit 1; }
	@set -a; . ./.env; set +a; ./bin/daemonvillage --check

# Runs with your Beszel data, using .env and, if present, village.json.
beszel: build
	@test -f .env || { echo "Copy .env.example to .env and fill it in first."; exit 1; }
	@set -a; . ./.env; set +a; ./bin/daemonvillage --adapter beszel --data data $(if $(wildcard village.json),--config village.json)

# Rewrites the sample that keeps the Go and TypeScript types in step.
generate:
	$(GO) test ./internal/server -run TestTypeScriptFixture -update

# Redraws the packs and the font from the grids in tools/art.
art:
	$(GO) run ./tools/art packs/default packs/template web/static
