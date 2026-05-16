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
