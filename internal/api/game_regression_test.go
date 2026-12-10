package api

import (
	"fmt"
	"testing"
	"time"

	"github.com/nsgo-dev/ci-status/internal/model"
)

func gameRegressionProjects(names ...string) []model.Project {
	projects := make([]model.Project, 0, len(names))
	for i, name := range names {
		projects = append(projects, model.Project{ID: int64(i + 1), OrgLogin: "o", FullName: "o/" + name, DefaultBranch: "main"})
	}
	return projects
}

func gameProjectMap(projects []model.Project) map[int64]model.Project {
	out := map[int64]model.Project{}
	for _, project := range projects {
		out[project.ID] = project
	}
	return out
}

func gameRow(project, run, workflow int64, name, branch, conclusion string, at time.Time) model.MetricRow {
	return model.MetricRow{RunID: run, ProjectID: project, WorkflowID: workflow, Workflow: name, Branch: branch,
		Conclusion: conclusion, Status: "completed", DurationSec: 60, CreatedAt: at}
}

func gameActive(project, run, workflow int64, repo, name, branch string, number int64, at time.Time) model.RunRow {
	return model.RunRow{RunID: run, ProjectID: project, WorkflowID: workflow, Project: repo, Workflow: name,
		Branch: branch, Status: "in_progress", CreatedAt: at, RunNumber: number}
}

func findGameRepo(game observatoryGame, name string) *gameRepo {
	for i := range game.Repos {
		if game.Repos[i].Name == name {
			return &game.Repos[i]
		}
	}
	return nil
}

// B15: another outstanding default-branch failure keeps a boss alive after one is fixed.
func TestGameBossRederivedAfterKill(t *testing.T) {
	projects := gameRegressionProjects("a", "b")
	rows := []model.MetricRow{
		gameRow(1, 1, 10, "CI", "main", "failure", gameTestNow.Add(-3*time.Hour)),
		gameRow(2, 2, 20, "Test", "main", "failure", gameTestNow.Add(-2*time.Hour)),
		gameRow(1, 3, 10, "CI", "main", "success", gameTestNow.Add(-time.Hour)),
	}
	game := buildGame(gameTestNow, 7, "o", projects, rows, nil, nil)
	if game.Boss == nil || game.Boss.Repo != "b" || game.Boss.Workflow != "Test" {
		t.Fatalf("boss = %+v, want o/b Test", game.Boss)
	}
	if game.PeaceSince != nil {
		t.Errorf("peace since %v while main of o/b is red", *game.PeaceSince)
	}
	if repo := findGameRepo(game, "b"); repo == nil || !repo.Boss {
		t.Errorf("repo b = %+v, want boss", repo)
	}
}

// B16: a green run on another branch does not kill a default-branch boss.
func TestGameBossSurvivesFeatureBranchSuccess(t *testing.T) {
	projects := gameRegressionProjects("a")
	for _, branch := range []string{"feature-x", "dependabot/foo"} {
		rows := []model.MetricRow{
			gameRow(1, 1, 10, "CI", "main", "failure", gameTestNow.Add(-3*time.Hour)),
			gameRow(1, 2, 10, "CI", branch, "success", gameTestNow.Add(-2*time.Hour)),
		}
		ledger := playGame(gameTestNow, gameProjectMap(projects), rows)
		if ledger.boss == nil || ledger.kills != 0 || ledger.quests()[3].Current != 0 {
			t.Errorf("%s: boss = %+v, kills = %d", branch, ledger.boss, ledger.kills)
		}
		if fact := ledger.facts[gameRunKey{project: 1, run: 2}]; fact.bossKill {
			t.Errorf("%s: branch run killed the boss: %+v", branch, fact)
		}
	}

	rows := []model.MetricRow{gameRow(1, 1, 10, "CI", "main", "failure", gameTestNow.Add(-time.Hour))}
	active := []model.RunRow{gameActive(1, 5, 10, "o/a", "CI", "feature-x", 7, gameTestNow.Add(-time.Minute))}
	game := buildGame(gameTestNow, 7, "o", projects, rows, active, nil)
	if game.Boss == nil || game.Boss.FixRun != 0 || game.Boss.HP != 100 {
		t.Errorf("boss with only a branch run = %+v, want full HP and no fix run", game.Boss)
	}
	active = append(active, gameActive(1, 6, 10, "o/a", "CI", "main", 8, gameTestNow.Add(-time.Minute)))
	game = buildGame(gameTestNow, 7, "o", projects, rows, active, nil)
	if game.Boss == nil || game.Boss.FixRun != 8 {
		t.Errorf("boss with a main run = %+v, want fix run 8", game.Boss)
	}
}

// B17: runs are replayed in completion order, not creation order.
func TestGameReplaysInCompletionOrder(t *testing.T) {
	projects := gameRegressionProjects("a")
	base := time.Date(2026, 12, 8, 9, 0, 0, 0, gameJST)
	failAt := base.Add(time.Hour)
	okAt := base.Add(15 * time.Minute)
	first := gameRow(1, 1, 10, "CI", "main", "failure", base)
	first.CompletedAt = &failAt
	second := gameRow(1, 2, 10, "CI", "main", "success", base.Add(10*time.Minute))
	second.CompletedAt = &okAt
	rows := []model.MetricRow{first, second}

	// Run 2 succeeds before run 1 fails, so it earns no fix or kill; run 2 is the newer commit, so its success has already fixed run 1's late failure and no boss is raised.
	ledger := playGame(gameTestNow, gameProjectMap(projects), rows)
	if ledger.boss != nil || ledger.kills != 0 || !ledger.lastKill.IsZero() {
		t.Errorf("boss = %+v, kills = %d, lastKill = %v", ledger.boss, ledger.kills, ledger.lastKill)
	}
	if fact := ledger.facts[gameRunKey{project: 1, run: 2}]; fact.fix || fact.bossKill {
		t.Errorf("earlier success got fix or kill credit: %+v", fact)
	}
	if got := ledger.repoStatus(1, 0); got != "success" {
		t.Errorf("repo status = %q, want success from the newer commit", got)
	}
	if rows[0].RunID != 1 {
		t.Error("playGame reordered the caller's rows")
	}
}

// B18: the boss repository stays in the repo list even when it fell outside the window.
func TestGameKeepsBossRepoOutsideWindow(t *testing.T) {
	projects := gameRegressionProjects("a", "b")
	rows := []model.MetricRow{
		gameRow(1, 1, 10, "CI", "main", "failure", gameTestNow.Add(-3*24*time.Hour)),
		gameRow(2, 2, 10, "CI", "main", "success", gameTestNow.Add(-2*time.Hour)),
	}
	game := buildGame(gameTestNow, 1, "o", projects, rows, nil, nil)
	if game.Boss == nil || game.Boss.Repo != "a" {
		t.Fatalf("boss = %+v, want o/a", game.Boss)
	}
	if repo := findGameRepo(game, "a"); repo == nil || !repo.Boss {
		t.Errorf("boss repository missing from repos: %+v", game.Repos)
	}
}

// B56: a cancelled run does not erase the failure before it.
func TestGameCancelledRunKeepsFailure(t *testing.T) {
	projects := gameProjectMap(gameRegressionProjects("a"))
	rows := []model.MetricRow{
		gameRow(1, 1, 10, "CI", "main", "failure", gameTestNow.Add(-3*time.Hour)),
		gameRow(1, 2, 10, "CI", "main", "cancelled", gameTestNow.Add(-2*time.Hour)),
	}
	ledger := playGame(gameTestNow, projects, rows)
	if got := ledger.repoStatus(1, 0); got != "failure" {
		t.Errorf("status after cancel = %q, want failure", got)
	}
	rows = append(rows, gameRow(1, 3, 10, "CI", "main", "success", gameTestNow.Add(-time.Hour)))
	ledger = playGame(gameTestNow, projects, rows)
	if fact := ledger.facts[gameRunKey{project: 1, run: 3}]; !fact.fix {
		t.Errorf("success after fail+cancel is not a fix: %+v", fact)
	}
	if ledger.quests()[1].Current != 1 {
		t.Errorf("fix quest = %d, want 1", ledger.quests()[1].Current)
	}
}

// B57: the per-repo rate ignores cancelled and skipped runs.
func TestGameRepoRateIgnoresOtherConclusions(t *testing.T) {
	projects := gameRegressionProjects("a", "k")
	var rows []model.MetricRow
	for i := int64(1); i <= 14; i++ {
		conclusion := "cancelled"
		if i <= 2 {
			conclusion = "success"
		}
		rows = append(rows, gameRow(1, i, 10, "CI", "main", conclusion, gameTestNow.Add(-time.Duration(30-i)*time.Hour)))
		rows = append(rows, gameRow(2, 100+i, 10, "CI", "main", "skipped", gameTestNow.Add(-time.Duration(30-i)*time.Hour)))
	}
	game := buildGame(gameTestNow, 7, "o", projects, rows, nil, nil)
	if repo := findGameRepo(game, "a"); repo == nil || repo.Rate != 1 {
		t.Errorf("repo a = %+v, want rate 1", repo)
	}
	if repo := findGameRepo(game, "k"); repo == nil || repo.Rate != 0 || len(repo.History) != 14 {
		t.Errorf("repo k = %+v, want rate 0 with 14 history entries", repo)
	}
}

// B59: the eight-repo cap keeps repositories that are building right now.
func TestGameCapKeepsRunningRepo(t *testing.T) {
	names := make([]string, 0, 10)
	for i := 1; i <= 10; i++ {
		names = append(names, fmt.Sprintf("repo%02d", i))
	}
	projects := gameRegressionProjects(names...)
	var rows []model.MetricRow
	for i := int64(1); i <= 9; i++ {
		rows = append(rows, gameRow(i, i, 10, "CI", "main", "success", gameTestNow.Add(-time.Duration(i)*time.Hour)))
	}
	rows = append(rows, gameRow(10, 10, 10, "CI", "main", "success", gameTestNow.Add(-3*24*time.Hour)))
	active := []model.RunRow{
		gameActive(10, 20, 10, "o/repo10", "CI", "main", 1, gameTestNow.Add(-time.Minute)),
		gameActive(10, 21, 11, "o/repo10", "Test", "main", 1, gameTestNow.Add(-time.Minute)),
	}
	game := buildGame(gameTestNow, 7, "o", projects, rows, active, nil)
	if len(game.Repos) != gameRepoLimit {
		t.Fatalf("repos = %d", len(game.Repos))
	}
	if repo := findGameRepo(game, "repo10"); repo == nil || repo.Running != 2 {
		t.Errorf("running repository was cut: %+v", game.Repos)
	}
}

// B84: the boss is the latest outstanding default-branch failure, and stale ones expire.
func TestGameBossIsLatestAndExpires(t *testing.T) {
	projects := gameRegressionProjects("a", "b")
	rows := []model.MetricRow{
		gameRow(1, 1, 10, "Release", "main", "failure", gameTestNow.Add(-20*24*time.Hour)),
		gameRow(2, 2, 10, "CI", "main", "failure", gameTestNow.Add(-time.Hour)),
	}
	game := buildGame(gameTestNow, 7, "o", projects, rows, nil, nil)
	if game.Boss == nil || game.Boss.Repo != "b" || game.Boss.Workflow != "CI" {
		t.Errorf("boss = %+v, want o/b CI", game.Boss)
	}

	rows = []model.MetricRow{
		gameRow(1, 1, 10, "CI", "main", "failure", gameTestNow.Add(-3*time.Hour)),
		gameRow(2, 2, 10, "CI", "main", "failure", gameTestNow.Add(-time.Hour)),
	}
	game = buildGame(gameTestNow, 7, "o", projects, rows, nil, nil)
	if game.Boss == nil || game.Boss.Repo != "b" {
		t.Errorf("boss = %+v, want the latest failure o/b", game.Boss)
	}

	rows = []model.MetricRow{gameRow(1, 1, 10, "Release", "main", "failure", gameTestNow.Add(-20*24*time.Hour))}
	game = buildGame(gameTestNow, 7, "o", projects, rows, nil, nil)
	if game.Boss != nil || game.PeaceSince == nil {
		t.Errorf("stale failure is still the boss: %+v", game.Boss)
	}
}

// B85: running and failing workflows survive the six-workflow cut.
func TestGameWorkflowsKeepRunningAndFailing(t *testing.T) {
	projects := gameRegressionProjects("a")
	var rows []model.MetricRow
	for i, name := range []string{"A", "B", "C", "D", "E", "F"} {
		rows = append(rows, gameRow(1, int64(i+1), int64(10+i), name, "main", "success", gameTestNow.Add(-time.Duration(10-i)*time.Hour)))
	}
	rows = append(rows, gameRow(1, 50, 50, "Y", "main", "failure", gameTestNow.Add(-30*time.Minute)))
	active := []model.RunRow{gameActive(1, 60, 60, "o/a", "Z", "main", 3, gameTestNow.Add(-time.Minute))}
	game := buildGame(gameTestNow, 7, "o", projects, rows, active, nil)
	repo := findGameRepo(game, "a")
	if repo == nil {
		t.Fatal("repo a missing")
	}
	states := map[string]string{}
	for _, flow := range repo.Workflows {
		states[flow.Name] = flow.State
	}
	if len(repo.Workflows) != gameRepoFlows || states["Z"] != "running" || states["Y"] != "failure" {
		t.Errorf("workflows = %+v", repo.Workflows)
	}
}

// B96: quest rewards from earlier days stay in the coin total after midnight.
func TestGameCoinsKeepEarlierQuestRewards(t *testing.T) {
	projects := gameRegressionProjects("a")
	yesterday := time.Date(2026, 12, 7, 10, 0, 0, 0, gameJST)
	var rows []model.MetricRow
	for i := int64(1); i <= 40; i++ {
		rows = append(rows, gameRow(1, i, 10, "Test", "main", "success", yesterday.Add(time.Duration(i)*time.Minute)))
	}
	ledger := playGame(gameTestNow, gameProjectMap(projects), rows)
	game := buildGame(gameTestNow, 7, "o", projects, rows, nil, nil)
	if want := ledger.coins + 50; game.Coins != want {
		t.Errorf("coins = %d, want %d (yesterday's quest reward kept)", game.Coins, want)
	}
	if game.Quests[0].Current != 0 || game.Quests[0].Done {
		t.Errorf("today's quest = %+v", game.Quests[0])
	}
}

// B44: the boss carries the default branch it sits on, which is not always main.
func TestGameBossCarriesItsBranch(t *testing.T) {
	projects := gameRegressionProjects("a")
	projects[0].DefaultBranch = "master"
	rows := []model.MetricRow{gameRow(1, 1, 10, "CI", "master", "failure", gameTestNow.Add(-time.Hour))}
	game := buildGame(gameTestNow, 7, "o", projects, rows, nil, nil)
	if game.Boss == nil || game.Boss.Branch != "master" {
		t.Fatalf("boss = %+v, want it on master", game.Boss)
	}
}
