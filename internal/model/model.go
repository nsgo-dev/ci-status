// Package model defines the domain types shared by storage, ingestion, and
// the HTTP API.
package model

import "time"

// Project is a repository included in the metrics.
type Project struct {
	ID       int64
	OrgID    int64
	OrgLogin string
	FullName string
	// GitHubID is GitHub's repository id, zero while it is not known.
	GitHubID          int64
	Enabled           bool
	Archived          bool
	DefaultBranch     string
	WorkflowsSyncedAt *time.Time
	LastSyncedAt      *time.Time
	WatermarkRunID    int64
	RunsETag          string
}

// Workflow is one GitHub Actions workflow of a project.
type Workflow struct {
	WorkflowID     int64
	Name           string
	Path           string
	Selected       bool
	WatermarkRunID int64
	RunsETag       string
	LastSyncedAt   *time.Time
	// BackfillTopRunID and BackfillPage record an unfinished catch-up: runs from BackfillTopRunID down to page BackfillPage are stored, and the next sync resumes at that page. Zero when none is pending.
	BackfillTopRunID int64
	BackfillPage     int
}

// Metric is one derived row for a workflow run.
type Metric struct {
	RunID        int64
	WorkflowID   int64
	WorkflowPath string
	Workflow     string
	DisplayTitle string
	HeadSHA      string
	Event        string
	Branch       string
	Status       string
	Conclusion   string
	CreatedAt    time.Time
	StartedAt    *time.Time
	CompletedAt  *time.Time
	DurationSec  int64
	JobsTotal    *int
	JobsFailed   *int
	PRNumber     *int
	HTMLURL      string
	// RunAttempt is GitHub's run_attempt, 1 for the first attempt and higher for each re-run; 0 when unknown.
	RunAttempt int
}

// MetricRow is the read model used for aggregation.
type MetricRow struct {
	ProjectID   int64
	RunID       int64
	WorkflowID  int64
	Workflow    string
	Event       string
	Branch      string
	Conclusion  string
	Status      string
	DurationSec int64
	CreatedAt   time.Time
	StartedAt   *time.Time
	CompletedAt *time.Time
	// PriorConclusion and PriorCompletedAt are the result of the run's attempt before the stored one, kept when a re-run replaced a completed attempt; empty and nil otherwise.
	PriorConclusion  string
	PriorCompletedAt *time.Time
	// EarlierAttempts are the results of the attempts before the prior one, oldest first, kept when another re-run replaced a run that already held a prior result.
	EarlierAttempts []AttemptResult
}

// AttemptResult is the result of one earlier attempt of a run.
type AttemptResult struct {
	Conclusion  string     `json:"conclusion"`
	CompletedAt *time.Time `json:"completed_at"`
}

// PriorAttempt names an earlier attempt of a stored run whose result is still to be read from GitHub.
type PriorAttempt struct {
	RunID   int64
	Attempt int
}

// JobPlatformRow is a job duration used to estimate platform shares.
type JobPlatformRow struct {
	ProjectID   int64
	Name        string
	RunnerName  string
	DurationSec int64
	StartedAt   time.Time
}

// RunRow is the read model for the recent runs table.
type RunRow struct {
	RunID        int64
	ProjectID    int64
	WorkflowID   int64
	Project      string
	Workflow     string
	Event        string
	Branch       string
	Status       string
	Conclusion   string
	CreatedAt    time.Time
	StartedAt    *time.Time
	CompletedAt  *time.Time
	DurationSec  int64
	HTMLURL      string
	DisplayTitle string
	HeadSHA      string
	PRNumber     *int
	RunNumber    int64
	Actor        string
	// RunAttempt is GitHub's run_attempt; 0 when unknown.
	RunAttempt int
}

// Job is one job of a workflow run.
type Job struct {
	JobID       int64
	RunID       int64
	WorkflowID  int64
	Name        string
	Status      string
	Conclusion  string
	StartedAt   *time.Time
	CompletedAt *time.Time
	DurationSec int64
	RunnerName  string
}

// DayDuration is one day of workflow durations.
type DayDuration struct {
	Date           string
	Runs           int
	AverageSeconds *int64
	P50Seconds     *int64
	MaxSeconds     *int64
}

// JobComponent aggregates one job name over a window.
type JobComponent struct {
	Name           string
	WorkflowID     int64
	Samples        int
	AverageSeconds *int64
	P50Seconds     *int64
}

// SyncRun records one pull attempt.
type SyncRun struct {
	ID           int64
	ProjectID    *int64
	Project      string
	Workflow     string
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
	Workflow        string
	Status          string
	Pages           int
	Requests        int
	RunsSeen        int
	RunsInserted    int
	RunsUpdated     int
	Error           string
}
