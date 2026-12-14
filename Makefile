.PHONY: test test-db race vet fmt run blog multi web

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

run:
	go run ./examples/hello

blog:
	MODRA_DB_DSN="$(TEST_DSN)" go run ./examples/blog

multi:
	MODRA_DB_DSN="$(TEST_DSN)" go run ./examples/multi

web:
	go run ./examples/web
