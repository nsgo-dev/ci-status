-- GitHub's repository id identifies a project across renames.
ALTER TABLE projects ADD COLUMN github_id bigint;
CREATE UNIQUE INDEX projects_github_id_key ON projects (github_id);

-- auto_selected is the last heuristic selection; a selected value that differs from it was set by hand and survives the daily refresh.
ALTER TABLE project_workflows ADD COLUMN auto_selected boolean NOT NULL DEFAULT true;
UPDATE project_workflows SET auto_selected = selected;

-- An unfinished catch-up: runs from backfill_top_run_id down to page backfill_page are stored, and the sync resumes at that page until it reaches watermark_run_id.
ALTER TABLE project_workflows ADD COLUMN backfill_top_run_id bigint NOT NULL DEFAULT 0;
ALTER TABLE project_workflows ADD COLUMN backfill_page integer NOT NULL DEFAULT 0;

-- Earlier syncs advanced the watermark past pages they never read. Re-read each workflow below its first page once, down to the end of the listing.
UPDATE project_workflows
SET backfill_top_run_id = watermark_run_id, backfill_page = 2, watermark_run_id = 0
WHERE watermark_run_id > 0;
