.PHONY: run-server run-client build test test-race cover vet tidy clean

run-server:
	go run ./cmd/server -seed

run-client:
	go run ./cmd/client

build:
	go build -o bin/server ./cmd/server
	go build -o bin/client ./cmd/client

test:
	go test ./...

test-race:
	go test -race ./...

cover:
	go test -cover ./...

vet:
	go vet ./...

tidy:
	go mod tidy

clean:
	rm -rf bin
	rm -f users.db users.db-wal users.db-shm
	rm -f .laba9-session*.json
