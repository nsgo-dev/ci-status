// Package ingest pulls GitHub Actions runs into the store, one workflow at a
// time.
package ingest

import (
	"context"
	"errors"
	"log"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/nsgo-dev/ci-status/internal/github"
	"github.com/nsgo-dev/ci-status/internal/metrics"
	"github.com/nsgo-dev/ci-status/internal/model"
)

const (
	runsPerPage       = 100
	globalConcurrency = 2
)

// Store is the write side needed by ingestion.
type Store interface {
	AcquireProjectLock(ctx context.Context, projectID int64) (acquired bool, release func(), err error)
	UpsertOrg(ctx context.Context, login string) (int64, error)
	UpsertProject(ctx context.Context, orgID int64, fullName string, archived bool) (model.Project, error)
	ListProjectsForSync(ctx context.Context, limit int) ([]model.Project, error)
	ListProjectsForTick(ctx context.Context, neverSynced, synced int) ([]model.Project, error)
	SetProjectRepo(ctx context.Context, projectID int64, defaultBranch string, syncedAt time.Time) error
	UpsertWorkflow(ctx context.Context, projectID, workflowID int64, name, workflowPath string, selected bool) error
	ListSelectedWorkflows(ctx context.Context, projectID int64) ([]model.Workflow, error)
	UpsertRun(ctx context.Context, projectID int64, rawRun, rawJobs []byte, m model.Metric) (bool, error)
	JobCandidates(ctx context.Context, projectID, workflowID int64, since time.Time, limit int) ([]int64, error)
	SaveJobs(ctx context.Context, projectID, runID int64, total, failed int, rawJobs []byte, jobs []model.Job) error
	UpdateProjectSync(ctx context.Context, projectID, watermark int64, syncedAt time.Time) error
	UpdateWorkflowSync(ctx context.Context, projectID, workflowID, watermark int64, syncedAt time.Time) error
	SaveWorkflowETag(ctx context.Context, projectID, workflowID int64, etag string) error
	StartSyncRun(ctx context.Context, projectID *int64, kind, workflow string) (int64, error)
	FinishSyncRun(ctx context.Context, id int64, result model.SyncResult) error
}

// Options configures one service instance.
type Options struct {
	MaxPages        int
	ProjectTimeout  time.Duration
	ProjectsPerTick int
	// FirstSyncsPerTick is the number of extra slots per tick for projects that have never been synced; zero means 3*ProjectsPerTick. A first sync in RunOnce fetches runs only, so these slots stay cheap.
	FirstSyncsPerTick int
	JobsPerSync       int
	JobsPerProject    int
	JobTrendDays      int
	WorkflowRefresh   time.Duration
	Now               func() time.Time
	Logf              func(format string, args ...any)
}

// Service coordinates discovery and workflow ingestion.
type Service struct {
	gh  github.Client
	st  Store
	opt Options
}

// New returns a service with defaults for zero option fields.
func New(gh github.Client, st Store, opt Options) *Service {
	if opt.MaxPages <= 0 {
		opt.MaxPages = 3
	}
	if opt.ProjectTimeout <= 0 {
		opt.ProjectTimeout = time.Minute
	}
	if opt.ProjectsPerTick <= 0 {
		opt.ProjectsPerTick = 6
	}
	if opt.FirstSyncsPerTick <= 0 {
		opt.FirstSyncsPerTick = 3 * opt.ProjectsPerTick
	}
	if opt.JobsPerSync <= 0 {
		opt.JobsPerSync = 20
	}
	if opt.JobsPerProject <= 0 {
		opt.JobsPerProject = 6
	}
	if opt.JobTrendDays <= 0 {
		opt.JobTrendDays = 14
	}
	if opt.WorkflowRefresh <= 0 {
		opt.WorkflowRefresh = 24 * time.Hour
	}
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.Logf == nil {
		opt.Logf = log.Printf
	}
	return &Service{gh: gh, st: st, opt: opt}
}

// DiscoverOrg upserts the org and its public repositories.
func (s *Service) DiscoverOrg(ctx context.Context, login string) (int, error) {
	syncID, err := s.st.StartSyncRun(ctx, nil, "discovery", "")
	if err != nil {
		return 0, err
	}
	result := model.SyncResult{Status: "done"}
	defer func() {
		if err := s.st.FinishSyncRun(ctx, syncID, result); err != nil {
			s.opt.Logf("finish discovery telemetry %d: %v", syncID, err)
		}
	}()

	repos, err := s.gh.ListOrgRepos(ctx, login)
	if err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		return 0, err
	}
	result.Pages = (len(repos) + runsPerPage - 1) / runsPerPage
	result.Requests = result.Pages
	result.RunsSeen = len(repos)

	orgID, err := s.st.UpsertOrg(ctx, login)
	if err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		return 0, err
	}
	for _, repo := range repos {
		if _, err := s.st.UpsertProject(ctx, orgID, repo.FullName, repo.Archived); err != nil {
			result.Status = "failed"
			result.Error = err.Error()
			return 0, err
		}
	}
	return len(repos), nil
}

// MaxProjectsPerTick is the most projects one RunOnce call syncs: the regular round robin plus the first-sync slots.
func (s *Service) MaxProjectsPerTick() int {
	return s.opt.ProjectsPerTick + s.opt.FirstSyncsPerTick
}

// RunOnce discovers the given orgs and syncs a bounded set of projects.
func (s *Service) RunOnce(ctx context.Context, orgs []string) []model.SyncResult {
	for _, org := range orgs {
		if strings.TrimSpace(org) == "" {
			continue
		}
		if _, err := s.DiscoverOrg(ctx, org); err != nil {
			s.opt.Logf("discover %s: %v", org, err)
		}
	}

	candidates, err := s.st.ListProjectsForTick(ctx, s.MaxProjectsPerTick(), s.opt.ProjectsPerTick)
	if err != nil {
		s.opt.Logf("list projects: %v", err)
		return nil
	}
	// Already-synced projects keep their ProjectsPerTick round robin; never-synced projects get the first-sync slots plus any round-robin slots left unused.
	var neverSynced, projects []model.Project
	for _, p := range candidates {
		if p.LastSyncedAt == nil {
			neverSynced = append(neverSynced, p)
		} else {
			projects = append(projects, p)
		}
	}
	firstSyncs := min(len(neverSynced), s.MaxProjectsPerTick()-len(projects))
	projects = append(neverSynced[:firstSyncs], projects...)

	results := make([]model.SyncResult, 0, len(projects))
	var mu sync.Mutex
	sem := make(chan struct{}, globalConcurrency)
	var wg sync.WaitGroup
	for _, project := range projects {
		project := project
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			// A first sync fetches runs only, keeping the first-sync burst cheap; later round-robin syncs sample the jobs.
			result, err := s.syncProject(ctx, project, s.opt.MaxPages, project.LastSyncedAt != nil)
			if err != nil {
				s.opt.Logf("sync %s: %v", project.FullName, err)
			}
			mu.Lock()
			results = append(results, result)
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.Slice(results, func(i, j int) bool {
		return results[i].ProjectFullName < results[j].ProjectFullName
	})
	return results
}

// SyncProject refreshes the project's workflows when stale, then syncs each
// selected workflow.
func (s *Service) SyncProject(ctx context.Context, project model.Project, maxPages int) (model.SyncResult, error) {
	return s.syncProject(ctx, project, maxPages, true)
}

func (s *Service) syncProject(ctx context.Context, project model.Project, maxPages int, sampleJobs bool) (model.SyncResult, error) {
	if maxPages <= 0 {
		maxPages = s.opt.MaxPages
	}
	result := model.SyncResult{ProjectFullName: project.FullName, Status: "done"}

	acquired, release, err := s.st.AcquireProjectLock(ctx, project.ID)
	if err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		return result, err
	}
	if !acquired {
		result.Status = "skipped"
		result.Error = "another sync holds the project lock"
		return result, nil
	}
	defer release()

	runCtx, cancel := context.WithTimeout(ctx, s.opt.ProjectTimeout)
	defer cancel()

	if s.workflowsStale(project) {
		if err := s.refreshWorkflows(runCtx, &project); err != nil {
			result.Status = "failed"
			result.Error = err.Error()
			s.touchProject(ctx, project.ID, err)
			return result, err
		}
	}

	workflows, err := s.st.ListSelectedWorkflows(runCtx, project.ID)
	if err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		s.touchProject(ctx, project.ID, err)
		return result, err
	}
	if len(workflows) == 0 {
		result.Status = "no_workflows"
		s.touchProject(ctx, project.ID, nil)
		return result, nil
	}

	jobsBudget, jobsPerWorkflow := s.opt.JobsPerSync, s.opt.JobsPerProject
	if !sampleJobs {
		jobsBudget, jobsPerWorkflow = 0, 0
	}
	var syncErr error
	for _, workflow := range workflows {
		if err := runCtx.Err(); err != nil {
			result.Status = "failed"
			result.Error = err.Error()
			syncErr = err
			break
		}
		jobRunBudget := jobsPerWorkflow
		workflowResult, err := s.syncWorkflow(runCtx, project, workflow, maxPages, &jobsBudget, &jobRunBudget)
		mergeResult(&result, workflowResult)
		if err != nil && syncErr == nil {
			syncErr = err
		}
	}
	s.touchProject(ctx, project.ID, syncErr)
	return result, syncErr
}

func (s *Service) workflowsStale(project model.Project) bool {
	if project.DefaultBranch == "" || project.WorkflowsSyncedAt == nil {
		return true
	}
	return s.opt.Now().Sub(*project.WorkflowsSyncedAt) > s.opt.WorkflowRefresh
}

func (s *Service) refreshWorkflows(ctx context.Context, project *model.Project) error {
	owner, repo, ok := splitFullName(project.FullName)
	if !ok {
		return errors.New("invalid project name")
	}
	syncID, err := s.st.StartSyncRun(ctx, &project.ID, "workflows", "")
	if err != nil {
		return err
	}
	result := model.SyncResult{Status: "done"}
	defer func() {
		if err := s.st.FinishSyncRun(ctx, syncID, result); err != nil {
			s.opt.Logf("finish workflows telemetry %d: %v", syncID, err)
		}
	}()

	repoInfo, err := s.gh.GetRepo(ctx, owner, repo)
	if err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		return err
	}
	result.Requests++
	workflows, err := s.gh.ListWorkflows(ctx, owner, repo)
	if err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		return err
	}
	result.Requests++
	result.RunsSeen = len(workflows)

	selections := SelectWorkflows(workflows)
	for i, workflow := range workflows {
		active := strings.EqualFold(workflow.State, "active")
		if err := s.st.UpsertWorkflow(ctx, project.ID, workflow.ID, workflow.Name,
			workflow.Path, active && selections[i]); err != nil {
			result.Status = "failed"
			result.Error = err.Error()
			return err
		}
	}
	now := s.opt.Now()
	if err := s.st.SetProjectRepo(ctx, project.ID, repoInfo.DefaultBranch, now); err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		return err
	}
	project.DefaultBranch = repoInfo.DefaultBranch
	project.WorkflowsSyncedAt = &now
	return nil
}

// SelectWorkflows marks a workflow as CI by its file path or by a word in
// its name. A project with no match selects none, and the page says so.
func SelectWorkflows(workflows []github.Workflow) []bool {
	selected := make([]bool, len(workflows))
	for i, workflow := range workflows {
		selected[i] = isCIWorkflow(workflow)
	}
	return selected
}

func isCIWorkflow(workflow github.Workflow) bool {
	base := strings.ToLower(path.Base(workflow.Path))
	switch base {
	case "ci.yml", "ci.yaml",
		"test.yml", "test.yaml",
		"tests.yml", "tests.yaml",
		"check.yml", "check.yaml",
		"build.yml", "build.yaml",
		"lint.yml", "lint.yaml":
		return true
	}
	for _, word := range strings.FieldsFunc(strings.ToLower(workflow.Name), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		switch word {
		case "ci", "test", "tests", "check", "build", "lint", "verify":
			return true
		}
	}
	return false
}

func (s *Service) syncWorkflow(ctx context.Context, project model.Project, workflow model.Workflow, maxPages int, jobsBudget, jobRunBudget *int) (model.SyncResult, error) {
	result := model.SyncResult{ProjectFullName: project.FullName, Workflow: workflow.Name, Status: "done"}
	owner, repo, ok := splitFullName(project.FullName)
	if !ok {
		err := errors.New("invalid project name")
		result.Status = "failed"
		result.Error = err.Error()
		return result, err
	}

	syncID, err := s.st.StartSyncRun(ctx, &project.ID, "workflow", workflow.Name)
	if err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		return result, err
	}
	defer func() {
		finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := s.st.FinishSyncRun(finishCtx, syncID, result); err != nil {
			s.opt.Logf("finish sync telemetry %d: %v", syncID, err)
		}
	}()

	watermark := workflow.WatermarkRunID
	pageOneMax := int64(0)
	var syncErr error

syncLoop:
	for page := 1; page <= maxPages; page++ {
		etag := ""
		if page == 1 {
			etag = workflow.RunsETag
		}
		pageData, err := s.gh.ListWorkflowRuns(ctx, owner, repo, workflow.WorkflowID,
			github.ListRunsOptions{Page: page, ETag: etag})
		if err != nil {
			result.Status = "failed"
			result.Error = err.Error()
			syncErr = err
			break syncLoop
		}
		result.Requests++
		if pageData.NotModified {
			result.Status = "not_modified"
			break
		}
		if len(pageData.Runs) == 0 {
			break
		}
		result.Pages++
		if page == 1 && pageData.ETag != "" {
			if err := s.st.SaveWorkflowETag(ctx, project.ID, workflow.WorkflowID, pageData.ETag); err != nil {
				s.opt.Logf("save etag for %s %s: %v", project.FullName, workflow.Name, err)
			}
		}

		pageMaxID := int64(0)
		for _, run := range pageData.Runs {
			if run.ID > pageMaxID {
				pageMaxID = run.ID
			}
			metric, rawJobs, runJobs, err := s.buildMetric(ctx, owner, repo, run, jobsBudget)
			if err != nil {
				// Jobs are auxiliary; keep the run metric.
				s.opt.Logf("jobs for %s %s#%d: %v", project.FullName, workflow.Name, run.ID, err)
			}
			metric.WorkflowID = workflow.WorkflowID
			metric.WorkflowPath = workflow.Path
			inserted, err := s.st.UpsertRun(ctx, project.ID, run.Raw, rawJobs, metric)
			if err != nil {
				result.Status = "failed"
				result.Error = err.Error()
				syncErr = err
				break syncLoop
			}
			result.RunsSeen++
			if inserted {
				result.RunsInserted++
			} else {
				result.RunsUpdated++
			}
			if len(runJobs) > 0 {
				for i := range runJobs {
					runJobs[i].WorkflowID = workflow.WorkflowID
				}
				failedJobs := 0
				for _, job := range runJobs {
					if metrics.IsFailure(job.Conclusion) {
						failedJobs++
					}
				}
				if err := s.st.SaveJobs(ctx, project.ID, run.ID, len(runJobs), failedJobs, rawJobs, runJobs); err != nil {
					s.opt.Logf("save jobs for %s %s#%d: %v", project.FullName, workflow.Name, run.ID, err)
				}
			}
		}
		if page == 1 && pageMaxID > pageOneMax {
			pageOneMax = pageMaxID
		}

		if len(pageData.Runs) < runsPerPage {
			break
		}
		if watermark > 0 && pageMaxID <= watermark {
			break
		}
		if page == maxPages {
			result.Status = "budget_exceeded"
		}
	}

	s.fetchJobs(ctx, project, workflow, jobRunBudget, &result)

	persistWatermark := watermark
	if pageOneMax > persistWatermark {
		persistWatermark = pageOneMax
	}
	finishCtx, cancelFinish := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancelFinish()
	if err := s.st.UpdateWorkflowSync(finishCtx, project.ID, workflow.WorkflowID, persistWatermark, s.opt.Now()); err != nil {
		s.opt.Logf("update workflow %s %s: %v", project.FullName, workflow.Name, err)
		if result.Status == "done" {
			result.Status = "failed"
			result.Error = err.Error()
		}
		if syncErr == nil {
			syncErr = err
		}
	}
	return result, syncErr
}

func (s *Service) fetchJobs(ctx context.Context, project model.Project, workflow model.Workflow, budget *int, result *model.SyncResult) {
	owner, repo, ok := splitFullName(project.FullName)
	if !ok {
		return
	}
	remaining := *budget
	if remaining <= 0 {
		return
	}
	since := s.opt.Now().Add(-time.Duration(s.opt.JobTrendDays) * 24 * time.Hour)
	candidates, err := s.st.JobCandidates(ctx, project.ID, workflow.WorkflowID, since, remaining)
	if err != nil {
		s.opt.Logf("job candidates for %s %s: %v", project.FullName, workflow.Name, err)
		return
	}
	for _, runID := range candidates {
		if remaining <= 0 || ctx.Err() != nil {
			break
		}
		jobs, err := s.gh.ListJobs(ctx, owner, repo, runID)
		if err != nil {
			s.opt.Logf("jobs for %s %s#%d: %v", project.FullName, workflow.Name, runID, err)
			continue
		}
		result.Requests++
		remaining--
		*budget = remaining
		stored := modelJobs(workflow.WorkflowID, runID, jobs)
		failed := 0
		for _, job := range stored {
			if metrics.IsFailure(job.Conclusion) {
				failed++
			}
		}
		raw, _ := jobs.RawJSON()
		total := jobs.TotalCount
		if total == 0 {
			total = len(stored)
		}
		if err := s.st.SaveJobs(ctx, project.ID, runID, total, failed, raw, stored); err != nil {
			s.opt.Logf("save jobs for %s %s#%d: %v", project.FullName, workflow.Name, runID, err)
			continue
		}
	}
}

func (s *Service) buildMetric(ctx context.Context, owner, repo string, run github.RunPayload, jobsBudget *int) (model.Metric, []byte, []model.Job, error) {
	conclusion := ""
	if run.Conclusion != nil {
		conclusion = *run.Conclusion
	}
	started := run.RunStartedAt
	if started == nil {
		created := run.CreatedAt
		started = &created
	}
	var completed *time.Time
	if run.Status == "completed" {
		updated := run.UpdatedAt
		completed = &updated
	}
	var duration int64
	if completed != nil && completed.After(*started) {
		duration = int64(completed.Sub(*started).Seconds())
	}

	metric := model.Metric{
		RunID:        run.ID,
		Workflow:     run.Name,
		DisplayTitle: run.DisplayTitle,
		HeadSHA:      run.HeadSHA,
		Event:        run.Event,
		Branch:       run.HeadBranch,
		Status:       run.Status,
		Conclusion:   conclusion,
		CreatedAt:    run.CreatedAt,
		StartedAt:    started,
		CompletedAt:  completed,
		DurationSec:  duration,
		HTMLURL:      run.HTMLURL,
	}
	if len(run.PullRequests) > 0 {
		number := run.PullRequests[0].Number
		metric.PRNumber = &number
	}

	var rawJobs []byte
	var storedJobs []model.Job
	if metrics.IsFailure(conclusion) && *jobsBudget > 0 {
		*jobsBudget--
		jobs, err := s.gh.ListJobs(ctx, owner, repo, run.ID)
		if err != nil {
			return metric, nil, nil, err
		}
		total := jobs.TotalCount
		failed := 0
		for _, job := range jobs.Jobs {
			if job.Conclusion != nil && *job.Conclusion == "failure" {
				failed++
			}
		}
		metric.JobsTotal = &total
		metric.JobsFailed = &failed
		rawJobs, _ = jobs.RawJSON()
		storedJobs = modelJobs(0, run.ID, jobs)
	}
	return metric, rawJobs, storedJobs, nil
}

func modelJobs(workflowID, runID int64, jobs *github.JobsPage) []model.Job {
	stored := make([]model.Job, 0, len(jobs.Jobs))
	for _, payload := range jobs.Jobs {
		conclusion := ""
		if payload.Conclusion != nil {
			conclusion = *payload.Conclusion
		}
		var duration int64
		if payload.StartedAt != nil && payload.CompletedAt != nil && payload.CompletedAt.After(*payload.StartedAt) {
			duration = int64(payload.CompletedAt.Sub(*payload.StartedAt).Seconds())
		}
		stored = append(stored, model.Job{
			JobID:       payload.ID,
			RunID:       runID,
			WorkflowID:  workflowID,
			Name:        payload.Name,
			Status:      payload.Status,
			Conclusion:  conclusion,
			StartedAt:   payload.StartedAt,
			CompletedAt: payload.CompletedAt,
			DurationSec: duration,
			RunnerName:  payload.RunnerName,
		})
	}
	return stored
}

// touchProject moves the project to the back of the round robin, unless GitHub rate-limited the sync: then the project keeps its place, so a throttled first sync is retried next tick instead of waiting a full round.
func (s *Service) touchProject(ctx context.Context, projectID int64, syncErr error) {
	if github.IsRateLimited(syncErr) {
		return
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := s.st.UpdateProjectSync(finishCtx, projectID, 0, s.opt.Now()); err != nil {
		s.opt.Logf("touch project %d: %v", projectID, err)
	}
}

func mergeResult(dst *model.SyncResult, src model.SyncResult) {
	dst.Pages += src.Pages
	dst.Requests += src.Requests
	dst.RunsSeen += src.RunsSeen
	dst.RunsInserted += src.RunsInserted
	dst.RunsUpdated += src.RunsUpdated
	if src.Error != "" {
		if dst.Error != "" {
			dst.Error += "; "
		}
		dst.Error += src.Workflow + ": " + src.Error
	}
	switch {
	case src.Status == "failed":
		dst.Status = "failed"
	case src.Status == "budget_exceeded" && dst.Status == "done":
		dst.Status = "budget_exceeded"
	}
}

func splitFullName(fullName string) (owner, repo string, ok bool) {
	owner, repo, ok = strings.Cut(fullName, "/")
	if owner == "" || repo == "" {
		return "", "", false
	}
	return owner, repo, true
}
