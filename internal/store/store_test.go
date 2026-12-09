package store

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nsgo-dev/ci-status/internal/model"
)

// testStore opens a fresh database on the server named by CI_STATUS_TEST_DATABASE_URL (a postgres:// URL) and migrates it; the test is skipped when the variable is unset.
func testStore(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("CI_STATUS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CI_STATUS_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	name := fmt.Sprintf("ci_status_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	testURL, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	testURL.Path = "/" + name
	st, err := Open(ctx, testURL.String())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() {
		st.Close()
		_, _ = admin.Exec(context.Background(), "DROP DATABASE "+name)
		_ = admin.Close(context.Background())
	})
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return st
}

func testProject(t *testing.T, st *Store, fullName string) model.Project {
	t.Helper()
	ctx := context.Background()
	orgID, err := st.UpsertOrg(ctx, "nsgo-dev")
	if err != nil {
		t.Fatalf("UpsertOrg: %v", err)
	}
	project, err := st.UpsertProject(ctx, orgID, 0, fullName, false)
	if err != nil {
		t.Fatalf("UpsertProject: %v", err)
	}
	return project
}

func TestUpsertWorkflowKeepsManualSelection(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	project := testProject(t, st, "nsgo-dev/nsgo")

	_ = st.UpsertWorkflow(ctx, project.ID, 1, "Release", "release.yml", false)
	_ = st.UpsertWorkflow(ctx, project.ID, 2, "Build docs", "docs.yml", true)
	if _, err := st.pool.Exec(ctx, `UPDATE project_workflows SET selected = NOT selected WHERE project_id = $1`, project.ID); err != nil {
		t.Fatalf("manual update: %v", err)
	}
	// The daily refresh offers the heuristic again.
	_ = st.UpsertWorkflow(ctx, project.ID, 1, "Release", "release.yml", false)
	_ = st.UpsertWorkflow(ctx, project.ID, 2, "Build docs", "docs.yml", true)

	selected, err := st.ListSelectedWorkflows(ctx, project.ID)
	if err != nil {
		t.Fatalf("ListSelectedWorkflows: %v", err)
	}
	if len(selected) != 1 || selected[0].Name != "Release" {
		t.Errorf("selected = %+v, want only the manually selected Release", selected)
	}

	// A heuristic change still applies to a workflow nobody changed by hand.
	_ = st.UpsertWorkflow(ctx, project.ID, 3, "Lint", "lint.yml", true)
	_ = st.UpsertWorkflow(ctx, project.ID, 3, "Lint", "lint.yml", false)
	selected, _ = st.ListSelectedWorkflows(ctx, project.ID)
	if len(selected) != 1 {
		t.Errorf("selected after the heuristic deselected Lint = %+v", selected)
	}
}

func TestJobTimingExcludesQueueTime(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	project := testProject(t, st, "nsgo-dev/nsgo")
	_ = st.UpsertWorkflow(ctx, project.ID, 42, "CI", "ci.yml", true)

	created := time.Date(2026, 12, 7, 11, 24, 35, 0, time.UTC)
	jobStart := created.Add(2 * time.Hour)
	completed := jobStart.Add(18 * time.Minute)
	metric := model.Metric{
		RunID: 7, WorkflowID: 42, Workflow: "CI", Status: "completed", Conclusion: "success",
		CreatedAt: created, StartedAt: &created, CompletedAt: &completed,
		DurationSec: int64(completed.Sub(created).Seconds()),
	}
	if _, err := st.UpsertRun(ctx, project.ID, []byte(`{"id":7}`), nil, metric); err != nil {
		t.Fatalf("UpsertRun: %v", err)
	}
	jobEnd := completed
	jobs := []model.Job{{JobID: 1, RunID: 7, WorkflowID: 42, Name: "test", Status: "completed", Conclusion: "success", StartedAt: &jobStart, CompletedAt: &jobEnd, DurationSec: 18 * 60}}
	if err := st.SaveJobs(ctx, project.ID, 7, 1, 0, nil, jobs); err != nil {
		t.Fatalf("SaveJobs: %v", err)
	}
	// The next listing carries GitHub's run_started_at again.
	if _, err := st.UpsertRun(ctx, project.ID, []byte(`{"id":7}`), nil, metric); err != nil {
		t.Fatalf("second UpsertRun: %v", err)
	}

	rows, err := st.ListAllMetricRows(ctx)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
	row := rows[0]
	if row.DurationSec != 18*60 {
		t.Errorf("duration = %ds, want %ds without the queue", row.DurationSec, 18*60)
	}
	if row.StartedAt == nil || !row.StartedAt.Equal(jobStart) {
		t.Errorf("started = %v, want the first job start %v", row.StartedAt, jobStart)
	}

	// A re-run is a new attempt: GitHub's new timing replaces the old job timing.
	rerunStart := completed.Add(time.Hour)
	rerunEnd := rerunStart.Add(5 * time.Minute)
	metric.StartedAt, metric.CompletedAt = &rerunStart, &rerunEnd
	metric.DurationSec = 300
	if _, err := st.UpsertRun(ctx, project.ID, []byte(`{"id":7}`), nil, metric); err != nil {
		t.Fatalf("re-run UpsertRun: %v", err)
	}
	rows, _ = st.ListAllMetricRows(ctx)
	if rows[0].DurationSec != 300 || !rows[0].StartedAt.Equal(rerunStart) {
		t.Errorf("re-run row = %+v, want the new attempt's timing", rows[0])
	}
}

func TestUpsertProjectFollowsRename(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	orgID, _ := st.UpsertOrg(ctx, "nsgo-dev")

	legacy, err := st.UpsertProject(ctx, orgID, 0, "nsgo-dev/foo", false)
	if err != nil {
		t.Fatalf("legacy upsert: %v", err)
	}
	claimed, err := st.UpsertProject(ctx, orgID, 7, "nsgo-dev/foo", false)
	if err != nil || claimed.ID != legacy.ID {
		t.Fatalf("claim by name = %+v, %v; want project %d", claimed, err, legacy.ID)
	}
	for _, name := range []string{"nsgo-dev/bar", "nsgo-dev/Bar"} {
		renamed, err := st.UpsertProject(ctx, orgID, 7, name, false)
		if err != nil {
			t.Fatalf("rename to %s: %v", name, err)
		}
		if renamed.ID != legacy.ID || renamed.FullName != name {
			t.Errorf("rename to %s = %+v, want project %d renamed", name, renamed, legacy.ID)
		}
	}
	projects, _ := st.ListProjects(ctx)
	if len(projects) != 1 {
		t.Errorf("projects = %d, want 1", len(projects))
	}
}

func TestWorkflowSyncState(t *testing.T) {
	st := testStore(t)
	ctx := context.Background()
	project := testProject(t, st, "nsgo-dev/nsgo")
	_ = st.UpsertWorkflow(ctx, project.ID, 42, "CI", "ci.yml", true)

	if err := st.SetWorkflowBackfill(ctx, project.ID, 42, 1100, 4); err != nil {
		t.Fatalf("SetWorkflowBackfill: %v", err)
	}
	workflows, _ := st.ListSelectedWorkflows(ctx, project.ID)
	if len(workflows) != 1 || workflows[0].BackfillTopRunID != 1100 || workflows[0].BackfillPage != 4 {
		t.Errorf("workflows = %+v", workflows)
	}

	completed := time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)
	for _, run := range []struct {
		id     int64
		status string
	}{{1, "completed"}, {2, "in_progress"}, {3, "queued"}, {4, "in_progress"}} {
		metric := model.Metric{RunID: run.id, WorkflowID: 42, Status: run.status, CreatedAt: completed}
		if run.status == "completed" {
			metric.CompletedAt = &completed
		}
		if _, err := st.UpsertRun(ctx, project.ID, []byte(`{}`), nil, metric); err != nil {
			t.Fatalf("UpsertRun: %v", err)
		}
	}
	unfinished, err := st.UnfinishedRuns(ctx, project.ID, 42, 4, 4, 10)
	if err != nil || fmt.Sprint(unfinished) != "[2 3]" {
		t.Errorf("UnfinishedRuns = %v, %v; want [2 3]", unfinished, err)
	}
	_ = st.SaveJobs(ctx, project.ID, 1, 0, 0, nil, nil)
	fetched, err := st.JobsFetched(ctx, project.ID, []int64{1, 2})
	if err != nil || !fetched[1] || fetched[2] {
		t.Errorf("JobsFetched = %v, %v", fetched, err)
	}
}
