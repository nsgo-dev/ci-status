package main

import (
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

var fixtureNow = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

// webGame starts the game in a web environment, where buttons and links take the keyboard focus.
func webGame(t *testing.T, source Source, w, h core.Points) *nsgotest.App {
	t.Helper()
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return GameRoot(cx, source)
	}, nsgotest.Size(w, h), nsgotest.WallTime(fixtureNow), nsgotest.Environment(core.Environment{OS: core.OSWeb, Idiom: core.IdiomDesktop}))
	app.WaitUntil(5*time.Second, func() bool {
		return app.Exists("text:CI 建造大作战") && app.Exists("id:org-card") && strings.Contains(app.Dump(), "构建虫")
	})
	return app
}

// B26: with no success or failure in the window the org success rate is a dash, not a red 0.0%.
func TestOrgSuccessRateWithoutDecidedRuns(t *testing.T) {
	game := Game{SuccessRate: 0, Decided: 0, MedianSeconds: 60}
	if sub := runsSub(game); strings.Contains(sub, "0.0%") || !strings.Contains(sub, "—") {
		t.Errorf("runs card sub = %q, want a dash", sub)
	}
	shot := fixture()
	shot.Observatory.Game.SuccessRate, shot.Observatory.Game.Decided = 0, 0
	app := startGame(t, fakeSource{snapshot: shot}, 1440, 900)
	app.Press("id:collapse-bottom")
	app.WaitUntil(2*time.Second, func() bool { return app.Exists("id:expand-bottom") })
	bar := app.Find("id:expand-bottom")
	if texts := viewTexts(bar); containsText(texts, "0.0%") || strings.Contains(bar.Props.Label, "0.0%") {
		t.Errorf("collapsed bar texts %q label %q show 0.0%%", texts, bar.Props.Label)
	}
	game = Game{SuccessRate: 0.5, Decided: 4}
	if sub := runsSub(game); !strings.Contains(sub, "50.0%") {
		t.Errorf("runs card sub = %q, want 50.0%%", sub)
	}
}

// B27: a re-run that ends with the same kind as an earlier attempt is news.
func TestFreshEventsTellsReRunAttemptsApart(t *testing.T) {
	first := GameEvent{ID: "1:7", Attempt: 1, Kind: "failure", BrokenCombo: 10}
	_, seen := freshEvents([]GameEvent{first}, nil)
	again := first
	again.Attempt = 2
	fresh, _ := freshEvents([]GameEvent{again}, seen)
	if len(fresh) != 1 {
		t.Fatalf("fresh = %+v, want the re-run", fresh)
	}
}

// B28: an event that left the window just before the memory filled up does not toast again when it returns.
func TestFreshEventsKeepsRecentEventsPastTheLimit(t *testing.T) {
	var seen map[string]int
	for i := 0; i < seenEventLimit/24; i++ {
		batch := make([]GameEvent, 24)
		for j := range batch {
			batch[j] = GameEvent{ID: fmt.Sprintf("old-%d-%d", i, j), Kind: "success"}
		}
		_, seen = freshEvents(batch, seen)
	}
	record := GameEvent{ID: "record", Kind: "success", Record: true}
	_, seen = freshEvents([]GameEvent{record}, seen)
	for i := 0; i < 3; i++ {
		batch := make([]GameEvent, 24)
		for j := range batch {
			batch[j] = GameEvent{ID: fmt.Sprintf("new-%d-%d", i, j), Kind: "success"}
		}
		_, seen = freshEvents(batch, seen)
	}
	if len(seen) > seenEventLimit {
		t.Fatalf("remembers %d keys, want at most %d", len(seen), seenEventLimit)
	}
	if fresh, _ := freshEvents([]GameEvent{record}, seen); len(fresh) != 0 {
		t.Fatalf("returning event is fresh again: %+v", fresh)
	}
}

// B29: a refresh keeps the keyboard focus on the control that had it.
func TestRefreshKeepsKeyboardFocus(t *testing.T) {
	first := fixture()
	second := fixture()
	second.Observatory.Game.Coins = 777
	second.Observatory.Game.Repos[0].Streak = 4
	for _, id := range []string{"id:repo-nsgo", "id:hide-hud", "id:boss-banner", "id:org-link"} {
		t.Run(id, func(t *testing.T) {
			app := webGame(t, &seqSource{shots: []Snapshot{first, second}}, 1440, 900)
			app.Focus(id)
			if !app.Find(id).Focused {
				t.Fatalf("%s not focused", id)
			}
			app.Advance(31 * time.Second)
			app.WaitUntil(5*time.Second, func() bool { return app.Exists("text:777") })
			if !app.Find(id).Focused {
				t.Fatalf("%s lost the keyboard focus on refresh", id)
			}
		})
	}
}

// B30: folding a panel, the HUD or the boss banner from the keyboard moves the focus to the control that unfolds it.
func TestTogglesKeepKeyboardFocus(t *testing.T) {
	for _, pair := range [][2]string{
		{"id:collapse-left", "id:expand-left"},
		{"id:collapse-right", "id:expand-right"},
		{"id:collapse-bottom", "id:expand-bottom"},
		{"id:boss-banner", "id:boss-pill"},
		{"id:hide-hud", "id:show-hud"},
	} {
		t.Run(pair[0], func(t *testing.T) {
			app := webGame(t, fakeSource{snapshot: fixture()}, 1440, 900)
			app.Focus(pair[0])
			app.Key("Enter")
			app.WaitUntil(2*time.Second, func() bool { return app.Exists(pair[1]) })
			if !app.Find(pair[1]).Focused {
				t.Fatalf("%s not focused after pressing %s", pair[1], pair[0])
			}
			app.Key("Enter")
			app.WaitUntil(2*time.Second, func() bool { return app.Exists(pair[0]) })
			if !app.Find(pair[0]).Focused {
				t.Fatalf("%s not focused after pressing %s", pair[0], pair[1])
			}
		})
	}
}

// B32: the peace banner and the legend speak of the default branch, which is not always main.
func TestPeaceBannerAndLegendDoNotAssumeMain(t *testing.T) {
	shot := fixture()
	peace := fixtureNow.Add(-3 * time.Hour)
	shot.Observatory.Game.Boss = nil
	shot.Observatory.Game.PeaceSince = &peace
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return GameRoot(cx, fakeSource{snapshot: shot}) }, nsgotest.Size(1440, 900))
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("text:和平时期") })
	dump := app.Dump()
	for _, phrase := range []string{"main 都是绿的", "main 红了"} {
		if strings.Contains(dump, phrase) {
			t.Errorf("screen says %q, assuming the default branch is main", phrase)
		}
	}
}

// B33: the toast's status region is in place before a toast appears, so screen readers announce it.
func TestToastStatusRegionStaysInPlace(t *testing.T) {
	first := fixture()
	second := fixture()
	second.Observatory.Game.Events = append([]GameEvent{{ID: "1:150", Repo: "nsgo", Workflow: "Check", Branch: "main",
		Kind: "success", At: fixtureNow, DurationSec: 300, XP: 15, Fix: true}}, second.Observatory.Game.Events...)
	app := startGame(t, &seqSource{shots: []Snapshot{first, second}}, 1440, 900)
	if len(app.QueryMounted("id:toast-region")) != 1 {
		t.Fatal("no status region before the first toast")
	}
	region := app.FindMounted("id:toast-region")
	if region.Props.Role != core.RoleStatus {
		t.Fatalf("region role = %v, want status", region.Props.Role)
	}
	app.Advance(31 * time.Second)
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:toast") })
	after := app.Find("id:toast-region")
	if after.ID != region.ID {
		t.Fatalf("status region rebuilt: %d, want %d", after.ID, region.ID)
	}
	if !strings.Contains(strings.Join(viewTexts(after), " "), "修好了") {
		t.Fatalf("region texts = %q, want the toast", viewTexts(after))
	}
	if toast := app.Find("id:toast"); toast.Props.Role == core.RoleStatus {
		t.Fatal("the toast is a second status region inside the first")
	}
}

// B34: a repository row reports whether its site is selected.
func TestRepoRowReportsSelection(t *testing.T) {
	app := startGame(t, fakeSource{snapshot: fixture()}, 1440, 900)
	if app.Find("id:repo-nsgo").Props.Selected {
		t.Fatal("row selected before it was pressed")
	}
	openFocus(t, app, "nsgo")
	if !app.Find("id:repo-nsgo").Props.Selected {
		t.Fatal("open site's row does not report selected")
	}
	if app.Find("id:repo-spruce-app").Props.Selected {
		t.Fatal("another row reports selected")
	}
}

// B36: live progress counts against the expected run time from successful runs, not the last run of any outcome.
func TestLiveProgressIgnoresShortCancelledRuns(t *testing.T) {
	now := fixtureNow
	game := Game{Repos: []GameRepo{{ID: "o/kiln-app", Name: "kiln-app", FullName: "o/kiln-app",
		Workflows: []GameWorkflow{{ID: 5, Name: "CI", State: "running", DurationSec: 11, Progress: 0}}}}}
	event := GameEvent{Kind: "start", Repo: "kiln-app", RepoID: "o/kiln-app", Workflow: "CI", WorkflowID: 5,
		At: now.Add(-60 * time.Second), Progress: 0, ExpectedSec: 6000}
	if got := liveProgress(game, event, now); math.Abs(got-0.01) > 0.001 {
		t.Fatalf("liveProgress = %g, want 0.01", got)
	}
	game.Boss = &GameBoss{Repo: "kiln-app", RepoID: "o/kiln-app", Workflow: "CI", WorkflowID: 5, FixRun: 3, HP: 100}
	event.RunNumber = 3
	game.Events = []GameEvent{event}
	if hp, _, _ := bossState(game, now); hp < 95 {
		t.Fatalf("boss hp = %d after a minute of a 100-minute fix, want about 99", hp)
	}
}

// B37: two workflows of one name each follow their own start event.
func TestSameNamedWorkflowsKeepTheirOwnProgress(t *testing.T) {
	now := fixtureNow
	a := GameWorkflow{ID: 1, Name: "CI", State: "running", Progress: 0}
	b := GameWorkflow{ID: 2, Name: "CI", State: "running", Progress: 0}
	repo := GameRepo{ID: "o/app", Name: "app", FullName: "o/app", Workflows: []GameWorkflow{a, b}}
	game := Game{Repos: []GameRepo{repo}, Events: []GameEvent{
		{Kind: "start", Repo: "app", RepoID: "o/app", Workflow: "CI", WorkflowID: 1, RunNumber: 8, At: now.Add(-30 * time.Second), ExpectedSec: 40},
		{Kind: "start", Repo: "app", RepoID: "o/app", Workflow: "CI", WorkflowID: 2, RunNumber: 9, At: now.Add(-600 * time.Second), ExpectedSec: 1200},
	}}
	if got := workflowProgress(game, repo, b, now); math.Abs(got-0.5) > 0.001 {
		t.Fatalf("workflow B progress = %g, want 0.5", got)
	}
	if got := workflowProgress(game, repo, a, now); math.Abs(got-0.75) > 0.001 {
		t.Fatalf("workflow A progress = %g, want 0.75", got)
	}
	game.Boss = &GameBoss{Repo: "app", RepoID: "o/app", Workflow: "CI", WorkflowID: 2, FixRun: 8, HP: 100}
	if hp, _, _ := bossState(game, now); hp != 100 {
		t.Fatalf("boss on B took run 8 of A: hp %d, want 100", hp)
	}
}

// B38: the HUD's live progress and boss HP move between snapshots, as the city's tags do.
func TestHUDLiveProgressMovesBetweenSnapshots(t *testing.T) {
	shot := fixture()
	game := &shot.Observatory.Game
	game.Events[0].At = fixtureNow.Add(-20 * time.Second)
	game.Events[0].ExpectedSec = 120
	app := startGame(t, fakeSource{snapshot: shot}, 1440, 900)
	before := app.Find("id:boss-banner").Props.Label
	row := strings.Join(viewTexts(app.Find("id:event-2:141")), " ")
	app.Advance(25 * time.Second)
	if after := app.Find("id:boss-banner").Props.Label; after == before {
		t.Errorf("boss banner still %q after 25 s", after)
	}
	if after := strings.Join(viewTexts(app.Find("id:event-2:141")), " "); after == row {
		t.Errorf("start event row still %q after 25 s", after)
	}
}

// B39: a zoomed site keeps its roof and tag inside the clipped viewport.
func TestFocusZoomKeepsTheTagInside(t *testing.T) {
	for _, c := range []struct {
		w, h  float32
		level int
	}{{1440, 800, 1}, {1440, 900, 3}, {1366, 600, 1}, {1366, 600, 6}} {
		game := sceneGame()
		for i := range game.Repos {
			game.Repos[i].Level = c.level
		}
		_, vy, _, _ := cityViewport(c.w, c.h, false, true, true, true, true, 0)
		d := core.NewDrawing(nil)
		drawCity(d, core.Size{Width: core.Points(c.w), Height: core.Points(c.h)}, game, game.Repos[0].ID, 0, true, 0, 1.15, nil,
			false, true, true, true, true, 0, fixtureNow)
		found := false
		for i, op := range d.Ops {
			if d.OpText(&d.Ops[i]) == game.Repos[0].Name {
				found = true
				if top := op.Y - 11; top < vy {
					t.Errorf("%gx%g level %d: tag top %g above the clip at %g", c.w, c.h, c.level, top, vy)
				}
			}
		}
		if !found {
			t.Errorf("%gx%g level %d: selected site's tag not drawn", c.w, c.h, c.level)
		}
	}
}

// B40: the city viewport follows folded side panels.
func TestCityViewportFollowsFoldedPanels(t *testing.T) {
	x, _, vw, _ := cityViewport(1440, 900, false, true, true, false, true, 0)
	if x != 20+46+14 || x+vw != 1440-20-352-14 {
		t.Errorf("left folded: viewport %g..%g, want %d..%d", x, x+vw, 20+46+14, 1440-20-352-14)
	}
	x, _, vw, _ = cityViewport(1440, 900, false, true, true, true, false, 0)
	if x != 20+302+14 || x+vw != 1440-20-46-14 {
		t.Errorf("right folded: viewport %g..%g, want %d..%d", x, x+vw, 20+302+14, 1440-20-46-14)
	}
}

// B41: turning reduced motion on finishes the intro and the celebrations instead of freezing them.
func TestReducedMotionSettlesTheIntroAndEffects(t *testing.T) {
	var ui *gameUI
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		ui = newGameUI(cx)
		return core.View{}
	})
	ui.beginIntro()
	ui.scene.addCelebrations([]GameEvent{{Kind: "success", Repo: "r", XP: 12}}, Game{Repos: []GameRepo{{Name: "r", Level: 1}}}, 0)
	for i := 0; i < 33; i++ {
		ui.frame(false)
	}
	if !ui.introActive || ui.rotation.Get() == 0 {
		t.Fatal("intro did not start")
	}
	ui.frame(true)
	if ui.introActive || ui.rotation.Get() != 0 {
		t.Errorf("intro active %v at %g after reduced motion, want finished at 0", ui.introActive, ui.rotation.Get())
	}
	if n := len(ui.scene.effectsSnapshot()); n != 0 {
		t.Errorf("%d effects left painted under reduced motion", n)
	}
}

// B42: a page open for a week still animates every frame.
func TestAnimationClockKeepsPrecision(t *testing.T) {
	game := sceneGame()
	game.Repos[0].Status = "running"
	game.Repos[0].Running = 1
	week := 7 * 24 * 3600 * sceneFPS
	draw := func(anim int) []string {
		d := core.NewDrawing(nil)
		drawCity(d, core.Size{Width: 1440, Height: 900}, game, "", anim, false, 0, 1.15, nil, false, true, true, true, true, 0, fixtureNow)
		out := make([]string, 0, len(d.Ops))
		for _, op := range d.Ops {
			out = append(out, fmt.Sprint(op.X, op.Y, op.X1, op.Y1, op.W, op.H))
		}
		return out
	}
	if reflect.DeepEqual(draw(week), draw(week+1)) {
		t.Fatal("two frames a week in draw the same scene")
	}
	scene := &cityScene{}
	scene.addCelebrations([]GameEvent{{Kind: "success", Repo: "r", XP: 12}}, Game{Repos: []GameRepo{{Name: "r", Level: 1}}}, week)
	boss := Game{Boss: &GameBoss{Repo: "r", Workflow: "CI"}}
	bossScaleFor(scene, boss, week, false)
	if s := bossScaleFor(scene, boss, week+sceneFPS, false); s != 1.15 {
		t.Fatalf("boss scale a second after it appeared = %g, want 1.15", s)
	}
}

// B43: the floor under construction grows with the live progress the tag shows.
func TestGhostFloorFollowsLiveProgress(t *testing.T) {
	repo := GameRepo{ID: "o/r", Name: "r", FullName: "o/r", Status: "running",
		Workflows: []GameWorkflow{{ID: 1, Name: "CI", State: "running", Progress: 0.1}}}
	game := Game{Repos: []GameRepo{repo}, Events: []GameEvent{{Kind: "start", Repo: "r", RepoID: "o/r", Workflow: "CI", WorkflowID: 1,
		At: fixtureNow.Add(-320 * time.Second), Progress: 0.1, ExpectedSec: 400}}}
	if got := ghostProgress(game, repo, fixtureNow); math.Abs(got-0.8) > 0.001 {
		t.Fatalf("ghost progress = %g, want the live 0.8", got)
	}
}

// B44: the HUD clock follows the wall clock, not a count of frames.
func TestHUDClockFollowsTheWallClock(t *testing.T) {
	app := startGame(t, fakeSource{snapshot: fixture()}, 1440, 900)
	for i := 0; i < 3; i++ {
		app.Advance(time.Second)
		want := fmtClock(app.Clock.WallTime())
		if !containsText(viewTexts(app.Find("id:clock-card")), want) {
			t.Fatalf("clock card %q, want %s", viewTexts(app.Find("id:clock-card")), want)
		}
	}
}

// B45: events and the boss find their repository by full name, so same-named repositories of two orgs stay apart.
func TestSameNamedReposInTwoOrgsStayApart(t *testing.T) {
	ours := GameRepo{ID: "nsgo-dev/app", Name: "app", FullName: "nsgo-dev/app", Status: "failure"}
	theirs := GameRepo{ID: "other/app", Name: "app", FullName: "other/app", Status: "running",
		Workflows: []GameWorkflow{{ID: 9, Name: "CI", State: "running", Progress: 0.1}}}
	boss := &GameBoss{Repo: "app", RepoID: "nsgo-dev/app", Workflow: "CI", WorkflowID: 3}
	if matchesBoss(boss, theirs) || !matchesBoss(boss, ours) {
		t.Fatal("the boss sits on both same-named repositories")
	}
	game := Game{Repos: []GameRepo{ours, theirs}, Events: []GameEvent{
		{Kind: "start", Repo: "app", RepoID: "nsgo-dev/app", Workflow: "CI", WorkflowID: 9, At: fixtureNow.Add(-100 * time.Second), ExpectedSec: 200},
	}}
	if got := workflowProgress(game, theirs, theirs.Workflows[0], fixtureNow); got != 0.1 {
		t.Fatalf("other/app progress = %g from nsgo-dev/app's run, want its own 0.1", got)
	}
}
