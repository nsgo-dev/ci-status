// Package model defines the domain types shared by storage, ingestion, and
// the HTTP API.
package model

import "time"

// Project is a repository included in the metrics.
type Project struct {
	ID             int64
	OrgID          int64
	OrgLogin       string
	FullName       string
	Enabled        bool
	Archived       bool
	LastSyncedAt   *time.Time
	WatermarkRunID int64
	RunsETag       string
}

// Metric is one derived row for a workflow run.
type Metric struct {
	RunID       int64
	Workflow    string
	Event       string
	Branch      string
	Status      string
	Conclusion  string
	CreatedAt   time.Time
	StartedAt   *time.Time
	CompletedAt *time.Time
	DurationSec int64
	JobsTotal   *int
	JobsFailed  *int
	PRNumber    *int
	HTMLURL     string
}

// MetricRow is the read model used for aggregation.
type MetricRow struct {
	ProjectID   int64
	Conclusion  string
	Status      string
	DurationSec int64
	CreatedAt   time.Time
}

// RunRow is the read model for the recent runs table.
type RunRow struct {
	RunID       int64
	ProjectID   int64
	Project     string
	Workflow    string
	Event       string
	Branch      string
	Status      string
	Conclusion  string
	CreatedAt   time.Time
	DurationSec int64
	HTMLURL     string
}

// SyncRun records one pull attempt.
type SyncRun struct {
	ID           int64
	ProjectID    *int64
	Project      string
	Kind         string
	StartedAt    time.Time
	FinishedAt   *time.Time
	Status       string
	Pages        int
	Requests     int
	RunsSeen     int
	RunsInserted int
	RunsUpdated  int
	DurationMS   int64
	Error        string
}

// SyncResult is the outcome of syncing one project.
type SyncResult struct {
	ProjectFullName string
	Status          string
	Pages           int
	Requests        int
	RunsSeen        int
	RunsInserted    int
	RunsUpdated     int
	Error           string
}
