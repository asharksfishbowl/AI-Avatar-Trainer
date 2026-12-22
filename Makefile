.PHONY: run tidy test build docker-up docker-down docker-logs

run:
	go run ./cmd/server

tidy:
	go mod tidy

test:
	go test ./...
	node --test "web/test/*.test.js"

build:
	mkdir -p bin
	go build -o bin/avatar-trainer ./cmd/server

docker-up:
	docker compose up --build -d

docker-down:
	docker compose down

docker-logs:
	docker compose logs -f app

azure-up:
	./scripts/azure-up.sh

azure-deploy:
	./scripts/azure-deploy.sh
