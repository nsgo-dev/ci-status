// Package ingest pulls GitHub Actions runs into the store.
package ingest

import (
	"context"
	"errors"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/laotree/ci-status/internal/github"
	"github.com/laotree/ci-status/internal/metrics"
	"github.com/laotree/ci-status/internal/model"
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
	UpsertRun(ctx context.Context, projectID int64, rawRun, rawJobs []byte, m model.Metric) (bool, error)
	UpdateProjectSync(ctx context.Context, projectID, watermark int64, syncedAt time.Time) error
	SaveETag(ctx context.Context, projectID int64, etag string) error
	StartSyncRun(ctx context.Context, projectID *int64, kind string) (int64, error)
	FinishSyncRun(ctx context.Context, id int64, result model.SyncResult) error
}

// Options configures one service instance.
type Options struct {
	MaxPages        int
	ProjectTimeout  time.Duration
	ProjectsPerTick int
	JobsPerSync     int
	Now             func() time.Time
	Logf            func(format string, args ...any)
}

// Service coordinates discovery and run ingestion.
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
	if opt.JobsPerSync <= 0 {
		opt.JobsPerSync = 20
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
	syncID, err := s.st.StartSyncRun(ctx, nil, "discovery")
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

	projects, err := s.st.ListProjectsForSync(ctx, s.opt.ProjectsPerTick)
	if err != nil {
		s.opt.Logf("list projects: %v", err)
		return nil
	}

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
			result, err := s.SyncProject(ctx, project, s.opt.MaxPages)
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

// SyncProject pulls pages of runs for one project until the watermark, an
// empty page, or the page budget.
func (s *Service) SyncProject(ctx context.Context, project model.Project, maxPages int) (model.SyncResult, error) {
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

	owner, repo, ok := splitFullName(project.FullName)
	if !ok {
		err := errors.New("invalid project name")
		result.Status = "failed"
		result.Error = err.Error()
		return result, err
	}

	runCtx, cancel := context.WithTimeout(ctx, s.opt.ProjectTimeout)
	defer cancel()

	syncID, err := s.st.StartSyncRun(runCtx, &project.ID, "runs")
	if err != nil {
		result.Status = "failed"
		result.Error = err.Error()
		return result, err
	}
	defer func() {
		// Telemetry must close even when the sync context ends.
		finishCtx, cancelFinish := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancelFinish()
		if err := s.st.FinishSyncRun(finishCtx, syncID, result); err != nil {
			s.opt.Logf("finish sync telemetry %d: %v", syncID, err)
		}
	}()

	watermark := project.WatermarkRunID
	pageOneMax := int64(0)
	jobsBudget := s.opt.JobsPerSync

	var syncErr error
syncLoop:
	for page := 1; page <= maxPages; page++ {
		etag := ""
		if page == 1 {
			etag = project.RunsETag
		}
		pageData, err := s.gh.ListRuns(runCtx, owner, repo, github.ListRunsOptions{Page: page, ETag: etag})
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
			if err := s.st.SaveETag(runCtx, project.ID, pageData.ETag); err != nil {
				s.opt.Logf("save etag for %s: %v", project.FullName, err)
			}
		}

		pageMaxID := int64(0)
		for _, run := range pageData.Runs {
			if run.ID > pageMaxID {
				pageMaxID = run.ID
			}
			metric, rawJobs, err := s.buildMetric(runCtx, owner, repo, run, &jobsBudget)
			if err != nil {
				// Jobs are auxiliary; keep the run metric.
				s.opt.Logf("jobs for %s#%d: %v", project.FullName, run.ID, err)
			}
			inserted, err := s.st.UpsertRun(runCtx, project.ID, run.Raw, rawJobs, metric)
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

	// Persist progress even when the sync fails, so the next attempt does not
	// re-fetch pages that are already stored. The watermark is the newest run
	// seen, so later syncs stop as soon as a page is entirely older.
	persistWatermark := watermark
	if pageOneMax > persistWatermark {
		persistWatermark = pageOneMax
	}
	finishCtx, cancelFinish := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancelFinish()
	if err := s.st.UpdateProjectSync(finishCtx, project.ID, persistWatermark, s.opt.Now()); err != nil {
		s.opt.Logf("update project %d: %v", project.ID, err)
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

func (s *Service) buildMetric(ctx context.Context, owner, repo string, run github.RunPayload, jobsBudget *int) (model.Metric, []byte, error) {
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
		RunID:       run.ID,
		Workflow:    run.Name,
		Event:       run.Event,
		Branch:      run.HeadBranch,
		Status:      run.Status,
		Conclusion:  conclusion,
		CreatedAt:   run.CreatedAt,
		StartedAt:   started,
		CompletedAt: completed,
		DurationSec: duration,
		HTMLURL:     run.HTMLURL,
	}
	if len(run.PullRequests) > 0 {
		number := run.PullRequests[0].Number
		metric.PRNumber = &number
	}

	var rawJobs []byte
	if metrics.IsFailure(conclusion) && *jobsBudget > 0 {
		*jobsBudget--
		jobs, err := s.gh.ListJobs(ctx, owner, repo, run.ID)
		if err != nil {
			return metric, nil, err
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
	}
	return metric, rawJobs, nil
}

func splitFullName(fullName string) (owner, repo string, ok bool) {
	owner, repo, ok = strings.Cut(fullName, "/")
	if owner == "" || repo == "" {
		return "", "", false
	}
	return owner, repo, true
}
