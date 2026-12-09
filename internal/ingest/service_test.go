package ingest_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/nsgo-dev/ci-status/internal/api"
	"github.com/nsgo-dev/ci-status/internal/github"
	"github.com/nsgo-dev/ci-status/internal/ingest"
	"github.com/nsgo-dev/ci-status/internal/model"
)

var baseTime = time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)

func quietLog(string, ...any) {}

func makeRun(id int64, conclusion string, created time.Time) github.RunPayload {
	value := conclusion
	started := created
	updated := created.Add(time.Minute)
	return github.RunPayload{
		ID:           id,
		Name:         "Test",
		Event:        "pull_request",
		HeadBranch:   "feature",
		Status:       "completed",
		Conclusion:   &value,
		CreatedAt:    created,
		RunStartedAt: &started,
		UpdatedAt:    updated,
		HTMLURL:      fmt.Sprintf("https://example.invalid/%d", id),
		Raw:          []byte(fmt.Sprintf(`{"id":%d}`, id)),
	}
}

func pageRuns(startID int64, count int) []github.RunPayload {
	runs := make([]github.RunPayload, count)
	for i := range runs {
		runs[i] = makeRun(startID-int64(i), "success", baseTime.Add(time.Duration(i)*time.Second))
	}
	return runs
}

var (
	testWorkflow  = github.Workflow{ID: 42, Name: "Test", Path: ".github/workflows/test.yml", State: "active"}
	checkWorkflow = github.Workflow{ID: 43, Name: "Check", Path: ".github/workflows/check.yml", State: "active"}
	triage        = github.Workflow{ID: 44, Name: "Pull request triage", Path: ".github/workflows/pr-triage.yml", State: "active"}
)

type fakeGitHub struct {
	repos      []github.Repo
	repoInfo   github.RepoInfo
	workflows  []github.Workflow
	pages      map[int64][][]github.RunPayload
	jobs       map[int64]*github.JobsPage
	sleep      time.Duration
	started    chan struct{}
	startOnce  sync.Once
	failPage   map[int64]int
	failRepo   error
	failWFList error

	mu               sync.Mutex
	repoCalls        int
	workflowCalls    int
	runRequests      map[int64][]int
	jobRequests      int
	workflowRequests int
}

func (f *fakeGitHub) ListOrgRepos(context.Context, string) ([]github.Repo, error) {
	if f.failRepo != nil {
		return nil, f.failRepo
	}
	return f.repos, nil
}

func (f *fakeGitHub) GetRepo(context.Context, string, string) (*github.RepoInfo, error) {
	f.mu.Lock()
	f.repoCalls++
	f.mu.Unlock()
	if f.failRepo != nil {
		return nil, f.failRepo
	}
	info := f.repoInfo
	if info.DefaultBranch == "" {
		info.DefaultBranch = "main"
	}
	return &info, nil
}

func (f *fakeGitHub) ListWorkflows(context.Context, string, string) ([]github.Workflow, error) {
	f.mu.Lock()
	f.workflowCalls++
	f.mu.Unlock()
	if f.failWFList != nil {
		return nil, f.failWFList
	}
	return f.workflows, nil
}

func (f *fakeGitHub) ListWorkflowRuns(ctx context.Context, _, _ string, workflowID int64, opts github.ListRunsOptions) (*github.RunsPage, error) {
	if f.started != nil {
		f.startOnce.Do(func() { close(f.started) })
	}
	if f.sleep > 0 {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(f.sleep):
		}
	}
	f.mu.Lock()
	f.workflowRequests++
	if f.runRequests == nil {
		f.runRequests = map[int64][]int{}
	}
	f.runRequests[workflowID] = append(f.runRequests[workflowID], opts.Page)
	f.mu.Unlock()
	if f.failPage[workflowID] == opts.Page {
		return nil, errors.New("simulated page failure")
	}
	pages := f.pages[workflowID]
	if opts.Page > len(pages) {
		return &github.RunsPage{}, nil
	}
	return &github.RunsPage{
		TotalCount: 1000,
		Runs:       pages[opts.Page-1],
		ETag:       fmt.Sprintf("etag-%d-%d", workflowID, opts.Page),
	}, nil
}

func (f *fakeGitHub) ListJobs(_ context.Context, _, _ string, runID int64) (*github.JobsPage, error) {
	f.mu.Lock()
	f.jobRequests++
	f.mu.Unlock()
	if jobs, ok := f.jobs[runID]; ok {
		return jobs, nil
	}
	return &github.JobsPage{}, nil
}

type memMetric struct {
	projectID int64
	metric    model.Metric
}

type memStore struct {
	mu          sync.Mutex
	nextOrg     int64
	nextProject int64
	nextSync    int64

	organizations map[string]int64
	orgLogins     map[int64]string
	projects      map[int64]*model.Project
	byName        map[string]int64
	workflows     map[int64]map[int64]*model.Workflow
	metrics       map[string]memMetric
	jobs          map[string][]model.Job
	jobsFetched   map[string]bool
	syncs         map[int64]*model.SyncRun
	results       map[int64]model.SyncResult
	locked        map[int64]bool
}

func newMemStore() *memStore {
	return &memStore{
		organizations: map[string]int64{},
		orgLogins:     map[int64]string{},
		projects:      map[int64]*model.Project{},
		byName:        map[string]int64{},
		workflows:     map[int64]map[int64]*model.Workflow{},
		metrics:       map[string]memMetric{},
		jobs:          map[string][]model.Job{},
		jobsFetched:   map[string]bool{},
		syncs:         map[int64]*model.SyncRun{},
		results:       map[int64]model.SyncResult{},
		locked:        map[int64]bool{},
	}
}

func (m *memStore) AcquireProjectLock(_ context.Context, projectID int64) (bool, func(), error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.locked[projectID] {
		return false, func() {}, nil
	}
	m.locked[projectID] = true
	return true, func() {
		m.mu.Lock()
		delete(m.locked, projectID)
		m.mu.Unlock()
	}, nil
}

func (m *memStore) UpsertOrg(_ context.Context, login string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := m.organizations[login]; ok {
		return id, nil
	}
	m.nextOrg++
	m.organizations[login] = m.nextOrg
	m.orgLogins[m.nextOrg] = login
	return m.nextOrg, nil
}

func (m *memStore) UpsertProject(_ context.Context, orgID int64, fullName string, archived bool) (model.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := m.byName[fullName]; ok {
		project := m.projects[id]
		project.OrgID = orgID
		project.Archived = archived
		return *project, nil
	}
	m.nextProject++
	project := &model.Project{
		ID:       m.nextProject,
		OrgID:    orgID,
		OrgLogin: m.orgLogins[orgID],
		FullName: fullName,
		Enabled:  true,
		Archived: archived,
	}
	m.projects[project.ID] = project
	m.byName[fullName] = project.ID
	return *project, nil
}

func (m *memStore) ListProjectsForSync(_ context.Context, limit int) ([]model.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var projects []model.Project
	for _, project := range m.projects {
		if project.Enabled && !project.Archived {
			projects = append(projects, *project)
		}
	}
	sort.Slice(projects, func(i, j int) bool {
		si, sj := projects[i].LastSyncedAt, projects[j].LastSyncedAt
		if si == nil && sj != nil {
			return true
		}
		if si != nil && sj == nil {
			return false
		}
		return projects[i].ID < projects[j].ID
	})
	if limit > 0 && len(projects) > limit {
		projects = projects[:limit]
	}
	return projects, nil
}

func (m *memStore) ListProjectsForTick(_ context.Context, neverSynced, synced int) ([]model.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var never, done []model.Project
	for _, project := range m.projects {
		if !project.Enabled || project.Archived {
			continue
		}
		if project.LastSyncedAt == nil {
			never = append(never, *project)
		} else {
			done = append(done, *project)
		}
	}
	sort.Slice(never, func(i, j int) bool { return never[i].ID < never[j].ID })
	sort.Slice(done, func(i, j int) bool {
		if !done[i].LastSyncedAt.Equal(*done[j].LastSyncedAt) {
			return done[i].LastSyncedAt.Before(*done[j].LastSyncedAt)
		}
		return done[i].ID < done[j].ID
	})
	return append(never[:min(len(never), neverSynced)], done[:min(len(done), synced)]...), nil
}

func (m *memStore) SetProjectRepo(_ context.Context, projectID int64, defaultBranch string, syncedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	project, ok := m.projects[projectID]
	if !ok {
		return errors.New("project not found")
	}
	project.DefaultBranch = defaultBranch
	project.WorkflowsSyncedAt = &syncedAt
	return nil
}

func (m *memStore) UpsertWorkflow(_ context.Context, projectID, workflowID int64, name, workflowPath string, selected bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.workflows[projectID] == nil {
		m.workflows[projectID] = map[int64]*model.Workflow{}
	}
	workflow, ok := m.workflows[projectID][workflowID]
	if !ok {
		workflow = &model.Workflow{WorkflowID: workflowID}
		m.workflows[projectID][workflowID] = workflow
	}
	workflow.Name = name
	workflow.Path = workflowPath
	workflow.Selected = selected
	return nil
}

func (m *memStore) ListSelectedWorkflows(_ context.Context, projectID int64) ([]model.Workflow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var workflows []model.Workflow
	for _, workflow := range m.workflows[projectID] {
		if workflow.Selected {
			workflows = append(workflows, *workflow)
		}
	}
	sort.Slice(workflows, func(i, j int) bool { return workflows[i].Name < workflows[j].Name })
	return workflows, nil
}

func (m *memStore) AllSelectedWorkflows(context.Context) (map[int64][]model.Workflow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := map[int64][]model.Workflow{}
	for projectID, workflows := range m.workflows {
		for _, workflow := range workflows {
			if workflow.Selected {
				result[projectID] = append(result[projectID], *workflow)
			}
		}
		sort.Slice(result[projectID], func(i, j int) bool {
			return result[projectID][i].Name < result[projectID][j].Name
		})
	}
	return result, nil
}

func (m *memStore) UpsertRun(_ context.Context, projectID int64, rawRun, _ []byte, metric model.Metric) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := fmt.Sprintf("%d/%d", projectID, metric.RunID)
	_, exists := m.metrics[key]
	m.metrics[key] = memMetric{projectID: projectID, metric: metric}
	return !exists, nil
}

func (m *memStore) JobCandidates(_ context.Context, projectID, workflowID int64, since time.Time, limit int) ([]int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	type candidate struct {
		runID   int64
		created time.Time
	}
	var candidates []candidate
	for key, entry := range m.metrics {
		if entry.projectID != projectID || entry.metric.WorkflowID != workflowID {
			continue
		}
		if entry.metric.CreatedAt.Before(since) {
			continue
		}
		if m.jobsFetched[key] {
			continue
		}
		candidates = append(candidates, candidate{runID: entry.metric.RunID, created: entry.metric.CreatedAt})
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].created.After(candidates[j].created) })
	var ids []int64
	for _, candidate := range candidates {
		if len(ids) >= limit {
			break
		}
		ids = append(ids, candidate.runID)
	}
	return ids, nil
}

func (m *memStore) SaveJobs(_ context.Context, projectID, runID int64, _, _ int, _ []byte, jobs []model.Job) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := fmt.Sprintf("%d/%d", projectID, runID)
	m.jobs[key] = jobs
	m.jobsFetched[key] = true
	return nil
}

func (m *memStore) UpdateProjectSync(_ context.Context, projectID, watermark int64, syncedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	project, ok := m.projects[projectID]
	if !ok {
		return errors.New("project not found")
	}
	if watermark > project.WatermarkRunID {
		project.WatermarkRunID = watermark
	}
	project.LastSyncedAt = &syncedAt
	return nil
}

func (m *memStore) UpdateWorkflowSync(_ context.Context, projectID, workflowID, watermark int64, syncedAt time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	workflow, ok := m.workflows[projectID][workflowID]
	if !ok {
		return errors.New("workflow not found")
	}
	if watermark > workflow.WatermarkRunID {
		workflow.WatermarkRunID = watermark
	}
	workflow.LastSyncedAt = &syncedAt
	return nil
}

func (m *memStore) SaveWorkflowETag(_ context.Context, projectID, workflowID int64, etag string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if workflow, ok := m.workflows[projectID][workflowID]; ok {
		workflow.RunsETag = etag
	}
	return nil
}

func (m *memStore) StartSyncRun(_ context.Context, projectID *int64, kind, workflow string) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextSync++
	run := &model.SyncRun{
		ID:        m.nextSync,
		ProjectID: projectID,
		Kind:      kind,
		Workflow:  workflow,
		Status:    "running",
		StartedAt: time.Now().UTC(),
	}
	if projectID != nil {
		if project, ok := m.projects[*projectID]; ok {
			run.Project = project.FullName
		}
	}
	m.syncs[run.ID] = run
	return run.ID, nil
}

func (m *memStore) FinishSyncRun(_ context.Context, id int64, result model.SyncResult) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if run, ok := m.syncs[id]; ok {
		run.Status = result.Status
		run.Pages = result.Pages
		run.Requests = result.Requests
		run.RunsSeen = result.RunsSeen
		run.RunsInserted = result.RunsInserted
		run.RunsUpdated = result.RunsUpdated
		run.Error = result.Error
	}
	m.results[id] = result
	return nil
}

func (m *memStore) Ping(context.Context) error { return nil }

func (m *memStore) AllJobComponents(_ context.Context, since time.Time) (map[int64]map[int64][]model.JobComponent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := map[int64]map[int64][]model.JobComponent{}
	type agg struct {
		total   int64
		samples int
		values  []int64
	}
	groups := map[string]*agg{}
	keys := map[string][3]int64{}
	for key, jobs := range m.jobs {
		var projectID, runID int64
		fmt.Sscanf(key, "%d/%d", &projectID, &runID)
		for _, job := range jobs {
			if job.StartedAt == nil || job.StartedAt.Before(since) || job.DurationSec <= 0 {
				continue
			}
			groupKey := fmt.Sprintf("%d/%d/%s", projectID, job.WorkflowID, job.Name)
			if groups[groupKey] == nil {
				groups[groupKey] = &agg{}
				keys[groupKey] = [3]int64{projectID, job.WorkflowID, 0}
			}
			groups[groupKey].total += job.DurationSec
			groups[groupKey].samples++
			groups[groupKey].values = append(groups[groupKey].values, job.DurationSec)
		}
	}
	for groupKey, group := range groups {
		ids := keys[groupKey]
		average := group.total / int64(group.samples)
		sort.Slice(group.values, func(i, j int) bool { return group.values[i] < group.values[j] })
		p50 := group.values[len(group.values)/2]
		if result[ids[0]] == nil {
			result[ids[0]] = map[int64][]model.JobComponent{}
		}
		result[ids[0]][ids[1]] = append(result[ids[0]][ids[1]], model.JobComponent{
			Name: groupKey[len(fmt.Sprintf("%d/%d/", ids[0], ids[1])):], WorkflowID: ids[1],
			Samples: group.samples, AverageSeconds: &average, P50Seconds: &p50})
	}
	return result, nil
}

func (m *memStore) AllLatestJobs(context.Context) (map[int64]map[int64][]model.Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := map[int64]map[int64][]model.Job{}
	for key, jobs := range m.jobs {
		var projectID, runID int64
		fmt.Sscanf(key, "%d/%d", &projectID, &runID)
		if len(jobs) == 0 {
			continue
		}
		workflowID := jobs[0].WorkflowID
		if result[projectID] == nil {
			result[projectID] = map[int64][]model.Job{}
		}
		result[projectID][workflowID] = jobs
	}
	return result, nil
}

func (m *memStore) JobPlatformRows(context.Context, time.Time) ([]model.JobPlatformRow, error) {
	return nil, nil
}

func (m *memStore) CountMetrics(context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, entry := range m.metrics {
		if m.selected(entry.projectID, entry.metric.WorkflowID) {
			count++
		}
	}
	return count, nil
}

func (m *memStore) ListProjects(context.Context) ([]model.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var projects []model.Project
	for _, project := range m.projects {
		projects = append(projects, *project)
	}
	sort.Slice(projects, func(i, j int) bool { return projects[i].FullName < projects[j].FullName })
	return projects, nil
}

func (m *memStore) ProjectByID(_ context.Context, id int64) (model.Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	project, ok := m.projects[id]
	if !ok {
		return model.Project{}, pgx.ErrNoRows
	}
	return *project, nil
}

func (m *memStore) selected(projectID, workflowID int64) bool {
	workflow, ok := m.workflows[projectID][workflowID]
	return ok && workflow.Selected
}

func (m *memStore) ListMetricRows(_ context.Context, projectID *int64, since time.Time) ([]model.MetricRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []model.MetricRow
	for _, entry := range m.metrics {
		if projectID != nil && entry.projectID != *projectID {
			continue
		}
		if entry.metric.CreatedAt.Before(since) {
			continue
		}
		if !m.selected(entry.projectID, entry.metric.WorkflowID) {
			continue
		}
		rows = append(rows, model.MetricRow{
			ProjectID:   entry.projectID,
			WorkflowID:  entry.metric.WorkflowID,
			Workflow:    entry.metric.Workflow,
			Conclusion:  entry.metric.Conclusion,
			Status:      entry.metric.Status,
			DurationSec: entry.metric.DurationSec,
			CreatedAt:   entry.metric.CreatedAt,
		})
	}
	return rows, nil
}

func (m *memStore) runRows() []model.RunRow {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []model.RunRow
	for _, entry := range m.metrics {
		if !m.selected(entry.projectID, entry.metric.WorkflowID) {
			continue
		}
		projectName := ""
		if project, ok := m.projects[entry.projectID]; ok {
			projectName = project.FullName
		}
		rows = append(rows, model.RunRow{
			RunID:       entry.metric.RunID,
			ProjectID:   entry.projectID,
			WorkflowID:  entry.metric.WorkflowID,
			Project:     projectName,
			Workflow:    entry.metric.Workflow,
			Event:       entry.metric.Event,
			Branch:      entry.metric.Branch,
			Status:      entry.metric.Status,
			Conclusion:  entry.metric.Conclusion,
			CreatedAt:   entry.metric.CreatedAt,
			DurationSec: entry.metric.DurationSec,
			HTMLURL:     entry.metric.HTMLURL,
		})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].CreatedAt.After(rows[j].CreatedAt) })
	return rows
}

func (m *memStore) ListRuns(_ context.Context, projectID int64, limit, offset int) ([]model.RunRow, error) {
	var filtered []model.RunRow
	for _, row := range m.runRows() {
		if row.ProjectID == projectID {
			filtered = append(filtered, row)
		}
	}
	if offset >= len(filtered) {
		return nil, nil
	}
	filtered = filtered[offset:]
	if limit > 0 && len(filtered) > limit {
		filtered = filtered[:limit]
	}
	return filtered, nil
}

func (m *memStore) ListRecentRuns(_ context.Context, limit int) ([]model.RunRow, error) {
	rows := m.runRows()
	if limit > 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	return rows, nil
}

func (m *memStore) ListAllMetricRows(ctx context.Context) ([]model.MetricRow, error) {
	return m.ListMetricRows(ctx, nil, time.Time{})
}

func (m *memStore) ListActiveRuns(_ context.Context, since time.Time) ([]model.RunRow, error) {
	var active []model.RunRow
	for _, row := range m.runRows() {
		if row.Status != "completed" && !row.CreatedAt.Before(since) {
			active = append(active, row)
		}
	}
	return active, nil
}

func (m *memStore) ListSyncs(_ context.Context, limit int) ([]model.SyncRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var syncs []model.SyncRun
	for _, run := range m.syncs {
		syncs = append(syncs, *run)
	}
	sort.Slice(syncs, func(i, j int) bool { return syncs[i].StartedAt.After(syncs[j].StartedAt) })
	if limit > 0 && len(syncs) > limit {
		syncs = syncs[:limit]
	}
	return syncs, nil
}

func (m *memStore) LatestSyncs(context.Context) (map[int64]model.SyncRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := map[int64]model.SyncRun{}
	for _, run := range m.syncs {
		if run.ProjectID == nil {
			continue
		}
		current, ok := result[*run.ProjectID]
		if !ok || run.StartedAt.After(current.StartedAt) {
			result[*run.ProjectID] = *run
		}
	}
	return result, nil
}

func (m *memStore) LastRuns(context.Context) (map[int64]model.RunRow, error) {
	result := map[int64]model.RunRow{}
	for _, row := range m.runRows() {
		current, ok := result[row.ProjectID]
		if !ok || row.CreatedAt.After(current.CreatedAt) {
			result[row.ProjectID] = row
		}
	}
	return result, nil
}

func (m *memStore) LastRunsByWorkflow(context.Context) (map[int64]map[int64]model.RunRow, error) {
	result := map[int64]map[int64]model.RunRow{}
	for _, row := range m.runRows() {
		if result[row.ProjectID] == nil {
			result[row.ProjectID] = map[int64]model.RunRow{}
		}
		current, ok := result[row.ProjectID][row.WorkflowID]
		if !ok || row.CreatedAt.After(current.CreatedAt) {
			result[row.ProjectID][row.WorkflowID] = row
		}
	}
	return result, nil
}

func (m *memStore) projectByName(t *testing.T, name string) model.Project {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.byName[name]
	if !ok {
		t.Fatalf("project %s not found", name)
	}
	return *m.projects[id]
}

func (m *memStore) workflow(t *testing.T, projectID, workflowID int64) model.Workflow {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	workflow, ok := m.workflows[projectID][workflowID]
	if !ok {
		t.Fatalf("workflow %d not found", workflowID)
	}
	return *workflow
}

func newService(t *testing.T, gh github.Client) (*ingest.Service, *memStore, model.Project) {
	t.Helper()
	st := newMemStore()
	orgID, err := st.UpsertOrg(context.Background(), "nsgo-dev")
	if err != nil {
		t.Fatalf("UpsertOrg: %v", err)
	}
	project, err := st.UpsertProject(context.Background(), orgID, "nsgo-dev/nsgo", false)
	if err != nil {
		t.Fatalf("UpsertProject: %v", err)
	}
	svc := ingest.New(gh, st, ingest.Options{
		MaxPages:        10,
		ProjectTimeout:  time.Minute,
		ProjectsPerTick: 6,
		JobsPerSync:     20,
		Now:             func() time.Time { return baseTime },
		Logf:            quietLog,
	})
	return svc, st, project
}

func TestSelectWorkflows(t *testing.T) {
	workflows := []github.Workflow{
		testWorkflow,
		checkWorkflow,
		triage,
		{ID: 45, Name: "Nightly", Path: ".github/workflows/nightly.yml", State: "active"},
	}
	if got := ingest.SelectWorkflows(workflows); fmt.Sprint(got) != "[true true false false]" {
		t.Errorf("selection = %v", got)
	}
	noMatch := []github.Workflow{
		{ID: 1, Name: "Nightly", Path: ".github/workflows/nightly.yml", State: "active"},
		triage,
	}
	if got := ingest.SelectWorkflows(noMatch); fmt.Sprint(got) != "[false false]" {
		t.Errorf("no-match selection = %v", got)
	}
	named := []github.Workflow{{ID: 9, Name: "Debug ARM64 tests", Path: ".github/workflows/debug-arm64.yml", State: "active"}}
	if got := ingest.SelectWorkflows(named); fmt.Sprint(got) != "[true]" {
		t.Errorf("word selection = %v", got)
	}
}

func TestSyncProjectSyncsSelectedWorkflows(t *testing.T) {
	gh := &fakeGitHub{
		repoInfo:  github.RepoInfo{DefaultBranch: "main"},
		workflows: []github.Workflow{testWorkflow, checkWorkflow, triage},
		pages: map[int64][][]github.RunPayload{
			42: {pageRuns(1100, 100)},
			43: {pageRuns(2100, 2)},
		},
	}
	svc, st, project := newService(t, gh)

	result, err := svc.SyncProject(context.Background(), project, 10)
	if err != nil {
		t.Fatalf("SyncProject error = %v", err)
	}
	if result.Status != "done" {
		t.Errorf("status = %q, want done", result.Status)
	}
	if result.Pages != 2 || result.Requests != 11 || result.RunsSeen != 102 || result.RunsInserted != 102 {
		t.Errorf("result = %+v", result)
	}
	selected, _ := st.ListSelectedWorkflows(context.Background(), project.ID)
	if len(selected) != 2 || selected[0].Name != "Check" || selected[1].Name != "Test" {
		t.Errorf("selected workflows = %+v", selected)
	}
	if gh.repoCalls != 1 || gh.workflowCalls != 1 {
		t.Errorf("repo calls = %d, workflow calls = %d", gh.repoCalls, gh.workflowCalls)
	}
	if len(gh.runRequests[44]) != 0 {
		t.Errorf("maintenance workflow was synced: %v", gh.runRequests[44])
	}
	if got := len(st.metrics); got != 102 {
		t.Errorf("stored metrics = %d, want 102", got)
	}
	stored := st.workflow(t, project.ID, 42)
	if stored.WatermarkRunID != 1100 {
		t.Errorf("workflow watermark = %d, want 1100", stored.WatermarkRunID)
	}
	updated := st.projectByName(t, "nsgo-dev/nsgo")
	if updated.DefaultBranch != "main" || updated.WorkflowsSyncedAt == nil {
		t.Errorf("project repo state = %+v", updated)
	}
}

func TestSyncProjectReusesFreshWorkflows(t *testing.T) {
	gh := &fakeGitHub{
		pages: map[int64][][]github.RunPayload{42: {pageRuns(1100, 2)}},
	}
	svc, st, project := newService(t, gh)
	_ = st.UpsertWorkflow(context.Background(), project.ID, 42, "Test", testWorkflow.Path, true)
	now := baseTime
	_ = st.SetProjectRepo(context.Background(), project.ID, "main", now)
	project = st.projectByName(t, "nsgo-dev/nsgo")

	if _, err := svc.SyncProject(context.Background(), project, 10); err != nil {
		t.Fatalf("SyncProject error = %v", err)
	}
	if gh.repoCalls != 0 || gh.workflowCalls != 0 {
		t.Errorf("refreshed workflows unnecessarily: repo=%d workflows=%d", gh.repoCalls, gh.workflowCalls)
	}
}

func TestWorkflowWatermarkAndIdempotency(t *testing.T) {
	gh := &fakeGitHub{
		repoInfo:  github.RepoInfo{DefaultBranch: "main"},
		workflows: []github.Workflow{testWorkflow},
		pages:     map[int64][][]github.RunPayload{42: {pageRuns(1100, 100)}},
	}
	svc, st, project := newService(t, gh)

	first, err := svc.SyncProject(context.Background(), project, 10)
	if err != nil {
		t.Fatalf("first sync error = %v", err)
	}
	if first.RunsInserted != 100 {
		t.Errorf("first inserted = %d, want 100", first.RunsInserted)
	}
	if len(gh.runRequests[42]) != 2 {
		t.Errorf("first requests = %v, want pages 1 and 2", gh.runRequests[42])
	}

	gh.runRequests = nil
	project = st.projectByName(t, "nsgo-dev/nsgo")
	second, err := svc.SyncProject(context.Background(), project, 10)
	if err != nil {
		t.Fatalf("second sync error = %v", err)
	}
	if len(gh.runRequests[42]) != 1 {
		t.Errorf("second requests = %v, want only page 1", gh.runRequests[42])
	}
	if second.RunsInserted != 0 || second.RunsUpdated != 100 {
		t.Errorf("second inserted=%d updated=%d", second.RunsInserted, second.RunsUpdated)
	}
	if got := len(st.metrics); got != 100 {
		t.Errorf("stored metrics = %d, want 100", got)
	}
}

func TestWorkflowStopsAtPageBudget(t *testing.T) {
	gh := &fakeGitHub{
		repoInfo:  github.RepoInfo{DefaultBranch: "main"},
		workflows: []github.Workflow{testWorkflow},
		pages:     map[int64][][]github.RunPayload{42: {pageRuns(1100, 100), pageRuns(1000, 100)}},
	}
	svc, _, project := newService(t, gh)

	result, err := svc.SyncProject(context.Background(), project, 1)
	if err != nil {
		t.Fatalf("SyncProject error = %v", err)
	}
	if result.Status != "budget_exceeded" {
		t.Errorf("status = %q, want budget_exceeded", result.Status)
	}
	if len(gh.runRequests[42]) != 1 {
		t.Errorf("requests = %v, want [1]", gh.runRequests[42])
	}
}

func TestWorkflowFetchesJobsForFailures(t *testing.T) {
	failure := makeRun(2, "failure", baseTime.Add(time.Second))
	gh := &fakeGitHub{
		repoInfo:  github.RepoInfo{DefaultBranch: "main"},
		workflows: []github.Workflow{testWorkflow},
		pages:     map[int64][][]github.RunPayload{42: {{makeRun(1, "success", baseTime), failure}}},
		jobs: map[int64]*github.JobsPage{
			2: {
				TotalCount: 2,
				Jobs: []github.JobPayload{
					{Name: "build"},
					{Name: "test", Conclusion: ptr("failure")},
				},
				Raw: []json.RawMessage{[]byte(`{"name":"build"}`), []byte(`{"name":"test"}`)},
			},
		},
	}
	svc, st, project := newService(t, gh)

	if _, err := svc.SyncProject(context.Background(), project, 10); err != nil {
		t.Fatalf("SyncProject error = %v", err)
	}
	if gh.jobRequests != 2 {
		t.Errorf("job requests = %d, want 2", gh.jobRequests)
	}
	var failed *model.Metric
	for _, entry := range st.metrics {
		if entry.metric.RunID == 2 {
			metric := entry.metric
			failed = &metric
		}
	}
	if failed == nil {
		t.Fatal("failure metric not stored")
	}
	if failed.WorkflowID != 42 {
		t.Errorf("workflow id = %d, want 42", failed.WorkflowID)
	}
	if failed.JobsTotal == nil || *failed.JobsTotal != 2 || failed.JobsFailed == nil || *failed.JobsFailed != 1 {
		t.Errorf("jobs = %v/%v", failed.JobsTotal, failed.JobsFailed)
	}
}

func TestSyncProjectPersistsProgressOnError(t *testing.T) {
	gh := &fakeGitHub{
		repoInfo:  github.RepoInfo{DefaultBranch: "main"},
		workflows: []github.Workflow{testWorkflow},
		pages:     map[int64][][]github.RunPayload{42: {pageRuns(1100, 100), pageRuns(1000, 100)}},
		failPage:  map[int64]int{42: 2},
	}
	svc, st, project := newService(t, gh)

	result, err := svc.SyncProject(context.Background(), project, 10)
	if err == nil {
		t.Fatal("SyncProject error = nil, want failure")
	}
	if result.Status != "failed" || result.Pages != 1 {
		t.Errorf("result = %+v", result)
	}
	stored := st.workflow(t, project.ID, 42)
	if stored.WatermarkRunID != 1100 {
		t.Errorf("watermark = %d, want 1100", stored.WatermarkRunID)
	}
	if stored.LastSyncedAt == nil {
		t.Error("workflow last_synced_at was not updated")
	}
}

func TestDiscoverOrgIsIdempotent(t *testing.T) {
	gh := &fakeGitHub{repos: []github.Repo{
		{FullName: "nsgo-dev/nsgo"},
		{FullName: "nsgo-dev/archived", Archived: true},
	}}
	svc, st, _ := newService(t, gh)

	if count, err := svc.DiscoverOrg(context.Background(), "nsgo-dev"); err != nil || count != 2 {
		t.Fatalf("DiscoverOrg = %d, %v", count, err)
	}
	if _, err := svc.DiscoverOrg(context.Background(), "nsgo-dev"); err != nil {
		t.Fatalf("second DiscoverOrg error = %v", err)
	}
	projects, _ := st.ListProjects(context.Background())
	if len(projects) != 2 {
		t.Errorf("projects = %d, want 2", len(projects))
	}
	archived := st.projectByName(t, "nsgo-dev/archived")
	if !archived.Archived {
		t.Error("archived project was not marked")
	}
}

func TestSlowSyncDoesNotBlockAPI(t *testing.T) {
	gh := &fakeGitHub{
		repoInfo:  github.RepoInfo{DefaultBranch: "main"},
		workflows: []github.Workflow{testWorkflow},
		pages:     map[int64][][]github.RunPayload{42: {pageRuns(1100, 100)}},
		sleep:     5 * time.Second,
		started:   make(chan struct{}),
	}
	svc, st, project := newService(t, gh)
	_ = st.UpsertWorkflow(context.Background(), project.ID, 42, "Test", testWorkflow.Path, true)
	_ = st.SetProjectRepo(context.Background(), project.ID, "main", baseTime)
	project = st.projectByName(t, "nsgo-dev/nsgo")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = svc.SyncProject(ctx, project, 10)
	}()

	select {
	case <-gh.started:
	case <-time.After(time.Second):
		t.Fatal("sync did not start")
	}

	server := httptest.NewServer(api.New(st, "").Handler())
	defer server.Close()

	start := time.Now()
	resp, err := http.Get(server.URL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status: %v", err)
	}
	resp.Body.Close()
	if elapsed := time.Since(start); elapsed >= time.Second {
		t.Errorf("/api/status took %v while sync sleeps", elapsed)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Error("sync did not stop after cancellation")
	}
}

func ptr(value string) *string { return &value }

func TestWorkflowSamplesJobsWithinBudget(t *testing.T) {
	started := baseTime
	completed := baseTime.Add(2 * time.Minute)
	jobs := &github.JobsPage{
		TotalCount: 2,
		Jobs: []github.JobPayload{
			{ID: 1, Name: "test", Status: "completed", Conclusion: ptr("success"), StartedAt: &started, CompletedAt: &completed},
			{ID: 2, Name: "vet", Status: "completed", Conclusion: ptr("success"), StartedAt: &started, CompletedAt: &completed},
		},
	}
	gh := &fakeGitHub{
		repoInfo:  github.RepoInfo{DefaultBranch: "main"},
		workflows: []github.Workflow{testWorkflow},
		pages: map[int64][][]github.RunPayload{42: {
			{makeRun(3, "success", baseTime), makeRun(2, "success", baseTime.Add(-time.Minute)), makeRun(1, "success", baseTime.Add(-2*time.Minute))},
		}},
		jobs: map[int64]*github.JobsPage{1: jobs, 2: jobs, 3: jobs},
	}
	st := newMemStore()
	orgID, _ := st.UpsertOrg(context.Background(), "nsgo-dev")
	project, _ := st.UpsertProject(context.Background(), orgID, "nsgo-dev/nsgo", false)
	svc := ingest.New(gh, st, ingest.Options{
		MaxPages: 10, ProjectTimeout: time.Minute, JobsPerProject: 2, JobTrendDays: 14,
		Now: func() time.Time { return baseTime }, Logf: quietLog,
	})

	if _, err := svc.SyncProject(context.Background(), project, 10); err != nil {
		t.Fatalf("first sync: %v", err)
	}
	if gh.jobRequests != 2 {
		t.Errorf("first job requests = %d, want 2", gh.jobRequests)
	}
	if got := len(st.jobs); got != 2 {
		t.Errorf("stored job runs = %d, want 2", got)
	}

	project = st.projectByName(t, "nsgo-dev/nsgo")
	if _, err := svc.SyncProject(context.Background(), project, 10); err != nil {
		t.Fatalf("second sync: %v", err)
	}
	if gh.jobRequests != 3 {
		t.Errorf("second job requests = %d, want 3", gh.jobRequests)
	}
	if got := len(st.jobs); got != 3 {
		t.Errorf("stored job runs = %d, want 3", got)
	}

	project = st.projectByName(t, "nsgo-dev/nsgo")
	if _, err := svc.SyncProject(context.Background(), project, 10); err != nil {
		t.Fatalf("third sync: %v", err)
	}
	if gh.jobRequests != 3 {
		t.Errorf("third job requests = %d, want no more than 3", gh.jobRequests)
	}
	first := st.jobs["1/1"]
	if len(first) != 2 || first[0].DurationSec != 120 || first[0].WorkflowID != 42 {
		t.Errorf("stored jobs = %+v", first)
	}
}

func orgFake(count int) *fakeGitHub {
	gh := &fakeGitHub{
		repoInfo:  github.RepoInfo{DefaultBranch: "main"},
		workflows: []github.Workflow{testWorkflow},
		pages:     map[int64][][]github.RunPayload{42: {{makeRun(1, "success", baseTime)}}},
	}
	for i := 1; i <= count; i++ {
		gh.repos = append(gh.repos, github.Repo{FullName: fmt.Sprintf("nsgo-dev/r%02d", i)})
	}
	return gh
}

func (m *memStore) syncedCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	synced := 0
	for _, project := range m.projects {
		if project.LastSyncedAt != nil {
			synced++
		}
	}
	return synced
}

func TestRunOnceSyncsNewReposInDiscoveryTick(t *testing.T) {
	gh := orgFake(4)
	st := newMemStore()
	svc := ingest.New(gh, st, ingest.Options{
		ProjectsPerTick: 2, Now: func() time.Time { return baseTime }, Logf: quietLog,
	})
	if got := svc.MaxProjectsPerTick(); got != 8 {
		t.Fatalf("MaxProjectsPerTick = %d, want 2 + 3*2 first-sync slots", got)
	}
	ctx := context.Background()

	if got := len(svc.RunOnce(ctx, []string{"nsgo-dev"})); got != 4 {
		t.Errorf("first tick results = %d, want 4", got)
	}
	if got := st.syncedCount(); got != 4 {
		t.Fatalf("synced after first tick = %d, want 4", got)
	}

	gh.repos = append(gh.repos, github.Repo{FullName: "nsgo-dev/r05"})
	results := svc.RunOnce(ctx, []string{"nsgo-dev"})
	if len(results) != 3 {
		t.Fatalf("second tick results = %d, want 2 round robin + 1 first sync", len(results))
	}
	if st.projectByName(t, "nsgo-dev/r05").LastSyncedAt == nil {
		t.Errorf("new repo was not synced in its discovery tick")
	}
}

func TestRunOnceRetriesLockedFirstSync(t *testing.T) {
	gh := orgFake(3)
	st := newMemStore()
	ctx := context.Background()
	orgID, _ := st.UpsertOrg(ctx, "nsgo-dev")
	locked, _ := st.UpsertProject(ctx, orgID, "nsgo-dev/r01", false)
	_, release, _ := st.AcquireProjectLock(ctx, locked.ID)
	svc := ingest.New(gh, st, ingest.Options{
		ProjectsPerTick: 1, Now: func() time.Time { return baseTime }, Logf: quietLog,
	})

	results := svc.RunOnce(ctx, []string{"nsgo-dev"})
	if len(results) != 3 {
		t.Fatalf("first tick results = %d, want 3", len(results))
	}
	if results[0].ProjectFullName != "nsgo-dev/r01" || results[0].Status != "skipped" {
		t.Errorf("locked project result = %+v, want skipped", results[0])
	}
	if st.projectByName(t, "nsgo-dev/r01").LastSyncedAt != nil {
		t.Errorf("skipped project was marked synced")
	}

	release()
	results = svc.RunOnce(ctx, []string{"nsgo-dev"})
	if len(results) != 2 || results[0].ProjectFullName != "nsgo-dev/r01" || results[0].Status != "done" {
		t.Errorf("second tick results = %+v, want nsgo-dev/r01 done plus one round-robin project", results)
	}
}

func TestRunOnceBurstsFirstSyncsWithinCap(t *testing.T) {
	gh := orgFake(12)
	st := newMemStore()
	svc := ingest.New(gh, st, ingest.Options{
		ProjectsPerTick: 2, FirstSyncsPerTick: 5,
		Now: func() time.Time { return baseTime }, Logf: quietLog,
	})
	if got := svc.MaxProjectsPerTick(); got != 7 {
		t.Fatalf("MaxProjectsPerTick = %d, want 7", got)
	}
	ctx := context.Background()

	if got := len(svc.RunOnce(ctx, []string{"nsgo-dev"})); got != 7 {
		t.Errorf("first tick results = %d, want 7", got)
	}
	if gh.repoCalls != 7 {
		t.Errorf("first tick repo calls = %d, want 7", gh.repoCalls)
	}
	if got := st.syncedCount(); got != 7 {
		t.Errorf("synced after first tick = %d, want 7", got)
	}

	// The round robin keeps its two slots while the five remaining never-synced projects use the first-sync slots.
	results := svc.RunOnce(ctx, []string{"nsgo-dev"})
	if len(results) != 7 {
		t.Fatalf("second tick results = %d, want 7", len(results))
	}
	if results[0].ProjectFullName != "nsgo-dev/r01" || results[1].ProjectFullName != "nsgo-dev/r02" {
		t.Errorf("second tick round robin = %s, %s, want nsgo-dev/r01, nsgo-dev/r02", results[0].ProjectFullName, results[1].ProjectFullName)
	}
	if got := st.syncedCount(); got != 12 {
		t.Errorf("synced after second tick = %d, want 12", got)
	}

	repoCalls := gh.repoCalls
	if got := len(svc.RunOnce(ctx, []string{"nsgo-dev"})); got != 2 {
		t.Errorf("steady tick results = %d, want ProjectsPerTick 2", got)
	}
	if gh.repoCalls != repoCalls {
		t.Errorf("steady tick repo calls = %d, want %d", gh.repoCalls, repoCalls)
	}
}

func TestRunOnceFirstSyncSkipsJobSampling(t *testing.T) {
	gh := orgFake(1)
	gh.pages = map[int64][][]github.RunPayload{42: {{makeRun(1, "failure", baseTime)}}}
	st := newMemStore()
	svc := ingest.New(gh, st, ingest.Options{
		ProjectsPerTick: 1, Now: func() time.Time { return baseTime }, Logf: quietLog,
	})
	ctx := context.Background()

	svc.RunOnce(ctx, []string{"nsgo-dev"})
	if gh.jobRequests != 0 {
		t.Errorf("first sync job requests = %d, want 0", gh.jobRequests)
	}
	if st.projectByName(t, "nsgo-dev/r01").LastSyncedAt == nil {
		t.Fatalf("first sync did not mark the project synced")
	}

	svc.RunOnce(ctx, []string{"nsgo-dev"})
	if gh.jobRequests == 0 {
		t.Errorf("second sync sampled no jobs")
	}
}

func TestRunOnceKeepsRateLimitedFirstSyncQueued(t *testing.T) {
	gh := orgFake(2)
	gh.failWFList = &github.APIError{Status: 403, Message: "API rate limit exceeded", RateLimited: true}
	st := newMemStore()
	svc := ingest.New(gh, st, ingest.Options{
		ProjectsPerTick: 1, Now: func() time.Time { return baseTime }, Logf: quietLog,
	})
	ctx := context.Background()

	for _, result := range svc.RunOnce(ctx, []string{"nsgo-dev"}) {
		if result.Status != "failed" {
			t.Errorf("rate-limited result = %+v, want failed", result)
		}
	}
	if got := st.syncedCount(); got != 0 {
		t.Fatalf("synced after rate-limited tick = %d, want 0", got)
	}

	gh.failWFList = errors.New("boom")
	svc.RunOnce(ctx, []string{"nsgo-dev"})
	if got := st.syncedCount(); got != 2 {
		t.Errorf("synced after failed tick = %d, want 2", got)
	}
}
