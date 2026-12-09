// Package store persists CI metrics in PostgreSQL.
package store

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/nsgo-dev/ci-status/internal/model"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store wraps a PostgreSQL connection pool.
type Store struct {
	pool *pgxpool.Pool
}

// Open connects to PostgreSQL and verifies the connection.
func Open(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, fmt.Errorf("open pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &Store{pool: pool}, nil
}

// Close releases the pool.
func (s *Store) Close() {
	s.pool.Close()
}

// Ping checks the database connection.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// Migrate applies embedded migrations once each.
func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.pool.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version text PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	entries, err := fs.ReadDir(migrations, "migrations")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".sql") {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		var applied bool
		if err := s.pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, name,
		).Scan(&applied); err != nil {
			return fmt.Errorf("check migration %s: %w", name, err)
		}
		if applied {
			continue
		}
		sqlBytes, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := s.pool.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(sqlBytes)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("apply %s: %w", name, err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations (version) VALUES ($1)`, name,
		); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
		if err := tx.Commit(ctx); err != nil {
			return err
		}
	}
	return nil
}

const projectColumns = `p.id, p.org_id, o.login, p.full_name, p.enabled, p.archived,
	p.default_branch, p.workflows_synced_at, p.last_synced_at, p.watermark_run_id, p.runs_etag`

func scanProject(row pgx.Row) (model.Project, error) {
	var project model.Project
	err := row.Scan(&project.ID, &project.OrgID, &project.OrgLogin, &project.FullName,
		&project.Enabled, &project.Archived, &project.DefaultBranch, &project.WorkflowsSyncedAt,
		&project.LastSyncedAt, &project.WatermarkRunID, &project.RunsETag)
	return project, err
}

// UpsertOrg returns the org id, creating the org when needed.
func (s *Store) UpsertOrg(ctx context.Context, login string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO orgs (login) VALUES ($1)
		 ON CONFLICT (login) DO UPDATE SET login = EXCLUDED.login
		 RETURNING id`, login,
	).Scan(&id)
	return id, err
}

// UpsertProject returns the project, creating or refreshing it.
func (s *Store) UpsertProject(ctx context.Context, orgID int64, fullName string, archived bool) (model.Project, error) {
	var project model.Project
	err := s.pool.QueryRow(ctx,
		`INSERT INTO projects (org_id, full_name, archived) VALUES ($1, $2, $3)
		 ON CONFLICT (full_name) DO UPDATE
		 SET org_id = EXCLUDED.org_id, archived = EXCLUDED.archived
		 RETURNING id, org_id, full_name, enabled, archived, default_branch,
		           workflows_synced_at, last_synced_at, watermark_run_id, runs_etag`,
		orgID, fullName, archived,
	).Scan(&project.ID, &project.OrgID, &project.FullName, &project.Enabled,
		&project.Archived, &project.DefaultBranch, &project.WorkflowsSyncedAt,
		&project.LastSyncedAt, &project.WatermarkRunID, &project.RunsETag)
	return project, err
}

// GetProjectByFullName returns one project or pgx.ErrNoRows.
func (s *Store) GetProjectByFullName(ctx context.Context, fullName string) (model.Project, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+projectColumns+`
		 FROM projects p JOIN orgs o ON o.id = p.org_id
		 WHERE p.full_name = $1`, fullName)
	return scanProject(row)
}

// ListProjectsForSync returns enabled projects, least recently synced first.
func (s *Store) ListProjectsForSync(ctx context.Context, limit int) ([]model.Project, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+projectColumns+`
		 FROM projects p JOIN orgs o ON o.id = p.org_id
		 WHERE p.enabled AND NOT p.archived
		 ORDER BY p.last_synced_at NULLS FIRST, p.id
		 LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []model.Project
	for rows.Next() {
		project, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}
	return projects, rows.Err()
}

// ListProjectsForTick returns up to neverSynced enabled projects that have never been synced, oldest first, plus up to synced enabled projects that have, least recently synced first.
func (s *Store) ListProjectsForTick(ctx context.Context, neverSynced, synced int) ([]model.Project, error) {
	rows, err := s.pool.Query(ctx,
		`(SELECT `+projectColumns+`
		  FROM projects p JOIN orgs o ON o.id = p.org_id
		  WHERE p.enabled AND NOT p.archived AND p.last_synced_at IS NULL
		  ORDER BY p.id
		  LIMIT $1)
		 UNION ALL
		 (SELECT `+projectColumns+`
		  FROM projects p JOIN orgs o ON o.id = p.org_id
		  WHERE p.enabled AND NOT p.archived AND p.last_synced_at IS NOT NULL
		  ORDER BY p.last_synced_at, p.id
		  LIMIT $2)`, neverSynced, synced)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []model.Project
	for rows.Next() {
		project, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}
	return projects, rows.Err()
}

// ListProjects returns every project for the API.
func (s *Store) ListProjects(ctx context.Context) ([]model.Project, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT `+projectColumns+`
		 FROM projects p JOIN orgs o ON o.id = p.org_id
		 ORDER BY o.login, p.full_name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var projects []model.Project
	for rows.Next() {
		project, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		projects = append(projects, project)
	}
	return projects, rows.Err()
}

// ProjectByID returns one project for the API.
func (s *Store) ProjectByID(ctx context.Context, id int64) (model.Project, error) {
	row := s.pool.QueryRow(ctx,
		`SELECT `+projectColumns+`
		 FROM projects p JOIN orgs o ON o.id = p.org_id
		 WHERE p.id = $1`, id)
	return scanProject(row)
}

// UpsertRun stores the raw payload and the derived metric. It reports whether
// the metric row was inserted rather than updated.
func (s *Store) UpsertRun(ctx context.Context, projectID int64, rawRun, rawJobs []byte, m model.Metric) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var jobs any
	if len(rawJobs) > 0 {
		jobs = string(rawJobs)
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO ci_logs (project_id, run_id, raw_run, raw_jobs, fetched_at)
		 VALUES ($1, $2, $3, $4, now())
		 ON CONFLICT (project_id, run_id) DO UPDATE
		 SET raw_run = EXCLUDED.raw_run,
		     raw_jobs = COALESCE(EXCLUDED.raw_jobs, ci_logs.raw_jobs),
		     fetched_at = now()`,
		projectID, m.RunID, string(rawRun), jobs,
	); err != nil {
		return false, err
	}

	var inserted bool
	if err := tx.QueryRow(ctx,
		`INSERT INTO ci_metrics (
		    project_id, run_id, workflow_id, workflow_path, workflow, display_title,
		    head_sha, event, branch, status, conclusion, run_created_at,
		    run_started_at, run_completed_at, duration_s, jobs_total, jobs_failed,
		    pr_number, html_url)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
		         $15, $16, $17, $18, $19)
		 ON CONFLICT (project_id, run_id) DO UPDATE
		 SET workflow_id = EXCLUDED.workflow_id,
		     workflow_path = EXCLUDED.workflow_path,
		     workflow = EXCLUDED.workflow,
		     display_title = EXCLUDED.display_title,
		     head_sha = EXCLUDED.head_sha,
		     event = EXCLUDED.event,
		     branch = EXCLUDED.branch,
		     status = EXCLUDED.status,
		     conclusion = EXCLUDED.conclusion,
		     run_created_at = EXCLUDED.run_created_at,
		     run_started_at = EXCLUDED.run_started_at,
		     run_completed_at = EXCLUDED.run_completed_at,
		     duration_s = EXCLUDED.duration_s,
		     jobs_total = COALESCE(EXCLUDED.jobs_total, ci_metrics.jobs_total),
		     jobs_failed = COALESCE(EXCLUDED.jobs_failed, ci_metrics.jobs_failed),
		     pr_number = COALESCE(EXCLUDED.pr_number, ci_metrics.pr_number),
		     html_url = EXCLUDED.html_url
		 RETURNING (xmax = 0)`,
		projectID, m.RunID, m.WorkflowID, m.WorkflowPath, m.Workflow,
		m.DisplayTitle, m.HeadSHA, m.Event, m.Branch, m.Status, m.Conclusion,
		m.CreatedAt, m.StartedAt, m.CompletedAt, m.DurationSec, m.JobsTotal,
		m.JobsFailed, m.PRNumber, m.HTMLURL,
	).Scan(&inserted); err != nil {
		return false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return inserted, nil
}

// SaveJobs replaces one run's jobs, updates its counters, and marks it
// fetched.
func (s *Store) SaveJobs(ctx context.Context, projectID, runID int64, total, failed int, rawJobs []byte, jobs []model.Job) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx,
		`DELETE FROM ci_jobs WHERE project_id = $1 AND run_id = $2`, projectID, runID); err != nil {
		return err
	}
	for _, job := range jobs {
		if _, err := tx.Exec(ctx,
			`INSERT INTO ci_jobs (project_id, run_id, workflow_id, job_id, name, status,
			    conclusion, started_at, completed_at, duration_s, runner_name)
			 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
			 ON CONFLICT (project_id, job_id) DO UPDATE
			 SET run_id = EXCLUDED.run_id, workflow_id = EXCLUDED.workflow_id,
			     name = EXCLUDED.name, status = EXCLUDED.status,
			     conclusion = EXCLUDED.conclusion, started_at = EXCLUDED.started_at,
			     completed_at = EXCLUDED.completed_at, duration_s = EXCLUDED.duration_s,
			     runner_name = EXCLUDED.runner_name`,
			projectID, runID, job.WorkflowID, job.JobID, job.Name, job.Status,
			job.Conclusion, job.StartedAt, job.CompletedAt, job.DurationSec,
			job.RunnerName); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx,
		`UPDATE ci_metrics SET jobs_total = $3, jobs_failed = $4, jobs_fetched_at = now()
		 WHERE project_id = $1 AND run_id = $2`,
		projectID, runID, total, failed); err != nil {
		return err
	}
	if len(rawJobs) > 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE ci_logs SET raw_jobs = $3 WHERE project_id = $1 AND run_id = $2`,
			projectID, runID, string(rawJobs)); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// JobCandidates returns runs that need job data: the two newest runs per day
// and failed runs, newest first.
func (s *Store) JobCandidates(ctx context.Context, projectID, workflowID int64, since time.Time, limit int) ([]int64, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT run_id FROM (
		    SELECT m.run_id, m.run_created_at, m.conclusion,
		           row_number() OVER (
		               PARTITION BY date_trunc('day', m.run_created_at)
		               ORDER BY m.run_created_at DESC
		           ) AS day_rank
		    FROM ci_metrics m
		    WHERE m.project_id = $1 AND m.workflow_id = $2
		      AND m.jobs_fetched_at IS NULL
		      AND m.run_created_at >= $3
		 ) ranked
		 WHERE day_rank <= 2
		    OR conclusion IN ('failure', 'timed_out', 'startup_failure', 'action_required')
		 ORDER BY (day_rank <= 2) DESC,
		          (conclusion IN ('failure', 'timed_out', 'startup_failure', 'action_required')) DESC,
		          run_created_at DESC
		 LIMIT $4`, projectID, workflowID, since, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// AllJobComponents aggregates job durations by workflow and job name.
func (s *Store) AllJobComponents(ctx context.Context, since time.Time) (map[int64]map[int64][]model.JobComponent, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT j.project_id, j.workflow_id, j.name, count(*),
		        avg(j.duration_s)::bigint,
		        percentile_cont(0.5) WITHIN GROUP (ORDER BY j.duration_s)::bigint
		 FROM ci_jobs j
		 JOIN project_workflows w ON w.project_id = j.project_id
		      AND w.workflow_id = j.workflow_id AND w.selected
		 WHERE j.started_at >= $1 AND j.duration_s > 0
		 GROUP BY 1, 2, 3
		 ORDER BY 1, 2, 5 DESC`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[int64]map[int64][]model.JobComponent)
	for rows.Next() {
		var projectID int64
		var component model.JobComponent
		var average, p50 int64
		if err := rows.Scan(&projectID, &component.WorkflowID, &component.Name,
			&component.Samples, &average, &p50); err != nil {
			return nil, err
		}
		component.AverageSeconds = &average
		component.P50Seconds = &p50
		if result[projectID] == nil {
			result[projectID] = make(map[int64][]model.JobComponent)
		}
		result[projectID][component.WorkflowID] = append(result[projectID][component.WorkflowID], component)
	}
	return result, rows.Err()
}

// AllLatestJobs returns the jobs of the latest completed run per workflow.
func (s *Store) AllLatestJobs(ctx context.Context) (map[int64]map[int64][]model.Job, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT j.project_id, j.workflow_id, j.job_id, j.run_id, j.name, j.status,
		        j.conclusion, j.started_at, j.completed_at, j.duration_s, j.runner_name
		 FROM ci_jobs j
		 JOIN (
		     SELECT DISTINCT ON (m.project_id, m.workflow_id)
		            m.project_id, m.workflow_id, m.run_id
		     FROM ci_metrics m
		     JOIN project_workflows w ON w.project_id = m.project_id
		          AND w.workflow_id = m.workflow_id AND w.selected
		     WHERE m.status = 'completed' AND m.jobs_fetched_at IS NOT NULL
		     ORDER BY m.project_id, m.workflow_id, m.run_created_at DESC
		 ) latest ON latest.project_id = j.project_id
		          AND latest.workflow_id = j.workflow_id
		          AND latest.run_id = j.run_id
		 ORDER BY j.project_id, j.workflow_id, j.started_at NULLS LAST`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[int64]map[int64][]model.Job)
	for rows.Next() {
		var projectID int64
		var job model.Job
		if err := rows.Scan(&projectID, &job.WorkflowID, &job.JobID, &job.RunID,
			&job.Name, &job.Status, &job.Conclusion, &job.StartedAt,
			&job.CompletedAt, &job.DurationSec, &job.RunnerName); err != nil {
			return nil, err
		}
		if result[projectID] == nil {
			result[projectID] = make(map[int64][]model.Job)
		}
		result[projectID][job.WorkflowID] = append(result[projectID][job.WorkflowID], job)
	}
	return result, rows.Err()
}

// UpdateProjectSync advances the watermark and records the sync time.
func (s *Store) UpdateProjectSync(ctx context.Context, projectID, watermark int64, syncedAt time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE projects
		 SET last_synced_at = $2, watermark_run_id = GREATEST(watermark_run_id, $3)
		 WHERE id = $1`, projectID, syncedAt, watermark)
	return err
}

// AcquireProjectLock takes a session advisory lock for one project. The
// returned release function must be called by the same caller.
func (s *Store) AcquireProjectLock(ctx context.Context, projectID int64) (bool, func(), error) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return false, nil, err
	}
	var acquired bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, projectID).Scan(&acquired); err != nil {
		conn.Release()
		return false, nil, err
	}
	if !acquired {
		conn.Release()
		return false, func() {}, nil
	}
	release := func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, projectID)
		conn.Release()
	}
	return true, release, nil
}

// SaveETag stores the conditional request tag for the first runs page.
func (s *Store) SaveETag(ctx context.Context, projectID int64, etag string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE projects SET runs_etag = $2 WHERE id = $1`, projectID, etag)
	return err
}

// SetProjectRepo records the default branch and when workflows were read.
func (s *Store) SetProjectRepo(ctx context.Context, projectID int64, defaultBranch string, syncedAt time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE projects SET default_branch = $2, workflows_synced_at = $3 WHERE id = $1`,
		projectID, defaultBranch, syncedAt)
	return err
}

// UpsertWorkflow stores a workflow and whether it counts as CI.
func (s *Store) UpsertWorkflow(ctx context.Context, projectID, workflowID int64, name, path string, selected bool) error {
	_, err := s.pool.Exec(ctx,
		`INSERT INTO project_workflows (project_id, workflow_id, name, path, selected)
		 VALUES ($1, $2, $3, $4, $5)
		 ON CONFLICT (project_id, workflow_id) DO UPDATE
		 SET name = EXCLUDED.name, path = EXCLUDED.path, selected = EXCLUDED.selected`,
		projectID, workflowID, name, path, selected)
	return err
}

// ListSelectedWorkflows returns the CI workflows of one project.
func (s *Store) ListSelectedWorkflows(ctx context.Context, projectID int64) ([]model.Workflow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT workflow_id, name, path, selected, watermark_run_id, runs_etag, last_synced_at
		 FROM project_workflows
		 WHERE project_id = $1 AND selected
		 ORDER BY name, workflow_id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var workflows []model.Workflow
	for rows.Next() {
		var workflow model.Workflow
		if err := rows.Scan(&workflow.WorkflowID, &workflow.Name, &workflow.Path,
			&workflow.Selected, &workflow.WatermarkRunID, &workflow.RunsETag,
			&workflow.LastSyncedAt); err != nil {
			return nil, err
		}
		workflows = append(workflows, workflow)
	}
	return workflows, rows.Err()
}

// AllSelectedWorkflows returns the selected workflows of every project.
func (s *Store) AllSelectedWorkflows(ctx context.Context) (map[int64][]model.Workflow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT project_id, workflow_id, name, path, selected, watermark_run_id,
		        runs_etag, last_synced_at
		 FROM project_workflows
		 WHERE selected
		 ORDER BY project_id, name, workflow_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[int64][]model.Workflow)
	for rows.Next() {
		var projectID int64
		var workflow model.Workflow
		if err := rows.Scan(&projectID, &workflow.WorkflowID, &workflow.Name,
			&workflow.Path, &workflow.Selected, &workflow.WatermarkRunID,
			&workflow.RunsETag, &workflow.LastSyncedAt); err != nil {
			return nil, err
		}
		result[projectID] = append(result[projectID], workflow)
	}
	return result, rows.Err()
}

// UpdateWorkflowSync advances one workflow's watermark.
func (s *Store) UpdateWorkflowSync(ctx context.Context, projectID, workflowID, watermark int64, syncedAt time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE project_workflows
		 SET last_synced_at = $4, watermark_run_id = GREATEST(watermark_run_id, $3)
		 WHERE project_id = $1 AND workflow_id = $2`,
		projectID, workflowID, watermark, syncedAt)
	return err
}

// SaveWorkflowETag stores the conditional request tag for a workflow's first page.
func (s *Store) SaveWorkflowETag(ctx context.Context, projectID, workflowID int64, etag string) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE project_workflows SET runs_etag = $3 WHERE project_id = $1 AND workflow_id = $2`,
		projectID, workflowID, etag)
	return err
}

// StartSyncRun opens a telemetry row.
func (s *Store) StartSyncRun(ctx context.Context, projectID *int64, kind, workflow string) (int64, error) {
	var id int64
	err := s.pool.QueryRow(ctx,
		`INSERT INTO sync_runs (project_id, kind, workflow, status)
		 VALUES ($1, $2, $3, 'running')
		 RETURNING id`, projectID, kind, workflow,
	).Scan(&id)
	return id, err
}

// FinishSyncRun closes a telemetry row.
func (s *Store) FinishSyncRun(ctx context.Context, id int64, result model.SyncResult) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE sync_runs
		 SET finished_at = now(), status = $2, pages = $3, requests = $4,
		     runs_seen = $5, runs_inserted = $6, runs_updated = $7, error = $8,
		     duration_ms = GREATEST(0, (EXTRACT(EPOCH FROM (now() - started_at)) * 1000)::bigint)
		 WHERE id = $1`,
		id, result.Status, result.Pages, result.Requests, result.RunsSeen,
		result.RunsInserted, result.RunsUpdated, result.Error)
	return err
}

// CountMetrics returns how many selected-workflow runs are stored.
func (s *Store) CountMetrics(ctx context.Context) (int, error) {
	var count int
	err := s.pool.QueryRow(ctx,
		`SELECT count(*)
		 FROM ci_metrics m
		 JOIN project_workflows w ON w.project_id = m.project_id
		      AND w.workflow_id = m.workflow_id AND w.selected`).Scan(&count)
	return count, err
}

// ListMetricRows returns metric rows for selected CI workflows since the given
// time, optionally for one project.
func (s *Store) ListMetricRows(ctx context.Context, projectID *int64, since time.Time) ([]model.MetricRow, error) {
	return s.queryMetricRows(ctx, projectID, &since)
}

// ListAllMetricRows returns metric rows for selected CI workflows in run order.
func (s *Store) ListAllMetricRows(ctx context.Context) ([]model.MetricRow, error) {
	return s.queryMetricRows(ctx, nil, nil)
}

func (s *Store) queryMetricRows(ctx context.Context, projectID *int64, since *time.Time) ([]model.MetricRow, error) {
	query := `SELECT m.project_id, m.run_id, m.workflow_id, m.workflow, m.branch, m.conclusion,
	                 m.status, m.duration_s, m.run_created_at, m.run_started_at,
	                 m.run_completed_at
	          FROM ci_metrics m
	          JOIN project_workflows w ON w.project_id = m.project_id
	               AND w.workflow_id = m.workflow_id AND w.selected
	          WHERE TRUE`
	var args []any
	if since != nil {
		args = append(args, *since)
		query += fmt.Sprintf(` AND m.run_created_at >= $%d`, len(args))
	}
	if projectID != nil {
		args = append(args, *projectID)
		query += fmt.Sprintf(` AND m.project_id = $%d`, len(args))
	}
	query += ` ORDER BY m.run_created_at, m.run_id`
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []model.MetricRow
	for rows.Next() {
		var row model.MetricRow
		if err := rows.Scan(&row.ProjectID, &row.RunID, &row.WorkflowID, &row.Workflow,
			&row.Branch, &row.Conclusion, &row.Status, &row.DurationSec, &row.CreatedAt,
			&row.StartedAt, &row.CompletedAt); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// JobPlatformRows returns job durations in the window for platform estimates.
func (s *Store) JobPlatformRows(ctx context.Context, since time.Time) ([]model.JobPlatformRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT j.name, j.runner_name, j.duration_s, j.started_at
		 FROM ci_jobs j
		 JOIN project_workflows w ON w.project_id = j.project_id
		      AND w.workflow_id = j.workflow_id AND w.selected
		 WHERE j.started_at >= $1 AND j.duration_s > 0`, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []model.JobPlatformRow
	for rows.Next() {
		var row model.JobPlatformRow
		if err := rows.Scan(&row.Name, &row.RunnerName, &row.DurationSec, &row.StartedAt); err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// ListRuns returns recent runs for one project.
func (s *Store) ListRuns(ctx context.Context, projectID int64, limit, offset int) ([]model.RunRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT m.run_id, m.project_id, m.workflow_id, p.full_name, m.workflow,
		        m.event, m.branch, m.status, m.conclusion, m.run_created_at,
		        m.duration_s, m.html_url, m.pr_number, m.display_title, m.head_sha
		 FROM ci_metrics m
		 JOIN projects p ON p.id = m.project_id
		 JOIN project_workflows w ON w.project_id = m.project_id
		      AND w.workflow_id = m.workflow_id AND w.selected
		 WHERE m.project_id = $1
		 ORDER BY m.run_created_at DESC
		 LIMIT $2 OFFSET $3`, projectID, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var runs []model.RunRow
	for rows.Next() {
		var run model.RunRow
		if err := rows.Scan(&run.RunID, &run.ProjectID, &run.WorkflowID, &run.Project,
			&run.Workflow, &run.Event, &run.Branch, &run.Status, &run.Conclusion,
			&run.CreatedAt, &run.DurationSec, &run.HTMLURL, &run.PRNumber,
			&run.DisplayTitle, &run.HeadSHA); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

// runRowsSQL selects run rows with the run number and actor from the stored
// payload, which keeps the schema unchanged.
const runRowsSQL = `SELECT m.run_id, m.project_id, m.workflow_id, p.full_name, m.workflow,
	        m.event, m.branch, m.status, m.conclusion, m.run_created_at,
	        m.run_started_at, m.run_completed_at, m.duration_s, m.html_url,
	        m.pr_number, m.display_title, m.head_sha,
	        COALESCE((l.raw_run->>'run_number')::bigint, 0),
	        COALESCE(l.raw_run->'actor'->>'login', '')
	 FROM ci_metrics m
	 JOIN projects p ON p.id = m.project_id
	 JOIN project_workflows w ON w.project_id = m.project_id
	      AND w.workflow_id = m.workflow_id AND w.selected
	 LEFT JOIN ci_logs l ON l.project_id = m.project_id AND l.run_id = m.run_id`

// ListRecentRuns returns the latest completed runs across all projects.
func (s *Store) ListRecentRuns(ctx context.Context, limit int) ([]model.RunRow, error) {
	return s.queryRunRows(ctx, runRowsSQL+`
	 WHERE m.status = 'completed'
	 ORDER BY m.run_created_at DESC
	 LIMIT $1`, limit)
}

// ListActiveRuns returns runs that have not completed, created since the given time.
func (s *Store) ListActiveRuns(ctx context.Context, since time.Time) ([]model.RunRow, error) {
	return s.queryRunRows(ctx, runRowsSQL+`
	 WHERE m.status <> 'completed' AND m.run_created_at >= $1
	 ORDER BY m.run_created_at DESC`, since)
}

func (s *Store) queryRunRows(ctx context.Context, query string, args ...any) ([]model.RunRow, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var runs []model.RunRow
	for rows.Next() {
		var run model.RunRow
		if err := rows.Scan(&run.RunID, &run.ProjectID, &run.WorkflowID, &run.Project,
			&run.Workflow, &run.Event, &run.Branch, &run.Status, &run.Conclusion,
			&run.CreatedAt, &run.StartedAt, &run.CompletedAt, &run.DurationSec,
			&run.HTMLURL, &run.PRNumber, &run.DisplayTitle, &run.HeadSHA,
			&run.RunNumber, &run.Actor); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

// ListSyncs returns recent sync telemetry for all projects.
func (s *Store) ListSyncs(ctx context.Context, limit int) ([]model.SyncRun, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT s.id, s.project_id, COALESCE(p.full_name, ''), s.workflow, s.kind,
		        s.started_at, s.finished_at, s.status, s.pages, s.requests,
		        s.runs_seen, s.runs_inserted, s.runs_updated, s.duration_ms, s.error
		 FROM sync_runs s LEFT JOIN projects p ON p.id = s.project_id
		 ORDER BY s.started_at DESC
		 LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var syncs []model.SyncRun
	for rows.Next() {
		var run model.SyncRun
		if err := rows.Scan(&run.ID, &run.ProjectID, &run.Project, &run.Workflow,
			&run.Kind, &run.StartedAt, &run.FinishedAt, &run.Status, &run.Pages,
			&run.Requests, &run.RunsSeen, &run.RunsInserted, &run.RunsUpdated,
			&run.DurationMS, &run.Error); err != nil {
			return nil, err
		}
		syncs = append(syncs, run)
	}
	return syncs, rows.Err()
}

// LatestSyncs returns the most recent sync per project.
func (s *Store) LatestSyncs(ctx context.Context) (map[int64]model.SyncRun, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT ON (s.project_id)
		        s.id, s.project_id, COALESCE(p.full_name, ''), s.workflow, s.kind,
		        s.started_at, s.finished_at, s.status, s.pages, s.requests,
		        s.runs_seen, s.runs_inserted, s.runs_updated, s.duration_ms, s.error
		 FROM sync_runs s LEFT JOIN projects p ON p.id = s.project_id
		 WHERE s.project_id IS NOT NULL
		 ORDER BY s.project_id, s.started_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[int64]model.SyncRun)
	for rows.Next() {
		var run model.SyncRun
		if err := rows.Scan(&run.ID, &run.ProjectID, &run.Project, &run.Workflow,
			&run.Kind, &run.StartedAt, &run.FinishedAt, &run.Status, &run.Pages,
			&run.Requests, &run.RunsSeen, &run.RunsInserted, &run.RunsUpdated,
			&run.DurationMS, &run.Error); err != nil {
			return nil, err
		}
		if run.ProjectID != nil {
			result[*run.ProjectID] = run
		}
	}
	return result, rows.Err()
}

// LastRuns returns the most recent run per project.
func (s *Store) LastRuns(ctx context.Context) (map[int64]model.RunRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT ON (m.project_id)
		        m.run_id, m.project_id, m.workflow_id, p.full_name, m.workflow,
		        m.event, m.branch, m.status, m.conclusion, m.run_created_at,
		        m.duration_s, m.html_url, m.pr_number, m.display_title, m.head_sha
		 FROM ci_metrics m
		 JOIN projects p ON p.id = m.project_id
		 JOIN project_workflows w ON w.project_id = m.project_id
		      AND w.workflow_id = m.workflow_id AND w.selected
		 ORDER BY m.project_id, m.run_created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[int64]model.RunRow)
	for rows.Next() {
		var run model.RunRow
		if err := rows.Scan(&run.RunID, &run.ProjectID, &run.WorkflowID, &run.Project,
			&run.Workflow, &run.Event, &run.Branch, &run.Status, &run.Conclusion,
			&run.CreatedAt, &run.DurationSec, &run.HTMLURL, &run.PRNumber,
			&run.DisplayTitle, &run.HeadSHA); err != nil {
			return nil, err
		}
		result[run.ProjectID] = run
	}
	return result, rows.Err()
}

// LastRunsByWorkflow returns the most recent run per project and workflow.
func (s *Store) LastRunsByWorkflow(ctx context.Context) (map[int64]map[int64]model.RunRow, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT DISTINCT ON (m.project_id, m.workflow_id)
		        m.run_id, m.project_id, m.workflow_id, p.full_name, m.workflow,
		        m.event, m.branch, m.status, m.conclusion, m.run_created_at,
		        m.duration_s, m.html_url, m.pr_number, m.display_title, m.head_sha
		 FROM ci_metrics m
		 JOIN projects p ON p.id = m.project_id
		 JOIN project_workflows w ON w.project_id = m.project_id
		      AND w.workflow_id = m.workflow_id AND w.selected
		 ORDER BY m.project_id, m.workflow_id, m.run_created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make(map[int64]map[int64]model.RunRow)
	for rows.Next() {
		var run model.RunRow
		if err := rows.Scan(&run.RunID, &run.ProjectID, &run.WorkflowID, &run.Project,
			&run.Workflow, &run.Event, &run.Branch, &run.Status, &run.Conclusion,
			&run.CreatedAt, &run.DurationSec, &run.HTMLURL, &run.PRNumber,
			&run.DisplayTitle, &run.HeadSHA); err != nil {
			return nil, err
		}
		if result[run.ProjectID] == nil {
			result[run.ProjectID] = make(map[int64]model.RunRow)
		}
		result[run.ProjectID][run.WorkflowID] = run
	}
	return result, rows.Err()
}
