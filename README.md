# Runway — iOS App Store Reviews Viewer

A small full-stack app that polls the App Store Connect RSS feed for one or more iOS apps, persists their reviews to Postgres, and renders the most recent ones (default: last 48 hours) in a React UI. Built for the Runway coding challenge.

For the deep dives, jump straight to:

- [`backend/README.md`](./backend/README.md) — architecture, the ingestion-job state machine, SSE, decisions and tradeoffs.
- [`frontend/README.md`](./frontend/README.md) — component layout, the SSE consumer, decisions and tradeoffs.

## Stack

- **Backend**: Go (stdlib `net/http` + `http.ServeMux`, `database/sql`). Only third-party runtime dep is `github.com/lib/pq` (Postgres driver). Schema is embedded with `//go:embed` and applied on every boot.
- **Frontend**: Vite + React 18 + TypeScript + Tailwind CSS 3. Three runtime deps (React, React-DOM, React Router).
- **Database**: Postgres 16 (Docker).

## Layout

```
runway/
├── backend/                              # Go service
│   ├── cmd/server/main.go                # composition root
│   ├── internal/
│   │   ├── app/router.go                 # http.ServeMux wiring
│   │   ├── modules/{health,apps,reviews} # producer-defined-interface modules
│   │   └── shared/
│   │       ├── config/
│   │       ├── database/                 # postgres.go + embedded schema.sql
│   │       └── providers/itunes/         # iTunes RSS client
│   ├── go.mod
│   └── Dockerfile
├── frontend/                             # Vite + React app
│   ├── src/{pages,features,routes,providers,shared,...}
│   ├── index.html, vite.config.ts, tailwind.config.js
│   └── Dockerfile
├── docker-compose.yml
├── Makefile
└── README.md                             # this file
```

## Prerequisites

- Go 1.23+
- Node 20+
- Docker + Docker Compose
- (Optional) `make`

## Quickstart

Copy the env file once:

```sh
cp .env.example .env
```

Then pick **one** of the two workflows below.

### Option A — Everything in Docker (one command)

```sh
make up
```

This runs Postgres (detached), the Go backend, and the Vite dev server inside Compose. Logs for the foreground services stream to your terminal; `Ctrl-C` stops them, and `make down` cleans up.

### Option B — Host dev loop (faster iteration)

Run Postgres in Docker, but the backend and frontend on the host so edits hot-reload without rebuilding images:

```sh
make db                  # Postgres only, detached on host port 15432

# Terminal 1
make backend             # go run ./cmd/server on :8080

# Terminal 2
make install             # one-time
make frontend            # vite dev server on :5173
```

### Verify

- Backend health: <http://localhost:8080/api/health>
- Frontend: <http://localhost:5173> (proxies `/api/*` → backend)

```sh
curl -s http://localhost:8080/api/health | jq
```

## Try it out

Once the stack is up, here's the demo path a reviewer can walk in under a minute:

1. Open <http://localhost:5173>.
2. Click **+ New app**. Use any App Store ID — e.g. Snapchat is `447188370` (find IDs in the App Store URL: `apps.apple.com/us/app/snapchat/id447188370`).
3. Click the new app's row, then **Enqueue scan**.
4. Watch the banner flip `Scan queued → Scanning … → Last scan completed at …` — that's the SSE stream pushing job-state updates from the backend.
5. Reviews from the last 48 hours appear below. Use the range dropdown (1h, 12h, 24h, 48h, 1w, 1m) to widen the window if 48 h is empty for that app.

If `make backend` is restarted mid-scan, the boot-time reaper picks up the orphaned job and resumes from its last persisted watermark — that's what makes "stopped/restarted without losing progress" actually true. See [`backend/README.md`](./backend/README.md#the-polling-pipeline) for the details.

## Common commands

| Command         | What it does                                                          |
| --------------- | --------------------------------------------------------------------- |
| `make help`     | Print this table from the Makefile itself.                            |
| `make up`       | Start db (detached) + backend + frontend (foreground) via Compose.    |
| `make down`     | Stop Compose services.                                                |
| `make logs`     | Tail Compose logs.                                                    |
| `make db`       | Start only the Postgres container.                                    |
| `make backend`  | Run the Go backend on the host (`go run ./cmd/server`).               |
| `make frontend` | Run the Vite dev server on `:5173`.                                   |
| `make install`  | `npm install` in `frontend/` (one-time).                              |
| `make build`    | Build backend + frontend Docker images via Compose.                   |
| `make tidy`     | `go mod tidy` in `backend/`.                                          |
| `make clean`    | Stop services **and drop the Postgres volume** (destructive).         |

### Tests and builds (no Makefile target)

| Command                                                | Where        | What it does                              |
| ------------------------------------------------------ | ------------ | ----------------------------------------- |
| `go test ./...`                                        | `backend/`   | Run the full Go test suite.               |
| `go test -run TestName ./internal/modules/<name>`      | `backend/`   | Run a single test in one package.         |
| `go build ./...`                                       | `backend/`   | Build everything.                         |
| `npm run build`                                        | `frontend/`  | Type-check (`tsc -b`) then bundle.        |
| `npm run preview`                                      | `frontend/`  | Serve the production bundle locally.      |

## Schema

The single source of truth lives at `backend/internal/shared/database/schema.sql`. It's embedded into the binary via `//go:embed` and executed on every boot. **All statements must be idempotent** (`CREATE TABLE IF NOT EXISTS`, etc.) because they run on every restart.

## Environment

The backend reads:

- `DATABASE_URL` (default `postgres://postgres:postgres@localhost:5432/runway?sslmode=disable`)
- `PORT` (default `8080`)
- `ITUNES_BASE_URL` (default `https://itunes.apple.com`)

Docker Compose derives `DATABASE_URL` from `POSTGRES_USER`/`POSTGRES_PASSWORD`/`POSTGRES_DB` in `.env`.

### A note on Postgres ports

Compose publishes Postgres on **host port `15432`** (mapped from container `5432`). The backend's default `DATABASE_URL` points at `:5432`, which is correct only when the backend itself runs inside Compose (it reaches Postgres at `db:5432`). When running the backend on the host with `make backend`, the Makefile already exports a `:15432` URL — but if you `go run` it yourself, set `DATABASE_URL` accordingly.
