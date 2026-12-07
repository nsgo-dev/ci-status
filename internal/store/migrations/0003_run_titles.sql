ALTER TABLE ci_metrics ADD COLUMN display_title text NOT NULL DEFAULT '';
ALTER TABLE ci_metrics ADD COLUMN head_sha text NOT NULL DEFAULT '';
CREATE INDEX ci_metrics_display_idx ON ci_metrics (project_id, run_created_at DESC);
