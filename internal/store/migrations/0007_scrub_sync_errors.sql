-- sync_runs.error is served by /api/syncs. Rows written before errors were filtered can hold raw database and network errors that name hosts, users and databases: keep only GitHub's API errors, the rate-limit pause, timeouts and the sync's own messages, and store anything else as "internal error", as new rows do.
UPDATE sync_runs
SET error = CASE
    WHEN position('github api: status ' IN error) > 0 THEN substr(error, position('github api: status ' IN error))
    WHEN error IN ('paused by a GitHub rate limit', 'the repository is not public', 'the repository moved or was replaced',
                   'invalid project name', 'another sync holds the project lock',
                   'context deadline exceeded', 'context canceled') THEN error
    WHEN error LIKE '%context deadline exceeded%' THEN 'context deadline exceeded'
    WHEN error LIKE '%context canceled%' THEN 'context canceled'
    ELSE 'internal error'
END
WHERE error <> '';

-- Earlier syncs could store a page 1 ETag after keeping only part of that page, and a 304 then hid the missing runs for good. Drop every stored ETag so the first sync after this migration reads page 1 again.
UPDATE projects SET runs_etag = '' WHERE runs_etag <> '';
UPDATE project_workflows SET runs_etag = '' WHERE runs_etag <> '';
