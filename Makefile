# Keep generated data separate from the checked-in reference experiment.
.DEFAULT_GOAL := build
.NOTPARALLEL:
PYTHON ?= python3
OUT ?= artifacts/local
export GOFLAGS := -buildvcs=false
export PYTHONDONTWRITEBYTECODE := 1
NPM_CI = npm ci --ignore-scripts --no-audit --no-fund --prefix
GO_BUILD = go build -trimpath -ldflags="-s -w"

.PHONY: help build cli run test check lint docs race verify audit browser browser-deps demo
.PHONY: bench tokens compact reproduce smoke ci token-deps ts-deps

help:
	@printf '%s\n' \
	  'make cli          Build the standalone CLI (Go only)' \
	  'make run          Build and run OnCall on 127.0.0.1' \
	  'make test         Go tests, vet, CLI and HTTP contracts for all servers' \
	  'make check        Install locked TypeScript packages and type-check' \
	  'make ci           Test, check docs, build WASM and run a short experiment' \
	  'make browser      Check both UIs with Playwright (see CONTRIBUTING.md)' \
	  'make verify       Check the recorded experiment offline (Python only)' \
	  'make audit        Recount recorded tokens and run verifier unit tests' \
	  'make reproduce    Repeat the full experiment in artifacts/local' \
	  'make demo         Build the optional browser demo in demo/dist'

cli:
	mkdir -p bin
	cd ailang && $(GO_BUILD) -o ../bin/ail ./cmd/ail

build: cli
	cd ailang && CGO_ENABLED=1 $(GO_BUILD) -o ../bin/ailang ./cmd/server

run: build
	./bin/ailang

test: build
	cd ailang && go test ./... && go vet ./...
	node --check web/app.js
	$(PYTHON) tests/test_cli.py
	$(PYTHON) tests/http_tests.py --output "$(OUT)"

race:
	cd ailang && go test -race ./...

lint:
	@files="$$(gofmt -l ailang)" && { test -z "$$files" || { echo "$$files"; exit 1; }; }
	sh -n start.sh
	sh -n demo/build.sh
	node --check demo/bridge.js
	node --check bench/tokenize.mjs
	node --check bench/compact.mjs
	node --check tests/browser/smoke.test.js

docs: cli
	$(PYTHON) tests/check_docs.py

ts-deps:
	$(NPM_CI) typescript

check: ts-deps
	npm run --prefix typescript check

token-deps:
	$(NPM_CI) bench

verify:
	$(PYTHON) tests/verify_results.py

audit: verify ts-deps token-deps
	$(PYTHON) tests/verify_results.py --recount
	$(PYTHON) -m unittest discover -s tests -p 'test_verify_results.py'

tokens: token-deps
	$(PYTHON) bench/tokens.py --output "$(OUT)"

compact: build check tokens
	$(PYTHON) bench/compact.py --output "$(OUT)"

bench: test
	$(PYTHON) bench/http_bench.py --rounds 12 --samples 80 --warmup 15 --output "$(OUT)"

reproduce: bench compact
	$(PYTHON) tests/verify_results.py --results "$(OUT)" --recount

smoke: OUT = artifacts/smoke
smoke: test compact
	$(PYTHON) bench/http_bench.py --rounds 1 --samples 3 --warmup 1 --output "$(OUT)"
	$(PYTHON) tests/verify_results.py --results "$(OUT)" --recount
	AILANG_TEST_RESULTS="$(OUT)" $(PYTHON) -m unittest discover -s tests -p 'test_verify_results.py'

demo:
	$(NPM_CI) demo
	sh demo/build.sh

browser-deps:
	$(NPM_CI) tests/browser

browser: build demo browser-deps
	PYTHON="$(PYTHON)" npm test --prefix tests/browser

ci: lint docs race smoke demo
