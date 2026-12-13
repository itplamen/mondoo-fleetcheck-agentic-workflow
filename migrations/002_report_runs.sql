CREATE TABLE IF NOT EXISTS report_runs (
    id             BIGSERIAL PRIMARY KEY,
    planned_at     TIMESTAMPTZ NOT NULL,
    kind           TEXT NOT NULL,
    status         TEXT NOT NULL DEFAULT 'running',
    error          TEXT NOT NULL DEFAULT '',
    started_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at    TIMESTAMPTZ,
    patch_plan_csv BYTEA,
    findings_zip   BYTEA
);

CREATE UNIQUE INDEX IF NOT EXISTS report_runs_schedule_idx
    ON report_runs (planned_at) WHERE kind = 'schedule';
