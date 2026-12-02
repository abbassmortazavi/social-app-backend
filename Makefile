.PHONY: run build up down destroy clean docker-build

BIN := bin/server

build:
	go build -o $(BIN) ./cmd/server
	@echo "✓ built $(BIN)"

run: build
	@echo "▶ starting server on http://localhost:$${PORT:-8085} (logs follow; Ctrl+C to stop)"
	@$(BIN)

docker-build:
	docker compose up --build -d

up:
	docker compose up -d

down:
	docker compose down

destroy:
	@echo "⚠  این کار والیوم pgdata و همه دیتای دیتابیس را پاک میکند!"
	@read -p "مطمئنی؟ [y/N] " a && [ "$$a" = "y" ] && docker compose down -v || echo "لغو شد"

clean:
	rm -rf bin