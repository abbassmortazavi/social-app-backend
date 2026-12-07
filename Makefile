.PHONY: run build up down destroy clean docker-build stop restart

BIN := bin/server

stop:
	@pid=$$(lsof -t -i :$${PORT:-8085} -sTCP:LISTEN); \
	if [ -n "$$pid" ]; then \
		kill $$pid && echo "■ stopped server (PID $$pid)"; \
	else \
		echo "nothing is listening on port $${PORT:-8085}"; \
	fi

restart: stop run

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