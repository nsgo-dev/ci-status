package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type tone int

const (
	toneNone tone = iota
	toneGood
	toneWarning
	toneCritical
	toneNeutral
)

func formatDuration(seconds *int64) string {
	if seconds == nil || *seconds <= 0 {
		return "—"
	}
	s := *seconds
	if s < 60 {
		return fmt.Sprintf("%ds", s)
	}
	if s < 3600 {
		minutes, rest := s/60, s%60
		if rest > 0 {
			return fmt.Sprintf("%dm %ds", minutes, rest)
		}
		return fmt.Sprintf("%dm", minutes)
	}
	hours, minutes := s/3600, (s%3600)/60
	if minutes > 0 {
		return fmt.Sprintf("%dh %dm", hours, minutes)
	}
	return fmt.Sprintf("%dh", hours)
}

func formatRate(rate *float64) string {
	if rate == nil {
		return "—"
	}
	if *rate >= 0.9995 {
		return "100%"
	}
	return fmt.Sprintf("%.1f%%", *rate*100)
}

func formatCount(n int) string {
	switch {
	case n >= 1_000_000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1_000_000)) + "M"
	case n >= 10_000:
		return trimZero(fmt.Sprintf("%.1f", float64(n)/1_000)) + "K"
	default:
		return strconv.Itoa(n)
	}
}

func trimZero(s string) string {
	return strings.TrimSuffix(s, ".0")
}

func relativeTime(t, now time.Time) string {
	seconds := int64(now.Sub(t).Seconds())
	if seconds < 0 {
		seconds = 0
	}
	switch {
	case seconds < 60:
		return "just now"
	case seconds < 3600:
		return fmt.Sprintf("%dm ago", seconds/60)
	case seconds < 86400:
		return fmt.Sprintf("%dh ago", seconds/3600)
	default:
		return fmt.Sprintf("%dd ago", seconds/86400)
	}
}

func dailyTone(rate *float64, total int) tone {
	if total <= 0 || rate == nil {
		return toneNone
	}
	switch {
	case *rate >= 0.99:
		return toneGood
	case *rate >= 0.95:
		return toneWarning
	default:
		return toneCritical
	}
}

func projectTone(stats WindowStats) tone {
	return dailyTone(stats.SuccessRate, stats.Total)
}

var conclusionLabels = map[string]string{
	"":                "In progress",
	"success":         "Success",
	"failure":         "Failure",
	"timed_out":       "Timed out",
	"startup_failure": "Startup failure",
	"action_required": "Action required",
	"cancelled":       "Cancelled",
	"skipped":         "Skipped",
	"neutral":         "Neutral",
	"stale":           "Stale",
}

func conclusionLabel(conclusion string) string {
	if label, ok := conclusionLabels[conclusion]; ok {
		return label
	}
	return conclusion
}

func conclusionTone(conclusion string) tone {
	switch conclusion {
	case "success":
		return toneGood
	case "failure", "timed_out", "startup_failure", "action_required":
		return toneCritical
	case "":
		return toneWarning
	default:
		return toneNeutral
	}
}

func syncTone(status string) tone {
	switch status {
	case "done", "not_modified":
		return toneGood
	case "budget_exceeded":
		return toneWarning
	case "failed":
		return toneCritical
	default:
		return toneNeutral
	}
}

func syncLabel(status string) string {
	switch status {
	case "done":
		return "Done"
	case "not_modified":
		return "Not modified"
	case "budget_exceeded":
		return "Budget reached"
	case "failed":
		return "Failed"
	case "skipped":
		return "Skipped"
	case "running":
		return "Running"
	case "":
		return "Unknown"
	default:
		return status
	}
}

func toneLabel(t tone) string {
	switch t {
	case toneGood:
		return "Good"
	case toneWarning:
		return "Degraded"
	case toneCritical:
		return "Failed"
	case toneNeutral:
		return "Unknown"
	default:
		return "No data"
	}
}

func formatDay(date string) string {
	parsed, err := time.Parse("2006-01-02", date)
	if err != nil {
		return date
	}
	return parsed.Format("Jan 2")
}

func formatTimestamp(t time.Time) string {
	return t.UTC().Format("Jan 2, 15:04")
}
