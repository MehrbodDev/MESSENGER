.PHONY: dev infra-up infra-down test fmt vet

infra-up:
	docker compose up -d postgres redis nats

infra-down:
	docker compose down

dev:
	cd backend && go run ./cmd/server

test:
	cd backend && go test ./...

fmt:
	cd backend && gofmt -w ./cmd ./internal

vet:
	cd backend && go vet ./...
