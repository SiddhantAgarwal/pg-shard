.PHONY: all deps build up setup test down clean

all: deps build

deps:
	go mod tidy

build:
	CGO_ENABLED=0 go build -o bin/router ./cmd/router

up:
	docker-compose up -d

setup: up
	@echo "Waiting for postgres-meta to be ready..."
	@sleep 3
	@docker exec -i pg-shard-meta psql -U postgres -d postgres < sql/meta_schema.sql
	@docker exec -i pg-shard-meta psql -U postgres -d postgres < sql/seed_topology.sql
	@echo "Topology seeded."

down:
	docker-compose down -v

test:
	go test ./...

clean: down
	rm -rf bin/
