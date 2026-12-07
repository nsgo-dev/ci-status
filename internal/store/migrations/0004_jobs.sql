ALTER TABLE ci_metrics ADD COLUMN jobs_fetched_at timestamptz;
CREATE INDEX ci_metrics_jobs_pending_idx ON ci_metrics (project_id, workflow_id, run_created_at DESC)
    WHERE jobs_fetched_at IS NULL;

CREATE TABLE ci_jobs (
    id bigserial PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    run_id bigint NOT NULL,
    workflow_id bigint NOT NULL,
    job_id bigint NOT NULL,
    name text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT '',
    conclusion text NOT NULL DEFAULT '',
    started_at timestamptz,
    completed_at timestamptz,
    duration_s bigint NOT NULL DEFAULT 0,
    runner_name text NOT NULL DEFAULT '',
    UNIQUE (project_id, job_id)
);

CREATE INDEX ci_jobs_run_idx ON ci_jobs (project_id, run_id);
CREATE INDEX ci_jobs_component_idx ON ci_jobs (project_id, workflow_id, name, started_at DESC);
