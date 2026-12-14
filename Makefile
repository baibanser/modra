.PHONY: test test-db race vet fmt fmt-check build lint contract-check compat-check coverage coverage-check bench fuzz-smoke vuln ci run blog multi web

TEST_DSN ?= postgres://root:root@127.0.0.1:5432/postgres?sslmode=disable
# Measured with PostgreSQL in v0.8: 79.4%. The gate leaves a small margin.
COVERAGE_MIN ?= 75.0
FUZZ_TIME ?= 3s
GOLANGCI_LINT ?= golangci-lint
GOVULNCHECK_VERSION ?= v1.11.0
BENCH_PKGS := ./routing ./validation ./scheduler ./database ./web

test:
	go test ./...

test-db:
	MODRA_TEST_DSN="$(TEST_DSN)" go test -race ./...

race:
	go test -race ./...

vet:
	go vet ./...

build:
	go build ./...

fmt:
	gofmt -w .

fmt-check:
	test -z "$$(gofmt -l .)"

lint:
	$(GOLANGCI_LINT) run

contract-check:
	go test . -run '^(TestManifestSnapshot|TestRepositoryContract|TestAPICompatibility)$$' -count=1
	go test ./internal/contract ./internal/manifest -count=1

compat-check:
	go test . -run '^TestAPICompatibility$$' -count=1
	go test ./internal/manifest -count=1

coverage:
	MODRA_TEST_DSN="$(TEST_DSN)" go test -race -coverprofile=coverage.out ./...

coverage-check:
	@go tool cover -func=coverage.out | awk -v min="$(COVERAGE_MIN)" '$$1 == "total:" { pct = $$3; sub("%", "", pct); if (pct + 0 < min + 0) { printf "coverage %.1f%% < %.1f%%\n", pct + 0, min + 0; exit 1 } printf "coverage %.1f%% >= %.1f%%\n", pct + 0, min + 0; found = 1 } END { if (!found) { print "coverage total not found"; exit 1 } }'

bench:
	go test -run '^$$' -bench . -benchmem $(BENCH_PKGS)

fuzz-smoke:
	go test -run '^$$' -fuzz '^FuzzSplitPathAndMatch$$' -fuzztime=$(FUZZ_TIME) ./routing
	go test -run '^$$' -fuzz '^FuzzParseRules$$' -fuzztime=$(FUZZ_TIME) ./validation
	go test -run '^$$' -fuzz '^FuzzNext$$' -fuzztime=$(FUZZ_TIME) ./scheduler
	go test -run '^$$' -fuzz '^FuzzRunArgs$$' -fuzztime=$(FUZZ_TIME) ./console
	go test -run '^$$' -fuzz '^FuzzRebind$$' -fuzztime=$(FUZZ_TIME) ./database

vuln:
	go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) ./...

ci: fmt-check vet build contract-check compat-check lint test coverage coverage-check fuzz-smoke

run:
	go run ./examples/hello

blog:
	MODRA_DB_DSN="$(TEST_DSN)" go run ./examples/blog

multi:
	MODRA_DB_DSN="$(TEST_DSN)" go run ./examples/multi

web:
	go run ./examples/web
