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

type GameWorkflow struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	State       string  `json:"state"`
	DurationSec int64   `json:"duration_sec"`
	Progress    float64 `json:"progress"`
}

type GameEvent struct {
	ID          string    `json:"id"`
	Attempt     int       `json:"attempt"`
	Repo        string    `json:"repo"`
	RepoID      string    `json:"repo_id"`
	Workflow    string    `json:"workflow"`
	WorkflowID  int64     `json:"workflow_id"`
	ExpectedSec float64   `json:"expected_sec"`
	Branch      string    `json:"branch"`
	Title       string    `json:"title"`
	RunNumber   int64     `json:"run_number"`
	Actor       string    `json:"actor"`
	Kind        string    `json:"kind"`
	At          time.Time `json:"at"`
	DurationSec int64     `json:"duration_sec"`
	Progress    float64   `json:"progress"`
	XP          int       `json:"xp"`
	URL         string    `json:"url"`
	Fix         bool      `json:"fix"`
	Record      bool      `json:"record"`
	BossKill    bool      `json:"boss_kill"`
	BossName    string    `json:"boss_name"`
	LevelUp     int       `json:"level_up"`
	Combo       int       `json:"combo"`
	BrokenCombo int       `json:"broken_combo"`
}

type GameRepo struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	FullName       string         `json:"full_name"`
	Level          int            `json:"level"`
	XP             int            `json:"xp"`
	Streak         int            `json:"streak"`
	OKTotal        int            `json:"ok_total"`
	Rate           float64        `json:"rate"`
	Decided        int            `json:"decided"`
	AverageSeconds float64        `json:"average_seconds"`
	Running        int            `json:"running"`
	Status         string         `json:"status"`
	Boss           bool           `json:"boss"`
	Accent         string         `json:"accent"`
	History        []string       `json:"history"`
	Workflows      []GameWorkflow `json:"workflows"`
	Recent         []GameEvent    `json:"recent"`
}

type GameBoss struct {
	Repo       string    `json:"repo"`
	RepoID     string    `json:"repo_id"`
	Workflow   string    `json:"workflow"`
	WorkflowID int64     `json:"workflow_id"`
	Branch     string    `json:"branch"`
	Name       string    `json:"name"`
	Since      time.Time `json:"since"`
	HP         int       `json:"hp"`
	FixRun     int64     `json:"fix_run"`
}

type GameQuest struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Current int    `json:"current"`
	Goal    int    `json:"goal"`
	Reward  int    `json:"reward"`
	Done    bool   `json:"done"`
}

type Game struct {
	Org           string      `json:"org"`
	Initials      string      `json:"initials"`
	Level         int         `json:"level"`
	XP            int         `json:"xp"`
	Coins         int         `json:"coins"`
	Combo         int         `json:"combo"`
	BestCombo     int         `json:"best_combo"`
	Repos         []GameRepo  `json:"repos"`
	Events        []GameEvent `json:"events"`
	Boss          *GameBoss   `json:"boss"`
	Quests        []GameQuest `json:"quests"`
	RunsToday     int         `json:"runs_today"`
	SuccessRate   float64     `json:"success_rate"`
	Decided       int         `json:"decided"`
	MedianSeconds int64       `json:"median_seconds"`
	Running       int         `json:"running"`
	Queued        int         `json:"queued"`
	BestBuild     int64       `json:"best_build"`
	Kills         int         `json:"kills"`
	Heat          [][]int     `json:"heat"`
	PeaceSince    *time.Time  `json:"peace_since"`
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
	Game        Game               `json:"game"`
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
