-- A re-run seen only after the attempts before it finished, because they were still running or never seen at the last read, has no stored result for them. attempts_wanted lists every attempt whose result ingestion still has to read from GitHub, ascending. attempts_wanted_at is when attempts were last added, so a fresh re-run is read before an older backlog; attempts_failed_at is when reading one last failed, so a run GitHub cannot answer now waits behind the others instead of blocking them.
ALTER TABLE ci_metrics
    ADD COLUMN attempts_wanted integer[] NOT NULL DEFAULT '{}',
    ADD COLUMN attempts_wanted_at timestamptz,
    ADD COLUMN attempts_failed_at timestamptz;

CREATE INDEX ci_metrics_attempts_wanted_idx ON ci_metrics (project_id) WHERE cardinality(attempts_wanted) > 0;
