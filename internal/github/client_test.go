package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func runRaw(id int64) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{
		"id":             id,
		"name":           "Test",
		"event":          "push",
		"head_branch":    "main",
		"status":         "completed",
		"conclusion":     "success",
		"created_at":     "2026-12-01T00:00:00Z",
		"run_started_at": "2026-12-01T00:00:01Z",
		"updated_at":     "2026-12-01T00:01:00Z",
		"html_url":       "https://example.invalid/runs/1",
	})
	return raw
}

func TestListRunsSendsETagAndReadsHeaders(t *testing.T) {
	var gotETag, gotPage string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo/actions/workflows/42/runs" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("authorization header missing")
		}
		gotETag = r.Header.Get("If-None-Match")
		gotPage = r.URL.Query().Get("page")
		w.Header().Set("ETag", `"etag-1"`)
		w.Header().Set("X-RateLimit-Remaining", "4321")
		fmt.Fprintf(w, `{"total_count": 1, "workflow_runs": [%s]}`, runRaw(7))
	}))
	defer server.Close()

	client := New("token")
	client.baseURL = server.URL
	client.backoff = time.Millisecond

	page, err := client.ListWorkflowRuns(context.Background(), "owner", "repo", 42, ListRunsOptions{Page: 1, ETag: `"old"`})
	if err != nil {
		t.Fatalf("ListRuns error = %v", err)
	}
	if gotETag != `"old"` || gotPage != "1" {
		t.Errorf("request etag=%q page=%q", gotETag, gotPage)
	}
	if len(page.Runs) != 1 || page.Runs[0].ID != 7 {
		t.Fatalf("runs = %+v", page.Runs)
	}
	if page.ETag != `"etag-1"` {
		t.Errorf("etag = %q", page.ETag)
	}
	if page.Remaining == nil || *page.Remaining != 4321 {
		t.Errorf("remaining = %v", page.Remaining)
	}
	if len(page.Runs[0].Raw) == 0 {
		t.Error("raw payload was not kept")
	}
}

func TestListRunsNotModified(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotModified)
	}))
	defer server.Close()

	client := New("token")
	client.baseURL = server.URL

	page, err := client.ListWorkflowRuns(context.Background(), "owner", "repo", 42, ListRunsOptions{Page: 1, ETag: `"same"`})
	if err != nil {
		t.Fatalf("ListRuns error = %v", err)
	}
	if !page.NotModified {
		t.Error("NotModified = false, want true")
	}
}

func TestListRunsRetriesServerErrors(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"message":"boom"}`)
			return
		}
		fmt.Fprintf(w, `{"total_count": 1, "workflow_runs": [%s]}`, runRaw(11))
	}))
	defer server.Close()

	client := New("token")
	client.baseURL = server.URL
	client.backoff = time.Millisecond

	page, err := client.ListWorkflowRuns(context.Background(), "owner", "repo", 42, ListRunsOptions{Page: 1})
	if err != nil {
		t.Fatalf("ListRuns error = %v", err)
	}
	if calls.Load() != 2 {
		t.Errorf("calls = %d, want 2", calls.Load())
	}
	if len(page.Runs) != 1 || page.Runs[0].ID != 11 {
		t.Errorf("runs = %+v", page.Runs)
	}
}

func TestRateLimitErrors(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		remaining string
		want      bool
	}{
		{"exhausted 403", http.StatusForbidden, "0", true},
		{"429", http.StatusTooManyRequests, "", true},
		{"forbidden with quota left", http.StatusForbidden, "10", false},
		{"not found", http.StatusNotFound, "0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.remaining != "" {
					w.Header().Set("X-RateLimit-Remaining", tc.remaining)
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, `{"message":"nope"}`)
			}))
			defer server.Close()

			client := New("token")
			client.baseURL = server.URL
			client.backoff = time.Millisecond

			_, err := client.ListWorkflows(context.Background(), "owner", "repo")
			if err == nil {
				t.Fatal("ListWorkflows error = nil")
			}
			if got := IsRateLimited(fmt.Errorf("wrapped: %w", err)); got != tc.want {
				t.Errorf("IsRateLimited(%v) = %v, want %v", err, got, tc.want)
			}
		})
	}
}

func TestListOrgReposPaginates(t *testing.T) {
	var pages atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		if r.URL.Query().Get("type") != "public" {
			t.Errorf("type = %q", r.URL.Query().Get("type"))
		}
		if page == "1" {
			pages.Add(1)
			repos := make([]Repo, 100)
			for i := range repos {
				repos[i] = Repo{FullName: fmt.Sprintf("org/repo-%d", i)}
			}
			json.NewEncoder(w).Encode(repos)
			return
		}
		pages.Add(1)
		json.NewEncoder(w).Encode([]Repo{{FullName: "org/last"}})
	}))
	defer server.Close()

	client := New("")
	client.baseURL = server.URL

	repos, err := client.ListOrgRepos(context.Background(), "org")
	if err != nil {
		t.Fatalf("ListOrgRepos error = %v", err)
	}
	if len(repos) != 101 {
		t.Errorf("len(repos) = %d, want 101", len(repos))
	}
	if pages.Load() != 2 {
		t.Errorf("pages = %d, want 2", pages.Load())
	}
}

func TestListJobsKeepsRawPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/owner/repo/actions/runs/9/jobs" {
			t.Errorf("path = %q", r.URL.Path)
		}
		fmt.Fprint(w, `{"total_count": 2, "jobs": [
			{"name": "build", "status": "completed", "conclusion": "success"},
			{"name": "test", "status": "completed", "conclusion": "failure"}
		]}`)
	}))
	defer server.Close()

	client := New("")
	client.baseURL = server.URL

	jobs, err := client.ListJobs(context.Background(), "owner", "repo", 9)
	if err != nil {
		t.Fatalf("ListJobs error = %v", err)
	}
	if jobs.TotalCount != 2 || len(jobs.Jobs) != 2 {
		t.Errorf("jobs = %+v", jobs)
	}
	raw, err := jobs.RawJSON()
	if err != nil {
		t.Fatalf("RawJSON error = %v", err)
	}
	var decoded []map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("raw json invalid: %v", err)
	}
}

func TestGetRepoAndListWorkflows(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/owner/repo":
			fmt.Fprint(w, `{"default_branch":"main"}`)
		case "/repos/owner/repo/actions/workflows":
			if r.URL.Query().Get("per_page") != "100" {
				t.Errorf("per_page = %q", r.URL.Query().Get("per_page"))
			}
			fmt.Fprint(w, `{"workflows":[
				{"id": 42, "name": "Test", "path": ".github/workflows/test.yml", "state": "active"},
				{"id": 43, "name": "Check", "path": ".github/workflows/check.yml", "state": "active"}
			]}`)
		default:
			t.Errorf("unexpected path %q", r.URL.Path)
		}
	}))
	defer server.Close()

	client := New("")
	client.baseURL = server.URL

	repo, err := client.GetRepo(context.Background(), "owner", "repo")
	if err != nil {
		t.Fatalf("GetRepo error = %v", err)
	}
	if repo.DefaultBranch != "main" {
		t.Errorf("default branch = %q", repo.DefaultBranch)
	}

	workflows, err := client.ListWorkflows(context.Background(), "owner", "repo")
	if err != nil {
		t.Fatalf("ListWorkflows error = %v", err)
	}
	if len(workflows) != 2 || workflows[0].ID != 42 || workflows[1].Path != ".github/workflows/check.yml" {
		t.Errorf("workflows = %+v", workflows)
	}
}
