package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

var jstZone = time.FixedZone("JST", 9*60*60)

func fmtClock(t time.Time) string {
	return t.In(jstZone).Format("15:04:05")
}

// fmtDur matches the design: "2m 12s" or "45s"; zero is a dash.
func fmtDur(seconds int64) string {
	if seconds <= 0 {
		return "—"
	}
	m, s := seconds/60, seconds%60
	if m > 0 {
		return fmt.Sprintf("%dm %02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func fmtSpan(d time.Duration) string {
	seconds := int64(d.Seconds())
	if seconds < 0 {
		seconds = 0
	}
	if seconds < 60 {
		return fmt.Sprintf("%d 秒", seconds)
	}
	if seconds < 3600 {
		return fmt.Sprintf("%d 分钟", seconds/60)
	}
	return fmt.Sprintf("%d 小时 %d 分", seconds/3600, (seconds%3600)/60)
}

func fmtAgo(at, now time.Time) string {
	if at.IsZero() {
		return "—"
	}
	d := now.Sub(at).Seconds()
	if d < 45 {
		return "刚刚"
	}
	if minutes := int(math.Round(d / 60)); minutes < 60 {
		return fmt.Sprintf("%d 分钟前", minutes)
	}
	// Whole hours elapsed, so the text reads 1 小时前 until the second hour has passed.
	return fmt.Sprintf("%d 小时前", max(1, int(d/3600)))
}

// levelBounds returns the XP at which a level starts and the XP of the next.
func levelBounds(level int) (int, int) {
	return (level - 1) * (level - 1) * 60, level * level * 60
}

// orgProgress returns the bar fraction and the "within level / level span" text.
func orgProgress(xp, level int) (float64, string) {
	lo, hi := levelBounds(level)
	fraction := float64(xp-lo) / float64(hi-lo)
	fraction = math.Min(1, math.Max(0, fraction))
	return fraction, fmt.Sprintf("%d / %d", xp-lo, hi-lo)
}

func rankName(level int) string {
	switch {
	case level < 4:
		return "见习工头"
	case level < 8:
		return "包工头"
	case level < 12:
		return "总工程师"
	}
	return "城市规划师"
}

func repoLevel(okTotal int) int {
	level := 1 + okTotal/12
	return int(math.Min(6, math.Max(1, float64(level))))
}

// nextLevelText is the focus card's line about the next repository level.
func nextLevelText(repo GameRepo) (string, float64) {
	if repo.Level >= 6 {
		return "已满级", 1
	}
	inLevel := repo.OKTotal % 12
	return fmt.Sprintf("再成功 %d 次升到 LV%d", 12-inLevel, repo.Level+1), float64(inLevel) / 12
}

func percentText(fraction float64) string {
	return fmt.Sprintf("%d%%", int(math.Round(fraction*100)))
}

func decimalPercent(fraction float64) string {
	return fmt.Sprintf("%.1f%%", fraction*100)
}

func rateColor(fraction float64) core.Color {
	if fraction < 0.8 {
		return gRed
	}
	return gGreen
}

func healthColor(fraction float64) core.Color {
	switch {
	case fraction >= 0.9:
		return gGreen
	case fraction >= 0.8:
		return gAmber
	}
	return gRed
}

// visibleRepos keeps at most eight repositories, ranked by boss, running work
// and recent activity, and returns them in the order they arrived.
func visibleRepos(repos []GameRepo) []GameRepo {
	const limit = 8
	if len(repos) <= limit {
		return repos
	}
	ranked := append([]GameRepo(nil), repos...)
	sort.SliceStable(ranked, func(i, j int) bool {
		return repoRank(ranked[i]) > repoRank(ranked[j])
	})
	keep := map[string]bool{}
	for _, repo := range ranked[:limit] {
		keep[repo.ID] = true
	}
	out := make([]GameRepo, 0, limit)
	for _, repo := range repos {
		if keep[repo.ID] {
			out = append(out, repo)
		}
	}
	return out
}

func repoRank(repo GameRepo) int {
	switch {
	case repo.Boss:
		return 3
	case repo.Running > 0:
		return 2
	case len(repo.Recent) > 0:
		return 1
	}
	return 0
}

func findRepo(repos []GameRepo, id string) *GameRepo {
	for i := range repos {
		if repos[i].ID == id {
			return &repos[i]
		}
	}
	return nil
}

// findRepoNamed finds a repository by the name an event or the boss carries, which is its short name, or by its ID or full name.
func findRepoNamed(repos []GameRepo, name string) *GameRepo {
	for i := range repos {
		if repos[i].Name == name || repos[i].ID == name || repos[i].FullName == name {
			return &repos[i]
		}
	}
	return nil
}

func repoStatusColor(status string) core.Color {
	switch status {
	case "success":
		return gGreen
	case "running":
		return gAmber
	case "failure":
		return gRed
	}
	return gDim
}

func repoStatusText(status string) string {
	switch status {
	case "success":
		return "全部通过"
	case "running":
		return "施工中"
	case "failure":
		return "有失败"
	}
	return "待机"
}

func conclusionColor(kind string) core.Color {
	switch kind {
	case "start":
		return gAmber
	case "success":
		return gGreen
	case "failure":
		return gRed
	}
	return gMuted
}

func eventVerb(kind string) string {
	switch kind {
	case "start":
		return "开工"
	case "success":
		return "完工"
	case "failure":
		return "翻车"
	}
	return ""
}

func eventReward(event GameEvent) string {
	switch event.Kind {
	case "start":
		if event.Progress < 0 {
			return "—"
		}
		return fmt.Sprintf("%d%%", int(math.Round(event.Progress*100)))
	case "success":
		return fmt.Sprintf("+%d XP", event.XP)
	}
	return fmtDur(event.DurationSec)
}

func eventAgo(event GameEvent, now time.Time) string {
	actor := event.Actor
	if actor == "" {
		actor = "—"
	}
	if event.Kind == "start" {
		return actor + " · 施工中"
	}
	return actor + " · " + fmtAgo(event.At, now)
}

var actorColors = map[string]string{
	"haduki":      "#AB7DF8",
	"dependabot":  "#3FB950",
	"ci-bot":      "#4493F8",
	"release-bot": "#DB6D28",
}

func actorColor(actor string) core.Color {
	if hex, ok := actorColors[actor]; ok {
		return hexColor(hex)
	}
	palette := []string{"#4493F8", "#AB7DF8", "#F778BA", "#E3B341", "#3FB950", "#DB6D28", "#56D4DD", "#8B949E"}
	hash := 0
	for _, r := range actor {
		hash = hash*31 + int(r)
	}
	if hash < 0 {
		hash = -hash
	}
	return hexColor(palette[hash%len(palette)])
}

func initialOf(name string) string {
	for _, r := range name {
		return strings.ToUpper(string(r))
	}
	return "?"
}

func comboColor(combo int) core.Color {
	switch {
	case combo >= 10:
		return gYellow
	case combo >= 5:
		return gAmber
	}
	return gMuted
}

func comboBackground(combo int) core.Color {
	if combo >= 5 {
		return core.RGBA(0xE3B341, 0.14)
	}
	return core.RGBA(0x6E7681, 0.12)
}

func streakColor(streak int) core.Color {
	if streak >= 10 {
		return gYellow
	}
	return gMuted
}

func bossHint(game Game, now time.Time) string {
	if game.Boss == nil {
		return ""
	}
	if game.Boss.FixRun > 0 {
		return fmt.Sprintf("修复 #%d 正在攻击", game.Boss.FixRun)
	}
	return "已存活 " + fmtSpan(now.Sub(game.Boss.Since))
}

func bossHP(game Game) int {
	if game.Boss == nil {
		return 0
	}
	return game.Boss.HP
}

func peaceText(game Game, now time.Time) string {
	if game.PeaceSince == nil {
		return ""
	}
	return fmtSpan(now.Sub(*game.PeaceSince))
}

func questCounts(quests []GameQuest) (done int) {
	for _, quest := range quests {
		if quest.Done {
			done++
		}
	}
	return done
}
