.PHONY: run build up down clean

BIN := bin/server

build:
	go build -o $(BIN) ./cmd/server
	@echo "✓ built $(BIN)"

run: build
	@echo "▶ starting server on http://localhost:$${PORT:-8085} (logs follow; Ctrl+C to stop)"
	@$(BIN)

up:
	docker compose up --build -d

down:
	docker compose down -v

clean:
	rm -rf bin