package api_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/ci-status/internal/model"
)

func writeWebFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func doGet(t *testing.T, url string, header map[string]string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range header {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(body)
}

func TestProjectsWindowLongerThanThirtyDays(t *testing.T) {
	now := time.Now()
	var rows []model.MetricRow
	for day := 0; day < 80; day++ {
		conclusion := "success"
		if day >= 45 && day <= 50 {
			conclusion = "failure"
		}
		rows = append(rows, model.MetricRow{ProjectID: 1, WorkflowID: 42, Workflow: "Test", Conclusion: conclusion, Status: "completed", DurationSec: 30, CreatedAt: now.Add(-time.Duration(day)*24*time.Hour - time.Hour)})
	}
	store := &fakeStore{
		projects:  []model.Project{{ID: 1, OrgLogin: "nsgo-dev", FullName: "nsgo-dev/nsgo", Enabled: true}},
		rows:      rows,
		workflows: map[int64][]model.Workflow{1: {{WorkflowID: 42, Name: "Test", Selected: true}}},
	}
	server := newServer(store, "")
	defer server.Close()

	var response struct {
		Days     int `json:"days"`
		Projects []struct {
			Daily []struct{} `json:"daily"`
			Stats struct {
				Total   int `json:"total"`
				Failure int `json:"failure"`
			} `json:"stats"`
			Workflows []struct {
				Stats struct {
					Total   int `json:"total"`
					Failure int `json:"failure"`
				} `json:"stats"`
				DurationTrend []struct{} `json:"duration_trend"`
			} `json:"workflows"`
		} `json:"projects"`
	}
	getJSON(t, server, "/api/projects?days=60", &response)
	if response.Days != 60 || len(response.Projects) != 1 {
		t.Fatalf("response = %+v", response)
	}
	project := response.Projects[0]
	if project.Stats.Total != 60 || project.Stats.Failure != 6 {
		t.Errorf("stats = %+v, want 60 runs with 6 failures", project.Stats)
	}
	if len(project.Workflows) != 1 || project.Workflows[0].Stats.Total != 60 || project.Workflows[0].Stats.Failure != 6 {
		t.Errorf("workflow stats = %+v", project.Workflows)
	}
	if len(project.Daily) != 30 || len(project.Workflows[0].DurationTrend) != 30 {
		t.Errorf("daily = %d, trend = %d, want 30 each", len(project.Daily), len(project.Workflows[0].DurationTrend))
	}
}

func TestUnknownAPIPathsReturnJSONNotFound(t *testing.T) {
	dir := t.TempDir()
	writeWebFile(t, dir, "index.html", "<html>status</html>")
	for _, webDir := range []string{dir, ""} {
		server := newServer(&fakeStore{}, webDir)
		for _, path := range []string{"/api", "/api/", "/api/nope", "/api/projects/", "/api/projects/abc", "/api/projects/1/nope"} {
			resp, body := doGet(t, server.URL+path, nil)
			if resp.StatusCode != http.StatusNotFound {
				t.Errorf("webDir %q GET %s status = %d, want 404", webDir, path, resp.StatusCode)
			}
			if got := resp.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
				t.Errorf("webDir %q GET %s Content-Type = %q, want JSON", webDir, path, got)
			}
			if !strings.Contains(body, `"error"`) {
				t.Errorf("webDir %q GET %s body = %q", webDir, path, body)
			}
		}
		server.Close()
	}
}

func TestPrecompressedHonoursQualityAndCase(t *testing.T) {
	dir := t.TempDir()
	writeWebFile(t, dir, "index.html", "<html>status</html>")
	writeWebFile(t, dir, "app.deadbeef.wasm", "raw-wasm")
	writeWebFile(t, dir, "app.deadbeef.wasm.br", "br-wasm")
	writeWebFile(t, dir, "app.deadbeef.wasm.gz", "gz-wasm")
	server := newServer(&fakeStore{}, dir)
	defer server.Close()

	cases := []struct{ accept, encoding, body string }{
		{"br;q=0, gzip", "gzip", "gz-wasm"},
		{"br;q=0.0, gzip;q=0", "", "raw-wasm"},
		{"BR", "br", "br-wasm"},
		{"Gzip", "gzip", "gz-wasm"},
		{"br ; q=0.5, gzip", "br", "br-wasm"},
		{"*", "br", "br-wasm"},
		{"*;q=0", "", "raw-wasm"},
		{"identity", "", "raw-wasm"},
	}
	for _, c := range cases {
		resp, body := doGet(t, server.URL+"/app.deadbeef.wasm", map[string]string{"Accept-Encoding": c.accept})
		if got := resp.Header.Get("Content-Encoding"); got != c.encoding || body != c.body {
			t.Errorf("Accept-Encoding %q: Content-Encoding = %q body = %q, want %q %q", c.accept, got, body, c.encoding, c.body)
		}
	}
}

func TestVaryOnIdentityResponseOfPrecompressedFile(t *testing.T) {
	dir := t.TempDir()
	writeWebFile(t, dir, "index.html", "<html>status</html>")
	writeWebFile(t, dir, "app.deadbeef.js", "raw-js")
	writeWebFile(t, dir, "app.deadbeef.js.gz", "gz-js")
	writeWebFile(t, dir, "plain.deadbeef.css", "css")
	server := newServer(&fakeStore{}, dir)
	defer server.Close()

	resp, body := doGet(t, server.URL+"/app.deadbeef.js", map[string]string{"Accept-Encoding": "identity"})
	if body != "raw-js" {
		t.Fatalf("body = %q", body)
	}
	if got := resp.Header.Values("Vary"); len(got) != 1 || got[0] != "Accept-Encoding" {
		t.Errorf("identity Vary = %q, want Accept-Encoding", got)
	}
	resp, _ = doGet(t, server.URL+"/app.deadbeef.js", map[string]string{"Accept-Encoding": "gzip"})
	if got := resp.Header.Values("Vary"); len(got) != 1 || got[0] != "Accept-Encoding" {
		t.Errorf("gzip Vary = %q, want Accept-Encoding", got)
	}
	resp, _ = doGet(t, server.URL+"/plain.deadbeef.css", nil)
	if got := resp.Header.Get("Vary"); got != "" {
		t.Errorf("Vary without variants = %q, want none", got)
	}
}

func TestNestedAppPathsRedirectToRoot(t *testing.T) {
	dir := t.TempDir()
	writeWebFile(t, dir, "index.html", "<html>status</html>")
	server := newServer(&fakeStore{}, dir)
	defer server.Close()

	resp, _ := doGet(t, server.URL+"/projects/1", nil)
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/" {
		t.Errorf("GET /projects/1 = %d Location %q, want 302 to /", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp, body := doGet(t, server.URL+"/projects", nil)
	if resp.StatusCode != http.StatusOK || body != "<html>status</html>" {
		t.Errorf("GET /projects = %d %q, want index", resp.StatusCode, body)
	}
}

func TestTrailingSlashAppPathsRedirectToRoot(t *testing.T) {
	dir := t.TempDir()
	writeWebFile(t, dir, "index.html", "<html>status</html>")
	writeWebFile(t, dir, "assets/app.css", "css")
	server := newServer(&fakeStore{}, dir)
	defer server.Close()

	for _, path := range []string{"/foo/", "/assets/"} {
		resp, _ := doGet(t, server.URL+path, nil)
		if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/" {
			t.Errorf("GET %s = %d Location %q, want 302 to /", path, resp.StatusCode, resp.Header.Get("Location"))
		}
	}
	resp, body := doGet(t, server.URL+"/assets/app.css", nil)
	if resp.StatusCode != http.StatusOK || body != "css" {
		t.Errorf("GET /assets/app.css = %d %q, want the file", resp.StatusCode, body)
	}
}

func TestRevalidatedFilesUseContentETag(t *testing.T) {
	dir := t.TempDir()
	index := writeWebFile(t, dir, "index.html", "<html>new</html>")
	newer := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(index, newer, newer); err != nil {
		t.Fatal(err)
	}
	server := newServer(&fakeStore{}, dir)
	defer server.Close()

	resp, _ := doGet(t, server.URL+"/", nil)
	etag := resp.Header.Get("ETag")
	if etag == "" {
		t.Fatal("index.html has no ETag")
	}
	lastModified := resp.Header.Get("Last-Modified")
	resp, _ = doGet(t, server.URL+"/", map[string]string{"If-None-Match": etag, "If-Modified-Since": lastModified})
	if resp.StatusCode != http.StatusNotModified {
		t.Errorf("unchanged index status = %d, want 304", resp.StatusCode)
	}

	// Roll back to an older build: same path, different content, older mtime.
	writeWebFile(t, dir, "index.html", "<html>old</html>")
	older := newer.Add(-24 * time.Hour)
	if err := os.Chtimes(index, older, older); err != nil {
		t.Fatal(err)
	}
	resp, body := doGet(t, server.URL+"/", map[string]string{"If-None-Match": etag, "If-Modified-Since": lastModified})
	if resp.StatusCode != http.StatusOK || body != "<html>old</html>" {
		t.Errorf("rolled back index = %d %q, want 200 with the old page", resp.StatusCode, body)
	}
	if got := resp.Header.Get("ETag"); got == "" || got == etag {
		t.Errorf("rolled back ETag = %q, previous %q", got, etag)
	}
}
