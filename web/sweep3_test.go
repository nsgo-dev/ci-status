package main

import (
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// cityDrawing returns the city canvas's last drawing.
func cityDrawing(t *testing.T, app *nsgotest.App) *core.Drawing {
	t.Helper()
	scene := app.Find("id:city-scene")
	if scene == nil || scene.Drawing == nil || len(scene.Drawing.Ops) == 0 {
		t.Fatal("city scene not drawn")
	}
	return scene.Drawing
}

// B03: the boss tag of a focused site stays inside the clipped viewport all the way round its orbit.
func TestFocusZoomKeepsTheBossTagInside(t *testing.T) {
	for _, c := range []struct {
		w, h  float32
		level int
	}{{1440, 800, 1}, {1366, 600, 1}, {1366, 768, 2}, {1440, 900, 1}} {
		game := sceneGame()
		for i := range game.Repos {
			game.Repos[i].Level = c.level
		}
		game.Boss = &GameBoss{Repo: game.Repos[0].Name, RepoID: game.Repos[0].ID, Workflow: "CI", Name: "构建虫", HP: 60}
		_, vy, _, _ := cityViewport(c.w, c.h, false, true, true, true, true, 0)
		highest := float32(1e9)
		for anim := 0; anim < 16*sceneFPS; anim += 3 {
			d := core.NewDrawing(nil)
			drawCity(d, core.Size{Width: core.Points(c.w), Height: core.Points(c.h)}, game, game.Repos[0].ID, anim, false, 0, 1.15, nil,
				false, true, true, true, true, 0, fixtureNow)
			for i, op := range d.Ops {
				if d.OpText(&d.Ops[i]) == game.Boss.Name {
					highest = min(highest, op.Y-11)
				}
			}
		}
		if highest == 1e9 {
			t.Errorf("%gx%g level %d: boss tag not drawn", c.w, c.h, c.level)
		} else if highest < vy {
			t.Errorf("%gx%g level %d: boss tag top reaches %g, above the clip at %g", c.w, c.h, c.level, highest, vy)
		}
	}
}

// B04: the city's viewport starts below the top bar as it is laid out, so the expanded boss banner does not cover a site's tag.
func TestCityViewportClearsTheBossBanner(t *testing.T) {
	for _, size := range [][2]core.Points{{1440, 900}, {1280, 800}, {1100, 760}} {
		app := startGame(t, fakeSource{snapshot: fixture()}, size[0], size[1])
		banner := app.Find("id:boss-banner").WindowFrame()
		bottom := float32(banner.Origin.Y + banner.Size.Height)
		openFocus(t, app, "nsgo")
		app.Advance(100 * time.Millisecond)
		found := false
		city := cityDrawing(t, app)
		for i, op := range city.Ops {
			if city.OpText(&city.Ops[i]) == "nsgo" {
				found = true
				if top := op.Y - 11; top < bottom {
					t.Errorf("%v: focused tag top %g under the banner ending at %g", size, top, bottom)
				}
			}
		}
		if !found {
			t.Errorf("%v: focused site's tag not drawn", size)
		}
	}
	// The overview keeps the tall back sites' tags below the banner too.
	for _, size := range [][2]core.Points{{1100, 700}, {1000, 650}, {1440, 900}} {
		shot := fixture()
		game := &shot.Observatory.Game
		for i := range game.Repos {
			game.Repos[i].Level = 6
		}
		game.Repos = append(game.Repos, sceneGame().Repos[:6]...)
		app := startGame(t, fakeSource{snapshot: shot}, size[0], size[1])
		app.Advance(4 * time.Second)
		banner := app.Find("id:boss-banner").WindowFrame()
		bottom := float32(banner.Origin.Y + banner.Size.Height)
		city := cityDrawing(t, app)
		for i, op := range city.Ops {
			text := city.OpText(&city.Ops[i])
			for _, repo := range game.Repos {
				if text == repo.Name && op.Y-11 < bottom {
					t.Errorf("%v: overview tag %s top %g under the banner ending at %g", size, repo.Name, op.Y-11, bottom)
				}
			}
		}
	}
}

// B05: a long actor name does not squeeze an event row's headline away on the narrow desktop layout.
func TestEventRowKeepsTheHeadlineBesideALongActor(t *testing.T) {
	shot := fixture()
	for i := range shot.Observatory.Game.Events {
		shot.Observatory.Game.Events[i].Actor = "github-actions[bot]"
	}
	app := startGame(t, fakeSource{snapshot: shot}, 1000, 800)
	for _, event := range shot.Observatory.Game.Events {
		row := app.Find("id:event-" + event.ID)
		headline := findText(row, event.Repo)
		if headline == nil {
			t.Fatalf("event %s: no headline in %q", event.ID, viewTexts(row))
		}
		if w := headline.WindowFrame().Size.Width; w < 60 {
			t.Errorf("event %s: headline %g pt wide", event.ID, w)
		}
		if ago := strings.Join(viewTexts(row), " "); !strings.Contains(ago, "前") && !strings.Contains(ago, "施工中") {
			t.Errorf("event %s: row %q lost its time", event.ID, ago)
		}
	}
}

// findText finds the first text view under v whose text starts with prefix.
func findText(v *nsgotest.View, prefix string) *nsgotest.View {
	if v == nil {
		return nil
	}
	if v.Text != "" && strings.HasPrefix(v.Text, prefix) {
		return v
	}
	for _, child := range v.Children {
		if found := findText(child, prefix); found != nil {
			return found
		}
	}
	return nil
}

// B07: the peace banner's duration follows the clock between snapshots.
func TestPeaceDurationTicks(t *testing.T) {
	shot := fixture()
	peace := fixtureNow.Add(-5 * time.Second)
	shot.Observatory.Game.Boss = nil
	shot.Observatory.Game.PeaceSince = &peace
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return GameRoot(cx, fakeSource{snapshot: shot}) },
		nsgotest.Size(1440, 900), nsgotest.WallTime(fixtureNow))
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("text:和平时期") })
	before := strings.Join(viewTexts(app.Find("id:game-title")), " ")
	app.Advance(10 * time.Second)
	after := strings.Join(viewTexts(app.Find("id:game-title")), " ")
	if after == before {
		t.Fatalf("peace banner still %q after 10 s", after)
	}
}

// B10: under reduced motion the city's live progress still moves between snapshots.
func TestReducedMotionCityProgressMoves(t *testing.T) {
	shot := fixture()
	game := &shot.Observatory.Game
	game.Events[0].At = fixtureNow.Add(-20 * time.Second)
	game.Events[0].ExpectedSec = 120
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { return GameRoot(cx, fakeSource{snapshot: shot}) },
		nsgotest.Size(1440, 900), nsgotest.WallTime(fixtureNow), nsgotest.Environment(core.Environment{ReduceMotion: true}))
	app.WaitUntil(5*time.Second, func() bool { return app.Exists("id:org-card") && strings.Contains(app.Dump(), "构建虫") })
	texts := func() string {
		var out []string
		for _, text := range drawnTexts(cityDrawing(t, app)) {
			if strings.HasSuffix(text, "%") || strings.HasPrefix(text, "HP ") {
				out = append(out, text)
			}
		}
		return strings.Join(out, " ")
	}
	before := texts()
	if before == "" {
		t.Fatal("no progress or HP drawn")
	}
	app.Advance(25 * time.Second)
	if after := texts(); after == before {
		t.Fatalf("city progress and HP still %q after 25 s", after)
	}
}

// B13: an older event that moves into the feed because a newer one left it is not news.
func TestFreshEventsIgnoresOlderEventsMovingIntoTheFeed(t *testing.T) {
	e1 := GameEvent{ID: "1", Kind: "start"}
	e2 := GameEvent{ID: "2", Kind: "success"}
	e3 := GameEvent{ID: "3", Kind: "failure"}
	old := GameEvent{ID: "0", Kind: "success", Fix: true}
	_, seen := freshEvents([]GameEvent{e1, e2, e3}, nil)
	fresh, seen := freshEvents([]GameEvent{e2, e3, old}, seen)
	if len(fresh) != 0 {
		t.Fatalf("fresh = %+v, want nothing: the older event only moved up", fresh)
	}
	news := GameEvent{ID: "4", Kind: "success"}
	late := GameEvent{ID: "5", Kind: "failure"}
	fresh, _ = freshEvents([]GameEvent{news, e2, late, e3, old}, seen)
	if len(fresh) != 2 || fresh[0].ID != "5" || fresh[1].ID != "4" {
		t.Fatalf("fresh = %+v, want the new events 5 and 4", fresh)
	}
}

// B19: closing the site detail card from the keyboard hands the focus back to the site's row.
func TestClosingTheFocusCardKeepsKeyboardFocus(t *testing.T) {
	app := webGame(t, fakeSource{snapshot: fixture()}, 1440, 900)
	openFocus(t, app, "nsgo")
	app.Focus("id:close-focus")
	app.Key("Enter")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:focus-card") })
	if !app.Find("id:repo-nsgo").Focused {
		t.Fatal("focus dropped when the detail card closed")
	}
}

// B24: a quest completed again on a later JST day toasts even when no snapshot showed it undone in between.
func TestNewlyDoneToastsAgainOnALaterDay(t *testing.T) {
	quests := []GameQuest{{Key: "ok", Done: true}}
	fresh, done := newlyDone(quests, nil, "2026-12-08")
	if len(fresh) != 1 {
		t.Fatalf("day 1: fresh = %d, want 1", len(fresh))
	}
	if fresh, done = newlyDone(quests, done, "2026-12-08"); len(fresh) != 0 {
		t.Fatalf("day 1 again: fresh = %d, want 0", len(fresh))
	}
	if fresh, _ = newlyDone(quests, done, "2026-12-09"); len(fresh) != 1 {
		t.Fatalf("day 2: fresh = %d, want 1", len(fresh))
	}
}

// A short desktop window that fits the city between the bars keeps it there when the boss banner pushes the middle row down.
func TestBossBannerOnAShortWindowKeepsTheCityBetweenTheBars(t *testing.T) {
	const bannerTop = 170
	for _, h := range []float32{515, 540, 549} {
		_, y, _, vh := cityViewport(1280, h, false, true, true, true, true, bannerTop)
		if y != bannerTop || vh != h-bannerTop-220 {
			t.Errorf("h=%g: city at y=%g height %g, want it between the banner and the bottom bar (y=%d, height %g)", h, y, vh, bannerTop, h-bannerTop-220)
		}
	}
	// A window too short for the bars even without the banner still draws the city full height.
	if _, y, _, vh := cityViewport(1280, 500, false, true, true, true, true, bannerTop); y != 0 || vh != 500 {
		t.Errorf("h=500: city at y=%g height %g, want full height", y, vh)
	}
}

// Closing the detail card while the repo list is folded moves the focus to the strip that unfolds it, as the site's row is not in the tree.
func TestClosingTheFocusCardWithTheListFoldedKeepsKeyboardFocus(t *testing.T) {
	app := webGame(t, fakeSource{snapshot: fixture()}, 1440, 900)
	openFocus(t, app, "nsgo")
	app.Press("id:collapse-left")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:repo-nsgo") && app.Exists("id:expand-left") })
	app.Focus("id:close-focus")
	app.Key("Enter")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:focus-card") })
	if !app.Find("id:expand-left").Focused {
		t.Fatal("focus dropped when the detail card closed with the repo list folded")
	}
}
