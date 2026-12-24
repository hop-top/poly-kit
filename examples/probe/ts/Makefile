.PHONY: build run test deps

deps:
	pnpm install --frozen-lockfile

build: deps
	pnpm exec tsc --noEmit

run: deps
	pnpm exec tsx probe.ts

test: deps
	pnpm exec vitest run
