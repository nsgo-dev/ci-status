-- A re-run replaces a run's stored result. Keep the attempt number and the result of the attempt before the stored one, so the game still sees the failure a re-run is fixing while it runs and credits the fix once it passes.
ALTER TABLE ci_metrics
    ADD COLUMN run_attempt integer NOT NULL DEFAULT 0,
    ADD COLUMN prior_conclusion text NOT NULL DEFAULT '',
    ADD COLUMN prior_completed_at timestamptz;

UPDATE ci_metrics m
SET run_attempt = (l.raw_run->>'run_attempt')::integer
FROM ci_logs l
WHERE l.project_id = m.project_id AND l.run_id = m.run_id
  AND jsonb_typeof(l.raw_run->'run_attempt') = 'number';

-- The game's event feed lists the latest completed runs by completion time.
CREATE INDEX ci_metrics_completed_idx ON ci_metrics (run_completed_at DESC NULLS LAST, run_id DESC) WHERE status = 'completed';
-- Each repository card lists its own latest completed runs.
CREATE INDEX ci_metrics_project_completed_idx ON ci_metrics (project_id, run_completed_at DESC NULLS LAST, run_id DESC) WHERE status = 'completed';
