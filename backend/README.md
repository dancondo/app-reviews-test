# Backend — App Store Reviews Service

A Go service that polls the App Store Connect RSS feed for one or more iOS apps, persists their reviews to Postgres, and exposes a small JSON + Server-Sent-Events API for the React frontend.

The service is built on Go's standard library only — `net/http` + `http.ServeMux` for routing, `database/sql` for persistence — with `github.com/lib/pq` as the lone third-party runtime dependency (Postgres driver). No web framework, no ORM, no router library, no migration tool. The abstraction layer is Go interfaces, defined by the producer module, wired together in a single composition root.

---

## Quickstart

From the repository root:

```sh
# Start Postgres (Compose publishes it on host port 15432)
make setup-infra

# Run the backend on the host (uses :15432 by default)
make backend

# Sanity check
curl -s http://localhost:8080/api/health | jq
```

Environment variables:

| Variable          | Default                                                                        | Notes                                              |
| ----------------- | ------------------------------------------------------------------------------ | -------------------------------------------------- |
| `DATABASE_URL`    | `postgres://postgres:postgres@localhost:5432/runway?sslmode=disable`           | Compose overrides this to point at `db:5432`. For host runs, `make backend` exports a `:15432` URL. |
| `PORT`            | `8080`                                                                         |                                                    |
| `ITUNES_BASE_URL` | `https://itunes.apple.com`                                                     | Overridable for tests/fixtures.                    |

---

## Architecture at a glance

```mermaid
sequenceDiagram
    actor User
    participant FE as React app
    participant API as HTTP API
    participant Svc as Reviews service
    participant DB as Postgres
    participant W as Worker (5s ticker)
    participant RSS as iTunes RSS

    User->>FE: Click "Enqueue scan"
    FE->>API: POST /api/apps/{slug}/reviews/job
    API->>Svc: EnqueueScan(appID)
    Svc->>DB: INSERT ingestion_jobs (status=queued)
    Svc-->>FE: 201 {job}

    FE->>API: GET /api/apps/{slug}/reviews/jobs  (SSE)
    API-->>FE: data: {status:"job-scheduled", currentJob:{...}}

    loop every 5s
        W->>DB: SELECT ... FOR UPDATE SKIP LOCKED
        DB-->>W: job (status -> processing)
        W->>RSS: GET /us/rss/customerreviews/id=.../page=N/json
        RSS-->>W: page of reviews
        W->>DB: BEGIN; INSERT ... UNNEST ON CONFLICT DO NOTHING; UPDATE watermark; COMMIT
        API-->>FE: data: {status:"processing", currentJob:{...}}
    end

    W->>DB: UPDATE jobs SET status='completed'
    API-->>FE: data: {status:"available-to-schedule", previousJob:{...}, hasNewReviews:true}
```

The request path is conventional: HTTP handler → service → repository → Postgres. The interesting half is the background path: a 5-second ticker drives a worker that claims `queued` jobs from Postgres (using `FOR UPDATE SKIP LOCKED`), walks the iTunes RSS feed one page at a time, and batch-upserts reviews while updating a per-job watermark inside the same transaction. The SSE endpoint streams job-state changes to the UI so the user sees `queued → processing → completed` without polling.

---

## Module layout

Every domain lives under `internal/modules/<name>/` and follows the same shape:

| File                  | Purpose                                                                 |
| --------------------- | ----------------------------------------------------------------------- |
| `<name>.go`           | Domain types (`App`, `Review`, `IngestionJob`).                         |
| `repository.go`       | DB access. Exports a `<Name>Repository` interface; struct is unexported. Constructor takes `*sql.DB` and returns the interface. |
| `service.go`          | Business logic. Exports a `<Name>Service` interface; struct is unexported. Constructor takes other modules' interfaces (never `*sql.DB`). |
| `api/handler.go`      | HTTP handlers. Constructor takes the service interface.                 |
| `*_test.go`           | Unit tests using `sqlmock` (repos) and hand-rolled fakes (services).    |

| Module    | Responsibility                                                                                       |
| --------- | ---------------------------------------------------------------------------------------------------- |
| `health`  | `GET /api/health` — pings Postgres with a 2 s timeout, reports a `DependencyHealth`.                 |
| `apps`    | CRUD-lite for the app catalog. Auto-generates a slug as `{provider}-{externalID}`.                   |
| `reviews` | Review storage, the iTunes RSS client, the ingestion-job state machine, the background worker, and the SSE summary endpoint. |

The producer-defined-interface convention (canonical example: `apps/repository.go:NewAppsRepository`, `apps/service.go:NewService`) means every consumer — handlers, `main.go`, tests — depends on an interface owned by the producing module. Swapping a real Postgres-backed `AppsRepository` for a fake in a test is one line; cross-module wiring stays uniform because every constructor returns an interface.

`main.go` is the single composition root. It loads config, opens the DB pool (25 max open, 5 idle, 5 min lifetime), runs the boot-time reaper (see below), constructs each module's repository → service in order, wires them into the router, and starts the worker goroutine and HTTP server. Shutdown is `signal.NotifyContext(SIGINT, SIGTERM)` cancelling the root context, which propagates to the worker's `select`-on-ticker loop and the HTTP server's 10 s graceful `Shutdown`.

---

## Domain model

Schema lives at `internal/shared/database/schema.sql`, embedded via `//go:embed`, and executed by `NewPostgres()` on every boot. Every statement is idempotent (`CREATE … IF NOT EXISTS`, enum creation wrapped in `DO $$ … EXCEPTION WHEN duplicate_object`).

### `apps`

| Column        | Type           | Notes                                              |
| ------------- | -------------- | -------------------------------------------------- |
| `id`          | `BIGSERIAL` PK |                                                    |
| `slug`        | `TEXT UNIQUE`  | `{provider}-{external_id}`, used in URLs.          |
| `name`        | `TEXT`         |                                                    |
| `provider`    | `app_provider` | Enum: `apple`, `google`. Google is plumbing-only.  |
| `external_id` | `TEXT`         | The App Store ID (e.g. `447188370` for Snapchat).  |

`UNIQUE (provider, external_id)` index lets the UI register the same app idempotently by external ID.

### `reviews`

| Column        | Type                        | Notes                                                                          |
| ------------- | --------------------------- | ------------------------------------------------------------------------------ |
| `id`          | `BIGSERIAL` PK              |                                                                                |
| `external_id` | `TEXT`                      | iTunes' review ID.                                                             |
| `app_id`      | `BIGINT FK -> apps(id)`     | `ON DELETE CASCADE`.                                                           |
| `author`, `score`, `title`, `body`, `version` | — | `score` is `1..5`; optional fields are nullable.                            |
| `reviewed_at` | `TIMESTAMPTZ`               | iTunes-provided timestamp; the column the 48 h window filters on.              |
| `created_at`  | `TIMESTAMPTZ DEFAULT NOW()` |                                                                                |

`UNIQUE (app_id, external_id)` is the foundation of insert-time idempotency: the worker uses `ON CONFLICT DO NOTHING` so re-ingesting the same review is a no-op. `(app_id, reviewed_at DESC)` index serves the time-range query.

### `ingestion_jobs`

One row per polling run. Tracks lifecycle, watermarks for resume, and timing.

| Column                              | Type                          | Notes                                                  |
| ----------------------------------- | ----------------------------- | ------------------------------------------------------ |
| `id`                                | `BIGSERIAL` PK                |                                                        |
| `app_id`                            | `BIGINT FK -> apps(id)`       |                                                        |
| `mode`                              | `ingestion_job_mode`          | `full_scan` or `most_recent`.                          |
| `status`                            | `ingestion_job_status`        | `queued` → `processing` → `completed` / `failed`. (`canceled` reserved.) |
| `last_processed_page`               | `INT`                         | Page checkpoint for resume.                            |
| `last_processed_review_external_id` | `TEXT`                        | Review-ID watermark for incremental polling.           |
| `error`                             | `TEXT`                        | Last failure message (or reaper note).                 |
| `job_start_time`                    | `TIMESTAMPTZ`                 | Earliest time the worker may claim the row.            |
| `created_at`, `updated_at`          | `TIMESTAMPTZ DEFAULT NOW()`   | Audit timestamps; `updated_at` is touched on state transitions. |
| `started_at`, `completed_at`        | `TIMESTAMPTZ`                 |                                                        |

Two indexes that earn their keep:

- `UNIQUE (app_id) WHERE status IN ('queued','processing')` — at-most-one active job per app. A duplicate `EnqueueScan` hits a `23505` violation, which the repository translates to `ErrActiveJobExists`; the service swallows it and returns the existing active job so the API stays idempotent.
- `(job_start_time, id) WHERE status='queued'` — supports the worker's claim query (`ORDER BY job_start_time, id FOR UPDATE SKIP LOCKED LIMIT 1`).

---

## The polling pipeline

### Mode auto-selection

`EnqueueScan` decides the mode the user never has to think about:

- **`full_scan`** on first run (no completed job exists for the app). Walks every page the RSS feed offers, storing every review.
- **`most_recent`** on every subsequent run. Watermark = the most recent review's `external_id`. The worker walks pages until it sees a known review, persists everything *above* the watermark, and stops.

### Worker loop (`internal/modules/reviews/worker.go`)

```
ticker fires every 5s
  drain():
    while ClaimNextQueuedJob() returns a job:
      ProcessJob(job)
      MarkJobCompleted | MarkJobFailed
```

`ClaimNextQueuedJob` is an atomic `UPDATE … RETURNING` driven by `FOR UPDATE SKIP LOCKED` — the row is locked, transitioned to `processing`, and returned to exactly one caller. No second goroutine can claim the same job concurrently.

### Page walk (`Service.ProcessJob` + `Repository.ApplyPageResult`)

Each page is fetched from iTunes, parsed into `[]CreateReviewInput`, then handed to a single transaction that:

1. Batch-inserts via `INSERT INTO reviews (...) SELECT * FROM UNNEST($1::text[], $2::bigint[], …) ON CONFLICT (app_id, external_id) DO NOTHING RETURNING …`. One round trip, one statement, naturally deduplicated by the unique constraint.
2. Updates the job's `last_processed_page` and `last_processed_review_external_id` in the same transaction.

Both the inserts and the watermark advance atomically: a mid-page crash never leaves the watermark ahead of the persisted reviews. A pagination guard terminates the loop if Apple's RSS returns a non-advancing `nextPage` (a quirk that would otherwise spin forever).

### Boot-time reaper (`main.go`)

```go
if reclaimed, err := jobsRepo.ReclaimOrphanedJobs(ctx); err != nil { … }
```

If the previous process died mid-job, the row stays in `processing` forever — no other worker will touch it because the unique index forbids a second active job for that app. On startup, the reaper resets every orphan row to `queued` and annotates the `error` column with a reclaim note. This is what makes the rubric line "the app should be able to be stopped/restarted without losing its progress and state" actually true: the watermark survives in Postgres, and the reaper hands the half-finished job back to the next tick.

---

## HTTP API

| Method | Path                                          | Purpose                                                                                      |
| ------ | --------------------------------------------- | -------------------------------------------------------------------------------------------- |
| GET    | `/api/health`                                 | Reports DB connectivity.                                                                     |
| GET    | `/api/apps`                                   | Lists apps. Query params: `limit`, `offset`.                                                 |
| GET    | `/api/apps/lookup?provider=&externalId=`      | Finds an app by external ID.                                                                 |
| GET    | `/api/apps/{slug}`                            | Fetches an app by slug.                                                                      |
| POST   | `/api/apps`                                   | Creates an app. Body: `{name, externalId, provider}`. Slug is auto-generated.                |
| POST   | `/api/apps/{slug}/reviews/job`                | Enqueues a polling job for the app. Idempotent: returns the existing active job if any.      |
| GET    | `/api/apps/{slug}/reviews/jobs`               | **SSE.** Streams the per-app job summary (current + previous).                               |
| GET    | `/api/apps/{slug}/reviews?range=48h`          | Lists reviews newer than `range` (one of `1h`, `12h`, `24h`, `48h`, `1w`, `1m`).             |

Routing uses Go 1.22+ `http.ServeMux` patterns with method prefixes (`GET /api/...`) and path variables (`{slug}`). No router library needed.

### The SSE endpoint

`GET /api/apps/{slug}/reviews/jobs` streams Server-Sent Events instead of returning a snapshot. The handler:

- Sets `Content-Type: text/event-stream`, `Cache-Control: no-cache`, `Connection: keep-alive`, `X-Accel-Buffering: no` (disables proxy buffering — relevant when fronted by nginx).
- Polls `Service.GetAppJobsSummary` every 1 s and emits a `data:` frame **only when the JSON payload byte-changes** (`bytes.Equal` on the marshalled body). Idle streams cost nothing on the wire.
- Writes a `: keepalive\n\n` comment frame every 20 s so intermediaries don't reap the connection.
- Terminates cleanly when the client disconnects: the request context cancels, the loop falls out, the goroutine returns.

The summary payload classifies the app into one of four states the UI can render directly without computing anything client-side: `available-to-schedule`, `job-scheduled`, `processing`, `error`. SSE was chosen over short polling (wasteful) and websockets (overkill — the stream is one-way, server-to-client, and HTTP/1.1 chunked encoding handles it natively without a second protocol).

Riding alongside the state, every frame carries a `hasNewReviews` boolean so the UI can prompt the user to refresh the list when fresh reviews land *while they're watching*:

- When the SSE connection opens, the handler captures `baselineCount = CountReviewsByAppID(appID)` — a per-stream, in-memory snapshot.
- `hasNewReviews` is emitted as a **one-shot spike**, not a sticky flag. It can only flip `true` on the emit where `previousJob.id` transitions to a new value (a job just completed), and only when **(a)** that new previous job's status is `completed` *and* **(b)** the refreshed count exceeds the running `baselineCount`. See `hasNewReviewsFromCounts` in `reviews/api/dto.go`.
- After every emit the handler advances `baselineCount = current`, so the very next poll with the same `previousJob.id` — and any later job that completes with zero new reviews — collapses back to `false`. Pinning the spike to *new-job-with-new-rows* (rather than a sticky "count ever grew" signal) is what stops a subsequent zero-add scan from re-triggering the UI banner.
- The count is refetched only on `previousJob.id` transitions, not on every poll. If that refetch fails the handler logs and reuses `baselineCount` for `current`, so the flag stays false rather than flapping.
- The baseline is intentionally per-stream: a browser refresh or EventSource auto-reconnect re-captures it from the current count, so the flag never fires on initial page load — only on reviews that arrive after the user started watching.
- The frontend (`ReviewsList.tsx`) latches the spike into a sticky local `hasNewReviews` state that the user clears with the reload button. The server's contract is "fire once per actual new-review growth tied to a newly-completed job"; the stickiness lives on the client.

---

## Testing

| Layer          | Pattern                                                                                                                            |
| -------------- | ---------------------------------------------------------------------------------------------------------------------------------- |
| Repositories   | `sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))` — verbatim SQL match. Shared `newTestRepo(t)` + `assertExpectations(t, mock)` helpers. Reference: `apps/repository_test.go`, `reviews/repository_test.go`. |
| Services       | Hand-rolled fakes that implement the producer-defined interfaces. Fakes record calls and return scripted results. Reference: `reviews/service_test.go`. |
| Worker         | Fake `IngestionJobsRepository` driving the `drain()` loop FIFO and asserting completion/failure paths. Reference: `reviews/worker_test.go`. |
| Convention     | One `Test<Type>(t *testing.T)` per package; sub-cases as `t.Run("Method_scenario", …)`. Wrapped errors checked with `errors.Is` / `errors.As`; module-prefixed error messages checked with `strings.Contains(err.Error(), "reviews: …")`. |

Only test-time third-party dep is `github.com/DATA-DOG/go-sqlmock`. There are intentionally no integration tests against a real Postgres — those would be the next addition, run via `testcontainers-go` against the `apps` and `reviews` repositories' richer queries.

---

## Decisions, assumptions, and tradeoffs

This section is what to read if there's only time for one.

### Stdlib-only Go (one runtime dependency)

`net/http` + `http.ServeMux` for routing, `database/sql` for persistence, `log` for logging, `encoding/json` for serialization, `context.Context` everywhere for cancellation. The only runtime dep is `lib/pq` (the Postgres driver — `database/sql` needs one, and `lib/pq` is the long-standing pure-Go choice).

The cost is more glue code (handlers parse query params by hand, errors are wrapped explicitly). The payoff is that every request flows through code that lives in this repository — no framework magic, no middleware stack to learn, no version-skew between a router and the language. For a 2-3 h challenge meant to demonstrate judgment, that visibility is the right tradeoff. At a real product scale the calculus shifts: `chi` or `echo` for routing, `sqlc` for typed queries, `slog` for structured logs.

### Producer-defined interfaces

Each module owns the interfaces it exposes. Consumers (`main.go`, handlers, sibling modules) only see the interface; the struct stays unexported. This:

- Makes every service swappable with a test fake in one line.
- Forbids the anti-pattern of a service constructor taking `*sql.DB` directly — the boundary is the repository interface, so swapping persistence (e.g. an in-memory implementation for a smoke test) doesn't ripple.
- Keeps `main.go`'s wiring uniform — every line looks like `svc := pkg.NewService(repo)`.

### Embedded schema, applied on every boot

`schema.sql` is `//go:embed`-ed into the binary and executed in `NewPostgres()`. Every statement is idempotent. Adding a column means adding a new column (never mutating in place) — the file is additive.

**This is not how the schema would evolve in production.** A real service uses a versioned migration tool: `golang-migrate`, `goose`, or `atlas` for declarative schemas. Those give a `schema_migrations` table for auditability, forward + backward migrations, dry-runs, and gated CI. The reason for not using one here is scope: the challenge runs locally against a single Postgres, the schema is small, and an idempotent SQL file lets a reviewer see the whole data model in one screen.

### Single-replica worker (idempotent today, not tomorrow)

The worker is correct under the single-replica assumption it ships with:

- **Insert idempotency.** `UNIQUE (app_id, external_id)` + `ON CONFLICT DO NOTHING` means re-running a page is a no-op for the data; only newly-seen rows materialize.
- **Claim idempotency.** `FOR UPDATE SKIP LOCKED` ensures at most one in-process goroutine ever holds a given job row.
- **Crash recovery.** The boot reaper resets `processing` orphans back to `queued` on the next start.

It is **not** correct under multiple replicas: a crashed replica's in-flight job stays orphaned until *its own* next boot reaps it (no other replica will), there is no retry policy or backoff, no exactly-once scheduling, and no visibility beyond `started_at` / `completed_at` columns. The production answer is **[Temporal](https://temporal.io)**: durable execution, exactly-once scheduling, retries with exponential backoff, a real state machine, and built-in visibility. Everything this implementation hand-rolls — the queue, the lease, the reaper, the watermark — is a miniature reproduction of what Temporal provides for free.

### 48-hour window enforced server-side

The client passes `range=48h` as a query param; the backend translates it to `WHERE reviewed_at >= NOW() - INTERVAL '48 hours'` against the `(app_id, reviewed_at DESC)` index. Doing the cut in SQL keeps the response payload bounded and lets the UI offer other windows (1 h … 1 m) using the same endpoint.

### Multi-app support is first-class

`apps` is a real table, not a config flag. `apps.provider` is an enum (`apple`, `google`); the iTunes client sits behind a small interface. Adding Google Play later is a second provider client and a branch in `FetchReviewsFromProvider` — not a refactor. The frontend already shows the provider dropdown (Google is disabled, plumbing exists).

### Explicit non-goals for the challenge

- **Auth.** All endpoints are public. Production: JWT or session cookies, with an auth middleware injected at the router boundary.
- **Rate limiting on outgoing iTunes calls.** A polite production worker would track `Retry-After` headers and back off; the challenge worker fetches at the speed of the ticker.
- **Observability.** `log.Printf` only. Production: `slog` with structured fields, OpenTelemetry traces around the worker loop and HTTP handlers, metrics for queue depth, page-fetch latency, and per-app review-rate.
- **Graceful degradation when iTunes is down.** Failures are logged and the job is marked `failed`; there is no retry-with-backoff or circuit-breaker. Temporal would address this as a side effect of activity retry policies.

---

## What would land next

1. A real migration tool (`golang-migrate`) with versioned migrations in `backend/migrations/`.
2. Temporal (or, as a smaller step, a leased-lock + scheduled retry layer around the existing repository).
3. Structured logging (`log/slog`) and OpenTelemetry traces around `Worker.drain`, `Service.ProcessJob`, and the SSE handler.
4. Per-app polling cadence as a column on `apps`, so popular apps can poll faster and dormant ones can poll once a day.
5. iTunes-side rate-limit handling (`Retry-After`, exponential backoff).
6. Integration tests against `testcontainers-go` Postgres for the repository SQL.

---

## Layout reference

```
backend/
├── cmd/server/main.go                          # composition root
├── internal/
│   ├── app/router.go                           # http.ServeMux wiring
│   ├── modules/
│   │   ├── health/                             # GET /api/health
│   │   ├── apps/                               # apps catalog
│   │   └── reviews/                            # reviews + ingestion jobs + worker + SSE
│   │       ├── reviews.go                      # domain types
│   │       ├── repository.go                   # reviews CRUD
│   │       ├── jobs.go                         # ingestion job types
│   │       ├── jobs_repository.go              # job state machine + batch insert
│   │       ├── service.go                      # business logic, page walk
│   │       ├── worker.go                       # 5s ticker, drain loop
│   │       └── api/handler.go                  # HTTP + SSE handlers
│   └── shared/
│       ├── config/config.go                    # env loading
│       ├── database/{postgres.go, schema.sql}  # //go:embed + idempotent DDL
│       └── providers/itunes/                   # iTunes RSS client
├── go.mod                                       # lib/pq (+ sqlmock for tests)
└── Dockerfile
```
