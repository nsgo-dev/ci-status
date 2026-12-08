package api

import (
	"testing"
	"time"

	"github.com/laotree/ci-status/internal/model"
)

var gameTestNow = time.Date(2026, 12, 8, 12, 0, 0, 0, gameJST)

func gameTestProjects() map[int64]model.Project {
	return map[int64]model.Project{1: {ID: 1, OrgLogin: "nsgo-dev", FullName: "nsgo-dev/nsgo", DefaultBranch: "main"}}
}

func gameTestRun(run, workflow int64, name, branch, conclusion string, seconds int64, at time.Time) model.MetricRow {
	return model.MetricRow{RunID: run, ProjectID: 1, WorkflowID: workflow, Workflow: name, Branch: branch,
		Conclusion: conclusion, Status: "completed", DurationSec: seconds, CreatedAt: at}
}

func TestGameLevelFormulas(t *testing.T) {
	for ok, want := range map[int]int{0: 1, 11: 1, 12: 2, 60: 6, 120: 6} {
		if got := gameLevel(ok); got != want {
			t.Errorf("gameLevel(%d) = %d, want %d", ok, got, want)
		}
	}
	for xp, want := range map[int]int{0: 1, 2159: 6, 2160: 7, 2678: 7} {
		if got := orgLevel(xp); got != want {
			t.Errorf("orgLevel(%d) = %d, want %d", xp, got, want)
		}
	}
}

func TestGameXPStreakFixAndLevelUp(t *testing.T) {
	var rows []model.MetricRow
	for i := int64(1); i <= 12; i++ {
		rows = append(rows, gameTestRun(i, 10, "Test", "main", "success", 100, gameTestNow.Add(-time.Duration(21-i)*time.Hour)))
	}
	rows = append(rows, gameTestRun(100, 10, "Test", "feat", "failure", 100, gameTestNow.Add(-5*time.Hour)))
	rows = append(rows, gameTestRun(101, 10, "Test", "main", "success", 100, gameTestNow.Add(-4*time.Hour)))
	ledger := playGame(gameTestNow, gameTestProjects(), rows)

	if got := ledger.facts[gameRunKey{project: 1, run: 1}].xp; got != 13 {
		t.Errorf("first success xp = %d, want 13", got)
	}
	twelfth := ledger.facts[gameRunKey{project: 1, run: 12}]
	if twelfth.xp != 22 || twelfth.levelUp != 2 || twelfth.combo != 12 {
		t.Errorf("twelfth success = %+v", twelfth)
	}
	fix := ledger.facts[gameRunKey{project: 1, run: 101}]
	if !fix.fix || fix.xp != 12+1+40 {
		t.Errorf("fix success = %+v", fix)
	}
	if ledger.boss != nil {
		t.Errorf("failure on a branch other than main created a boss: %+v", ledger.boss)
	}
}

func TestGameBossLifecycle(t *testing.T) {
	rows := []model.MetricRow{
		gameTestRun(1, 10, "Test", "main", "failure", 600, gameTestNow.Add(-3*time.Hour)),
		gameTestRun(2, 11, "Check", "main", "success", 200, gameTestNow.Add(-2*time.Hour)),
		gameTestRun(3, 10, "Test", "main", "success", 500, gameTestNow.Add(-time.Hour)),
	}
	ledger := playGame(gameTestNow, gameTestProjects(), rows)

	if ledger.boss != nil {
		t.Errorf("boss still alive: %+v", ledger.boss)
	}
	if ledger.kills != 1 || ledger.lastKill.IsZero() {
		t.Errorf("kills = %d, lastKill = %v", ledger.kills, ledger.lastKill)
	}
	if fact := ledger.facts[gameRunKey{project: 1, run: 3}]; !fact.bossKill || fact.xp != 14+40+60 {
		t.Errorf("boss kill fact = %+v", fact)
	}
	if fact := ledger.facts[gameRunKey{project: 1, run: 2}]; fact.bossKill {
		t.Errorf("another workflow ended the boss: %+v", fact)
	}
}

func TestGameBossHPFollowsFix(t *testing.T) {
	rows := []model.MetricRow{gameTestRun(1, 10, "CI", "main", "failure", 600, gameTestNow.Add(-time.Hour))}
	ledger := playGame(gameTestNow, gameTestProjects(), rows)
	if boss := ledger.bossView(nil); boss == nil || boss.HP != 100 || boss.Name != "构建虫" || boss.FixRun != 0 {
		t.Errorf("idle boss = %+v", boss)
	}
	starts := map[gameFlowKey]gameEvent{{project: 1, workflow: 10}: {RunNumber: 9, Progress: 0.5}}
	if boss := ledger.bossView(starts); boss == nil || boss.HP != 53 || boss.FixRun != 9 {
		t.Errorf("boss under fix = %+v", boss)
	}
}

func TestGameComboAndCoins(t *testing.T) {
	var rows []model.MetricRow
	want := 0
	for i := int64(1); i <= 31; i++ {
		rows = append(rows, gameTestRun(i, 10, "Test", "main", "success", 100, gameTestNow.Add(-time.Duration(40-i)*time.Hour)))
		combo := int(i)
		if combo > 30 {
			combo = 30
		}
		want += 3 + combo/3
	}
	rows = append(rows, gameTestRun(40, 10, "Test", "main", "failure", 100, gameTestNow.Add(-time.Hour)))
	ledger := playGame(gameTestNow, gameTestProjects(), rows)

	if ledger.coins != want {
		t.Errorf("coins = %d, want %d", ledger.coins, want)
	}
	if ledger.bestCombo != 31 || ledger.combo != 0 {
		t.Errorf("combo = %d, best = %d", ledger.combo, ledger.bestCombo)
	}
	if fact := ledger.facts[gameRunKey{project: 1, run: 40}]; fact.brokenCombo != 31 {
		t.Errorf("broken combo = %d", fact.brokenCombo)
	}
}

func TestGameRecordAfterFirstBuild(t *testing.T) {
	rows := []model.MetricRow{
		gameTestRun(1, 10, "CI", "main", "success", 300, gameTestNow.Add(-3*time.Hour)),
		gameTestRun(2, 10, "CI", "main", "success", 250, gameTestNow.Add(-2*time.Hour)),
		gameTestRun(3, 10, "CI", "main", "success", 260, gameTestNow.Add(-time.Hour)),
	}
	ledger := playGame(gameTestNow, gameTestProjects(), rows)
	if ledger.facts[gameRunKey{project: 1, run: 1}].record {
		t.Error("first build counted as a record")
	}
	if !ledger.facts[gameRunKey{project: 1, run: 2}].record {
		t.Error("faster build did not count as a record")
	}
	if ledger.facts[gameRunKey{project: 1, run: 3}].record {
		t.Error("slower build counted as a record")
	}
	if ledger.bestCI != 250 {
		t.Errorf("best CI = %d", ledger.bestCI)
	}
}

func TestGameProgressUsesWorkflowAverage(t *testing.T) {
	rows := []model.MetricRow{gameTestRun(1, 10, "Test", "main", "success", 400, gameTestNow.Add(-time.Hour))}
	ledger := playGame(gameTestNow, gameTestProjects(), rows)
	key := gameFlowKey{project: 1, workflow: 10}
	if got := ledger.progressOf(key, gameTestNow.Add(-100*time.Second)); got != 0.25 {
		t.Errorf("progress = %v, want 0.25", got)
	}
	if got := ledger.progressOf(gameFlowKey{project: 1, workflow: 99}, gameTestNow); got != -1 {
		t.Errorf("unknown workflow progress = %v, want -1", got)
	}
}

func TestBugNamesFollowTheDesign(t *testing.T) {
	cases := map[string]string{
		"Admin browser smoke": "超时虫",
		"Chrome":              "扩展虫",
		"Agent Eval":          "幻觉虫",
		"Test":                "Flaky 虫",
		"CI":                  "构建虫",
		"docs":                "Bug 虫",
	}
	for workflow, want := range cases {
		if got := bugName(workflow); got != want {
			t.Errorf("bugName(%q) = %q, want %q", workflow, got, want)
		}
	}
}

func TestHeatBucketsUseJapanTime(t *testing.T) {
	rows := []model.MetricRow{
		{ProjectID: 1, RunID: 1, CreatedAt: time.Date(2026, 12, 2, 0, 10, 0, 0, gameJST)},
		{ProjectID: 1, RunID: 2, CreatedAt: time.Date(2026, 12, 8, 0, 30, 0, 0, gameJST)},
		{ProjectID: 1, RunID: 3, CreatedAt: time.Date(2026, 12, 1, 23, 30, 0, 0, gameJST)},
	}
	heat := buildHeat(gameTestNow, rows)
	if heat[0][0] != 1 || heat[6][0] != 1 {
		t.Errorf("heat = %v", heat)
	}
	total := 0
	for _, day := range heat {
		for _, count := range day {
			total += count
		}
	}
	if total != 2 {
		t.Errorf("total = %d, want 2 (the run before the window is excluded)", total)
	}
}
