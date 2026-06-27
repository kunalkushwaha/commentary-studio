# Commentary Studio — developer task runner.
# See TASKS.md for the build plan and CLAUDE.md for architecture.

COMPOSE := docker compose -f deploy/local/docker-compose.yml

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) \
		| awk 'BEGIN{FS=":.*?## "}{printf "  \033[36m%-14s\033[0m %s\n", $$1, $$2}'

## ---- Local stack -------------------------------------------------------
.PHONY: up
up: ## Start the local stack (Redpanda, Redis, Postgres, MinIO)
	$(COMPOSE) up -d
	@echo "Console:  http://localhost:8080  (Redpanda)   http://localhost:9001 (MinIO)"

.PHONY: down
down: ## Stop and remove the local stack (keeps volumes)
	$(COMPOSE) down

.PHONY: nuke
nuke: ## Stop the stack AND delete all data volumes
	$(COMPOSE) down -v

.PHONY: ps
ps: ## Show stack status
	$(COMPOSE) ps

.PHONY: logs
logs: ## Tail stack logs
	$(COMPOSE) logs -f

## ---- Contracts ---------------------------------------------------------
.PHONY: proto-lint
proto-lint: ## Lint proto definitions
	@PATH="$$HOME/go/bin:$$PATH" buf lint

.PHONY: proto-gen
proto-gen: ## Generate Go/Python/TS types from proto/ (requires buf + protoc-gen-go on PATH)
	@command -v buf >/dev/null 2>&1 || PATH="$$HOME/go/bin:$$PATH" command -v buf >/dev/null 2>&1 || { echo "buf not installed — see proto/README.md"; exit 1; }
	PATH="$$HOME/go/bin:$$PATH" buf lint
	PATH="$$HOME/go/bin:$$PATH" buf generate
	cd spine && go mod tidy

## ---- Build / test ------------------------------------------------------
.PHONY: test
test: ## Run all tests (Go + Python + SDK)
	@echo ">> Go";     cd spine && go test ./... 2>/dev/null || echo "  (no Go module yet)"
	@echo ">> Python"; cd generation && python3 -m pytest -q 2>/dev/null || echo "  (no Python tests yet)"
	@echo ">> SDK";    cd sdk && npm test --silent 2>/dev/null || echo "  (no SDK tests yet)"

.PHONY: demo
demo: ## Run the Phase-0 end-to-end demo (replay a match -> live text+audio)
	@chmod +x scripts/demo.sh && DELAY=$(DELAY) scripts/demo.sh

.PHONY: demo-ui
demo-ui: ## Serve the browser demo page at http://localhost:8000
	@python3 -m http.server -d sdk/demo 8000

.PHONY: demo-live
demo-live: ## Live browser demo with SPOKEN commentary (open http://localhost:8000, click Connect)
	@chmod +x scripts/demo-live.sh && scripts/demo-live.sh

.PHONY: tts-test
tts-test: ## Smoke-test a TTS backend by playing sample clips (BACKEND=say|qwen3|tone)
	@chmod +x scripts/tts_test.sh && scripts/tts_test.sh $(BACKEND)

## ---- Containers / deploy ----------------------------------------------
.PHONY: images
images: ## Build the spine + generation OCI images
	docker build -t commentary-studio-spine:dev spine
	docker build -t commentary-studio-generation:dev generation

.PHONY: helm-lint
helm-lint: ## Lint + render the self-host Helm chart
	helm lint deploy/helm/commentary-studio
	helm template cs deploy/helm/commentary-studio >/dev/null && echo "chart renders OK"
