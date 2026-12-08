package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Readouts struct {
	RunsPerDay         float64 `json:"runs_per_day"`
	HoursPerDay        float64 `json:"hours_per_day"`
	AverageConcurrency float64 `json:"average_concurrency"`
	PeakConcurrency    int     `json:"peak_concurrency"`
}

type Entry struct {
	ID             string   `json:"id"`
	Kind           string   `json:"kind"`
	Name           string   `json:"name"`
	Project        string   `json:"project"`
	Sub            string   `json:"sub"`
	RunsPerDay     float64  `json:"runs_per_day"`
	HoursPerDay    float64  `json:"hours_per_day"`
	AverageMinutes *float64 `json:"average_minutes"`
	SuccessRate    *float64 `json:"success_rate"`
	ShareHours     float64  `json:"share_hours"`
	ShareRuns      *float64 `json:"share_runs"`
}

type LaneRun struct {
	Start      float64 `json:"start"`
	Duration   float64 `json:"duration"`
	Conclusion string  `json:"conclusion"`
}

type Lane struct {
	Name        string    `json:"name"`
	Project     string    `json:"project"`
	RunsPerDay  float64   `json:"runs_per_day"`
	HoursPerDay float64   `json:"hours_per_day"`
	Fail        bool      `json:"fail"`
	Runs        []LaneRun `json:"runs"`
}

type Pulse struct {
	Points []float64 `json:"points"`
	Max    float64   `json:"max"`
	Lanes  []Lane    `json:"lanes"`
}

type Finding struct {
	Severity        string `json:"severity"`
	Title           string `json:"title"`
	Body            string `json:"body"`
	Evidence        string `json:"evidence"`
	EvidenceCaption string `json:"evidence_caption"`
	Check           string `json:"check"`
	Target          string `json:"target"`
}

type Lever struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Project        string  `json:"project"`
	RunsPerDay     float64 `json:"runs_per_day"`
	AverageMinutes float64 `json:"average_minutes"`
	HoursPerDay    float64 `json:"hours_per_day"`
}

type WhatIf struct {
	TotalHoursPerDay float64 `json:"total_hours_per_day"`
	Levers           []Lever `json:"levers"`
}

type Observatory struct {
	WindowDays  int                `json:"window_days"`
	From        time.Time          `json:"from"`
	To          time.Time          `json:"to"`
	Org         string             `json:"org"`
	ReposTotal  int                `json:"repos_total"`
	ReposActive int                `json:"repos_active"`
	Readouts    Readouts           `json:"readouts"`
	Pulse       Pulse              `json:"pulse"`
	Anatomy     map[string][]Entry `json:"anatomy"`
	Findings    []Finding          `json:"findings"`
	WhatIf      WhatIf             `json:"what_if"`
	Ledger      []Entry            `json:"ledger"`
	Notes       string             `json:"notes"`
}

type Snapshot struct {
	Observatory Observatory
	FetchedAt   time.Time
}

// Source loads one observatory snapshot.
type Source interface {
	Load(ctx context.Context) (Snapshot, error)
}

// HTTPClient reads the observatory API.
type HTTPClient struct {
	BaseURL string
	client  *http.Client
}

func NewHTTPClient(baseURL string) *HTTPClient {
	return &HTTPClient{BaseURL: baseURL, client: &http.Client{Timeout: 20 * time.Second}}
}

func (c *HTTPClient) Load(ctx context.Context) (Snapshot, error) {
	var observatory Observatory
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+"/api/observatory?days=7", nil)
	if err != nil {
		return Snapshot{}, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return Snapshot{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Snapshot{}, fmt.Errorf("/api/observatory returned %d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&observatory); err != nil {
		return Snapshot{}, fmt.Errorf("decode observatory: %w", err)
	}
	return Snapshot{Observatory: observatory, FetchedAt: time.Now()}, nil
}
