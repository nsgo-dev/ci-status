-- Jobs read while their run was still in progress were kept after the run completed; read them again.
UPDATE ci_metrics m
SET jobs_fetched_at = NULL
WHERE m.status = 'completed'
  AND m.jobs_fetched_at IS NOT NULL
  AND EXISTS (
      SELECT 1 FROM ci_jobs j
      WHERE j.project_id = m.project_id AND j.run_id = m.run_id AND j.status <> 'completed'
  );
