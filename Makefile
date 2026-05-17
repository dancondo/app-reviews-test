.PHONY: help setup-infra down logs backend frontend install tidy clean build

help:
	@echo "Available targets:"
	@echo "  make setup-infra - Start the Postgres container (detached)"
	@echo "  make down        - Stop docker compose services"
	@echo "  make logs        - Tail docker compose logs"
	@echo "  make backend     - Run the Go backend on the host (requires local Postgres)"
	@echo "  make frontend    - Run the Vite dev server"
	@echo "  make install     - Install frontend npm dependencies"
	@echo "  make tidy        - Run go mod tidy in the backend"
	@echo "  make build       - Build backend + frontend images via docker compose"
	@echo "  make clean       - Stop services and drop the Postgres volume"

setup-infra:
	docker compose up -d db

down:
	docker compose down

logs:
	docker compose logs -f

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
