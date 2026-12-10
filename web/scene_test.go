package main

import (
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

func TestHeatLevel(t *testing.T) {
	cases := []struct {
		count int
		want  int
	}{
		{0, 0}, {1, 1}, {3, 1}, {4, 2}, {7, 2}, {8, 3}, {10, 3}, {11, 4}, {40, 4},
	}
	for _, c := range cases {
		if got := heatLevel(c.count); got != c.want {
			t.Fatalf("heatLevel(%d) = %d, want %d", c.count, got, c.want)
		}
	}
}

func TestCityViewport(t *testing.T) {
	cases := []struct {
		name          string
		w, h          float32
		embedded, hud bool
		x, y, vw, vh  float32
	}{
		{"wide", 1440, 920, false, true, 336, 135, 718, 565},
		{"medium", 1024, 900, false, true, 286, 135, 452, 545},
		{"hidden hud", 1440, 920, false, false, 0, 0, 1440, 870},
		{"embedded", 760, 420, true, true, 0, 0, 760, 356},
	}
	for _, c := range cases {
		x, y, vw, vh := cityViewport(c.w, c.h, c.embedded, c.hud, true, true, true, 0)
		if x != c.x || y != c.y || vw != c.vw || vh != c.vh {
			t.Fatalf("%s: got (%g,%g,%g,%g), want (%g,%g,%g,%g)", c.name, x, y, vw, vh, c.x, c.y, c.vw, c.vh)
		}
	}
}

func TestBuildingHitCoversProjectedBase(t *testing.T) {
	p := iso{s: 23, ox: 700, oy: 400}
	b := cityBuilding{repo: GameRepo{ID: "org/repo"}, bx: -4, bz: -6, height: 2.6}
	hit := buildingHit(p, b)
	cx, cy := p.point(b.bx, 0, b.bz)
	if cx < hit.x0 || cx > hit.x1 || cy < hit.y0 || cy > hit.y1 {
		t.Fatalf("base (%g,%g) outside hit box %+v", cx, cy, hit)
	}
	if hit.id != "org/repo" {
		t.Fatalf("hit id = %q", hit.id)
	}
}

func TestEventToastsOrder(t *testing.T) {
	ev := GameEvent{
		Kind: "success", Repo: "org/repo", Workflow: "Site", DurationSec: 95,
		Fix: true, LevelUp: 3, Combo: 10, Record: true, BossKill: true, BossName: "404 虫",
	}
	got := eventToasts(ev)
	want := []string{"力挽狂澜", "工地升级", "连击", "新纪录", "BOSS 击杀"}
	if len(got) != len(want) {
		t.Fatalf("got %d toasts, want %d", len(got), len(want))
	}
	for i, kicker := range want {
		if got[i].kicker != kicker {
			t.Fatalf("toast %d kicker = %q, want %q", i, got[i].kicker, kicker)
		}
	}
}

func TestToastQueueLimitAndLifetime(t *testing.T) {
	now := time.Now()
	var q toastQueue
	for i := 0; i < 6; i++ {
		q = enqueueToasts(q, toastItem{kicker: "k"})
	}
	if len(q.queue) != toastQueueLimit {
		t.Fatalf("queue length = %d, want %d", len(q.queue), toastQueueLimit)
	}
	q, changed := advanceToasts(q, now)
	if !changed || q.current == nil {
		t.Fatal("first advance should show a toast")
	}
	if !q.until.Equal(now.Add(toastLifetime)) {
		t.Fatalf("until = %v, want %v", q.until, now.Add(toastLifetime))
	}
	q, changed = advanceToasts(q, now.Add(time.Second))
	if changed || q.current == nil {
		t.Fatal("a live toast should stay")
	}
	q, changed = advanceToasts(q, now.Add(4*time.Second))
	if !changed || q.current == nil {
		t.Fatal("an expired toast should be replaced")
	}
}

func TestFreshEventsKeepsFirstLoadQuiet(t *testing.T) {
	events := []GameEvent{
		{ID: "b", Kind: "success"},
		{ID: "a", Kind: "failure"},
	}
	seen := map[string]int{"a/0/failure": 1, "b/0/success": 1}
	fresh, next := freshEvents(events, seen)
	if len(fresh) != 0 {
		t.Fatalf("fresh = %d, want 0", len(fresh))
	}
	if _, ok := next["a/0/failure"]; !ok {
		t.Fatalf("next = %+v", next)
	}
	if _, ok := next["b/0/success"]; !ok {
		t.Fatalf("next = %+v", next)
	}
}

func TestIsoProjectionMatchesTheDesignCamera(t *testing.T) {
	p := makeIso(23, 0, 0, math.Pi/4)
	x, y := p.point(1, 0, 0)
	if math.Abs(float64(x)-isoA*23) > 0.01 || math.Abs(float64(y)-isoB*23) > 0.01 {
		t.Fatalf("projection = (%g,%g), want (%g,%g)", x, y, isoA*23, isoB*23)
	}
	x, y = p.point(0, 1, 0)
	if math.Abs(float64(x)) > 0.01 || math.Abs(float64(y)+isoC*23) > 0.01 {
		t.Fatalf("height projection = (%g,%g)", x, y)
	}
}

func TestCelebrationsRaiseEffectsAndStayCapped(t *testing.T) {
	game := Game{Repos: []GameRepo{{Name: "repo", Level: 2}}}
	scene := &cityScene{}
	scene.addCelebrations([]GameEvent{{Kind: "success", Repo: "repo", XP: 12, LevelUp: 2}}, game, 30)
	if len(scene.effects) < 4 {
		t.Fatalf("effects = %d, want at least 4", len(scene.effects))
	}
	for i := 0; i < 40; i++ {
		scene.addCelebrations([]GameEvent{{Kind: "success", Repo: "repo", XP: 12}}, game, 60+i)
	}
	if len(scene.effects) > effectLimit {
		t.Fatalf("effects = %d, want at most %d", len(scene.effects), effectLimit)
	}
}

func TestIsoFacesFollowTheCamera(t *testing.T) {
	cases := []struct {
		az float64
		xf float32
		zf float32
	}{
		{math.Pi / 4, 1, 1},
		{3 * math.Pi / 4, -1, 1},
		{5 * math.Pi / 4, -1, -1},
		{7 * math.Pi / 4, 1, -1},
	}
	for _, c := range cases {
		p := makeIso(1, 0, 0, float32(c.az))
		if p.xFace != c.xf || p.zFace != c.zf {
			t.Fatalf("az %v: faces = (%g,%g), want (%g,%g)", c.az, p.xFace, p.zFace, c.xf, c.zf)
		}
	}
}

func TestSiteDepthFollowsRotation(t *testing.T) {
	game := Game{Repos: []GameRepo{{ID: "a", Name: "a", Level: 1}, {ID: "b", Name: "b", Level: 1}}}
	depth := func(sin, cos float32) (float32, float32) {
		var a, b float32
		for _, prop := range cityProps(game, "", sin, cos) {
			if prop.building == nil {
				continue
			}
			if prop.building.repo.ID == "a" {
				a = prop.depth
			} else {
				b = prop.depth
			}
		}
		return a, b
	}
	a, b := depth(float32(math.Sqrt2/2), float32(math.Sqrt2/2))
	if a >= b {
		t.Fatalf("at 45 degrees a=%g b=%g, want a behind b", a, b)
	}
	a, b = depth(float32(-math.Sqrt2/2), float32(-math.Sqrt2/2))
	if a <= b {
		t.Fatalf("at 225 degrees a=%g b=%g, want a in front of b", a, b)
	}
}

func TestBossPoseFollowsTheDesignOrbit(t *testing.T) {
	b := cityBuilding{bx: 2, bz: -3}
	pose := bossPoseOf(b, 0)
	wantX := float32(2) + 2.4*float32(math.Cos(0.8))
	wantZ := float32(-3) + 2.4*float32(math.Sin(0.8))
	if math.Abs(float64(pose.x-wantX)) > 1e-4 || math.Abs(float64(pose.z-wantZ)) > 1e-4 {
		t.Fatalf("pose = (%g,%g), want (%g,%g)", pose.x, pose.z, wantX, wantZ)
	}
	if math.Abs(float64(pose.yaw+0.8)) > 1e-4 {
		t.Fatalf("yaw = %g, want %g", pose.yaw, -0.8)
	}
}

func TestBossScaleGrowsFromAPoint(t *testing.T) {
	scene := &cityScene{}
	game := Game{Boss: &GameBoss{Repo: "repo", Workflow: "CI"}}
	if got := bossScaleFor(scene, game, 0, false); got > 0.02 {
		t.Fatalf("first frame scale = %g, want about 0.01", got)
	}
	if got := bossScaleFor(scene, game, sceneFPS, false); math.Abs(float64(got-1.15)) > 1e-4 {
		t.Fatalf("after a second scale = %g, want 1.15", got)
	}
}

func TestDragRotationFollowsPointer(t *testing.T) {
	cx := core.NewRoot(core.RootOptions{})
	defer cx.Dispose()
	ui := &gameUI{cx: cx, rotation: core.NewSignal(cx, float32(0))}

	// Front corner at the design angle sits directly below the origin (x == 0, depth > 0).
	frontX := func(rot float32) float32 {
		p := makeIso(23, 0, 0, float32(math.Pi/4)+rot)
		sx, _ := p.point(10, 0, 10)
		return sx
	}
	baseX := frontX(0)

	ui.rotate(core.PanEvent{Phase: core.GestureBegan})
	ui.rotate(core.PanEvent{Phase: core.GestureChanged, Translation: core.Point{X: 100}})
	if got := frontX(ui.rotation.Get()); got <= baseX {
		t.Fatalf("dragging right moved front corner to x=%g (base %g), want right", got, baseX)
	}
	ui.rotate(core.PanEvent{Phase: core.GestureEnded, Velocity: core.Point{X: 400}})
	if ui.fling <= 0 {
		t.Fatalf("flinging right set fling=%g, want > 0", ui.fling)
	}

	ui.rotation.Set(0)
	ui.rotate(core.PanEvent{Phase: core.GestureBegan})
	ui.rotate(core.PanEvent{Phase: core.GestureChanged, Translation: core.Point{X: -100}})
	if got := frontX(ui.rotation.Get()); got >= baseX {
		t.Fatalf("dragging left moved front corner to x=%g (base %g), want left", got, baseX)
	}
	ui.rotate(core.PanEvent{Phase: core.GestureEnded, Velocity: core.Point{X: -400}})
	if ui.fling >= 0 {
		t.Fatalf("flinging left set fling=%g, want < 0", ui.fling)
	}
}
