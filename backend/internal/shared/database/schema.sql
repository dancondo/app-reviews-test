-- Runway database schema.
-- This file is embedded into the Go binary via //go:embed and executed on
-- every boot. All statements MUST be idempotent (use IF NOT EXISTS, etc.)
-- because they will run repeatedly across application restarts.

CREATE TABLE IF NOT EXISTS _meta (
    key         TEXT PRIMARY KEY,
    value       TEXT        NOT NULL,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO _meta (key, value)
VALUES ('schema_initialized', 'true')
ON CONFLICT (key) DO NOTHING;

-- apps: catalog of apps we track (Apple / Google).
DO $$ BEGIN
    CREATE TYPE app_provider AS ENUM ('apple', 'google');
EXCEPTION WHEN duplicate_object THEN null;
END $$;

CREATE TABLE IF NOT EXISTS apps (
    id          BIGSERIAL    PRIMARY KEY,
    slug        TEXT         NOT NULL UNIQUE,
    name        TEXT         NOT NULL,
    provider    app_provider NOT NULL,
    external_id TEXT         NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS apps_provider_external_id_idx
    ON apps (provider, external_id);

-- reviews: app-store reviews tied to apps.id
CREATE TABLE IF NOT EXISTS reviews (
    id           BIGSERIAL    PRIMARY KEY,
    external_id  TEXT         NOT NULL,
    app_id       BIGINT       NOT NULL,
    author       TEXT         NOT NULL,
    score        INT          NOT NULL,
    title        TEXT,
    body         TEXT,
    version      TEXT,
    raw_payload  TEXT,
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    reviewed_at  TIMESTAMPTZ  NOT NULL,
    CONSTRAINT fk_reviews_app
        FOREIGN KEY (app_id) REFERENCES apps(id) ON DELETE CASCADE,
    CONSTRAINT uq_reviews_app_external
        UNIQUE (app_id, external_id)
);

CREATE INDEX IF NOT EXISTS reviews_app_reviewed_at_idx
    ON reviews (app_id, reviewed_at DESC);

-- ingestion_jobs: tracks per-app review-feed ingestion runs.
DO $$ BEGIN
    CREATE TYPE ingestion_job_status AS ENUM (
        'queued',
        'processing',
        'completed',
        'failed',
        'canceled'
    );
EXCEPTION WHEN duplicate_object THEN null;
END $$;

DO $$ BEGIN
    CREATE TYPE ingestion_job_mode AS ENUM (
        'full_scan',
        'most_recent'
    );
EXCEPTION WHEN duplicate_object THEN null;
END $$;

CREATE TABLE IF NOT EXISTS ingestion_jobs (
    id                                  BIGSERIAL PRIMARY KEY,
    app_id                              BIGINT NOT NULL REFERENCES apps(id) ON DELETE CASCADE,
    mode                                ingestion_job_mode NOT NULL,
    status                              ingestion_job_status NOT NULL DEFAULT 'queued',
    last_processed_page                 INT,
    last_processed_review_external_id   TEXT,
    error                               TEXT,
    job_start_time                      TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at                          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at                          TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at                          TIMESTAMPTZ,
    completed_at                        TIMESTAMPTZ
);

-- At most one active (queued or processing) job per app. A second concurrent
-- POST /reviews/job for the same app hits a 23505 violation, which the
-- repository translates to ErrActiveJobExists so the caller can no-op.
-- Recovery of orphaned 'processing' rows after a crash is handled by the
-- boot reaper, not by re-claim.
CREATE UNIQUE INDEX IF NOT EXISTS uq_ingestion_jobs_active_per_app
    ON ingestion_jobs (app_id)
    WHERE status IN ('queued', 'processing');

-- Supports the worker's claim query: scan queued rows whose job_start_time
-- has arrived, ordered by start time then id.
CREATE INDEX IF NOT EXISTS idx_ingestion_jobs_claimable
    ON ingestion_jobs (job_start_time, id)
    WHERE status = 'queued';
