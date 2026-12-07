package main

import (
	"testing"
	"time"
)

func intPtr(v int64) *int64       { return &v }
func floatPtr(v float64) *float64 { return &v }

func TestFormatDuration(t *testing.T) {
	cases := []struct {
		in   *int64
		want string
	}{
		{nil, "—"},
		{intPtr(0), "—"},
		{intPtr(42), "42s"},
		{intPtr(65), "1m 5s"},
		{intPtr(3600), "1h"},
		{intPtr(3900), "1h 5m"},
	}
	for _, tc := range cases {
		if got := formatDuration(tc.in); got != tc.want {
			t.Errorf("formatDuration(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatRate(t *testing.T) {
	cases := []struct {
		in   *float64
		want string
	}{
		{nil, "—"},
		{floatPtr(0.99), "99.0%"},
		{floatPtr(0.9999), "100%"},
		{floatPtr(0), "0.0%"},
	}
	for _, tc := range cases {
		if got := formatRate(tc.in); got != tc.want {
			t.Errorf("formatRate(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatCount(t *testing.T) {
	if got := formatCount(223); got != "223" {
		t.Errorf("formatCount(223) = %q", got)
	}
	if got := formatCount(40000); got != "40K" {
		t.Errorf("formatCount(40000) = %q", got)
	}
}

func TestRelativeTime(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		at   time.Time
		want string
	}{
		{now.Add(-20 * time.Second), "just now"},
		{now.Add(-5 * time.Minute), "5m ago"},
		{now.Add(-3 * time.Hour), "3h ago"},
		{now.Add(-48 * time.Hour), "2d ago"},
	}
	for _, tc := range cases {
		if got := relativeTime(tc.at, now); got != tc.want {
			t.Errorf("relativeTime(%v) = %q, want %q", tc.at, got, tc.want)
		}
	}
}

func TestTones(t *testing.T) {
	if got := dailyTone(floatPtr(0.995), 10); got != toneGood {
		t.Errorf("dailyTone(99.5%%) = %v", got)
	}
	if got := dailyTone(floatPtr(0.97), 10); got != toneWarning {
		t.Errorf("dailyTone(97%%) = %v", got)
	}
	if got := dailyTone(floatPtr(0.9), 10); got != toneCritical {
		t.Errorf("dailyTone(90%%) = %v", got)
	}
	if got := dailyTone(nil, 0); got != toneNone {
		t.Errorf("dailyTone(empty) = %v", got)
	}
	if got := projectTone(WindowStats{Total: 0}); got != toneNone {
		t.Errorf("projectTone(empty) = %v", got)
	}
	if conclusionTone("success") != toneGood || conclusionTone("failure") != toneCritical {
		t.Error("conclusion tones are wrong")
	}
	if conclusionLabel("timed_out") != "Timed out" || conclusionLabel("") != "In progress" {
		t.Error("conclusion labels are wrong")
	}
	if syncTone("done") != toneGood || syncTone("budget_exceeded") != toneWarning || syncTone("failed") != toneCritical {
		t.Error("sync tones are wrong")
	}
	if syncLabel("not_modified") != "Not modified" {
		t.Error("sync label is wrong")
	}
}
