ALTER TABLE projects ADD COLUMN default_branch text NOT NULL DEFAULT '';
ALTER TABLE projects ADD COLUMN workflows_synced_at timestamptz;

ALTER TABLE ci_metrics ADD COLUMN workflow_id bigint NOT NULL DEFAULT 0;
ALTER TABLE ci_metrics ADD COLUMN workflow_path text NOT NULL DEFAULT '';
CREATE INDEX ci_metrics_workflow_idx ON ci_metrics (project_id, workflow_id, run_created_at DESC);

ALTER TABLE sync_runs ADD COLUMN workflow text NOT NULL DEFAULT '';

CREATE TABLE project_workflows (
    id bigserial PRIMARY KEY,
    project_id bigint NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    workflow_id bigint NOT NULL,
    name text NOT NULL DEFAULT '',
    path text NOT NULL DEFAULT '',
    selected boolean NOT NULL DEFAULT true,
    watermark_run_id bigint NOT NULL DEFAULT 0,
    runs_etag text NOT NULL DEFAULT '',
    last_synced_at timestamptz,
    UNIQUE (project_id, workflow_id)
);

CREATE INDEX project_workflows_selected_idx ON project_workflows (project_id, selected);
