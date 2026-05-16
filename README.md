# Runway

Monorepo boilerplate: Go backend + React/TypeScript/Tailwind frontend + Postgres.

## Stack

- **Backend**: Go (stdlib `net/http` + `http.ServeMux`, `database/sql`). Only third-party dep is `github.com/lib/pq` (Postgres driver). Schema is embedded with `//go:embed` and applied on every boot.
- **Frontend**: Vite + React 18 + TypeScript + Tailwind CSS 3.
- **Database**: Postgres 16 (Docker).

## Layout

```
runway/
├── backend/
│   ├── cmd/server/main.go
│   ├── internal/
│   │   ├── app/           # future app-level wiring
│   │   ├── modules/       # future feature modules
│   │   └── shared/
│   │       ├── config/
│   │       └── database/  # postgres.go embeds schema.sql
│   ├── go.mod
│   └── Dockerfile
├── frontend/
│   ├── src/{main.tsx, App.tsx, index.css}
│   ├── index.html, vite.config.ts, tailwind.config.js, ...
│   └── Dockerfile
├── docker-compose.yml
├── Makefile
└── README.md
```

## Prerequisites

- Go 1.23+
- Node 20+
- Docker + Docker Compose
- (Optional) `make`

## Quickstart

```sh
cp .env.example .env

# Start Postgres + backend via Docker
make up

# In another terminal, start the Vite dev server
make install   # one-time
make frontend
```

Then visit:

- Backend health: <http://localhost:8080/health>
- Frontend: <http://localhost:5173> (proxies `/api/*` → backend)

## Common commands

| Command         | What it does                                  |
| --------------- | --------------------------------------------- |
| `make up`       | Start db + backend (Docker)                   |
| `make down`     | Stop compose services                         |
| `make db`       | Start only the Postgres container             |
| `make backend`  | Run backend on the host (`go run`)            |
| `make frontend` | Run Vite dev server                           |
| `make build`    | Build backend + frontend Docker images        |
| `make tidy`     | `go mod tidy` in backend                      |
| `make clean`    | Stop services and drop the Postgres volume    |

## Schema

The single source of truth lives at `backend/internal/shared/database/schema.sql`. It's embedded into the binary via `//go:embed` and executed on every boot. **All statements must be idempotent** (`CREATE TABLE IF NOT EXISTS`, etc.) because they run on every restart.

## Environment

The backend reads:

- `DATABASE_URL` (default `postgres://postgres:postgres@localhost:5432/runway?sslmode=disable`)
- `PORT` (default `8080`)

Docker Compose derives `DATABASE_URL` from `POSTGRES_USER`/`POSTGRES_PASSWORD`/`POSTGRES_DB` in `.env`.
