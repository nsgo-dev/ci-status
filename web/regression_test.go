package main

import (
	"context"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// seqSource returns its snapshots in order and then keeps returning the last one.
type seqSource struct {
	mu    sync.Mutex
	shots []Snapshot
	loads int
}

func (s *seqSource) Load(context.Context) (Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.loads
	if i >= len(s.shots) {
		i = len(s.shots) - 1
	}
	s.loads++
	return s.shots[i], nil
}

// viewTexts returns the text of every text view under v, in tree order.
func viewTexts(v *nsgotest.View) []string {
	if v == nil {
		return nil
	}
	var out []string
	if v.Text != "" {
		out = append(out, v.Text)
	}
	for _, child := range v.Children {
		out = append(out, viewTexts(child)...)
	}
	return out
}

func containsText(texts []string, want string) bool {
	for _, text := range texts {
		if text == want {
			return true
		}
	}
	return false
}

func startGame(t *testing.T, source Source, w, h core.Points) *nsgotest.App {
	t.Helper()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return GameRoot(cx, source)
	}, nsgotest.Size(w, h), nsgotest.WallTime(fixtureNow))
	app.WaitUntil(5*time.Second, func() bool {
		return app.Exists("text:CI 建造大作战") && app.Exists("id:org-card") && strings.Contains(app.Dump(), "构建虫")
	})
	return app
}

func openFocus(t *testing.T, app *nsgotest.App, repo string) *nsgotest.View {
	t.Helper()
	app.Press("id:repo-" + repo)
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:focus-card") })
	return app.Find("id:focus-card")
}

// B31: the live progress of a start event is found by the repository's short name, which is what events carry.
func TestLiveProgressFindsTheRepoByShortName(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	game := Game{Repos: []GameRepo{{ID: "nsgo-dev/spruce-app", Name: "spruce-app", FullName: "nsgo-dev/spruce-app",
		Workflows: []GameWorkflow{{Name: "CI", State: "running", DurationSec: 420, Progress: 0.1}}}}}
	event := GameEvent{Kind: "start", Repo: "spruce-app", Workflow: "CI", At: now.Add(-210 * time.Second), Progress: 0.1, ExpectedSec: 420}
	if got := liveProgress(game, event, now); math.Abs(got-0.5) > 0.01 {
		t.Fatalf("liveProgress = %g, want 0.5", got)
	}
	event.Progress = -1
	if got := rewardText(game, event, now); got != "50%" {
		t.Fatalf("rewardText = %q, want 50%%", got)
	}
}

// B32: a running workflow with no known progress reads 运行中, not 0%.
func TestFocusCardRunningWorkflowWithUnknownProgress(t *testing.T) {
	shot := fixture()
	game := &shot.Observatory.Game
	game.Repos[0].Workflows = []GameWorkflow{{Name: "Test", State: "running", DurationSec: 0, Progress: -1}}
	app := startGame(t, fakeSource{snapshot: shot}, 1440, 900)
	texts := viewTexts(openFocus(t, app, "nsgo"))
	if containsText(texts, "0%") || !containsText(texts, "运行中") {
		t.Fatalf("focus card texts = %q, want Test 运行中", texts)
	}
}

// B34: a daily quest that resets and completes again on a later day toasts again.
func TestNewlyDoneForgetsQuestsThatReset(t *testing.T) {
	done := map[string]string{}
	fresh, done := newlyDone([]GameQuest{{Key: "ok", Done: true}}, done, "2026-12-08")
	if len(fresh) != 1 {
		t.Fatalf("day 1: fresh = %d, want 1", len(fresh))
	}
	fresh, done = newlyDone([]GameQuest{{Key: "ok", Done: false}}, done, "2026-12-08")
	if len(fresh) != 0 {
		t.Fatalf("after reset: fresh = %d, want 0", len(fresh))
	}
	fresh, _ = newlyDone([]GameQuest{{Key: "ok", Done: true}}, done, "2026-12-09")
	if len(fresh) != 1 {
		t.Fatalf("day 2: fresh = %d, want 1", len(fresh))
	}
}

// B35: a refresh and a toast keep the HUD's views, so scroll offsets and the open detail card stay.
func TestRefreshKeepsScrollAndFocusCard(t *testing.T) {
	first := fixture()
	second := fixture()
	second.Observatory.Game.Coins = 777
	second.Observatory.Game.Events = append([]GameEvent{{ID: "1:150", Repo: "nsgo", Workflow: "Check", Branch: "main",
		Title: "fix: again", RunNumber: 150, Actor: "haduki", Kind: "success", At: time.Now(), DurationSec: 300, XP: 15, Fix: true}},
		second.Observatory.Game.Events...)

	t.Run("narrow", func(t *testing.T) {
		app := startGame(t, &seqSource{shots: []Snapshot{first, second}}, 400, 800)
		app.ScrollTo("id:hud-scroll", core.Point{Y: 696})
		before := app.Find("id:hud-scroll")
		if before.Offset.Y != 696 {
			t.Fatalf("scrolled to %v, want 696", before.Offset)
		}
		app.Advance(31 * time.Second)
		app.WaitUntil(5*time.Second, func() bool { return app.Exists("text:777") })
		after := app.Find("id:hud-scroll")
		if after.ID != before.ID || after.Offset.Y != 696 {
			t.Fatalf("after refresh scroll view %d offset %v, want view %d at 696", after.ID, after.Offset, before.ID)
		}
	})

	t.Run("wide", func(t *testing.T) {
		app := startGame(t, &seqSource{shots: []Snapshot{first, second}}, 1440, 900)
		card := openFocus(t, app, "nsgo").ID
		panel := app.Find("id:repo-panel").ID
		events := app.Find("id:event-panel").ID
		app.Advance(31 * time.Second)
		app.WaitUntil(5*time.Second, func() bool { return app.Exists("text:777") && app.Exists("id:toast") })
		if got := app.Find("id:focus-card").ID; got != card {
			t.Errorf("focus card rebuilt: %d, want %d", got, card)
		}
		if got := app.Find("id:repo-panel").ID; got != panel {
			t.Errorf("repo panel rebuilt: %d, want %d", got, panel)
		}
		if got := app.Find("id:event-panel").ID; got != events {
			t.Errorf("event panel rebuilt: %d, want %d", got, events)
		}
		if !app.Exists("id:event-1:150") {
			t.Error("event list did not refresh")
		}
	})
}

// sceneGame is eight level-six sites, the most a city shows.
func sceneGame() Game {
	game := Game{Org: "o"}
	for i := 0; i < 8; i++ {
		name := fmt.Sprintf("r%d", i)
		game.Repos = append(game.Repos, GameRepo{ID: "o/" + name, Name: name, FullName: "o/" + name, Level: 6, Status: "success"})
	}
	return game
}

func sceneHits(game Game, w, h float32, selected string, hud, bottom bool) ([]cityHit, *core.Drawing) {
	d := core.NewDrawing(nil)
	hits := drawCity(d, core.Size{Width: core.Points(w), Height: core.Points(h)}, game, selected, 0, true, 0, 1.15, nil, false, hud, bottom, true, true, 0, fixtureNow)
	return hits, d
}

// B36: where sites overlap, a tap picks the one drawn in front.
func TestCityTapPicksTheFrontSite(t *testing.T) {
	game := sceneGame()
	w, h := float32(1440), float32(900)
	hits, _ := sceneHits(game, w, h, "", true, true)
	if len(hits) != 8 {
		t.Fatalf("hits = %d, want 8", len(hits))
	}
	vx, vy, vw, vh := cityViewport(w, h, false, true, true, true, true, 0)
	s := min32(vw/31, vh/18.5)
	p := makeIso(s, vx+vw/2, vy+vh/2+isoC*0.6*s, math.Pi/4)
	index := map[string]int{}
	for i, repo := range game.Repos {
		index[repo.ID] = i
	}
	wrong := 0
	for k, hit := range hits {
		pos := buildingPositions[index[hit.id]]
		for _, y := range []float32{1, 2, 3, 4, 5} {
			x, sy := p.point(float32(pos[0]-12), y, float32(pos[1]-7))
			covered := false
			for _, later := range hits[k+1:] {
				if x >= later.x0 && x <= later.x1 && sy >= later.y0 && sy <= later.y1 {
					covered = true
				}
			}
			if covered {
				continue
			}
			if got, _ := hitAt(hits, x, sy); got != hit.id {
				wrong++
				t.Errorf("tap on %s at height %g opened %q", hit.id, y, got)
			}
		}
	}
	if wrong > 0 {
		t.Fatalf("%d taps opened the wrong site", wrong)
	}
}

// B37: the boss's fix run is matched in the boss's own repository.
func TestBossStateIgnoresSameRunNumberElsewhere(t *testing.T) {
	now := time.Now()
	game := Game{
		Boss:   &GameBoss{Repo: "nsgo-game", Workflow: "CI", FixRun: 42, HP: 100},
		Events: []GameEvent{{Kind: "start", Repo: "weft-app", Workflow: "CI", RunNumber: 42, At: now.Add(-100 * time.Second), Progress: 0.5}},
	}
	if hp, _, _ := bossState(game, now); hp != 100 {
		t.Fatalf("hp = %d, want 100 from the boss snapshot", hp)
	}
}

// B38: trees sort by the same camera depth as every other prop.
func TestTreeDepthFollowsTheCamera(t *testing.T) {
	for _, az := range []float64{math.Pi / 4, 5 * math.Pi / 4} {
		sin, cos := float32(math.Sin(az)), float32(math.Cos(az))
		trees := 0
		for _, prop := range cityProps(Game{}, "", sin, cos) {
			if prop.tree == nil {
				continue
			}
			trees++
			want := prop.tree.x*cos + prop.tree.z*sin
			if math.Abs(float64(prop.depth-want)) > 0.25 {
				t.Fatalf("az %.2f: tree (%g,%g) depth %g, want about %g", az, prop.tree.x, prop.tree.z, prop.depth, want)
			}
		}
		if trees == 0 {
			t.Fatal("no trees")
		}
	}
}

// B44: the boss banner names the branch the boss sits on.
func TestBossBannerShowsTheBossBranch(t *testing.T) {
	shot := fixture()
	shot.Observatory.Game.Boss.Branch = "master"
	app := startGame(t, fakeSource{snapshot: shot}, 1440, 900)
	texts := viewTexts(app.Find("id:boss-banner"))
	if !containsText(texts, "盘踞在 spruce-app / CI · master") {
		t.Fatalf("banner texts = %q, want the master branch", texts)
	}
}

// B45: the kill toast names the branch that turned green.
func TestBossKillToastNamesTheBranch(t *testing.T) {
	toasts := eventToasts(GameEvent{Kind: "success", Repo: "ci-status", Branch: "master", BossKill: true, BossName: "构建虫"})
	last := toasts[len(toasts)-1]
	if last.kicker != "BOSS 击杀" || !strings.Contains(last.sub, "master") || strings.Contains(last.sub, "main") {
		t.Fatalf("kill toast = %+v, want the master branch", last)
	}
}

// B68: a repository with no finished runs shows no success rate rather than a red 0%.
func TestFocusCardRateWithoutFinishedRuns(t *testing.T) {
	shot := fixture()
	repo := &shot.Observatory.Game.Repos[0]
	repo.History, repo.Rate, repo.Decided = nil, 0, 0
	app := startGame(t, fakeSource{snapshot: shot}, 1440, 900)
	texts := viewTexts(openFocus(t, app, "nsgo"))
	if containsText(texts, "0%") {
		t.Fatalf("focus card texts = %q, want no 0%% rate", texts)
	}
}

// B69: ages round within a unit and never read 60 分钟.
func TestFmtAgoUnits(t *testing.T) {
	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	cases := []struct {
		ago  time.Duration
		want string
	}{
		{30 * time.Second, "刚刚"},
		{50 * time.Second, "1 分钟前"},
		{59 * time.Minute, "59 分钟前"},
		{59*time.Minute + 40*time.Second, "1 小时前"},
		{90 * time.Minute, "1 小时前"},
		{2*time.Hour + 20*time.Minute, "2 小时前"},
	}
	for _, c := range cases {
		if got := fmtAgo(now.Add(-c.ago), now); got != c.want {
			t.Errorf("fmtAgo(%v) = %q, want %q", c.ago, got, c.want)
		}
	}
}

// B70: under reduced motion the boss is drawn at full size from the first frame.
func TestBossScaleUnderReducedMotion(t *testing.T) {
	scene := &cityScene{}
	game := Game{Boss: &GameBoss{Repo: "repo", Workflow: "CI"}}
	if got := bossScaleFor(scene, game, 0, true); math.Abs(float64(got-1.15)) > 1e-4 {
		t.Fatalf("reduced scale = %g, want 1.15", got)
	}
}

// B71: a cancelled or skipped workflow is not labelled as passed.
func TestFocusCardOtherWorkflowIsNotPassed(t *testing.T) {
	shot := fixture()
	shot.Observatory.Game.Repos[0].Workflows = []GameWorkflow{{Name: "CI", State: "other", DurationSec: 60, Progress: -1}}
	app := startGame(t, fakeSource{snapshot: shot}, 1440, 900)
	texts := viewTexts(openFocus(t, app, "nsgo"))
	if containsText(texts, "通过") {
		t.Fatalf("focus card texts = %q, want no 通过 for a cancelled workflow", texts)
	}
}

// B72: a tree stands on its own tile whatever way its jitter goes.
func TestTreeStandsOnItsOwnTile(t *testing.T) {
	var g groundGrid
	c, r := 5, 5
	g.lv[r*gridCols+c] = 4
	for _, jitter := range []float32{-0.14, 0.14} {
		tree := treeSpot{x: float32(c-12) + jitter, z: float32(r-7) + jitter}
		if base, ok := treeGround(g, tree); !ok || math.Abs(float64(base-1.02)) > 1e-4 {
			t.Fatalf("jitter %g: ground = %g, want 1.02", jitter, base)
		}
	}
}

func drawnTexts(d *core.Drawing) []string {
	var out []string
	for i := range d.Ops {
		if text := d.OpText(&d.Ops[i]); text != "" {
			out = append(out, text)
		}
	}
	return out
}

// B73: a running site's tag shows the live progress, and no number when it is unknown.
func TestCityTagRunningProgress(t *testing.T) {
	now := fixtureNow
	game := sceneGame()
	game.Repos = game.Repos[:1]
	game.Repos[0].Status = "running"
	game.Repos[0].Workflows = []GameWorkflow{{Name: "CI", State: "running", Progress: -1}}
	_, d := sceneHits(game, 1440, 900, "", true, true)
	if texts := drawnTexts(d); containsText(texts, "1%") || containsText(texts, "0%") {
		t.Fatalf("unknown progress drew %q", texts)
	}
	game.Repos[0].Workflows = []GameWorkflow{{Name: "CI", State: "running", DurationSec: 400, Progress: 0.1}}
	game.Events = []GameEvent{{Kind: "start", Repo: "r0", Workflow: "CI", At: now.Add(-200 * time.Second), Progress: 0.1, ExpectedSec: 400}}
	_, d = sceneHits(game, 1440, 900, "", true, true)
	if texts := drawnTexts(d); !containsText(texts, "50%") {
		t.Fatalf("live progress drew %q, want 50%%", texts)
	}
}

// B74: in focus mode no tap target reaches outside the clipped viewport.
func TestFocusModeHitsStayInTheViewport(t *testing.T) {
	game := sceneGame()
	w, h := float32(1440), float32(900)
	vx, vy, vw, vh := cityViewport(w, h, false, true, true, true, true, 0)
	hits, _ := sceneHits(game, w, h, game.Repos[0].ID, true, true)
	for _, hit := range hits {
		if hit.x0 < vx || hit.y0 < vy || hit.x1 > vx+vw || hit.y1 > vy+vh {
			t.Errorf("hit %s %+v outside viewport (%g,%g,%g,%g)", hit.id, hit, vx, vy, vw, vh)
		}
	}
	if id, ok := hitAt(hits, vx+vw/2, vy-10); ok {
		t.Fatalf("tap above the viewport opened %s", id)
	}
}

// B75: with the HUD hidden a selected site no longer zooms the city.
func TestHiddenHUDDropsFocusZoom(t *testing.T) {
	game := sceneGame()
	whole, _ := sceneHits(game, 1440, 900, "", false, true)
	selected, _ := sceneHits(game, 1440, 900, game.Repos[0].ID, false, true)
	if fmt.Sprint(whole) != fmt.Sprint(selected) {
		t.Fatalf("hidden HUD still zooms: %v vs %v", selected, whole)
	}
}

// B76 and B101: the viewport clears both side panels and keeps the city drawn on short windows.
func TestCityViewportFitsThePanels(t *testing.T) {
	x, _, vw, _ := cityViewport(1100, 900, false, true, true, true, true, 0)
	if x != 20+252+14 || x+vw != 1100-20-252-14 {
		t.Fatalf("1100 wide: viewport x %g..%g, want %d..%d", x, x+vw, 20+252+14, 1100-20-252-14)
	}
	for _, bottom := range []bool{true, false} {
		for _, size := range [][2]float32{{1280, 430}, {932, 430}} {
			hits, _ := sceneHits(sceneGame(), size[0], size[1], "", true, bottom)
			if len(hits) != 8 {
				t.Errorf("%gx%g bottom=%v: %d sites drawn, want 8", size[0], size[1], bottom, len(hits))
			}
		}
	}
	_, _, _, open := cityViewport(1280, 700, false, true, true, true, true, 0)
	_, _, _, folded := cityViewport(1280, 700, false, true, false, true, true, 0)
	if folded <= open {
		t.Fatalf("collapsed bottom bar viewport %g, want taller than %g", folded, open)
	}
}

// B87: an event that drops out of the window and comes back is not fresh again.
func TestFreshEventsRemembersEventsThatLeaveTheWindow(t *testing.T) {
	a := GameEvent{ID: "a", Kind: "success", Fix: true}
	b := GameEvent{ID: "b", Kind: "start"}
	_, seen := freshEvents([]GameEvent{a}, map[string]int{})
	_, seen = freshEvents([]GameEvent{b}, seen)
	fresh, _ := freshEvents([]GameEvent{a}, seen)
	if len(fresh) != 0 {
		t.Fatalf("fresh = %+v, want none", fresh)
	}
}

// B88: on narrow layouts the panels have no collapse buttons, which would only persist a state seen later on desktop.
func TestNarrowLayoutHasNoPanelCollapse(t *testing.T) {
	app := startGame(t, fakeSource{snapshot: fixture()}, 400, 800)
	for _, id := range []string{"id:collapse-left", "id:collapse-right"} {
		if app.Exists(id) {
			t.Errorf("%s shown on a narrow layout", id)
		}
	}
}

// B89: buttons that carry information keep it in what assistive technology reads.
func TestButtonLabelsKeepTheirContent(t *testing.T) {
	app := startGame(t, fakeSource{snapshot: fixture()}, 1440, 900)
	banner := app.Find("id:boss-banner").Props
	if !strings.Contains(banner.Label, "构建虫") || !strings.Contains(banner.Label, "HP") || !strings.Contains(banner.Label, "spruce-app") {
		t.Errorf("banner label = %q", banner.Label)
	}
	if !strings.Contains(banner.Hint, "收起") {
		t.Errorf("banner hint = %q", banner.Hint)
	}
	row := app.Find("id:repo-spruce-app").Props
	if !strings.Contains(row.Label, "LV2") || !strings.Contains(row.Label, "BOSS") || !strings.Contains(row.Label, "施工中") {
		t.Errorf("repo row label = %q", row.Label)
	}
	app.Press("id:collapse-bottom")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:expand-bottom") })
	if bar := app.Find("id:expand-bottom").Props; !strings.Contains(bar.Label, "今日运行 36") {
		t.Errorf("collapsed bottom label = %q", bar.Label)
	}
	app.Press("id:collapse-left")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:expand-left") })
	if bar := app.Find("id:expand-left").Props; !strings.Contains(bar.Label, "施工中") || !strings.Contains(bar.Label, "BOSS 在 spruce-app") || !strings.Contains(bar.Hint, "展开") {
		t.Errorf("collapsed site list label = %q hint = %q", bar.Label, bar.Hint)
	}
	app.Press("id:collapse-right")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:expand-right") })
	if bar := app.Find("id:expand-right").Props; !strings.Contains(bar.Label, "3") {
		t.Errorf("collapsed log label = %q", bar.Label)
	}
	app.Press("id:boss-banner")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:boss-pill") })
	if pill := app.Find("id:boss-pill").Props; !strings.Contains(pill.Label, "构建虫") || !strings.Contains(pill.Label, "HP") {
		t.Errorf("boss pill label = %q", pill.Label)
	}
}

// B90: the GitHub links are links for assistive technology.
func TestGitHubLinksHaveTheLinkRole(t *testing.T) {
	app := startGame(t, fakeSource{snapshot: fixture()}, 1440, 900)
	if role := app.Find("text:在 GitHub 打开 nsgo-dev").Props.Role; role != core.RoleLink {
		t.Errorf("org link role = %v", role)
	}
	openFocus(t, app, "nsgo")
	if role := app.Find("text:在 GitHub 查看 nsgo 的 Actions").Props.Role; role != core.RoleLink {
		t.Errorf("actions link role = %v", role)
	}
}

func within(inner, outer core.Bounds) bool {
	const eps = 0.5
	return inner.Origin.X >= outer.Origin.X-eps && inner.Origin.Y >= outer.Origin.Y-eps &&
		inner.Origin.X+inner.Size.Width <= outer.Origin.X+outer.Size.Width+eps &&
		inner.Origin.Y+inner.Size.Height <= outer.Origin.Y+outer.Size.Height+eps
}

// B99: a long repository name ellipsizes and keeps the close button inside the card.
func TestFocusCardCloseButtonStaysInside(t *testing.T) {
	for _, size := range [][2]core.Points{{390, 844}, {1440, 900}} {
		shot := fixture()
		shot.Observatory.Game.Repos[0].Name = "observatory-frontend-and-api-server"
		app := startGame(t, fakeSource{snapshot: shot}, size[0], size[1])
		card := openFocus(t, app, "observatory-frontend-and-api-server").WindowFrame()
		close := app.Find("id:close-focus").WindowFrame()
		if close.Origin.X+close.Size.Width > card.Origin.X+card.Size.Width+0.5 {
			t.Errorf("%v: close button %+v outside card %+v", size, close, card)
		}
	}
}

// B100: the boss location and toasts stay inside their containers.
func TestBannerAndToastFitTheirContainers(t *testing.T) {
	first := fixture()
	first.Observatory.Game.Boss.Workflow = "Release desktop and mobile builds"
	second := first
	second.Observatory.Game.Events = append([]GameEvent{{ID: "2:150", Repo: "spruce-app", Workflow: "Release desktop and mobile builds",
		Branch: "main", Kind: "success", At: time.Now(), DurationSec: 300, XP: 15, Fix: true}}, first.Observatory.Game.Events...)
	app := startGame(t, &seqSource{shots: []Snapshot{first, second}}, 390, 844)
	banner := app.Find("id:boss-banner")
	for _, text := range banner.Children[len(banner.Children)-1].Children {
		if !within(text.WindowFrame(), banner.WindowFrame()) {
			t.Errorf("banner text %q at %+v outside banner %+v", text.Text, text.WindowFrame(), banner.WindowFrame())
		}
	}
	app.Advance(31 * time.Second)
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:toast") })
	toast := app.Find("id:toast").WindowFrame()
	if toast.Origin.X < 0 || toast.Origin.X+toast.Size.Width > 390 {
		t.Fatalf("toast %+v outside the 390pt window", toast)
	}
}
