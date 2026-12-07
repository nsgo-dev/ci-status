package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// WindowStats mirrors the API's aggregate block.
type WindowStats struct {
	Total          int      `json:"total"`
	Success        int      `json:"success"`
	Failure        int      `json:"failure"`
	Other          int      `json:"other"`
	SuccessRate    *float64 `json:"success_rate"`
	AverageSeconds *int64   `json:"average_s"`
	P50Seconds     *int64   `json:"p50_s"`
	P95Seconds     *int64   `json:"p95_s"`
	MaxSeconds     *int64   `json:"max_s"`
	MaxWorkflow    string   `json:"max_workflow"`
}

// DayBucket mirrors one UTC day of counts.
type DayBucket struct {
	Date        string   `json:"date"`
	Total       int      `json:"total"`
	Success     int      `json:"success"`
	Failure     int      `json:"failure"`
	Other       int      `json:"other"`
	SuccessRate *float64 `json:"success_rate"`
}

// SyncInfo mirrors one pull attempt.
type SyncInfo struct {
	At         time.Time `json:"at"`
	Status     string    `json:"status"`
	Pages      int       `json:"pages"`
	Requests   int       `json:"requests"`
	DurationMS int64     `json:"duration_ms"`
	Error      string    `json:"error"`
	AgeSeconds int64     `json:"age_seconds"`
}

// RunInfo mirrors one workflow run.
type RunInfo struct {
	RunID       int64     `json:"run_id"`
	Project     string    `json:"project"`
	Workflow    string    `json:"workflow"`
	Title       string    `json:"title"`
	SHA         string    `json:"sha"`
	PRNumber    *int      `json:"pr_number"`
	Event       string    `json:"event"`
	Branch      string    `json:"branch"`
	Status      string    `json:"status"`
	Conclusion  string    `json:"conclusion"`
	CreatedAt   time.Time `json:"created_at"`
	DurationSec int64     `json:"duration_s"`
	HTMLURL     string    `json:"html_url"`
}

// DurationDay mirrors one day of workflow durations.
type DurationDay struct {
	Date           string `json:"date"`
	Runs           int    `json:"runs"`
	AverageSeconds *int64 `json:"average_s"`
	P50Seconds     *int64 `json:"p50_s"`
	MaxSeconds     *int64 `json:"max_s"`
}

// JobComponent mirrors one job name aggregate.
type JobComponent struct {
	Name           string `json:"name"`
	Samples        int    `json:"samples"`
	AverageSeconds *int64 `json:"average_s"`
	P50Seconds     *int64 `json:"p50_s"`
}

// JobInfo mirrors one job of the latest run.
type JobInfo struct {
	JobID       int64      `json:"job_id"`
	Name        string     `json:"name"`
	Conclusion  string     `json:"conclusion"`
	DurationSec int64      `json:"duration_s"`
	StartedAt   *time.Time `json:"started_at"`
}

// WorkflowInfo mirrors one CI workflow of a project.
type WorkflowInfo struct {
	WorkflowID    int64          `json:"workflow_id"`
	Name          string         `json:"name"`
	Path          string         `json:"path"`
	Stats         WindowStats    `json:"stats"`
	LastRun       *RunInfo       `json:"last_run"`
	DurationTrend []DurationDay  `json:"duration_trend"`
	Components    []JobComponent `json:"components"`
	LatestJobs    []JobInfo      `json:"latest_jobs"`
}

// ProjectInfo mirrors one project card.
type ProjectInfo struct {
	ID        int64          `json:"id"`
	Org       string         `json:"org"`
	FullName  string         `json:"full_name"`
	Enabled   bool           `json:"enabled"`
	Archived  bool           `json:"archived"`
	Stats     WindowStats    `json:"stats"`
	Daily     []DayBucket    `json:"daily"`
	Workflows []WorkflowInfo `json:"workflows"`
	LastRun   *RunInfo       `json:"last_run"`
	LastSync  *SyncInfo      `json:"last_sync"`
}

// StatusResponse mirrors the banner response.
type StatusResponse struct {
	Overall          string      `json:"overall"`
	GeneratedAt      time.Time   `json:"generated_at"`
	WindowDays       int         `json:"window_days"`
	Totals           WindowStats `json:"totals"`
	IngestionHealthy bool        `json:"ingestion_healthy"`
	LastSync         *SyncInfo   `json:"last_sync"`
	StoredRuns       int         `json:"stored_runs"`
	Projects         int         `json:"projects"`
	Workflows        int         `json:"workflows"`
}

// SyncRow mirrors one ingestion table row.
type SyncRow struct {
	ID           int64      `json:"id"`
	Project      string     `json:"project"`
	Workflow     string     `json:"workflow"`
	Kind         string     `json:"kind"`
	At           time.Time  `json:"at"`
	FinishedAt   *time.Time `json:"finished_at"`
	Status       string     `json:"status"`
	Pages        int        `json:"pages"`
	Requests     int        `json:"requests"`
	RunsSeen     int        `json:"runs_seen"`
	RunsInserted int        `json:"runs_inserted"`
	RunsUpdated  int        `json:"runs_updated"`
	DurationMS   int64      `json:"duration_ms"`
	Error        string     `json:"error"`
}

// Snapshot is one consistent read of the status API.
type Snapshot struct {
	Status    StatusResponse
	Projects  []ProjectInfo
	Runs      []RunInfo
	Syncs     []SyncRow
	FetchedAt time.Time
}

// Source loads a snapshot for a time window in days.
type Source interface {
	Load(ctx context.Context, days int) (Snapshot, error)
}

// HTTPClient reads the status API over HTTP.
type HTTPClient struct {
	BaseURL string
	client  *http.Client
}

// NewHTTPClient returns a client rooted at baseURL.
func NewHTTPClient(baseURL string) *HTTPClient {
	return &HTTPClient{BaseURL: baseURL, client: &http.Client{Timeout: 15 * time.Second}}
}

// Load fetches the four API documents in sequence.
func (c *HTTPClient) Load(ctx context.Context, days int) (Snapshot, error) {
	if days <= 0 {
		days = 1
	}
	var snap Snapshot
	if err := c.get(ctx, fmt.Sprintf("/api/status?days=%d", days), &snap.Status); err != nil {
		return Snapshot{}, err
	}
	var projects struct {
		Projects []ProjectInfo `json:"projects"`
	}
	if err := c.get(ctx, fmt.Sprintf("/api/projects?days=%d", days), &projects); err != nil {
		return Snapshot{}, err
	}
	var runs struct {
		Runs []RunInfo `json:"runs"`
	}
	if err := c.get(ctx, "/api/runs?limit=20", &runs); err != nil {
		return Snapshot{}, err
	}
	var syncs struct {
		Syncs []SyncRow `json:"syncs"`
	}
	if err := c.get(ctx, "/api/syncs?limit=10", &syncs); err != nil {
		return Snapshot{}, err
	}
	snap.Projects = projects.Projects
	snap.Runs = runs.Runs
	snap.Syncs = syncs.Syncs
	snap.FetchedAt = time.Now()
	return snap, nil
}

func (c *HTTPClient) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %d", path, resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}
