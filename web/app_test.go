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
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	points := make([]float64, 144)
	for i := range points {
		points[i] = 10 + float64(i%20)
	}
	points[60] = 40
	repos := []Entry{{
		ID: "repo:nsgo-dev/nsgo", Kind: "repo", Name: "nsgo", Project: "nsgo-dev/nsgo",
		RunsPerDay: 10, HoursPerDay: 20, AverageMinutes: floatPtr(5), SuccessRate: floatPtr(0.8),
		ShareHours: 40, ShareRuns: floatPtr(10),
	}}
	flows := []Entry{
		{ID: "flow:nsgo-dev/nsgo/Test", Kind: "flow", Name: "Test", Project: "nsgo",
			RunsPerDay: 8, HoursPerDay: 18, AverageMinutes: floatPtr(9), SuccessRate: floatPtr(0.75),
			ShareHours: 36, ShareRuns: floatPtr(8)},
		{ID: "flow:nsgo-dev/nsgo/Check", Kind: "flow", Name: "Check", Project: "nsgo",
			RunsPerDay: 4, HoursPerDay: 9, AverageMinutes: floatPtr(7), SuccessRate: floatPtr(0.9),
			ShareHours: 18, ShareRuns: floatPtr(4)},
	}
	platforms := []Entry{{ID: "plat:Linux", Kind: "plat", Name: "Linux", Sub: "job 时长",
		HoursPerDay: 30, ShareHours: 60}}
	ledger := append(append(append([]Entry{}, repos...), flows...), platforms...)
	return Snapshot{FetchedAt: now, Observatory: Observatory{
		WindowDays: 7, From: now.AddDate(0, 0, -7), To: now, Org: "nsgo-dev",
		ReposTotal: 10, ReposActive: 4,
		Readouts: Readouts{RunsPerDay: 100, HoursPerDay: 50, AverageConcurrency: 12.5, PeakConcurrency: 40},
		Pulse: Pulse{Points: points, Max: 40, Lanes: []Lane{{
			Name: "Test", Project: "nsgo", RunsPerDay: 12, HoursPerDay: 8,
			Runs: []LaneRun{{Start: 0.1, Duration: 0.01, Conclusion: "success"},
				{Start: 0.5, Duration: 0.02, Conclusion: "failure"}},
		}}},
		Anatomy: map[string][]Entry{"repos": repos, "flows": flows},
		Findings: []Finding{
			{Severity: "crit", Title: "Test 在窗口内从未成功", Body: "nsgo：3 次失败、1 次取消、0 次成功。",
				Evidence: "0 / 3", EvidenceCaption: "成功 / 失败", Check: "→ 查失败原因",
				Target: "flow:nsgo-dev/nsgo/Test"},
			{Severity: "high", Title: "Test 一项占全组织约 36% 的时长", Body: "每天约 8 次、18 小时。",
				Evidence: "18 h", EvidenceCaption: "/ 天", Check: "→ 查触发条件",
				Target: "flow:nsgo-dev/nsgo/Test"},
		},
		WhatIf: WhatIf{TotalHoursPerDay: 50, Levers: []Lever{
			{ID: "flow:nsgo-dev/nsgo/Test", Name: "Test", Project: "nsgo", RunsPerDay: 8, AverageMinutes: 9, HoursPerDay: 18},
			{ID: "flow:nsgo-dev/nsgo/Check", Name: "Check", Project: "nsgo", RunsPerDay: 4, AverageMinutes: 7, HoursPerDay: 9},
		}},
		Ledger: ledger, Notes: "窗口内 run 时长来自已同步运行。",
	}}
}

func TestObservatoryRendersAndSwitchesViews(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Root(cx, fakeSource{snapshot: fixture()})
	}, nsgotest.Size(1440, 900))

	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:readouts") })
	for _, selector := range []string{
		"id:nav-pulse", "id:nav-anatomy", "id:nav-audit", "id:nav-ledger",
		"id:runs-per-day", "id:hours-per-day", "id:avg-concurrency", "id:peak-concurrency",
		"id:pulse-lanes", "id:pulse-clock", "id:pulse-slider", "id:inspector-name",
	} {
		if !app.Exists(selector) {
			t.Errorf("missing %s", selector)
		}
	}
	if got := app.Find("id:inspector-name").Text; got != "Test" {
		t.Errorf("inspector name = %q", got)
	}

	app.Press("id:nav-anatomy")
	app.Press("id:anatomy-flows")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:bubble-flow:nsgo-dev/nsgo/Test") })
	app.Press("id:bubble-flow:nsgo-dev/nsgo/Test")
	app.Press("id:nav-audit")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:whatif-save") })
	if got := app.Find("id:whatif-save").Text; got == "" {
		t.Error("what-if savings empty")
	}
	if !app.Exists("text:Test 在窗口内从未成功") {
		t.Error("finding missing")
	}

	app.Press("id:nav-ledger")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("text:Linux") })
	if !app.Exists("id:ledger-search") {
		t.Error("ledger search missing")
	}
}

func TestObservatoryShowsAPIError(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return Root(cx, fakeSource{err: errors.New("api down")})
	}, nsgotest.Size(1440, 900))

	app.WaitUntil(5*time.Second, func() bool { return app.Exists("text:无法读取观测数据：api down") })
	if !strings.Contains(app.Dump(), "无法读取观测数据") {
		t.Error("error message missing")
	}
}
