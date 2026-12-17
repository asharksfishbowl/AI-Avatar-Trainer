.PHONY: run tidy test build

run:
	go run ./cmd/server

tidy:
	go mod tidy

test:
	go test ./...

build:
	mkdir -p bin
	go build -o bin/avatar-trainer ./cmd/server
