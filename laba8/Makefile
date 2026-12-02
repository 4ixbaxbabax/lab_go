.PHONY: run run-seed build test cover vet fmt clean

run:
	go run ./cmd/server

run-seed:
	go run ./cmd/server -seed

build:
	go build -o bin/server ./cmd/server

test:
	go test ./...

cover:
	go test ./... -coverprofile=coverage.out
	go tool cover -func=coverage.out

vet:
	go vet ./...

fmt:
	gofmt -w .

clean:
	rm -f users.db users.db-wal users.db-shm coverage.out
	rm -rf bin
