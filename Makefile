.PHONY: help up down logs db backend frontend install tidy clean build

help:
	@echo "Available targets:"
	@echo "  make up         - Start db (detached) + backend + frontend (foreground) via docker compose"
	@echo "  make down       - Stop docker compose services"
	@echo "  make logs       - Tail docker compose logs"
	@echo "  make db         - Start only the Postgres container"
	@echo "  make backend    - Run the Go backend on the host (requires local Postgres)"
	@echo "  make frontend   - Run the Vite dev server"
	@echo "  make install    - Install frontend npm dependencies"
	@echo "  make tidy       - Run go mod tidy in the backend"
	@echo "  make build      - Build backend + frontend images via docker compose"
	@echo "  make clean      - Stop services and drop the Postgres volume"

up:
	docker compose up -d db
	docker compose up backend frontend

down:
	docker compose down

logs:
	docker compose logs -f

db:
	docker compose up -d db

backend:
	cd backend && DATABASE_URL=$${DATABASE_URL:-postgres://postgres:postgres@localhost:15432/runway?sslmode=disable} go run ./cmd/server

frontend:
	cd frontend && npm run dev

install:
	cd frontend && npm install

tidy:
	cd backend && go mod tidy

build:
	docker compose build

clean:
	docker compose down -v
