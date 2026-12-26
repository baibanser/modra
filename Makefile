# Modra 常用开发命令
SHELL := /bin/sh

.PHONY: dev build test test-integration lint fmt vet migrate migrate-status web-install web-build web-dev route-list e2e-db e2e screenshots perf-db doctor doctor-security config-check

dev:
	go run . serve

build:
	go build -o bin/modra .

test:
	go test ./... -race -count=1

test-integration:
	@test -n "$(RISEGO_TEST_PG_DSN)" || (echo "请设置 RISEGO_TEST_PG_DSN（指向一次性测试库 modra_test）"; exit 1)
	RISEGO_TEST_PG_DSN='$(RISEGO_TEST_PG_DSN)' go test -tags integration -p 1 ./... -count=1

lint: fmt-check vet
	cd web && npm run check:deps

fmt:
	gofmt -w main.go bootstrap routes app database

fmt-check:
	@test -z "$$(gofmt -l main.go bootstrap routes app database)" || (echo "以下文件未 gofmt:"; gofmt -l main.go bootstrap routes app database; exit 1)

vet:
	go vet ./...

migrate:
	go run . migrate

migrate-status:
	go run . migrate:status

web-install:
	cd web && npm install

web-build:
	cd web && npm run build

web-dev:
	cd web && npm run dev

route-list:
	go run . route:list

doctor:
	rise doctor --json

doctor-security:
	rise doctor --security --json

config-check:
	go run . config:check --json

e2e-db:
	go run ./scripts/e2e-db

e2e: e2e-db
	cd web && npm run test:e2e

screenshots:
	cd web && npm run screenshots

perf-db:
	go run ./scripts/loadtest -mode seed
