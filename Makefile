.PHONY: up down seed seed-large test

up:
	docker compose up --build

down:
	docker compose down -v

seed:
	go run ./cmd/seed --small

seed-large:
	go run ./cmd/seed --large

test:
	go test ./...
