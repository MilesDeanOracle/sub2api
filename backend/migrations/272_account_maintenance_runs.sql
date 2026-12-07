-- Account maintenance runs (pull / probe) and probe reports.
-- This is an independent table: no foreign keys, triggers, or changes to
-- existing tables. Pull only updates accounts.credentials.model_mapping at
-- runtime; all task/report data lives here.
CREATE TABLE IF NOT EXISTS account_maintenance_runs (
    id              BIGSERIAL PRIMARY KEY,
    account_id      BIGINT NOT NULL,
    kind            VARCHAR(16) NOT NULL CHECK (kind IN ('pull', 'probe')),
    status          VARCHAR(16) NOT NULL CHECK (status IN ('queued', 'running', 'success', 'partial', 'failed')),
    model_count     INT NOT NULL DEFAULT 0 CHECK (model_count >= 0),
    success_count   INT NOT NULL DEFAULT 0 CHECK (success_count >= 0),
    failure_count   INT NOT NULL DEFAULT 0 CHECK (failure_count >= 0),
    skipped_count   INT NOT NULL DEFAULT 0 CHECK (skipped_count >= 0),
    error_message   TEXT NOT NULL DEFAULT '',
    results         JSONB NOT NULL DEFAULT '[]'::jsonb,
    started_at      TIMESTAMPTZ,
    finished_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_account_maintenance_runs_latest
    ON account_maintenance_runs (account_id, kind, created_at DESC, id DESC);

-- At most one active pull/probe per account. The worker clears the row by
-- moving it to a terminal status; interrupted rows are failed on startup.
CREATE UNIQUE INDEX IF NOT EXISTS uq_account_maintenance_runs_active
    ON account_maintenance_runs (account_id)
    WHERE status IN ('queued', 'running');
