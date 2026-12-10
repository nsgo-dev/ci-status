-- prior_attempt_wanted held one attempt, so a run first seen two or more attempts past its stored one, or re-run again before the wanted attempt was read, lost the attempts in between. attempts_wanted lists every attempt whose result ingestion still has to read from GitHub, ascending. attempts_wanted_at is when attempts were last added, so a fresh re-run is read before an older backlog; attempts_failed_at is when reading one last failed, so a run GitHub cannot answer now waits behind the others instead of blocking them.
ALTER TABLE ci_metrics
    ADD COLUMN attempts_wanted integer[] NOT NULL DEFAULT '{}',
    ADD COLUMN attempts_wanted_at timestamptz,
    ADD COLUMN attempts_failed_at timestamptz;

UPDATE ci_metrics
SET attempts_wanted = ARRAY[prior_attempt_wanted], attempts_wanted_at = now()
WHERE prior_attempt_wanted > 0;

DROP INDEX IF EXISTS ci_metrics_prior_wanted_idx;
ALTER TABLE ci_metrics DROP COLUMN prior_attempt_wanted;

CREATE INDEX ci_metrics_attempts_wanted_idx ON ci_metrics (project_id) WHERE cardinality(attempts_wanted) > 0;
