-- A re-run seen only after the attempt before it finished, because that attempt was still running or never seen at the last read, has no stored result for it. prior_attempt_wanted is the attempt whose result ingestion still has to read from GitHub; 0 when none.
ALTER TABLE ci_metrics ADD COLUMN prior_attempt_wanted integer NOT NULL DEFAULT 0;

CREATE INDEX ci_metrics_prior_wanted_idx ON ci_metrics (project_id, run_created_at DESC, run_id DESC) WHERE prior_attempt_wanted > 0;
