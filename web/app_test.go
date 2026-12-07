package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type fakeSource struct {
	snapshot Snapshot
	err      error
}

func (f fakeSource) Load(context.Context, int) (Snapshot, error) {
	if f.err != nil {
		return Snapshot{}, f.err
	}
	return f.snapshot, nil
}

func fixture() Snapshot {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	stats := WindowStats{Total: 100, Success: 99, Failure: 1, Other: 0,
		SuccessRate: floatPtr(0.99), AverageSeconds: intPtr(65), P50Seconds: intPtr(60),
		P95Seconds: intPtr(240), MaxSeconds: intPtr(420), MaxWorkflow: "Test"}
	daily := make([]DayBucket, 30)
	for i := range daily {
		date := time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format("2006-01-02")
		rate := 0.9
		if i == 29 {
			daily[i] = DayBucket{Date: date}
			continue
		}
		daily[i] = DayBucket{Date: date, Total: 10, Success: 9, Failure: 1, SuccessRate: &rate}
	}
	older := RunInfo{RunID: 8, Project: "nsgo-dev/nsgo", Workflow: "Test", Title: "Fix: earlier change",
		Status: "completed", Conclusion: "success", CreatedAt: now.Add(-20 * time.Minute),
		DurationSec: 30, HTMLURL: "https://example.invalid/8"}
	run := RunInfo{RunID: 9, Project: "nsgo-dev/nsgo", Workflow: "Test", Title: "Fix: memory leak",
		SHA: "abc1234", PRNumber: ptrInt(42), Event: "pull_request", Branch: "codex/fix-leak",
		Status: "completed", Conclusion: "success", CreatedAt: now.Add(-5 * time.Minute),
		DurationSec: 65, HTMLURL: "https://example.invalid/9"}
	trend := make([]DurationDay, 30)
	for i := range trend {
		date := time.Date(2026, 11, 8, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format("2006-01-02")
		average := int64(60 + i)
		trend[i] = DurationDay{Date: date, Runs: 1, AverageSeconds: &average, P50Seconds: &average, MaxSeconds: &average}
	}
	workflow := WorkflowInfo{WorkflowID: 42, Name: "Test", Path: ".github/workflows/test.yml",
		Stats: stats, LastRun: &run, DurationTrend: trend,
		Components: []JobComponent{{Name: "test", Samples: 10, AverageSeconds: intPtr(120), P50Seconds: intPtr(120)}},
		LatestJobs: []JobInfo{{JobID: 7, Name: "test", Conclusion: "success", DurationSec: 120}}}
	sync := SyncRow{ID: 5, Project: "nsgo-dev/nsgo", Workflow: "Test", Kind: "workflow",
		At: now.Add(-time.Minute), Status: "budget_exceeded", Pages: 3, Requests: 4,
		RunsSeen: 300, RunsInserted: 250, RunsUpdated: 50, DurationMS: 812}
	syncInfo := SyncInfo{At: now.Add(-time.Minute), Status: "done", Pages: 2, Requests: 3, DurationMS: 450}
	project := ProjectInfo{ID: 1, Org: "nsgo-dev", FullName: "nsgo-dev/nsgo", Enabled: true,
		Stats: stats, Daily: daily, Workflows: []WorkflowInfo{workflow},
		LastRun: &run, LastSync: &syncInfo}
	return Snapshot{
		Status: StatusResponse{Overall: "operational", WindowDays: 1, Totals: stats,
			IngestionHealthy: true, LastSync: &syncInfo, StoredRuns: 3003, Projects: 19, Workflows: 5},
		Projects:  []ProjectInfo{project},
		Runs:      []RunInfo{run, older},
		Syncs:     []SyncRow{sync},
		FetchedAt: now,
	}
}

func TestDashboardRendersSnapshot(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Root(cx, fakeSource{snapshot: fixture()})
	}, nsgotest.Size(1280, 1000))

	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:overall") })
	if got := app.Find("id:overall").Text; got != "All Systems Operational" {
		t.Errorf("overall = %q", got)
	}
	if got := app.Find("id:success-rate").Text; got != "99.0%" {
		t.Errorf("success rate = %q", got)
	}
	if got := app.Find("id:failed-builds").Text; got != "1" {
		t.Errorf("failed builds = %q", got)
	}
	if got := app.Find("id:avg-duration").Text; got != "1m 5s" {
		t.Errorf("avg duration = %q", got)
	}
	if got := app.Find("id:updated").Text; !strings.Contains(got, "Updated") {
		t.Errorf("updated = %q", got)
	}
	for _, selector := range []string{
		"id:project-tile-1",
		"id:execution-9",
		"id:stored-runs",
		"id:ingestion-percent",
		"id:recent-trend",
		"id:delta-9",
		"id:clock",
		"text:Fix: memory leak",
	} {
		if !app.Exists(selector) {
			t.Errorf("missing %s", selector)
		}
	}
	if got := app.Find("id:delta-9").Text; !strings.Contains(got, "35s slower") {
		t.Errorf("delta = %q", got)
	}

	app.Press("id:project-tile-1")
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:project-drawer") })
	for _, selector := range []string{
		"id:project-name-1",
		"id:project-state-1",
		"id:workflow-1-42",
		"text:Daily data",
		"text:Duration & trend",
	} {
		if !app.Exists(selector) {
			t.Errorf("missing in drawer: %s", selector)
		}
	}
	app.Press(`label:Duration & trend`)
	for _, selector := range []string{
		"text:DURATION // 30D",
		"id:dot-matrix",
		"text:COMPONENTS // MEDIAN JOB",
		"text:LATEST RUN // JOBS",
		"text:test",
	} {
		if !app.Exists(selector) {
			t.Errorf("missing after expanding: %s", selector)
		}
	}
}

func TestDashboardShowsAPIError(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Root(cx, fakeSource{err: errors.New("api down")})
	}, nsgotest.Size(1280, 1000))

	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:error") })
	if got := app.Find("id:error").Text; !strings.Contains(got, "api down") {
		t.Errorf("error = %q", got)
	}
}

func ptrInt(value int) *int { return &value }
