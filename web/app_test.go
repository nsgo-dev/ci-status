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

func (f fakeSource) Load(context.Context) (Snapshot, error) {
	if f.err != nil {
		return Snapshot{}, f.err
	}
	return f.snapshot, nil
}

func fixture() Snapshot {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	stats := WindowStats{Total: 100, Success: 99, Failure: 1, Other: 0,
		SuccessRate: floatPtr(0.99), P50Seconds: intPtr(65), P95Seconds: intPtr(240)}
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
	run := RunInfo{RunID: 9, Project: "nsgo-dev/nsgo", Workflow: "Test", Event: "push", Branch: "main",
		Status: "completed", Conclusion: "success", CreatedAt: now.Add(-5 * time.Minute),
		DurationSec: 65, HTMLURL: "https://example.invalid/9"}
	sync := SyncRow{ID: 5, Project: "nsgo-dev/nsgo", Kind: "runs", At: now.Add(-time.Minute),
		Status: "budget_exceeded", Pages: 3, Requests: 4, RunsSeen: 300, RunsInserted: 250,
		RunsUpdated: 50, DurationMS: 812}
	syncInfo := SyncInfo{At: now.Add(-time.Minute), Status: "done", Pages: 2, Requests: 3, DurationMS: 450}
	project := ProjectInfo{ID: 1, Org: "nsgo-dev", FullName: "nsgo-dev/nsgo", Enabled: true,
		Stats24h: stats, Stats30d: WindowStats{Total: 223, Success: 221, Failure: 2, Other: 0,
			SuccessRate: floatPtr(0.99), P50Seconds: intPtr(65), P95Seconds: intPtr(240)},
		Daily: daily, LastRun: &run, LastSync: &syncInfo}
	return Snapshot{
		Status: StatusResponse{Overall: "operational", Totals24h: stats,
			Totals30d: project.Stats30d, IngestionHealthy: true, LastSync: &syncInfo},
		Projects:  []ProjectInfo{project},
		Runs:      []RunInfo{run},
		Syncs:     []SyncRow{sync},
		FetchedAt: now,
	}
}

func TestPageRendersSnapshot(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Root(cx, fakeSource{snapshot: fixture()})
	}, nsgotest.Size(1080, 900))

	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:banner-title") })
	if got := app.Find("id:banner-title").Text; got != "All systems operational" {
		t.Errorf("banner = %q", got)
	}
	if got := app.Find("id:updated").Text; !strings.Contains(got, "Updated") {
		t.Errorf("updated = %q", got)
	}
	for _, selector := range []string{
		"id:project-1",
		"id:project-name-1",
		"id:project-state-1",
		"id:daily-1",
		"text:99.0%",
		"text:Test",
		"text:Budget reached",
		"text:Daily data",
	} {
		if !app.Exists(selector) {
			t.Errorf("missing %s", selector)
		}
	}
}

func TestPageShowsAPIError(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Root(cx, fakeSource{err: errors.New("api down")})
	}, nsgotest.Size(1080, 900))

	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:error") })
	if got := app.Find("id:error").Text; !strings.Contains(got, "api down") {
		t.Errorf("error = %q", got)
	}
}
