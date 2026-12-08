package api

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/laotree/ci-status/internal/metrics"
	"github.com/laotree/ci-status/internal/model"
)

const (
	gameHeatDays  = 7
	gameHeatHours = 24
	gameHistory   = 14
	gameRecent    = 8
	gameEvents    = 10
	gameLevelStep = 12
	gameMaxLevel  = 6
)

var gameAccents = []string{
	"#4493F8", "#AB7DF8", "#F778BA", "#E3B341",
	"#3FB950", "#DB6D28", "#56D4DD", "#8B949E",
}

type gameRun struct {
	Workflow    string    `json:"workflow"`
	Branch      string    `json:"branch"`
	Title       string    `json:"title"`
	Conclusion  string    `json:"conclusion"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	DurationSec int64     `json:"duration_sec"`
	URL         string    `json:"url"`
}

type gameWorkflow struct {
	Name        string `json:"name"`
	State       string `json:"state"`
	DurationSec int64  `json:"duration_sec"`
}

type gameRepo struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	FullName       string         `json:"full_name"`
	Level          int            `json:"level"`
	XP             int            `json:"xp"`
	Streak         int            `json:"streak"`
	OKTotal        int            `json:"ok_total"`
	Rate           float64        `json:"rate"`
	AverageSeconds float64        `json:"average_seconds"`
	Running        int            `json:"running"`
	Boss           bool           `json:"boss"`
	Accent         string         `json:"accent"`
	History        []string       `json:"history"`
	Workflows      []gameWorkflow `json:"workflows"`
	Recent         []gameRun      `json:"recent"`
}

type gameEvent struct {
	Repo        string    `json:"repo"`
	Workflow    string    `json:"workflow"`
	Branch      string    `json:"branch"`
	Title       string    `json:"title"`
	Conclusion  string    `json:"conclusion"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	DurationSec int64     `json:"duration_sec"`
	URL         string    `json:"url"`
}

type gameBoss struct {
	Repo     string    `json:"repo"`
	Workflow string    `json:"workflow"`
	Name     string    `json:"name"`
	Since    time.Time `json:"since"`
	HP       int       `json:"hp"`
}

type gameQuest struct {
	Key     string `json:"key"`
	Title   string `json:"title"`
	Current int    `json:"current"`
	Goal    int    `json:"goal"`
	Reward  int    `json:"reward"`
	Done    bool   `json:"done"`
}

type observatoryGame struct {
	Org           string      `json:"org"`
	Initials      string      `json:"initials"`
	Level         int         `json:"level"`
	XP            int         `json:"xp"`
	Coins         int         `json:"coins"`
	Combo         int         `json:"combo"`
	BestCombo     int         `json:"best_combo"`
	Repos         []gameRepo  `json:"repos"`
	Events        []gameEvent `json:"events"`
	Boss          *gameBoss   `json:"boss,omitempty"`
	Quests        []gameQuest `json:"quests"`
	RunsToday     int         `json:"runs_today"`
	SuccessRate   float64     `json:"success_rate"`
	MedianSeconds int64       `json:"median_seconds"`
	Running       int         `json:"running"`
	Queued        int         `json:"queued"`
	BestBuild     int64       `json:"best_build"`
	Kills         int         `json:"kills"`
	Heat          [][]int     `json:"heat"`
	PeaceSince    *time.Time  `json:"peace_since,omitempty"`
}

type gameAgg struct {
	projectID int64
	fullName  string
	name      string
	runs      int
	success   int
	failure   int
	other     int
	seconds   int64
	durations []int64
	okTotal   int
	streak    int
	history   []string
	running   int
	queued    int
	lastMain  *model.MetricRow
}

func buildGame(now time.Time, days int, projects []model.Project, rows []model.MetricRow,
	recent []model.RunRow) observatoryGame {
	windowStart := now.Add(-time.Duration(days) * 24 * time.Hour)
	projectByID := map[int64]model.Project{}
	for _, project := range projects {
		projectByID[project.ID] = project
	}

	asc := append([]model.MetricRow(nil), rows...)
	sort.Slice(asc, func(i, j int) bool { return asc[i].CreatedAt.Before(asc[j].CreatedAt) })
	desc := reverse(asc)

	aggs := map[int64]*gameAgg{}
	active := map[int64]bool{}
	for _, row := range asc {
		project := projectByID[row.ProjectID]
		agg := aggs[row.ProjectID]
		if agg == nil {
			agg = &gameAgg{projectID: row.ProjectID, fullName: project.FullName, name: shortRepo(project.FullName)}
			aggs[row.ProjectID] = agg
		}
		if row.Status != "completed" {
			// A run left open for days is stale, not live work.
			if row.CreatedAt.Before(now.Add(-2 * time.Hour)) {
				continue
			}
			if row.Status == "queued" || row.Status == "requested" || row.Status == "waiting" || row.Status == "pending" {
				agg.queued++
			} else {
				agg.running++
			}
			continue
		}
		active[row.ProjectID] = true
		agg.runs++
		agg.durations = append(agg.durations, row.DurationSec)
		agg.seconds += row.DurationSec
		switch {
		case metrics.IsSuccess(row.Conclusion):
			agg.success++
			agg.okTotal++
			agg.history = append(agg.history, "success")
		case metrics.IsFailure(row.Conclusion):
			agg.failure++
			agg.history = append(agg.history, "failure")
		default:
			agg.other++
			agg.history = append(agg.history, "other")
		}
		if len(agg.history) > gameHistory {
			agg.history = agg.history[len(agg.history)-gameHistory:]
		}
		if isMainBranch(project, row) {
			copied := row
			agg.lastMain = &copied
		}
	}

	// Current streak counts back from the newest completed run per repository.
	streakDone := map[int64]bool{}
	for _, row := range desc {
		if row.Status != "completed" || streakDone[row.ProjectID] ||
			(!metrics.IsSuccess(row.Conclusion) && !metrics.IsFailure(row.Conclusion)) {
			continue
		}
		streakDone[row.ProjectID] = true
		agg := aggs[row.ProjectID]
		if agg == nil {
			continue
		}
		for _, candidate := range desc {
			if candidate.ProjectID != row.ProjectID || candidate.Status != "completed" {
				continue
			}
			if metrics.IsSuccess(candidate.Conclusion) {
				agg.streak++
				continue
			}
			break
		}
	}

	recentByProject := map[int64][]model.RunRow{}
	for _, run := range recent {
		recentByProject[run.ProjectID] = append(recentByProject[run.ProjectID], run)
	}

	ids := make([]int64, 0, len(aggs))
	for id, agg := range aggs {
		if active[id] || agg.running > 0 || agg.queued > 0 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := aggs[ids[i]], aggs[ids[j]]
		if a.running != b.running {
			return a.running > b.running
		}
		if a.runs != b.runs {
			return a.runs > b.runs
		}
		return a.name < b.name
	})

	repos := make([]gameRepo, 0, len(ids))
	for index, id := range ids {
		agg := aggs[id]
		repo := gameRepo{
			ID:        agg.fullName,
			Name:      agg.name,
			FullName:  agg.fullName,
			Level:     levelOf(agg.okTotal),
			XP:        agg.okTotal * 12,
			Streak:    agg.streak,
			OKTotal:   agg.okTotal,
			Running:   agg.running,
			Accent:    gameAccents[index%len(gameAccents)],
			History:   append([]string{}, agg.history...),
			Boss:      agg.lastMain != nil && metrics.IsFailure(agg.lastMain.Conclusion),
			Recent:    gameRuns(recentByProject[id], gameRecent),
			Workflows: gameWorkflows(agg.projectID, asc, recentByProject[id]),
		}
		if denom := agg.success + agg.failure; denom > 0 {
			repo.Rate = float64(agg.success) / float64(denom)
		}
		if agg.runs > 0 {
			repo.AverageSeconds = float64(agg.seconds) / float64(agg.runs)
		}
		repos = append(repos, repo)
	}

	events := make([]gameEvent, 0, gameEvents)
	for _, run := range recent {
		if len(events) >= gameEvents {
			break
		}
		if !metrics.IsSuccess(run.Conclusion) && !metrics.IsFailure(run.Conclusion) {
			continue
		}
		events = append(events, gameEvent{
			Repo: shortRepo(run.Project), Workflow: run.Workflow, Branch: run.Branch,
			Title: run.DisplayTitle, Conclusion: run.Conclusion, Status: run.Status,
			CreatedAt: run.CreatedAt, DurationSec: run.DurationSec, URL: run.HTMLURL,
		})
	}

	var boss *gameBoss
	for _, id := range ids {
		agg := aggs[id]
		if agg.lastMain == nil || !metrics.IsFailure(agg.lastMain.Conclusion) {
			continue
		}
		failure := agg.lastMain
		hp := 100 - int(now.Sub(failure.CreatedAt).Hours()*4)
		if hp < 10 {
			hp = 10
		}
		if hp > 100 {
			hp = 100
		}
		if boss == nil || failure.CreatedAt.After(boss.Since) {
			boss = &gameBoss{
				Repo: agg.name, Workflow: failure.Workflow, Name: bugName(failure.Workflow),
				Since: failure.CreatedAt, HP: hp,
			}
		}
	}

	game := observatoryGame{
		Org:    "",
		Level:  1,
		Repos:  repos,
		Events: events,
		Boss:   boss,
		Heat:   buildHeat(now, rows),
		Quests: []gameQuest{},
		Kills:  mainRecoveries(asc, projectByID, windowStart),
	}
	if len(projects) > 0 {
		game.Org = projects[0].OrgLogin
	}
	game.Initials = initials(game.Org)

	var totalOK int
	var bestDurations []int64
	for _, row := range asc {
		if row.Status != "completed" || !metrics.IsSuccess(row.Conclusion) {
			continue
		}
		bestDurations = append(bestDurations, row.DurationSec)
	}
	for _, agg := range aggs {
		totalOK += agg.okTotal
	}
	game.XP = totalOK * 12
	game.Level = levelOf(totalOK)
	game.BestBuild = minDuration(bestDurations)

	// Daily reads use the last 24 hours; the window reads stay for context.
	var dayRows []model.MetricRow
	var dayDurations []int64
	successToday, successes, failures := 0, 0, 0
	for _, row := range asc {
		if row.Status != "completed" {
			continue
		}
		if row.CreatedAt.After(now.Add(-24 * time.Hour)) {
			dayRows = append(dayRows, row)
			if metrics.IsSuccess(row.Conclusion) {
				successToday++
				successes++
			} else if metrics.IsFailure(row.Conclusion) {
				failures++
			}
			if row.DurationSec > 0 {
				dayDurations = append(dayDurations, row.DurationSec)
			}
		}
	}
	game.RunsToday = len(dayRows)
	if denom := successes + failures; denom > 0 {
		game.SuccessRate = float64(successes) / float64(denom)
	}
	game.MedianSeconds = median(dayDurations)
	game.Running, game.Queued = countRunning(rows, now.Add(-2*time.Hour))
	game.BestCombo, game.Combo = combos(asc)
	game.Coins = totalOK*3 + game.BestCombo*2

	fixes := workflowFixes(dayRows)
	ship := 0
	for _, row := range dayRows {
		if metrics.IsSuccess(row.Conclusion) && isShipWorkflow(row.Workflow) {
			ship++
		}
	}
	killsToday := mainRecoveries(asc, projectByID, now.Add(-24*time.Hour))
	game.Quests = []gameQuest{
		{Key: "ok", Title: "成功跑完 40 次 workflow", Current: successToday, Goal: 40, Reward: 50},
		{Key: "fix", Title: "修好 3 个失败的 workflow", Current: fixes, Goal: 3, Reward: 80},
		{Key: "ship", Title: "发版 / 发布站点成功 4 次", Current: ship, Goal: 4, Reward: 60},
		{Key: "kill", Title: "击杀 1 只 BUG Boss", Current: killsToday, Goal: 1, Reward: 120},
	}
	for i := range game.Quests {
		if game.Quests[i].Current >= game.Quests[i].Goal {
			game.Quests[i].Current = game.Quests[i].Goal
			game.Quests[i].Done = true
		}
	}
	if boss == nil {
		since := peaceSince(asc, projectByID, windowStart)
		game.PeaceSince = &since
	}
	return game
}

func isMainBranch(project model.Project, row model.MetricRow) bool {
	branch := project.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	return row.Branch == "" || row.Branch == branch
}

func levelOf(okTotal int) int {
	level := 1 + okTotal/gameLevelStep
	if level > gameMaxLevel {
		level = gameMaxLevel
	}
	if level < 1 {
		level = 1
	}
	return level
}

func gameRuns(runs []model.RunRow, limit int) []gameRun {
	out := make([]gameRun, 0, limit)
	for _, run := range runs {
		if len(out) >= limit {
			break
		}
		out = append(out, gameRun{
			Workflow: run.Workflow, Branch: run.Branch, Title: run.DisplayTitle,
			Conclusion: run.Conclusion, Status: run.Status, CreatedAt: run.CreatedAt,
			DurationSec: run.DurationSec, URL: run.HTMLURL,
		})
	}
	return out
}

func gameWorkflows(projectID int64, rows []model.MetricRow, runs []model.RunRow) []gameWorkflow {
	out := []gameWorkflow{}
	seen := map[string]bool{}
	for _, run := range runs {
		if seen[run.Workflow] {
			continue
		}
		seen[run.Workflow] = true
		out = append(out, gameWorkflow{Name: run.Workflow, State: run.Conclusion, DurationSec: run.DurationSec})
		if len(out) >= 4 {
			return out
		}
	}
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		if row.ProjectID != projectID || row.Status != "completed" || seen[row.Workflow] {
			continue
		}
		seen[row.Workflow] = true
		out = append(out, gameWorkflow{Name: row.Workflow, State: row.Conclusion, DurationSec: row.DurationSec})
		if len(out) >= 4 {
			break
		}
	}
	return out
}

func buildHeat(now time.Time, rows []model.MetricRow) [][]int {
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).AddDate(0, 0, -(gameHeatDays - 1))
	heat := make([][]int, gameHeatDays)
	for i := range heat {
		heat[i] = make([]int, gameHeatHours)
	}
	for _, row := range rows {
		if row.CreatedAt.Before(start) || row.CreatedAt.After(now) {
			continue
		}
		day := int(row.CreatedAt.Sub(start).Hours() / 24)
		if day < 0 || day >= gameHeatDays {
			continue
		}
		heat[day][row.CreatedAt.Hour()]++
	}
	return heat
}

func median(values []int64) int64 {
	if len(values) == 0 {
		return 0
	}
	copied := append([]int64(nil), values...)
	sort.Slice(copied, func(i, j int) bool { return copied[i] < copied[j] })
	return copied[len(copied)/2]
}

func minDuration(values []int64) int64 {
	best := int64(0)
	for _, value := range values {
		if value > 0 && (best == 0 || value < best) {
			best = value
		}
	}
	return best
}

func countRunning(rows []model.MetricRow, since time.Time) (int, int) {
	running, queued := 0, 0
	for _, row := range rows {
		if row.Status == "completed" || row.CreatedAt.Before(since) {
			continue
		}
		switch row.Status {
		case "queued", "requested", "waiting", "pending":
			queued++
		default:
			running++
		}
	}
	return running, queued
}

func combos(rows []model.MetricRow) (best, current int) {
	for _, row := range rows {
		if row.Status != "completed" {
			continue
		}
		if metrics.IsSuccess(row.Conclusion) {
			current++
			if current > best {
				best = current
			}
		} else if metrics.IsFailure(row.Conclusion) {
			current = 0
		}
	}
	cur := 0
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		if row.Status != "completed" {
			continue
		}
		if metrics.IsSuccess(row.Conclusion) {
			cur++
			continue
		}
		if metrics.IsFailure(row.Conclusion) {
			break
		}
	}
	return best, cur
}

func mainRecoveries(rows []model.MetricRow, projects map[int64]model.Project, since time.Time) int {
	failed := map[int64]bool{}
	count := 0
	for _, row := range rows {
		if row.Status != "completed" || !isMainBranch(projects[row.ProjectID], row) {
			continue
		}
		if metrics.IsFailure(row.Conclusion) {
			failed[row.ProjectID] = true
		} else if metrics.IsSuccess(row.Conclusion) && failed[row.ProjectID] {
			failed[row.ProjectID] = false
			if row.CreatedAt.After(since) {
				count++
			}
		}
	}
	return count
}

func workflowFixes(rows []model.MetricRow) int {
	key := func(row model.MetricRow) string {
		return fmt.Sprintf("%d/%d", row.ProjectID, row.WorkflowID)
	}
	failed := map[string]bool{}
	fixes := 0
	for _, row := range rows {
		if metrics.IsFailure(row.Conclusion) {
			failed[key(row)] = true
		} else if metrics.IsSuccess(row.Conclusion) && failed[key(row)] {
			failed[key(row)] = false
			fixes++
		}
	}
	return fixes
}

func isShipWorkflow(name string) bool {
	lower := strings.ToLower(name)
	for _, token := range []string{"release", "deploy", "publish", "pages", "site", "website", "package"} {
		if strings.Contains(lower, token) {
			return true
		}
	}
	return false
}

func peaceSince(rows []model.MetricRow, projects map[int64]model.Project, windowStart time.Time) time.Time {
	var lastFailure time.Time
	for _, row := range rows {
		if row.Status == "completed" && isMainBranch(projects[row.ProjectID], row) && metrics.IsFailure(row.Conclusion) {
			lastFailure = row.CreatedAt
		}
	}
	if lastFailure.IsZero() {
		return windowStart
	}
	for _, row := range rows {
		if row.CreatedAt.After(lastFailure) && row.Status == "completed" &&
			isMainBranch(projects[row.ProjectID], row) && metrics.IsSuccess(row.Conclusion) {
			return row.CreatedAt
		}
	}
	return lastFailure
}

func bugName(workflow string) string {
	lower := strings.ToLower(workflow)
	switch {
	case strings.Contains(lower, "test"):
		return "Flaky 虫"
	case strings.Contains(lower, "check"):
		return "检查虫"
	case strings.Contains(lower, "codeql") || strings.Contains(lower, "security"):
		return "漏洞虫"
	case strings.Contains(lower, "release"):
		return "发版虫"
	case strings.Contains(lower, "package"):
		return "打包虫"
	case strings.Contains(lower, "site") || strings.Contains(lower, "pages") || strings.Contains(lower, "website"):
		return "404 虫"
	case strings.Contains(lower, "build") || strings.Contains(lower, "ci"):
		return "构建虫"
	default:
		return "Bug 虫"
	}
}

func initials(org string) string {
	var letters []rune
	for _, r := range strings.ToUpper(org) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			letters = append(letters, r)
		}
	}
	if len(letters) >= 2 {
		return string(letters[:2])
	}
	if len(letters) == 1 {
		return string(letters[0])
	}
	return "CI"
}

func reverse(rows []model.MetricRow) []model.MetricRow {
	out := make([]model.MetricRow, len(rows))
	for i := range rows {
		out[i] = rows[len(rows)-1-i]
	}
	return out
}
