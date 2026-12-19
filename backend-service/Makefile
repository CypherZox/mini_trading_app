-include .env
export

.PHONY: run build test vet generate check test-db

run:
	go run ./services/trading/cmd/server

build:
	go build -o bin/trading ./services/trading/cmd/server

test:
	go test -race ./...

vet:
	go vet ./...

generate:
	go generate ./...

# Everything a change must pass before review. Needs no database; Postgres tests are skipped.
check: generate vet test
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed:"; gofmt -l .; exit 1; }

# Starts the compose Postgres and runs every test, including the ones that need a database.
test-db:
	docker compose up -d --wait postgres
	TEST_DATABASE_URL="postgres://trading:trading@localhost:5432/trading?sslmode=disable" go test -race ./...
