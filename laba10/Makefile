.PHONY: all build test vet fmt clean run seed certs tls-server tls-client tools demo smoke

export JWT_SECRET ?= demo-secret-0123456789abcdef0123456789abcdef

all: build

build:
	go build ./...

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w ./cmd ./internal

clean:
	go clean
	rm -f users.db users.db-shm users.db-wal .laba10-session.json

run:
	go run ./cmd/server -seed -addr :8080 -db users.db

seed:
	go run ./cmd/server -seed -db users.db -addr :8080

certs:
	go run ./cmd/certgen -dir certs

tls-server:
	go run ./cmd/tls-server -addr localhost:8443 -certs certs -mutual

tls-client:
	go run ./cmd/tls-client -addr localhost:8443 -certs certs

tools:
	go run ./cmd/security help

demo:
	go run ./cmd/security demo

smoke:
	powershell -ExecutionPolicy Bypass -File ./scripts/api-smoke.ps1
