CREATE TABLE orgs (
    id bigserial PRIMARY KEY,
    login text NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE projects (
    id bigserial PRIMARY KEY,
    org_id bigint NOT NULL REFERENCES orgs (id) ON DELETE CASCADE,
    full_name text NOT NULL UNIQUE,
    enabled boolean NOT NULL DEFAULT true,
    archived boolean NOT NULL DEFAULT false,
    watermark_run_id bigint NOT NULL DEFAULT 0,
    runs_etag text NOT NULL DEFAULT '',
    discovered_at timestamptz NOT NULL DEFAULT now(),
    last_synced_at timestamptz
);

CREATE INDEX projects_sync_order_idx ON projects (enabled, last_synced_at NULLS FIRST);

CREATE TABLE ci_logs (
    id bigserial PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    run_id bigint NOT NULL,
    raw_run jsonb NOT NULL,
    raw_jobs jsonb,
    fetched_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id, run_id)
);

CREATE TABLE ci_metrics (
    id bigserial PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    run_id bigint NOT NULL,
    workflow text NOT NULL DEFAULT '',
    event text NOT NULL DEFAULT '',
    branch text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT '',
    conclusion text NOT NULL DEFAULT '',
    run_created_at timestamptz NOT NULL,
    run_started_at timestamptz,
    run_completed_at timestamptz,
    duration_s bigint NOT NULL DEFAULT 0,
    jobs_total integer,
    jobs_failed integer,
    pr_number integer,
    html_url text NOT NULL DEFAULT '',
    UNIQUE (project_id, run_id)
);

CREATE INDEX ci_metrics_project_created_idx ON ci_metrics (project_id, run_created_at DESC);
CREATE INDEX ci_metrics_created_idx ON ci_metrics (run_created_at);

CREATE TABLE sync_runs (
    id bigserial PRIMARY KEY,
    project_id bigint REFERENCES projects (id) ON DELETE CASCADE,
    kind text NOT NULL,
    started_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    status text NOT NULL DEFAULT 'running',
    pages integer NOT NULL DEFAULT 0,
    requests integer NOT NULL DEFAULT 0,
    runs_seen integer NOT NULL DEFAULT 0,
    runs_inserted integer NOT NULL DEFAULT 0,
    runs_updated integer NOT NULL DEFAULT 0,
    duration_ms bigint NOT NULL DEFAULT 0,
    error text NOT NULL DEFAULT ''
);

CREATE INDEX sync_runs_started_idx ON sync_runs (started_at DESC);
CREATE INDEX sync_runs_project_idx ON sync_runs (project_id, started_at DESC);
