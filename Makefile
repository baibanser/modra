.PHONY: test test-db race vet fmt fmt-check contract-check ci run blog multi web

TEST_DSN ?= postgres://root:root@127.0.0.1:5432/postgres?sslmode=disable

test:
	go test ./...

test-db:
	MODRA_TEST_DSN="$(TEST_DSN)" go test -race ./...

race:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

fmt-check:
	test -z "$$(gofmt -l .)"

contract-check:
	go test . -run '^(TestManifestSnapshot|TestRepositoryContract)$$' -count=1
	go test ./internal/contract ./internal/manifest -count=1

ci: fmt-check vet contract-check test-db

run:
	go run ./examples/hello

blog:
	MODRA_DB_DSN="$(TEST_DSN)" go run ./examples/blog

multi:
	MODRA_DB_DSN="$(TEST_DSN)" go run ./examples/multi

web:
	go run ./examples/web
