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
	Total       int      `json:"total"`
	Success     int      `json:"success"`
	Failure     int      `json:"failure"`
	Other       int      `json:"other"`
	SuccessRate *float64 `json:"success_rate"`
	P50Seconds  *int64   `json:"p50_s"`
	P95Seconds  *int64   `json:"p95_s"`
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
	Event       string    `json:"event"`
	Branch      string    `json:"branch"`
	Status      string    `json:"status"`
	Conclusion  string    `json:"conclusion"`
	CreatedAt   time.Time `json:"created_at"`
	DurationSec int64     `json:"duration_s"`
	HTMLURL     string    `json:"html_url"`
}

// ProjectInfo mirrors one project card.
type ProjectInfo struct {
	ID       int64       `json:"id"`
	Org      string      `json:"org"`
	FullName string      `json:"full_name"`
	Enabled  bool        `json:"enabled"`
	Archived bool        `json:"archived"`
	Stats24h WindowStats `json:"stats_24h"`
	Stats30d WindowStats `json:"stats_30d"`
	Daily    []DayBucket `json:"daily"`
	LastRun  *RunInfo    `json:"last_run"`
	LastSync *SyncInfo   `json:"last_sync"`
}

// StatusResponse mirrors the banner response.
type StatusResponse struct {
	Overall          string      `json:"overall"`
	GeneratedAt      time.Time   `json:"generated_at"`
	Totals24h        WindowStats `json:"totals_24h"`
	Totals30d        WindowStats `json:"totals_30d"`
	IngestionHealthy bool        `json:"ingestion_healthy"`
	LastSync         *SyncInfo   `json:"last_sync"`
}

// SyncRow mirrors one ingestion table row.
type SyncRow struct {
	ID           int64      `json:"id"`
	Project      string     `json:"project"`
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

// Source loads a snapshot. Tests replace the HTTP client with a fixture.
type Source interface {
	Load(ctx context.Context) (Snapshot, error)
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
func (c *HTTPClient) Load(ctx context.Context) (Snapshot, error) {
	var snap Snapshot
	if err := c.get(ctx, "/api/status", &snap.Status); err != nil {
		return Snapshot{}, err
	}
	var projects struct {
		Projects []ProjectInfo `json:"projects"`
	}
	if err := c.get(ctx, "/api/projects", &projects); err != nil {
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
