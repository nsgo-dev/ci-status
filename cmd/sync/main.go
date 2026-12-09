// Command sync runs one ingestion pass for local testing and demos.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/nsgo-dev/ci-status/internal/config"
	"github.com/nsgo-dev/ci-status/internal/github"
	"github.com/nsgo-dev/ci-status/internal/ingest"
	"github.com/nsgo-dev/ci-status/internal/model"
	"github.com/nsgo-dev/ci-status/internal/store"
)

type projectList []string

func (p *projectList) String() string {
	return strings.Join(*p, ",")
}

func (p *projectList) Set(value string) error {
	*p = append(*p, value)
	return nil
}

func main() {
	var projects projectList
	org := flag.String("org", "", "discover this org and sync its projects")
	all := flag.Bool("all", false, "sync every enabled project")
	maxPages := flag.Int("max-pages", 0, "page budget per project; 0 uses the configured default")
	timeout := flag.Duration("timeout", 5*time.Minute, "time budget per project for this run")
	jobs := flag.Int("jobs", 0, "job samples per project this run; 0 uses the configured default")
	migrateOnly := flag.Bool("migrate-only", false, "apply migrations and exit")
	asJSON := flag.Bool("json", false, "print results as JSON")
	flag.Var(&projects, "project", "sync one project, for example owner/repo; repeatable")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}

	ctx := context.Background()
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		log.Fatal(err)
	}
	if *migrateOnly {
		fmt.Println("migrations applied")
		return
	}

	if cfg.GitHubToken == "" {
		log.Fatal("GITHUB_TOKEN is required for sync")
	}
	jobsPerProject := cfg.JobsPerProject
	if *jobs > 0 {
		jobsPerProject = *jobs
	}
	service := ingest.New(github.New(cfg.GitHubToken), db, ingest.Options{
		MaxPages:        cfg.SyncMaxPages,
		ProjectTimeout:  *timeout,
		ProjectsPerTick: cfg.SyncProjectLimit,
		JobsPerProject:  jobsPerProject,
	})

	if *org != "" {
		count, err := service.DiscoverOrg(ctx, *org)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("discovered %d repositories in %s\n", count, *org)
	}

	targets, err := collectTargets(ctx, db, projects, *all, cfg.SyncProjectLimit)
	if err != nil {
		log.Fatal(err)
	}
	if len(targets) == 0 {
		fmt.Println("no projects to sync")
		return
	}

	pageBudget := *maxPages
	if pageBudget <= 0 {
		pageBudget = cfg.SyncMaxPages
	}

	results := make([]model.SyncResult, 0, len(targets))
	for _, project := range targets {
		result, err := service.SyncProject(ctx, project, pageBudget)
		if err != nil {
			log.Printf("sync %s: %v", project.FullName, err)
		}
		results = append(results, result)
	}

	failed := false
	for _, result := range results {
		if result.Status == "failed" {
			failed = true
		}
	}
	if *asJSON {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		_ = encoder.Encode(results)
	} else {
		for _, result := range results {
			fmt.Printf("%-42s status=%-15s pages=%d requests=%d seen=%d inserted=%d updated=%d\n",
				result.ProjectFullName, result.Status, result.Pages, result.Requests,
				result.RunsSeen, result.RunsInserted, result.RunsUpdated)
			if result.Error != "" {
				fmt.Printf("  error: %s\n", result.Error)
			}
		}
	}
	if failed {
		os.Exit(1)
	}
}

func collectTargets(ctx context.Context, db *store.Store, projects projectList, all bool, limit int) ([]model.Project, error) {
	if len(projects) > 0 {
		seen := make(map[int64]bool)
		var targets []model.Project
		for _, fullName := range projects {
			fullName = strings.TrimSpace(fullName)
			owner, _, ok := strings.Cut(fullName, "/")
			if !ok || owner == "" {
				return nil, fmt.Errorf("invalid project %q; want owner/repo", fullName)
			}
			orgID, err := db.UpsertOrg(ctx, owner)
			if err != nil {
				return nil, err
			}
			project, err := db.UpsertProject(ctx, orgID, 0, fullName, false)
			if err != nil {
				return nil, err
			}
			if project.OrgLogin == "" {
				project.OrgLogin = owner
			}
			if !seen[project.ID] {
				seen[project.ID] = true
				targets = append(targets, project)
			}
		}
		sort.Slice(targets, func(i, j int) bool { return targets[i].FullName < targets[j].FullName })
		return targets, nil
	}

	projectLimit := limit
	if all {
		projectLimit = 1000
	}
	return db.ListProjectsForSync(ctx, projectLimit)
}
