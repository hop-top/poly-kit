# spaced/ts — standalone TypeScript build/test/lint

.DEFAULT_GOAL := help

.PHONY: help
help: ## List targets
	@awk 'BEGIN {FS=":.*##"} /^[a-zA-Z_-]+:.*##/ {printf "  %-12s %s\n",$$1,$$2}' $(MAKEFILE_LIST)

.PHONY: build
build: ## Type-check
	pnpm exec tsc --noEmit --skipLibCheck

.PHONY: start
start: ## Run spaced
	pnpm dlx --allow-build=esbuild tsx spaced.ts

.PHONY: test
test: ## Run tests
	pnpm exec vitest run

.PHONY: lint
lint: ## ESLint
	pnpm exec eslint .
