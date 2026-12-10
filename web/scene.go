package main

import (
	"fmt"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	isoA = 0.70710678 // cos(45°), the camera azimuth
	isoB = 0.39930718 // sin(45°) · sin(camera elevation)
	isoC = 0.82533561 // cos(camera elevation)
	isoE = 0.56464247 // sin(camera elevation)

	gridCols = 25
	gridRows = 15
)

// buildingPositions are the grid cells of the eight construction sites. The
// order follows the repository order, so the first repository takes the
// left plot.
var buildingPositions = [8][2]int{
	{3, 3}, {8, 1}, {17, 1}, {22, 4}, {21, 11}, {15, 13}, {8, 13}, {3, 10},
}

var accentColors = []core.Color{
	core.RGB(0x4493F8), core.RGB(0xAB7DF8), core.RGB(0xF778BA), core.RGB(0xE3B341),
	core.RGB(0x3FB950), core.RGB(0xDB6D28), core.RGB(0x56D4DD), core.RGB(0x8B949E),
}

type cityHit struct {
	id     string
	x0, y0 float32
	x1, y1 float32
}

type cityScene struct {
	mu       sync.Mutex
	hits     []cityHit
	effects  []cityEffect
	bossKey  string
	bossSeen int
}

const (
	effectBurst = iota + 1
	effectCoins
	effectText
	effectRing

	effectBurstLife = 1.1
	effectCoinsLife = 1.3
	effectTextLife  = 1.8
	effectRingLife  = 0.9
	effectLimit     = 32
)

type cityEffect struct {
	kind int
	// at is the animation frame the effect started on.
	at    int
	x, y  float32
	z     float32
	color core.Color
	text  string
	big   bool
	seed  int
}

// cityStage lets a horizontal drag turn the city before the canvas sees a
// press, so a click still opens a site and a vertical drag still scrolls.
func cityStage(ui *gameUI, embedded bool) core.Node {
	return core.View{
		Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0),
			Width: core.Pct(100), Height: core.Pct(100)},
		PanActivation: core.PanActivation{ActiveOffsetX: core.Points(8), FailOffsetY: core.Points(40)},
		OnPan:         func(event core.PanEvent) { ui.rotate(event) },
		Children:      []core.Node{cityCanvas(ui, embedded)},
	}
}

// cityCanvas draws the isometric construction site. On wide layouts the
// canvas fills the window and the site is fitted between the side panels; on
// narrow layouts the canvas lives inside the scrolling column.
func cityCanvas(ui *gameUI, embedded bool) core.Node {
	if ui.scene == nil {
		ui.scene = &cityScene{}
	}
	scene := ui.scene
	return core.Canvas{TestID: "city-scene", Label: "CI 建造场景：每栋楼是一个仓库，地面是近 7 天运行热力图",
		Style: core.Style{Position: core.Absolute, ZIndex: 0, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0),
			Width: core.Pct(100), Height: core.Pct(100)},
		Draw: func(d *core.Drawing, size core.Size) {
			game := gameData(ui)
			// The live clock redraws the tags' progress and the boss's hit points every second, also under reduced motion, where the animation clock stands still.
			now := ui.liveNow()
			effects := scene.effectsSnapshot()
			hits := drawCity(d, size, game, ui.selected.Get(), ui.anim.Get(), ui.Reduce(), ui.rotation.Get(),
				bossScaleFor(scene, game, ui.anim.Get(), ui.Reduce()), effects, embedded, ui.hud.Get(), ui.bottom.Get(), ui.left.Get(), ui.right.Get(), ui.midTop.Get(), now)
			scene.mu.Lock()
			scene.hits = hits
			scene.mu.Unlock()
		},
		OnPress: func(event core.PressEvent) {
			x, y := float32(event.Position.X), float32(event.Position.Y)
			scene.mu.Lock()
			defer scene.mu.Unlock()
			if id, ok := hitAt(scene.hits, x, y); ok {
				if ui.selected.Get() == id {
					ui.selected.Set("")
				} else {
					ui.selected.Set(id)
				}
				return
			}
			ui.selected.Set("")
		}}
}

// iso projects world coordinates onto the canvas with the design's orthographic
// camera: 45° azimuth, 0.6 rad elevation.
type iso struct {
	s            float32 // screen pixels per world unit
	ox, oy       float32
	sinAz, cosAz float32
	xFace, zFace float32 // +1 or -1: the box faces toward the camera
}

func makeIso(s, ox, oy, az float32) iso {
	sin, cos := float32(math.Sin(float64(az))), float32(math.Cos(float64(az)))
	xf, zf := float32(1), float32(1)
	if cos < 0 {
		xf = -1
	}
	if sin < 0 {
		zf = -1
	}
	return iso{s: s, ox: ox, oy: oy, sinAz: sin, cosAz: cos, xFace: xf, zFace: zf}
}

func (p iso) point(x, y, z float32) (float32, float32) {
	return p.ox + (x*p.sinAz-z*p.cosAz)*p.s,
		p.oy + (x*p.cosAz+z*p.sinAz)*isoE*p.s - y*isoC*p.s
}

// foldedPanel is the width of a side panel folded to its strip.
const foldedPanel = 46

// minCityHeight is the least height between the top and bottom bars the city is fitted into; a shorter window draws it full height behind the bars.
const minCityHeight = 160

// cityViewport returns the rectangle the site is fitted into, between the side panels as they are, open or folded.
func cityViewport(w, h float32, embedded, hud, bottom, left, right bool, top float32) (x, y, vw, vh float32) {
	if embedded {
		return 0, 0, w, h - 64
	}
	if !hud {
		return 0, 0, w, h - 50
	}
	// The side panels' flex bases, which they never shrink below.
	sideL, sideR := float32(302), float32(352)
	if w <= 1180 {
		sideL, sideR = 252, 252
	}
	if !left {
		sideL = foldedPanel
	}
	if !right {
		sideR = foldedPanel
	}
	x, vw = 20+sideL+14, w-40-sideL-sideR-28
	// The middle row starts below the top bar at top, as laid out: 135, or lower while the boss banner is open; before the first layout it is taken as 135. The bottom bar with its gap and padding takes 220, or 66 when folded.
	if top <= 0 {
		top = 135
	}
	reserve := float32(220)
	if !bottom {
		reserve = 66
	}
	y, vh = top, h-top-reserve
	// A window too short for both bars still shows the city, at full height behind them. Whether it is too short is judged with the top bar alone (135), so opening the boss banner on a window that fits the city between the bars only makes the city shorter, unless that leaves it almost nothing.
	if h-135-reserve < minCityHeight || vh < minCityHeight/2 {
		y, vh = 0, h
	}
	return x, y, vw, vh
}

// sceneWrap is the animation frames after which the scene's phase clock starts over: an hour, so a float32 still tells frames apart on a page open for weeks. The wrap is one jump an hour; effects and the boss's entrance count frames and never see it.
const sceneWrap = sceneFPS * 3600

// sceneSeconds is the phase clock the scene's looping animations run on.
func sceneSeconds(anim int) float32 {
	return float32(anim%sceneWrap) / sceneFPS
}

func drawCity(d *core.Drawing, size core.Size, game Game, selected string, anim int, reduced bool, rotation float32, bossScale float32, effects []cityEffect, embedded, hud, bottom, left, right bool, top float32, now time.Time) []cityHit {
	w, h := float32(size.Width), float32(size.Height)
	if w <= 0 || h <= 0 {
		return nil
	}
	d.SetFillColor(gBg)
	d.FillRect(0, 0, w, h)

	vx, vy, vw, vh := cityViewport(w, h, embedded, hud, bottom, left, right, top)
	if vw <= 80 || vh <= 80 {
		return nil
	}
	s := vw / 31
	if f := vh / 18.5; f < s {
		s = f
	}
	if s <= 0 {
		return nil
	}
	centerY := vy + vh/2
	if embedded {
		centerY = vy + h*0.54
	}
	t := sceneSeconds(anim)
	az := float32(math.Pi/4) + rotation
	p := makeIso(s, vx+vw/2, centerY+isoC*0.6*s, az)
	// A hidden HUD hides the detail card too, so the city shows whole.
	focusMode := !embedded && hud && selected != ""
	// A focused site zooms in and keeps clear of the detail card below.
	if focusMode {
		for i, repo := range sceneRepos(game, selected) {
			if repo.ID != selected {
				continue
			}
			pos := buildingPositions[i%len(buildingPositions)]
			bx, bz := float32(pos[0]-12), float32(pos[1]-7)
			s *= 1.85
			tx, ty := vx+vw/2, vy+(vh-280)/2
			p = makeIso(s, 0, 0, az)
			sx, sy := p.point(bx, 1.6, bz)
			p.ox, p.oy = tx-sx, ty-sy
			// The site's tag is the highest thing drawn for it, 41 points above its anchor; it stays inside the clip, even where that leaves less room above the detail card.
			_, tagY := p.point(bx, siteHeight(repo.Level)+1.92, bz)
			// A boss on the site carries its tag round its 2.4-unit orbit, at most 0.27 + 2.2 × 1.15 up at full size, and is highest on screen at the back of the orbit, 2.4 units deeper.
			if game.Boss != nil && matchesBoss(game.Boss, repo) {
				_, bossY := p.point(bx, 0.27+2.2*1.15, bz)
				tagY = min(tagY, bossY-2.4*isoE*p.s)
			}
			if top := tagY - 41 - 4; top < vy {
				p.oy += vy - top
			}
			break
		}
	}

	if focusMode {
		d.Save()
		d.BeginPath()
		d.Rect(vx, vy, vw, vh)
		d.Clip()
	}
	drawSky(d, p, vx, vy, vw, vh)
	drawSlab(d, p)

	grid := buildGrid(game)
	drawTiles(d, p, grid)

	props := cityProps(game, selected, p.sinAz, p.cosAz)
	sort.SliceStable(props, func(i, j int) bool { return props[i].depth < props[j].depth })
	tags := make([]cityTag, 0, 10)
	hits := make([]cityHit, 0, 8)
	for _, item := range props {
		switch {
		case item.tree != nil:
			drawTree(d, p, *item.tree, grid, t)
		case item.lamp != nil:
			drawLamp(d, p, *item.lamp, t, reduced)
		case item.hq:
			drawHQ(d, p, game, t, reduced)
			tags = append(tags, cityTag{x: tagPoint(p, 0, 6.62, 0), kind: tagHQ, name: game.Org})
		case item.building != nil:
			b := item.building
			bossHere := game.Boss != nil && matchesBoss(game.Boss, b.repo)
			pose := bossPoseOf(*b, t)
			bugDepth := pose.x*p.cosAz + pose.z*p.sinAz
			if bossHere && bugDepth < b.depth {
				drawBoss(d, p, pose, t, reduced, bossScale)
			}
			drawBuilding(d, p, *b, game, selected == b.repo.ID, t, reduced, now)
			if bossHere && bugDepth >= b.depth {
				drawBoss(d, p, pose, t, reduced, bossScale)
			}
			if bossHere {
				drawBossBeam(d, p, *b, t, reduced)
				bossHP, _, _ := bossState(game, now)
				tags = append(tags, cityTag{x: tagPoint(p, pose.x, pose.y+2.2*bossScale, pose.z),
					kind: tagBoss, name: game.Boss.Name, hp: bossHP})
			}
			tags = append(tags, cityTag{x: tagPoint(p, b.bx, b.height+1.92, b.bz), kind: tagRepo, repo: b.repo, name: b.repo.Name, level: b.floors,
				progress: repoLiveProgress(game, b.repo, now)})
			hits = append(hits, buildingHit(p, *b))
		case item.worker != nil:
			drawWorker(d, p, *item.worker, t, reduced)
		}
	}
	if !reduced {
		drawDust(d, p, t)
	}
	drawEffects(d, p, effects, anim)
	drawVignette(d, w, h)
	// The overview fits the ground and the buildings, not the tags 41 points above them, so a tall back site's tag stops at the top of the viewport instead of going under the top bar.
	if !focusMode {
		for i := range tags {
			if top := float32(tags[i].x.Y) - 41 - 4; top < vy {
				tags[i].x.Y += core.Points(vy - top)
			}
		}
	}
	sort.SliceStable(tags, func(i, j int) bool { return tags[i].x.Y < tags[j].x.Y })
	for _, tag := range tags {
		drawTag(d, p, tag)
	}
	if focusMode {
		d.Restore()
		hits = clipHits(hits, vx, vy, vx+vw, vy+vh)
	}
	return hits
}

// clipHits cuts the tap targets to the clipped viewport and drops those left outside it, so a tap on what is not drawn opens nothing.
func clipHits(hits []cityHit, x0, y0, x1, y1 float32) []cityHit {
	out := hits[:0]
	for _, hit := range hits {
		hit.x0, hit.y0 = max(hit.x0, x0), max(hit.y0, y0)
		hit.x1, hit.y1 = min(hit.x1, x1), min(hit.y1, y1)
		if hit.x0 < hit.x1 && hit.y0 < hit.y1 {
			out = append(out, hit)
		}
	}
	return out
}

/* ---------- props and depth order ---------- */

type cityProp struct {
	depth    float32
	tree     *treeSpot
	lamp     *lampSpot
	hq       bool
	building *cityBuilding
	worker   *workerSpot
}

type treeSpot struct {
	x, z  float32
	scale float32
	color int
}

type lampSpot struct {
	x, z float32
}

type workerSpot struct {
	x, z  float32
	index int
}

type cityBuilding struct {
	repo    GameRepo
	index   int
	bx, bz  float32
	depth   float32
	floors  int
	height  float32
	accent  core.Color
	flip    bool
	running bool
	queued  bool
	failed  bool
}

func cityProps(game Game, selected string, sinAz, cosAz float32) []cityProp {
	depthOf := func(x, z float32) float32 { return x*cosAz + z*sinAz }
	props := make([]cityProp, 0, 80)
	props = append(props, cityProp{hq: true, depth: 0})
	repos := sceneRepos(game, selected)
	for i, repo := range repos {
		pos := buildingPositions[i%len(buildingPositions)]
		floors := siteFloors(repo.Level)
		accent := hexColor(repo.Accent)
		if repo.Accent == "" {
			accent = accentColors[i%len(accentColors)]
		}
		status := repo.Status
		b := &cityBuilding{
			repo: repo, index: i, bx: float32(pos[0] - 12), bz: float32(pos[1] - 7), depth: depthOf(float32(pos[0]-12), float32(pos[1]-7)) + 0.1,
			floors: floors, height: siteHeight(repo.Level),
			accent: accent, flip: pos[1] > 7, running: status == "running", queued: status == "queued",
			failed: status == "failure",
		}
		props = append(props, cityProp{building: b, depth: b.depth})
		if b.running {
			gate := float32(1)
			if b.flip {
				gate = -1
			}
			w1 := &workerSpot{x: b.bx + 0.55, z: b.bz + gate*2.05, index: i}
			props = append(props, cityProp{worker: w1, depth: depthOf(w1.x, w1.z) + 0.1})
			if repo.Running > 1 {
				w2 := &workerSpot{x: b.bx - 1.15, z: b.bz + gate*1.35, index: i}
				props = append(props, cityProp{worker: w2, depth: depthOf(w2.x, w2.z) + 0.1})
			}
		}
	}
	// Trees on quiet tiles, chosen by a fixed hash so they never flicker.
	for idx := 0; idx < gridCols*gridRows; idx++ {
		c, r := idx%gridCols, idx/gridCols
		if c == 12 && r == 7 {
			continue
		}
		if hash01(idx) >= 0.18 {
			continue
		}
		if onSite(c, r) {
			continue
		}
		tree := &treeSpot{x: float32(c-12) + (hash01(idx+7)-0.5)*0.3,
			z:     float32(r-7) + (hash01(idx+13)-0.5)*0.3,
			scale: 0.8 + hash01(idx+3)*0.5, color: idx % 4}
		props = append(props, cityProp{tree: tree, depth: depthOf(tree.x, tree.z)})
	}
	for _, spot := range [][3]float32{
		{1, 7, 0.44}, {4, 7, -0.44}, {7, 7, 0.44}, {17, 7, -0.44}, {20, 7, 0.44}, {23, 7, -0.44},
		{12, 1, 0.44}, {12, 3, -0.44}, {12, 11, 0.44}, {12, 13, -0.44},
	} {
		x, z := spot[0]-12, spot[1]-7
		if spot[1] == 7 {
			z += spot[2]
		} else {
			x += spot[2]
		}
		props = append(props, cityProp{lamp: &lampSpot{x: x, z: z}, depth: depthOf(x, z)})
	}
	return props
}

// siteFloors is the number of floors a site of a level has.
func siteFloors(level int) int {
	return min(6, max(1, level))
}

// siteHeight is the height of a site's building of a level, in world units.
func siteHeight(level int) float32 {
	return 0.3 + float32(siteFloors(level))*0.85
}

func matchesBoss(boss *GameBoss, repo GameRepo) bool {
	return inRepo(boss.RepoID, boss.Repo, repo)
}

// onSite reports whether a tile belongs to a site, the HQ block, a road or a
// tree-free plot.
func onSite(c, r int) bool {
	if c == 12 || r == 7 {
		return true
	}
	if c >= 10 && c <= 14 && r >= 5 && r <= 9 {
		return true
	}
	for _, pos := range buildingPositions {
		if c >= pos[0]-1 && c <= pos[0]+1 && r >= pos[1]-1 && r <= pos[1]+1 {
			return true
		}
	}
	return false
}

/* ---------- ground ---------- */

type groundGrid struct {
	kind [gridCols * gridRows]int
	lv   [gridCols * gridRows]int
}

func buildGrid(game Game) groundGrid {
	var g groundGrid
	mark := func(c, r, k int) {
		if c < 0 || c >= gridCols || r < 0 || r >= gridRows {
			return
		}
		if k > g.kind[r*gridCols+c] {
			g.kind[r*gridCols+c] = k
		}
	}
	for c := 0; c < gridCols; c++ {
		mark(c, 7, 2)
	}
	for r := 0; r < gridRows; r++ {
		mark(12, r, 2)
	}
	for _, pos := range buildingPositions {
		bc, br := pos[0], pos[1]
		door := br + 2
		if br >= 7 {
			door = br - 2
		}
		lo, hi := 7, door
		if lo > hi {
			lo, hi = hi, lo
		}
		for r := lo; r <= hi; r++ {
			mark(bc, r, 2)
		}
		for dc := -1; dc <= 1; dc++ {
			for dr := -1; dr <= 1; dr++ {
				mark(bc+dc, br+dr, 3)
			}
		}
	}
	for c := 10; c <= 14; c++ {
		for r := 5; r <= 9; r++ {
			mark(c, r, 3)
		}
	}
	for idx := 0; idx < gridCols*gridRows; idx++ {
		if g.kind[idx] != 0 {
			continue
		}
		h := idx % 168
		day, hour := h/24, h%24
		if day < len(game.Heat) && hour < len(game.Heat[day]) {
			g.lv[idx] = heatLevel(game.Heat[day][hour])
		}
	}
	return g
}

// heatLevel maps an hourly run count to the five ground shades of the design.
func heatLevel(v int) int {
	switch {
	case v <= 0:
		return 0
	case v < 4:
		return 1
	case v < 8:
		return 2
	case v < 11:
		return 3
	default:
		return 4
	}
}

func drawSky(d *core.Drawing, p iso, vx, vy, vw, vh float32) {
	radius := vw
	if vh > radius {
		radius = vh
	}
	radius *= 0.75
	drawGlow(d, vx+vw*0.5, vy+vh*0.5, radius, core.RGB(0x1F6FEB), 0.10)
	drawGlow(d, vx+vw*0.5, vy+vh*0.58, radius*0.6, core.RGB(0x238636), 0.06)
}

func drawSlab(d *core.Drawing, p iso) {
	hx, hz := float32(13.2), float32(8.2)
	top := [][2]float32{
		proj(p, -hx, 0.04, -hz), proj(p, hx, 0.04, -hz), proj(p, hx, 0.04, hz), proj(p, -hx, 0.04, hz),
	}
	poly(d, top, core.RGB(0x161B22))
	d.SetStrokeColor(core.RGB(0x3A414A))
	d.SetLineWidth(2)
	strokePoly(d, top)
	xp, zp := p.xFace*hx, p.zFace*hz
	right := [][2]float32{
		proj(p, xp, 0.04, -hz), proj(p, xp, -1.36, -hz), proj(p, xp, -1.36, hz), proj(p, xp, 0.04, hz),
	}
	poly(d, right, core.RGB(0x1A2028))
	front := [][2]float32{
		proj(p, -hx, 0.04, zp), proj(p, -hx, -1.36, zp), proj(p, hx, -1.36, zp), proj(p, hx, 0.04, zp),
	}
	poly(d, front, core.RGB(0x141A21))
	base := [][2]float32{
		proj(p, -hx, -1.36, hz), proj(p, hx, -1.36, hz), proj(p, hx, -1.36, -hz), proj(p, -hx, -1.36, -hz),
	}
	d.SetStrokeColor(core.RGB(0x21262D))
	strokePoly(d, base)
}

func drawTiles(d *core.Drawing, p iso, g groundGrid) {
	leaf := [5]core.Color{
		core.RGB(0x1F262E), core.RGB(0x0E4429), core.RGB(0x006D32), core.RGB(0x26A641), core.RGB(0x39D353),
	}
	type batch struct {
		color core.Color
		polys [][4][2]float32
	}
	var sides, tops []batch
	add := func(list *[]batch, color core.Color, pts [4][2]float32) {
		for i := range *list {
			if (*list)[i].color == color {
				(*list)[i].polys = append((*list)[i].polys, pts)
				return
			}
		}
		*list = append(*list, batch{color: color, polys: [][4][2]float32{pts}})
	}
	addBox := func(color core.Color, x, y, z, sx, sy, sz float32) {
		top, right, front := boxPolys(p, x, y, z, sx, sy, sz)
		add(&sides, shade(color, 0.62), right)
		add(&sides, shade(color, 0.42), front)
		add(&tops, color, top)
	}
	for sum := 0; sum <= gridCols+gridRows-2; sum++ {
		for c := 0; c < gridCols; c++ {
			r := sum - c
			if r < 0 || r >= gridRows {
				continue
			}
			idx := r*gridCols + c
			top := leaf[g.lv[idx]]
			switch g.kind[idx] {
			case 2:
				top = core.RGB(0x3A414A)
			case 3:
				top = core.RGB(0x262C34)
			}
			hgt := float32(0.22)
			if g.kind[idx] == 0 {
				hgt += float32(g.lv[idx]) * 0.2
			}
			addBox(top, float32(c-12), 0, float32(r-7), 0.92, hgt, 0.92)
			if g.kind[idx] == 2 {
				dash := core.RGB(0x6E7681)
				if r == 7 && c != 12 {
					addBox(dash, float32(c-12), hgt, float32(r-7), 0.34, 0.02, 0.06)
				} else {
					addBox(dash, float32(c-12), hgt, float32(r-7), 0.06, 0.02, 0.34)
				}
			}
		}
	}
	for _, list := range [][]batch{sides, tops} {
		for _, b := range list {
			fillPolys(d, b.color, b.polys)
		}
	}
}

func fillPolys(d *core.Drawing, color core.Color, polys [][4][2]float32) {
	if len(polys) == 0 {
		return
	}
	d.SetFillColor(color)
	d.BeginPath()
	for _, pts := range polys {
		d.MoveTo(pts[0][0], pts[0][1])
		for _, pt := range pts[1:] {
			d.LineTo(pt[0], pt[1])
		}
		d.ClosePath()
	}
	d.Fill()
}

func drawTree(d *core.Drawing, p iso, tree treeSpot, g groundGrid, t float32) {
	base, ok := treeGround(g, tree)
	if !ok {
		return
	}
	scale := tree.scale
	drawBox(d, p, tree.x, base, tree.z, 0.1*scale, 0.32*scale, 0.1*scale,
		core.RGB(0x7A5432), core.RGB(0x6E4B2A), core.RGB(0x5C3E23))
	greens := [4]core.Color{core.RGB(0x238636), core.RGB(0x1A7F37), core.RGB(0x2EA043), core.RGB(0x216E39)}
	col := greens[tree.color%4]
	cx, cy := p.point(tree.x, base+0.5*scale, tree.z)
	rw := 0.3 * scale * p.s
	rh := 0.25 * scale * p.s
	pts := [][2]float32{
		{cx, cy - rh*1.35}, {cx + rw*0.72, cy - rh*0.9}, {cx + rw, cy},
		{cx + rw*0.7, cy + rh*0.75}, {cx, cy + rh*1.05}, {cx - rw*0.7, cy + rh*0.75},
		{cx - rw, cy}, {cx - rw*0.72, cy - rh*0.9},
	}
	poly(d, pts, shade(col, 0.92))
	poly(d, [][2]float32{pts[0], pts[1], pts[2], pts[3], pts[4], {cx, cy + rh*0.2}}, shade(col, 0.7))
	poly(d, [][2]float32{pts[0], pts[7], pts[6], pts[5], pts[4], {cx, cy + rh*0.2}}, col)
}

// treeGround returns the top of the tile a tree stands on. A tree sits within 0.15 of its tile's centre either way, so rounding recovers the tile.
func treeGround(g groundGrid, tree treeSpot) (float32, bool) {
	c := int(math.Round(float64(tree.x))) + 12
	r := int(math.Round(float64(tree.z))) + 7
	if c < 0 || c >= gridCols || r < 0 || r >= gridRows {
		return 0, false
	}
	base := float32(0.22)
	if g.kind[r*gridCols+c] == 0 {
		base += float32(g.lv[r*gridCols+c]) * 0.2
	}
	return base, true
}

func drawLamp(d *core.Drawing, p iso, lamp lampSpot, t float32, reduced bool) {
	base := float32(0.22)
	drawBox(d, p, lamp.x, base, lamp.z, 0.05, 0.8, 0.05,
		core.RGB(0x484F58), core.RGB(0x484F58), core.RGB(0x30363D))
	hx, hy := p.point(lamp.x, base+0.83, lamp.z)
	flicker := float32(0.45)
	if !reduced {
		flicker += 0.08 * float32(math.Sin(float64(t*2+hash01(int(lamp.x*7+lamp.z*13))*6)))
	}
	drawGlow(d, hx, hy, 16*p.s/23, core.RGB(0xFFD58A), flicker)
	drawBox(d, p, lamp.x, base+0.78, lamp.z, 0.14, 0.07, 0.14,
		core.RGB(0xFFD58A), core.RGB(0xE3B341), core.RGB(0xD29922))
}

/* ---------- headquarters ---------- */

func drawHQ(d *core.Drawing, p iso, game Game, t float32, reduced bool) {
	base := float32(0.22)
	blue := gBlue
	drawBox(d, p, 0, base, 0, 4.4, 0.35, 4.4,
		core.RGB(0x2E343C), core.RGB(0x21262D), core.RGB(0x1B2028))
	drawBox(d, p, 0, base+0.33, 0, 4.5, 0.07, 4.5,
		core.RGB(0x8CC4FF), blue, core.RGB(0x2D6CDF))
	drawBox(d, p, 0, base+0.4, 0, 3.0, 2.2, 3.0,
		core.RGB(0x474F59), core.RGB(0x3A414A), core.RGB(0x2E343C))
	drawBox(d, p, 0, base+2.55, 0, 3.12, 0.1, 3.12,
		core.RGB(0x565E68), core.RGB(0x484F58), core.RGB(0x3A414A))
	drawBox(d, p, 0, base+2.65, 0, 1.6, 1.3, 1.6,
		core.RGB(0x474F59), core.RGB(0x3A414A), core.RGB(0x2E343C))
	drawBox(d, p, 0, base+3.93, 0, 1.72, 0.08, 1.72,
		core.RGB(0x6CB0FF), blue, core.RGB(0x2D6CDF))

	win := core.RGB(0x79B8FF)
	for floor := 0; floor < 3; floor++ {
		y := base + 0.85 + float32(floor)*0.75
		for _, wx := range []float32{-0.88, 0, 0.88} {
			if floor == 0 && wx == 0 {
				continue
			}
			faceQuad(d, p, wx-0.3, y-0.29, wx+0.3, y+0.29, p.zFace*1.51, true, alphaColor(win, 0.35))
			faceQuad(d, p, wx-0.23, y-0.22, wx+0.23, y+0.22, p.zFace*1.52, true, win)
		}
		for _, wz := range []float32{-0.88, 0, 0.88} {
			faceQuad(d, p, wz-0.3, y-0.29, wz+0.3, y+0.29, p.xFace*1.51, false, alphaColor(win, 0.3))
			faceQuad(d, p, wz-0.23, y-0.22, wz+0.23, y+0.22, p.xFace*1.52, false, shade(win, 0.92))
		}
	}
	for _, wx := range []float32{-0.42, 0.42} {
		faceQuad(d, p, wx-0.19, base+3.0, wx+0.19, base+3.6, p.zFace*0.81, true, alphaColor(win, 0.35))
		faceQuad(d, p, wx-0.16, base+3.03, wx+0.16, base+3.57, p.zFace*0.815, true, win)
	}
	faceQuad(d, p, -0.35, base+0.4, 0.35, base+1.3, p.zFace*1.53, true, blue)
	faceQuad(d, p, -0.28, base+0.45, 0.28, base+1.22, p.zFace*1.55, true, core.RGB(0x0D1117))
	drawBox(d, p, 0, base+1.3, p.zFace*1.6, 1.1, 0.06, 0.42, blue, shade(blue, 0.8), shade(blue, 0.65))

	drawGlow(d, p.ox, p.oy-isoC*0.4*p.s, 3.4*p.s, blue, 0.16)
	bob := float32(0)
	tilt := float32(0)
	glowPulse := float32(0)
	if !reduced {
		bob = float32(math.Sin(float64(t*2))) * 0.18
		tilt = float32(math.Sin(float64(t*0.8))) * 0.35
		glowPulse = float32(math.Sin(float64(t*3))) * 0.08
	}
	cx, cy := p.point(0, base+5.1+bob, 0)
	r := 1.15 * p.s
	drawGlow(d, cx, cy, r*5.6, blue, 0.5+glowPulse)
	drawGlow(d, cx, cy, r*2.2, core.RGB(0x9BCBFF), 0.3+glowPulse*0.5)
	beamTop := cy - 3.2*r
	poly(d, [][2]float32{{cx - r*0.25, beamTop}, {cx + r*0.25, beamTop}, {cx + r*0.6, cy}, {cx - r*0.6, cy}},
		core.RGBA(0x4493F8, 0.10+glowPulse*0.2))
	topY := cy - isoC*r
	botY := cy + isoC*r
	ex := isoA * r
	ey := isoB * r
	poly(d, [][2]float32{{cx, topY}, {cx + ex, cy}, {cx, cy + ey}, {cx - ex, cy}}, core.RGB(0xA8D4FF))
	poly(d, [][2]float32{{cx, topY}, {cx - ex, cy}, {cx, cy - ey}, {cx + ex, cy}}, core.RGB(0x79B8FF))
	poly(d, [][2]float32{{cx, botY}, {cx + ex, cy}, {cx, cy + ey}, {cx - ex, cy}}, core.RGB(0x1F6FEB))
	poly(d, [][2]float32{{cx, cy - ey*0.55}, {cx + ex*0.45, cy}, {cx, cy + ey*0.3}, {cx - ex*0.45, cy}}, core.RGB(0xD6EAFF))
	d.SetStrokeColor(core.RGBA(0x9BCBFF, 0.95))
	d.SetLineWidth(2.2)
	d.BeginPath()
	d.Ellipse(cx, cy, 1.5*isoA*p.s, 1.5*isoB*p.s*float32(math.Cos(float64(tilt))))
	d.Stroke()
	d.SetStrokeColor(core.RGBA(0x4493F8, 0.5))
	d.SetLineWidth(1.5)
	d.BeginPath()
	d.Ellipse(cx, cy+3, 1.15*isoA*p.s, 1.15*isoB*p.s*float32(math.Cos(float64(tilt*1.3))))
	d.Stroke()
}

/* ---------- construction sites ---------- */

func drawBuilding(d *core.Drawing, p iso, b cityBuilding, game Game, selected bool, t float32, reduced bool, now time.Time) {
	base := float32(0.22)
	accent := b.accent
	if selected {
		cx, cy := p.point(b.bx, base+0.05, b.bz)
		d.SetStrokeColor(accent)
		d.SetLineWidth(2)
		d.BeginPath()
		d.Ellipse(cx, cy, 2.0*isoA*p.s, 2.0*isoB*p.s)
		d.Stroke()
	}

	// Accent light spilling out of the site.
	bx0, by0 := p.point(b.bx, base, b.bz)
	drawGlow(d, bx0, by0, 2.6*p.s, accent, 0.10)

	// Soft shadow cast away from the sun.
	shadow := [][2]float32{
		proj(p, b.bx-1.9, 0.24, b.bz-1.9), proj(p, b.bx+1.3, 0.24, b.bz-1.9),
		proj(p, b.bx+1.3, 0.24, b.bz+1.3), proj(p, b.bx-1.9, 0.24, b.bz+1.3),
	}
	poly(d, shadow, core.RGBA(0x010409, 0.28))

	drawFenceBack(d, p, b)
	drawBox(d, p, b.bx, base, b.bz, 2.7, 0.25, 2.7,
		core.RGB(0x262C34), core.RGB(0x21262D), core.RGB(0x1B2028))
	drawBox(d, p, b.bx, base+0.25, b.bz, 2.76, 0.08, 2.76,
		shade(accent, 0.95), accent, shade(accent, 0.62))

	status := b.repo.Status
	win := statusWindowColor(status)
	flicker := float32(1)
	if !reduced {
		switch status {
		case "failure":
			flicker = 0.5 + 0.5*float32(math.Abs(math.Sin(float64(t*8+float32(b.index)))))
		case "running":
			flicker = 0.8 + 0.2*float32(math.Sin(float64(t*5+float32(b.index))))
		}
	}
	win = shade(win, flicker)
	for floor := 0; floor < b.floors; floor++ {
		y0 := base + 0.3 + float32(floor)*0.85
		body := core.RGB(0x333A44)
		if floor%2 == 1 {
			body = core.RGB(0x3A414A)
		}
		drawBox(d, p, b.bx, y0, b.bz, 1.9, 0.79, 1.9,
			shade(body, 1.2), shade(body, 1.02), shade(body, 0.82))
		drawBox(d, p, b.bx, y0+0.79, b.bz, 2.0, 0.06, 2.0,
			core.RGB(0x6E7681), core.RGB(0x565E68), core.RGB(0x3A414A))
		winY := y0 + 0.42
		for _, wx := range []float32{-0.55, 0, 0.55} {
			if floor == 0 && wx == 0 {
				continue
			}
			faceQuad(d, p, b.bx+wx-0.21, winY-0.24, b.bx+wx+0.21, winY+0.24, b.bz+p.zFace*0.955, true, alphaColor(win, 0.42))
			faceQuad(d, p, b.bx+wx-0.16, winY-0.19, b.bx+wx+0.16, winY+0.19, b.bz+p.zFace*0.96, true, win)
		}
		for _, wz := range []float32{-0.55, 0, 0.55} {
			faceQuad(d, p, b.bz+wz-0.21, winY-0.24, b.bz+wz+0.21, winY+0.24, b.bx+p.xFace*0.955, false, alphaColor(win, 0.36))
			faceQuad(d, p, b.bz+wz-0.16, winY-0.19, b.bz+wz+0.16, winY+0.19, b.bx+p.xFace*0.96, false, shade(win, 0.9))
		}
		if floor == 0 {
			gateSign := float32(1)
			if b.flip {
				gateSign = -1
			}
			if gateSign == p.zFace {
				doorZ := b.bz + gateSign*0.955
				faceQuad(d, p, b.bx-0.25, y0+0.02, b.bx+0.25, y0+0.64, doorZ, true, accent)
				faceQuad(d, p, b.bx-0.19, y0+0.07, b.bx+0.19, y0+0.58, doorZ, true, core.RGB(0x0D1117))
			}
		}
	}

	h := b.height
	drawBox(d, p, b.bx, base+h, b.bz, 2.02, 0.2, 2.02,
		shade(accent, 1.0), accent, shade(accent, 0.62))
	drawBox(d, p, b.bx, base+h+0.16, b.bz, 1.7, 0.06, 1.7,
		core.RGB(0x2A3038), core.RGB(0x21262D), core.RGB(0x1B2028))
	drawBox(d, p, b.bx-0.45, base+h+0.22, b.bz-0.4, 0.46, 0.28, 0.36,
		core.RGB(0x9AA1A9), core.RGB(0x8B949E), core.RGB(0x6E7681))
	drawBox(d, p, b.bx-0.45, base+h+0.5, b.bz-0.4, 0.2, 0.03, 0.2,
		core.RGB(0x565E68), core.RGB(0x484F58), core.RGB(0x30363D))
	drawBox(d, p, b.bx+0.55, base+h+0.22, b.bz-0.55, 0.04, 0.9, 0.04,
		core.RGB(0xC9D1D9), core.RGB(0xB1BAC4), core.RGB(0x8B949E))
	ax, ay := p.point(b.bx+0.55, base+h+1.15, b.bz-0.55)
	d.SetFillColor(gRed)
	d.BeginPath()
	d.Arc(ax, ay, 2.2, 0, 6.2832, false)
	d.Fill()

	// Flag pole and pennant, coloured by the latest result.
	px := b.bx - 0.6
	pz := b.bz + 0.6
	if b.flip {
		px, pz = b.bx+0.6, b.bz-0.6
	}
	drawBox(d, p, px, base+h+0.16, pz, 0.05, 1.2, 0.05,
		core.RGB(0xC9D1D9), core.RGB(0xC9D1D9), core.RGB(0x8B949E))
	fx, fy := p.point(px, base+h+1.2, pz)
	poly(d, [][2]float32{{fx, fy}, {fx + 13, fy + 2.5}, {fx + 1, fy + 8}}, statusColor(status))

	if b.queued || b.running {
		drawCones(d, p, b, base)
	}
	if b.running {
		drawScaffold(d, p, b, base, t)
		drawGhost(d, p, b, base, ghostProgress(game, b.repo, now))
		drawCrane(d, p, b, base, t)
	}
	if b.failed {
		drawFire(d, p, b, base, t)
	}
	drawFenceFront(d, p, b)
}

func statusWindowColor(status string) core.Color {
	switch status {
	case "failure":
		return core.RGB(0xFF7B72)
	case "running", "queued":
		return core.RGB(0xF0C674)
	case "success":
		return core.RGB(0x56D364)
	default:
		return core.RGB(0x8B949E)
	}
}

func drawFenceBack(d *core.Drawing, p iso, b cityBuilding) {
	f := float32(1.47)
	base := float32(0.22)
	rail := core.RGB(0xDB6D28)
	post := core.RGB(0xB1BAC4)
	x := -p.xFace * f
	z := -p.zFace * f
	fenceRun(d, p, b, x, -f, x, f, base, rail, post)
	fenceRunZ(d, p, b, z, base, rail, post)
}

func drawFenceFront(d *core.Drawing, p iso, b cityBuilding) {
	f := float32(1.47)
	base := float32(0.22)
	rail := core.RGB(0xDB6D28)
	post := core.RGB(0xB1BAC4)
	x := p.xFace * f
	z := p.zFace * f
	fenceRun(d, p, b, x, -f, x, f, base, rail, post)
	fenceRunZ(d, p, b, z, base, rail, post)
}

// fenceRunZ draws the fence along z, with the gate on the road side.
func fenceRunZ(d *core.Drawing, p iso, b cityBuilding, z, base float32, rail, post core.Color) {
	f := float32(1.47)
	gate := float32(1)
	if b.flip {
		gate = -1
	}
	if z != gate*f {
		fenceRun(d, p, b, -f, z, f, z, base, rail, post)
		return
	}
	fenceRun(d, p, b, -f, z, -0.98, z, base, rail, post)
	fenceRun(d, p, b, 0.98, z, f, z, base, rail, post)
}

func fenceRun(d *core.Drawing, p iso, b cityBuilding, x0, z0, x1, z1, base float32, rail, post core.Color) {
	d.SetStrokeColor(rail)
	d.SetLineWidth(2.2)
	for _, y := range []float32{0.16, 0.34} {
		ax, ay := p.point(b.bx+x0, base+y, b.bz+z0)
		bx, by := p.point(b.bx+x1, base+y, b.bz+z1)
		d.BeginPath()
		d.MoveTo(ax, ay)
		d.LineTo(bx, by)
		d.Stroke()
	}
	d.SetStrokeColor(post)
	d.SetLineWidth(1.7)
	n := int(max32(abs32(x1-x0), abs32(z1-z0))/0.74) + 1
	if n < 2 {
		n = 2
	}
	for i := 0; i < n; i++ {
		t := float32(i) / float32(n-1)
		x := b.bx + x0 + (x1-x0)*t
		z := b.bz + z0 + (z1-z0)*t
		ax, ay := p.point(x, base+0.05, z)
		tx, ty := p.point(x, base+0.44, z)
		d.BeginPath()
		d.MoveTo(ax, ay)
		d.LineTo(tx, ty)
		d.Stroke()
	}
}

func drawCones(d *core.Drawing, p iso, b cityBuilding, base float32) {
	gate := float32(1)
	if b.flip {
		gate = -1
	}
	if gate != p.zFace {
		return
	}
	for _, side := range []float32{-0.72, 0.72} {
		x := b.bx + side
		z := b.bz + gate*1.75
		x0, y0 := p.point(x, base+0.3, z)
		x1, y1 := p.point(x, base+0.6, z)
		poly(d, [][2]float32{{x1, y1}, {x0 + 4, y0}, {x0 - 4, y0}}, core.RGB(0xF0883E))
		d.SetFillColor(core.RGB(0xF0F6FC))
		d.FillRect(x0-3, y0-4, 6, 2)
	}
}

func drawScaffold(d *core.Drawing, p iso, b cityBuilding, base, t float32) {
	half := float32(1.18)
	top := base + b.height + 0.4
	d.SetStrokeColor(core.RGBA(0xD29922, 0.8))
	d.SetLineWidth(1)
	corners := [][2]float32{{-half, -half}, {half, -half}, {half, half}, {-half, half}}
	for _, c := range corners {
		ax, ay := p.point(b.bx+c[0], base+0.3, b.bz+c[1])
		bx, by := p.point(b.bx+c[0], top, b.bz+c[1])
		d.BeginPath()
		d.MoveTo(ax, ay)
		d.LineTo(bx, by)
		d.Stroke()
	}
	for y := base + 0.3; y <= top+0.01; y += 0.85 {
		for i := 0; i < 4; i++ {
			a, c := corners[i], corners[(i+1)%4]
			ax, ay := p.point(b.bx+a[0], y, b.bz+a[1])
			bx, by := p.point(b.bx+c[0], y, b.bz+c[1])
			d.BeginPath()
			d.MoveTo(ax, ay)
			d.LineTo(bx, by)
			d.Stroke()
		}
	}
}

// ghostProgress is how far the floor under construction has risen: the live progress the site's tag shows, or a third of a floor when it is unknown.
func ghostProgress(game Game, repo GameRepo, now time.Time) float64 {
	progress := repoLiveProgress(game, repo, now)
	if progress <= 0 {
		return 0.35
	}
	return progress
}

func drawGhost(d *core.Drawing, p iso, b cityBuilding, base float32, progress float64) {
	y := base + b.height + 0.16
	hgt := float32(0.8 * progress)
	alpha := float32(0.22)
	drawBoxAlpha(d, p, b.bx, y, b.bz, 1.9, hgt, 1.9,
		core.RGBA(0xE3B341, alpha), core.RGBA(0xE3B341, alpha*0.7), core.RGBA(0xE3B341, alpha*0.55))
	d.SetStrokeColor(core.RGBA(0xE3B341, 0.75))
	d.SetLineWidth(1)
	boxEdges(d, p, b.bx, y, b.bz, 1.9, hgt, 1.9)
}

func drawCrane(d *core.Drawing, p iso, b cityBuilding, base, t float32) {
	amber := core.RGB(0xD29922)
	dark := shade(amber, 0.7)
	lx, lz := float32(-1.55), float32(-1.55)
	if b.flip {
		lx, lz = 1.55, 1.55
	}
	mx := b.bx + lx
	mz := b.bz + lz
	top := base + b.height + 2.3
	drawBox(d, p, mx, base, mz, 0.18, b.height+2.3, 0.18, shade(amber, 1.1), amber, dark)
	drawBox(d, p, mx, top-0.1, mz, 0.3, 0.26, 0.3, core.RGB(0x3A414A), core.RGB(0x30363D), core.RGB(0x262B33))
	ang := float32(math.Sin(float64(t*0.5+float32(b.index)))) * 1.4
	dirX, dirZ := float32(math.Cos(float64(ang))), float32(math.Sin(float64(ang)))
	if b.flip {
		dirX, dirZ = -dirX, -dirZ
	}
	tipX := mx + dirX*3.2
	tipZ := mz + dirZ*3.2
	backX := mx - dirX*1.1
	backZ := mz - dirZ*1.1
	d.SetStrokeColor(amber)
	d.SetLineWidth(4)
	drawLine3(d, p, mx, top, mz, tipX, top, tipZ)
	d.SetLineWidth(2)
	drawLine3(d, p, mx, top, mz, backX, top, backZ)
	drawBox(d, p, backX, top-0.4, backZ, 0.36, 0.34, 0.3,
		core.RGB(0x6E7681), core.RGB(0x6E7681), core.RGB(0x484F58))
	cable := 1.4 + float32(math.Sin(float64(t*1.6+float32(b.index))))*0.7
	d.SetStrokeColor(core.RGB(0x8B949E))
	d.SetLineWidth(1)
	drawLine3(d, p, tipX, top-0.1, tipZ, tipX, top-0.1-cable, tipZ)
	drawBox(d, p, tipX, top-0.1-cable-0.36, tipZ, 0.42, 0.36, 0.42,
		core.RGB(0xB07B12), core.RGB(0x9E6A03), core.RGB(0x7A5202))
}

func drawFire(d *core.Drawing, p iso, b cityBuilding, base, t float32) {
	cx, cy := p.point(b.bx, base+b.height+0.35, b.bz)
	r := p.s * 1.35
	drawGlow(d, cx, cy-r*0.6, r*3.2, core.RGB(0xF85149), 0.3)
	drawGlow(d, cx, cy-r*0.3, r*1.6, core.RGB(0xE3B341), 0.25)
	for i := 0; i < 12; i++ {
		phase := t*6 + float32(i)*1.37
		h := r * (0.5 + 0.6*float32(math.Abs(math.Sin(float64(phase)))))
		ox := (hash01(i*31+b.index) - 0.5) * r * 1.2
		oy := (hash01(i*17+b.index+9) - 0.5) * r * 0.3
		col := core.RGB(0xF85149)
		alpha := float32(0.78)
		switch i % 3 {
		case 1:
			col = core.RGB(0xF0883E)
			alpha = 0.85
		case 2:
			col = core.RGB(0xE3B341)
			alpha = 0.9
		}
		w := r * 0.22
		poly(d, [][2]float32{
			{cx + ox, cy + oy - h}, {cx + ox + w, cy + oy - h*0.2}, {cx + ox, cy + oy + r*0.08}, {cx + ox - w, cy + oy - h*0.2},
		}, core.RGBA(uint32(col)>>8, alpha))
	}
	// Bright core.
	poly(d, [][2]float32{
		{cx, cy - r*0.7}, {cx + r*0.16, cy}, {cx, cy + r*0.1}, {cx - r*0.16, cy},
	}, core.RGBA(0xFFD58A, 0.9))
	for i := 0; i < 6; i++ {
		phase := float32(math.Mod(float64(t*0.3+float32(i)*0.19), 1))
		sx := cx + (hash01(i*53+b.index)-0.5)*r*1.6
		sy := cy - r*0.8 - phase*r*4
		alpha := float32(0.28) * (1 - phase)
		d.SetFillColor(core.RGBA(0x6E7681, alpha))
		d.BeginPath()
		d.Arc(sx, sy, r*(0.35+phase*0.7), 0, 6.2832, false)
		d.Fill()
	}
}

func repoProgress(repo GameRepo) float64 {
	best := 0.0
	for _, flow := range repo.Workflows {
		if flow.State == "running" && flow.Progress > best {
			best = flow.Progress
		}
	}
	return best
}

// repoLiveProgress is the furthest live progress of a repository's running workflows, or -1 when none is known.
func repoLiveProgress(game Game, repo GameRepo, now time.Time) float64 {
	best := -1.0
	for _, flow := range repo.Workflows {
		if flow.State == "running" {
			best = max(best, workflowProgress(game, repo, flow, now))
		}
	}
	return best
}

/* ---------- workers ---------- */

func drawWorker(d *core.Drawing, p iso, w workerSpot, t float32, reduced bool) {
	x, y := p.point(w.x, 0.22, w.z)
	swing := float32(math.Abs(math.Sin(float64(t*9 + float32(w.index)))))
	step := float32(0)
	bob := float32(0)
	if !reduced {
		step = float32(math.Sin(float64(t*12 + float32(w.index))))
		bob = float32(math.Abs(math.Sin(float64(t*12+float32(w.index))))) * 1.2
	}
	y -= bob
	drawGlow(d, x, y+2, 12, core.RGB(0x4493F8), 0.12)
	// Legs.
	d.SetStrokeColor(core.RGB(0x30363D))
	d.SetLineWidth(2.5)
	d.BeginPath()
	d.MoveTo(x-2, y-6)
	d.LineTo(x-3+step*2, y)
	d.MoveTo(x+2, y-6)
	d.LineTo(x+3-step*2, y)
	d.Stroke()
	// Body and vest.
	d.SetFillColor(core.RGB(0x1F6FEB))
	d.FillRect(x-4, y-13, 8, 8)
	d.SetFillColor(core.RGB(0xE3B341))
	d.FillRect(x-4, y-11, 8, 2)
	// Head and helmet.
	d.SetFillColor(core.RGB(0xF0D6B8))
	d.FillRect(x-2.5, y-18, 5, 5)
	d.SetFillColor(core.RGB(0xD29922))
	d.FillRect(x-3.5, y-19.5, 7, 2.5)
	// Arm with the hammer.
	ax := x + 4
	ay := y - 12
	hx := ax + 5
	hy := ay - 4 + swing*7
	d.SetStrokeColor(core.RGB(0x1F6FEB))
	d.SetLineWidth(2)
	d.BeginPath()
	d.MoveTo(ax, ay)
	d.LineTo(hx, hy)
	d.Stroke()
	d.SetFillColor(core.RGB(0x8B949E))
	d.FillRect(hx-2, hy-2, 5, 3)
}

/* ---------- BOSS ---------- */

// bossScaleFor grows a new boss from a point to its full size in 0.6 s.
func bossScaleFor(scene *cityScene, game Game, anim int, reduced bool) float32 {
	// Reduced motion stops the animation clock, so the boss shows at full size at once.
	if game.Boss == nil || reduced {
		scene.bossKey = ""
		return 1.15
	}
	key := fmt.Sprintf("%s/%s/%d/%s", game.Boss.RepoID, game.Boss.Repo, game.Boss.WorkflowID, game.Boss.Workflow)
	if scene.bossKey != key {
		scene.bossKey = key
		scene.bossSeen = anim
	}
	e := float32(anim-scene.bossSeen) / sceneFPS / 0.6
	if e < 0 {
		e = 0
	}
	if e > 1 {
		e = 1
	}
	scale := 1.15 * (1 - (1-e)*(1-e)*(1-e))
	if scale < 0.01 {
		scale = 0.01
	}
	return scale
}

// bossPose puts the bug on its 2.4-unit orbit around the site. It faces the
// direction it walks and bobs with the design's seven-cycle rhythm.
type bossPose struct {
	x, y, z, yaw float32
}

func bossPoseOf(b cityBuilding, t float32) bossPose {
	ang := 0.8 + t*0.42
	return bossPose{
		x:   b.bx + float32(math.Cos(float64(ang)))*2.4,
		z:   b.bz + float32(math.Sin(float64(ang)))*2.4,
		y:   0.22 + float32(math.Abs(math.Sin(float64(t*7))))*0.05,
		yaw: -ang,
	}
}

func (p bossPose) world(lx, ly, lz float32) (x, y, z float32) {
	c, s := float32(math.Cos(float64(p.yaw))), float32(math.Sin(float64(p.yaw)))
	return p.x + lx*c + lz*s, p.y + ly, p.z - lx*s + lz*c
}

func drawBossBeam(d *core.Drawing, p iso, b cityBuilding, t float32, reduced bool) {
	topX, topY := p.point(b.bx, 8.2, b.bz)
	botX, botY := p.point(b.bx, 0.5, b.bz)
	halfTop := 0.8 * isoA * p.s
	halfBot := 1.6 * isoA * p.s
	alpha := float32(0.22)
	if !reduced {
		alpha += 0.06 * float32(math.Sin(float64(t*4)))
	}
	poly(d, [][2]float32{
		{topX - halfTop, topY}, {topX + halfTop, topY}, {botX + halfBot, botY}, {botX - halfBot, botY},
	}, core.RGBA(0xF85149, alpha))
}

// drawBoss paints the boss bug from the design's model: a red shell with a
// seam and five spots, a dark head with eyes, two antennae and six walking
// legs, all on the site's orbit.
func drawBoss(d *core.Drawing, p iso, pose bossPose, t float32, reduced bool, scale float32) {
	cosY, sinY := float32(math.Cos(float64(pose.yaw))), float32(math.Sin(float64(pose.yaw)))
	camX, camY, camZ := p.cosAz*isoC, float32(isoE), p.sinAz*isoC
	lightX, lightY, lightZ := float32(0.44), float32(0.82), float32(0.36)
	rot := func(lx, ly, lz float32) (float32, float32, float32) {
		return lx*cosY + lz*sinY, ly, -lx*sinY + lz*cosY
	}
	point3 := func(lx, ly, lz float32) (float32, float32, float32) {
		wx, wy, wz := rot(lx, ly, lz)
		sx, sy := p.point(pose.x+wx, pose.y+wy, pose.z+wz)
		return sx, sy, (pose.x+wx)*p.cosAz + (pose.z+wz)*p.sinAz
	}

	// Ground shadow.
	sx, sy := p.point(pose.x, 0.24, pose.z)
	d.SetFillColor(core.RGBA(0x010409, 0.32))
	d.BeginPath()
	d.Ellipse(sx, sy, 1.3*scale*isoA*p.s, 1.3*scale*isoB*p.s)
	d.Fill()

	// Six legs, the far side darker, stepping with the design's rhythm.
	camLocalX := isoC * (p.cosAz*cosY - p.sinAz*sinY)
	for side := float32(-1); side <= 1; side += 2 {
		for k := 0; k < 3; k++ {
			z0 := []float32{-0.5, 0.05, 0.6}[k] * scale
			swing, lift := float32(0), float32(0)
			if !reduced {
				s := float32(math.Sin(float64(t*12 + float32(k)*2.1)))
				swing = s * 0.12 * scale
				if s > 0 {
					lift = s * 0.05 * scale
				}
			}
			hx, hy, _ := point3(side*0.62*scale, 0.55*scale, z0)
			kx, ky, _ := point3(side*1.02*scale, 0.28*scale, z0+swing*0.6)
			fx, fy, _ := point3(side*1.16*scale, 0.02*scale+lift, z0+swing)
			col := shade(core.RGB(0x5C0E10), 0.7)
			if side*camLocalX > 0 {
				col = core.RGB(0x5C0E10)
			}
			d.SetStrokeColor(col)
			d.SetLineWidth(3.4)
			d.BeginPath()
			d.MoveTo(hx, hy)
			d.LineTo(kx, ky)
			d.Stroke()
			d.SetLineWidth(2.6)
			d.BeginPath()
			d.MoveTo(kx, ky)
			d.LineTo(fx, fy)
			d.Stroke()
			d.SetFillColor(col)
			d.BeginPath()
			d.Arc(fx, fy, 1.4, 0, 6.2832, false)
			d.Fill()
		}
	}

	headFront := func() bool {
		wx, wy, wz := rot(0, 0, 1)
		return wx*camX+wy*camY+wz*camZ > 0
	}()
	if !headFront {
		drawBossHead(d, p, pose, scale, t, reduced, false)
	}

	// Shell: visible quads of the scaled sphere, far to near.
	rx, ry, rz := 0.78*scale, 0.5*scale, 1.05*scale
	cy := 0.62 * scale
	type shellQuad struct {
		pts   [4][2]float32
		depth float32
		col   core.Color
	}
	quads := make([]shellQuad, 0, 84)
	const latN, lonN = 6, 14
	for i := 0; i < latN; i++ {
		lat0 := -math.Pi/2 + math.Pi*float64(i)/latN
		lat1 := -math.Pi/2 + math.Pi*float64(i+1)/latN
		midLat := (lat0 + lat1) / 2
		for j := 0; j < lonN; j++ {
			lon0 := 2 * math.Pi * float64(j) / lonN
			lon1 := 2 * math.Pi * float64(j+1) / lonN
			midLon := (lon0 + lon1) / 2
			nx := math.Cos(midLat) * math.Cos(midLon) / 0.78
			ny := math.Sin(midLat) / 0.5
			nz := math.Cos(midLat) * math.Sin(midLon) / 1.05
			norm := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if norm == 0 {
				continue
			}
			wnx, wny, wnz := rot(float32(nx/norm), float32(ny/norm), float32(nz/norm))
			if wnx*camX+wny*camY+wnz*camZ <= 0 {
				continue
			}
			corner := func(lat, lon float64) ([2]float32, float32) {
				lx := rx * float32(math.Cos(lat)*math.Cos(lon))
				ly := cy + ry*float32(math.Sin(lat))
				lz := rz * float32(math.Cos(lat)*math.Sin(lon))
				sx, sy, depth := point3(lx, ly, lz)
				return [2]float32{sx, sy}, depth
			}
			c00, d00 := corner(lat0, lon0)
			c10, d10 := corner(lat0, lon1)
			c11, d11 := corner(lat1, lon1)
			c01, d01 := corner(lat1, lon0)
			lit := wnx*lightX + wny*lightY + wnz*lightZ
			if lit < 0 {
				lit = 0
			}
			quads = append(quads, shellQuad{
				pts:   [4][2]float32{c00, c10, c11, c01},
				depth: (d00 + d10 + d11 + d01) / 4,
				col:   shade(core.RGB(0xDA3633), 0.65+0.55*lit),
			})
		}
	}
	sort.SliceStable(quads, func(i, j int) bool { return quads[i].depth < quads[j].depth })
	for _, q := range quads {
		poly(d, [][2]float32{q.pts[0], q.pts[1], q.pts[2], q.pts[3]}, q.col)
	}

	// Seam along the shell's spine.
	d.SetStrokeColor(core.RGB(0x5C0E10))
	d.SetLineWidth(2.2)
	d.BeginPath()
	for k := 0; k <= 8; k++ {
		lz := (-0.85 + 1.7*float64(k)/8) * float64(scale)
		ly := cy + ry*float32(math.Sqrt(math.Max(0, 1-(lz/float64(rz))*(lz/float64(rz)))))
		sx, sy, _ := point3(0, ly+0.015*scale, float32(lz))
		if k == 0 {
			d.MoveTo(sx, sy)
		} else {
			d.LineTo(sx, sy)
		}
	}
	d.Stroke()

	// Five shell spots.
	for _, spot := range [][2]float32{{0.35, -0.3}, {-0.35, -0.3}, {0.32, 0.3}, {-0.32, 0.3}, {0, -0.7}} {
		lx, lz := spot[0]*scale, spot[1]*scale
		q := 1 - (lx/rx)*(lx/rx) - (lz/rz)*(lz/rz)
		if q < 0 {
			continue
		}
		ly := cy + ry*float32(math.Sqrt(float64(q))) + 0.02*scale
		sx, sy, _ := point3(lx, ly, lz)
		d.SetFillColor(core.RGB(0x2D0A0B))
		d.BeginPath()
		d.Ellipse(sx, sy, 0.16*scale*p.s, 0.12*scale*p.s)
		d.Fill()
	}

	if headFront {
		drawBossHead(d, p, pose, scale, t, reduced, true)
	}
}

// drawBossHead paints the head, and its eyes and antennae when the head
// faces the camera.
func drawBossHead(d *core.Drawing, p iso, pose bossPose, scale, t float32, reduced, face bool) {
	hx, hy, _ := func() (float32, float32, float32) {
		wx, wy, wz := pose.world(0, 0.62*scale, 1.0*scale)
		sx, sy := p.point(wx, wy, wz)
		return sx, sy, 0
	}()
	r := 0.44 * scale * p.s
	d.SetFillColor(core.RGB(0x7A1114))
	d.BeginPath()
	d.Arc(hx, hy, r, 0, 6.2832, false)
	d.Fill()
	d.SetFillColor(core.RGB(0x8E1519))
	d.BeginPath()
	d.Arc(hx-r*0.1, hy-r*0.1, r*0.78, 0, 6.2832, false)
	d.Fill()
	if !face {
		return
	}
	for _, side := range []float32{-1, 1} {
		wx, wy, wz := pose.world(side*0.2*scale, 0.8*scale, 1.3*scale)
		ex, ey := p.point(wx, wy, wz)
		d.SetFillColor(core.RGB(0xFFE0DC))
		d.BeginPath()
		d.Arc(ex, ey, 0.14*scale*p.s, 0, 6.2832, false)
		d.Fill()
		pxw, pyw, pzw := pose.world(side*0.21*scale, 0.82*scale, 1.43*scale)
		sx, sy := p.point(pxw, pyw, pzw)
		d.SetFillColor(core.RGB(0x0D1117))
		d.BeginPath()
		d.Arc(sx, sy, 0.07*scale*p.s, 0, 6.2832, false)
		d.Fill()
		// Antenna.
		bxw, byw, bzw := pose.world(side*0.55*scale, 0.98*scale, 1.12*scale)
		tipX := side*1.05*scale + 0.04*scale*float32(math.Sin(float64(t*3+side)))
		txw, tyw, tzw := pose.world(tipX, 1.35*scale, 1.4*scale)
		ax, ay := p.point(bxw, byw, bzw)
		cx, cy := p.point(txw, tyw, tzw)
		d.SetStrokeColor(core.RGB(0x5C0E10))
		d.SetLineWidth(2.2)
		d.BeginPath()
		d.MoveTo(ax, ay)
		d.LineTo(cx, cy)
		d.Stroke()
		d.SetFillColor(core.RGB(0xFF7B72))
		d.BeginPath()
		d.Arc(cx, cy, 0.07*scale*p.s, 0, 6.2832, false)
		d.Fill()
	}
}

/* ---------- floating tags ---------- */

type tagKind int

const (
	tagRepo tagKind = iota
	tagHQ
	tagBoss
)

type cityTag struct {
	x     core.Point
	kind  tagKind
	name  string
	level int
	repo  GameRepo
	hp    int
	// progress is a running site's live progress, -1 when unknown.
	progress float64
}

func drawTag(d *core.Drawing, p iso, tag cityTag) {
	ax, ay := float32(tag.x.X), float32(tag.x.Y)
	d.SetTextBaseline(core.BaselineMiddle)
	d.SetTextAlign(core.TextAlignLeft)

	badge := "HQ"
	badgeColor := gBlue
	border := gBlue
	status := "success"
	if tag.kind == tagRepo {
		badge = fmt.Sprintf("LV%d", maxInt(1, tag.level))
		badgeColor = gYellow
		border = statusColor(tag.repo.Status)
		status = tag.repo.Status
	} else if tag.kind == tagBoss {
		badge = "BOSS"
		badgeColor = gRed
		border = gRed
	}
	nameFont := core.Font{Size: 14, Weight: core.FontWeightBold}
	name := tag.name
	if d.MeasureText(name, nameFont) > 128 {
		nameFont.Size = 12
	}
	name = ellipsize(d, name, nameFont, 128)
	nameW := d.MeasureText(name, nameFont)
	badgeW := d.MeasureText(badge, core.Font{Size: 9.5, Weight: core.FontWeightBold}) + 11
	pillW := 5 + badgeW + 5 + 5 + 5 + 4 + nameW + 9
	if pillW > 198 {
		pillW = 198
	}
	if pillW < badgeW+38 {
		pillW = badgeW + 38
	}
	pillH := float32(22)
	x0 := ax - pillW/2
	y0 := ay - 41

	if tag.kind == tagRepo && status == "failure" {
		drawGlow(d, ax, y0+pillH/2, pillW*0.8, gRed, 0.18)
	}
	roundRectFill(d, x0, y0, pillW, pillH, pillH/2, core.RGBA(0x0D1117, 0.92))
	d.SetStrokeColor(border)
	d.SetLineWidth(1.4)
	roundRectStroke(d, x0, y0, pillW, pillH, pillH/2)
	roundRectFill(d, x0+5, y0+4, badgeW, pillH-8, 5, badgeColor)
	d.SetFillColor(core.RGB(0x0D1117))
	d.SetTextAlign(core.TextAlignCenter)
	d.FillText(badge, x0+5+badgeW/2, y0+pillH/2, core.Font{Size: 9.5, Weight: core.FontWeightBold})
	dotX := x0 + 5 + badgeW + 7
	d.SetFillColor(statusColor(status))
	d.BeginPath()
	d.Arc(dotX, y0+pillH/2, 2.3, 0, 6.2832, false)
	d.Fill()
	d.SetFillColor(gInk)
	d.SetTextAlign(core.TextAlignLeft)
	d.FillText(name, dotX+5, y0+pillH/2, nameFont)

	if tag.kind == tagHQ {
		return
	}
	barY := ay - 13
	barH := float32(11)
	barW := float32(128)
	bx0 := ax - barW/2
	roundRectFill(d, bx0, barY, barW, barH, barH/2, core.RGBA(0x0D1117, 0.88))
	if tag.kind == tagBoss {
		fill := float32(tag.hp) / 100
		roundRectFill(d, bx0+5, barY+3, (barW-10)*fill, barH-6, 3, gRed)
		d.SetFillColor(gRedPale)
		d.SetTextAlign(core.TextAlignRight)
		d.FillText(fmt.Sprintf("HP %d", tag.hp), bx0+barW-6, barY+barH/2+0.5, core.Font{Size: 8.5, Weight: core.FontWeightBold})
		return
	}
	if tag.repo.Status == "running" {
		d.SetTextAlign(core.TextAlignRight)
		d.SetFillColor(gYellow)
		// Unknown progress leaves the bar empty with a dash, as the event list shows.
		if tag.progress < 0 {
			d.FillText("—", bx0+barW-6, barY+barH/2+0.5, core.Font{Size: 8.5, Weight: core.FontWeightBold})
			return
		}
		progress := max(tag.progress, 0.01)
		roundRectFill(d, bx0+5, barY+3, (barW-10)*float32(progress), barH-6, 3, gYellow)
		d.SetFillColor(gYellow)
		d.FillText(fmt.Sprintf("%.0f%%", progress*100), bx0+barW-6, barY+barH/2+0.5, core.Font{Size: 8.5, Weight: core.FontWeightBold})
		return
	}
	history := tag.repo.History
	if len(history) > 14 {
		history = history[len(history)-14:]
	}
	segW := float32(4.6)
	gap := float32(1.6)
	start := bx0 + 6
	ok := 0
	for i := 0; i < 14; i++ {
		col := core.RGB(0x30363D)
		if i < len(history) {
			switch history[i] {
			case "success":
				col = gGreen
				ok++
			case "failure":
				col = gRed
			case "other":
				col = gDim
			}
		}
		roundRectFill(d, start+float32(i)*(segW+gap), barY+3, segW, barH-6, 2, col)
	}
	d.SetFillColor(gMuted)
	d.SetTextAlign(core.TextAlignRight)
	d.FillText(fmt.Sprintf("%d/%d", ok, len(history)), bx0+barW-5, barY+barH/2+0.5, core.Font{Size: 8.5, Weight: core.FontWeightSemibold})
}

// clearEffects drops the celebrations in flight.
func (s *cityScene) clearEffects() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.effects = nil
}

func (s *cityScene) effectsSnapshot() []cityEffect {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]cityEffect(nil), s.effects...)
}

// addCelebrations turns fresh decisive runs into short scene effects. The
// first snapshot is seeded by absorb, so it raises nothing.
func (s *cityScene) addCelebrations(events []GameEvent, game Game, anim int) {
	at := anim
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, event := range events {
		index := -1
		for j, repo := range game.Repos {
			if inRepo(event.RepoID, event.Repo, repo) {
				index = j
				break
			}
		}
		if index < 0 {
			continue
		}
		pos := buildingPositions[index%len(buildingPositions)]
		x, z := float32(pos[0]-12), float32(pos[1]-7)
		height := float32(0.3) + float32(game.Repos[index].Level)*0.85
		top := 0.22 + height
		seed := anim*7 + i*13
		switch event.Kind {
		case "success":
			if event.XP > 0 {
				s.effects = append(s.effects, cityEffect{kind: effectText, at: at, x: x, z: z, y: top + 3.4,
					color: gGreen, text: fmt.Sprintf("+%d XP", event.XP), seed: seed})
			}
			s.effects = append(s.effects,
				cityEffect{kind: effectBurst, at: at, x: x, z: z, y: top + 0.8, color: gGreen, seed: seed},
				cityEffect{kind: effectCoins, at: at, x: x, z: z, y: top + 1.0, color: gYellow, seed: seed},
				cityEffect{kind: effectRing, at: at, x: x, z: z, y: 0.24, color: gGreen, seed: seed})
		case "failure":
			s.effects = append(s.effects,
				cityEffect{kind: effectBurst, at: at, x: x, z: z, y: top + 0.8, color: gRed, seed: seed},
				cityEffect{kind: effectText, at: at, x: x, z: z, y: top + 3.4, color: gRed, text: "失败", seed: seed})
		}
		if event.LevelUp > 0 {
			s.effects = append(s.effects,
				cityEffect{kind: effectText, at: at, x: x, z: z, y: top + 4.6, color: gYellow,
					text: "LEVEL UP", big: true, seed: seed + 3},
				cityEffect{kind: effectBurst, at: at, x: x, z: z, y: top + 1.0, color: gYellow, seed: seed + 5},
				cityEffect{kind: effectRing, at: at, x: x, z: z, y: 0.24, color: gYellow, seed: seed + 5})
		}
		if event.BossKill {
			s.effects = append(s.effects,
				cityEffect{kind: effectText, at: at, x: x, z: z, y: top + 4.6, color: gPurple,
					text: "BOSS 击杀 +60 XP", big: true, seed: seed + 7},
				cityEffect{kind: effectBurst, at: at, x: x, z: z, y: top + 1.2, color: gPurple, seed: seed + 9},
				cityEffect{kind: effectCoins, at: at, x: x, z: z, y: top + 1.2, color: gYellow, seed: seed + 9})
		}
	}
	if len(s.effects) > effectLimit {
		s.effects = s.effects[len(s.effects)-effectLimit:]
	}
}

func drawEffects(d *core.Drawing, p iso, effects []cityEffect, anim int) {
	for _, effect := range effects {
		elapsed := float32(anim-effect.at) / sceneFPS
		if elapsed < 0 {
			continue
		}
		sx, sy := p.point(effect.x, effect.y, effect.z)
		switch effect.kind {
		case effectBurst:
			if elapsed > effectBurstLife {
				continue
			}
			s := elapsed / effectBurstLife
			alpha := 1 - s
			for i := 0; i < 18; i++ {
				ang := float64(hash01(effect.seed+i*3)) * 6.2832
				speed := float64(22 + hash01(effect.seed+i*5)*34)
				px := sx + float32(math.Cos(ang))*float32(speed)*elapsed
				py := sy + float32(math.Sin(ang))*float32(speed)*elapsed - 42*elapsed + 34*elapsed*elapsed
				d.SetFillColor(alphaColor(effect.color, alpha))
				d.BeginPath()
				d.Arc(px, py, 2.2, 0, 6.2832, false)
				d.Fill()
			}
		case effectCoins:
			if elapsed > effectCoinsLife {
				continue
			}
			s := elapsed / effectCoinsLife
			alpha := float32(1)
			if s > 0.7 {
				alpha = 1 - (s-0.7)/0.3
			}
			for i := 0; i < 7; i++ {
				ang := float64(hash01(effect.seed+i*11)) * 6.2832
				speed := float64(12 + hash01(effect.seed+i*13)*22)
				px := sx + float32(math.Cos(ang))*float32(speed)*elapsed
				py := sy - 40*elapsed + 58*elapsed*elapsed + float32(math.Sin(ang))*8*elapsed
				d.SetFillColor(alphaColor(gYellow, alpha))
				d.BeginPath()
				d.Arc(px, py, 3.2, 0, 6.2832, false)
				d.Fill()
				d.SetStrokeColor(alphaColor(core.RGB(0x9E6A03), alpha))
				d.SetLineWidth(1)
				d.BeginPath()
				d.Arc(px, py, 1.5, 0, 6.2832, false)
				d.Stroke()
			}
		case effectText:
			if elapsed > effectTextLife {
				continue
			}
			s := elapsed / effectTextLife
			rise := float32(2.2) * (1 - (1-s)*(1-s))
			alpha := float32(1)
			if s > 0.7 {
				alpha = 1 - (s-0.7)/0.3
			}
			px, py := p.point(effect.x, effect.y+rise, effect.z)
			fontSize := float32(16)
			if effect.big {
				fontSize = 20
			}
			font := core.Font{Size: core.Points(fontSize), Weight: core.FontWeight(800)}
			d.SetTextAlign(core.TextAlignCenter)
			d.SetTextBaseline(core.BaselineMiddle)
			d.SetLineWidth(3.5)
			d.SetStrokeColor(core.RGBA(0x010409, alpha*0.9))
			d.StrokeText(effect.text, px, py, font)
			d.SetFillColor(alphaColor(effect.color, alpha))
			d.FillText(effect.text, px, py, font)
		case effectRing:
			if elapsed > effectRingLife {
				continue
			}
			s := elapsed / effectRingLife
			rx := (0.8 + 2.4*s) * isoA * p.s
			ry := (0.8 + 2.4*s) * isoB * p.s
			d.SetStrokeColor(alphaColor(effect.color, (1-s)*0.8))
			d.SetLineWidth(2)
			d.BeginPath()
			d.Ellipse(sx, sy, rx, ry)
			d.Stroke()
		}
	}
	d.SetTextAlign(core.TextAlignCenter)
}

func drawDust(d *core.Drawing, p iso, t float32) {
	for i := 0; i < 24; i++ {
		x := (hash01(i*3+1) - 0.5) * 28
		z := (hash01(i*7+2) - 0.5) * 18
		y := float32(math.Mod(float64(t*0.35+hash01(i*11+5)*12), 12))
		sx, sy := p.point(x, y, z)
		alpha := 0.16 + 0.12*float32(math.Sin(float64(t*2+float32(i))))
		d.SetFillColor(core.RGBA(0x56D364, alpha))
		d.BeginPath()
		d.Arc(sx, sy, 1.3, 0, 6.2832, false)
		d.Fill()
	}
}

func drawVignette(d *core.Drawing, w, h float32) {
	g := core.CanvasRadial(w*0.5, h*0.52, min32(w, h)*0.32, w*0.5, h*0.52, max32(w, h)*0.62,
		core.GradientStop{Offset: 0, Color: core.RGBA(0x0D1117, 0)},
		core.GradientStop{Offset: 0.62, Color: core.RGBA(0x0D1117, 0)},
		core.GradientStop{Offset: 1, Color: core.RGBA(0x0D1117, 0.72)})
	d.SetFillGradient(g)
	d.FillRect(0, 0, w, h)
}

/* ---------- primitives ---------- */

func tagPoint(p iso, x, y, z float32) core.Point {
	sx, sy := p.point(x, y, z)
	return core.Point{X: core.Points(sx), Y: core.Points(sy)}
}

func proj(p iso, x, y, z float32) [2]float32 {
	sx, sy := p.point(x, y, z)
	return [2]float32{sx, sy}
}

func boxPolys(p iso, x, y, z, sx, sy, sz float32) (top, right, front [4][2]float32) {
	hx, hz := sx/2, sz/2
	xp, zp := x+p.xFace*hx, z+p.zFace*hz
	top = [4][2]float32{
		proj(p, x-hx, y+sy, z-hz), proj(p, x+hx, y+sy, z-hz),
		proj(p, x+hx, y+sy, z+hz), proj(p, x-hx, y+sy, z+hz),
	}
	right = [4][2]float32{
		proj(p, xp, y, z-hz), proj(p, xp, y+sy, z-hz),
		proj(p, xp, y+sy, z+hz), proj(p, xp, y, z+hz),
	}
	front = [4][2]float32{
		proj(p, x-hx, y, zp), proj(p, x-hx, y+sy, zp),
		proj(p, x+hx, y+sy, zp), proj(p, x+hx, y, zp),
	}
	return top, right, front
}

func drawBox(d *core.Drawing, p iso, x, y, z, sx, sy, sz float32, top, right, front core.Color) {
	topPoly, rightPoly, frontPoly := boxPolys(p, x, y, z, sx, sy, sz)
	// Keep the face on the screen's right lighter, whichever world side it is.
	if p.xFace*(sx/2)*p.sinAz < -p.zFace*(sz/2)*p.cosAz {
		right, front = front, right
	}
	poly4(d, topPoly, top)
	poly4(d, rightPoly, right)
	poly4(d, frontPoly, front)
}

func poly4(d *core.Drawing, pts [4][2]float32, color core.Color) {
	poly(d, [][2]float32{pts[0], pts[1], pts[2], pts[3]}, color)
}

func drawBoxAlpha(d *core.Drawing, p iso, x, y, z, sx, sy, sz float32, top, right, front core.Color) {
	drawBox(d, p, x, y, z, sx, sy, sz, top, right, front)
}

func boxEdges(d *core.Drawing, p iso, x, y, z, sx, sy, sz float32) {
	hx, hz := sx/2, sz/2
	edges := [][4][3]float32{
		{{x - hx, y, z - hz}, {x + hx, y, z - hz}, {x + hx, y + sy, z - hz}, {x - hx, y + sy, z - hz}},
		{{x - hx, y, z + hz}, {x + hx, y, z + hz}, {x + hx, y + sy, z + hz}, {x - hx, y + sy, z + hz}},
		{{x + hx, y, z - hz}, {x + hx, y, z + hz}, {x + hx, y + sy, z + hz}, {x + hx, y + sy, z - hz}},
	}
	for _, face := range edges {
		d.BeginPath()
		ax, ay := p.point(face[0][0], face[0][1], face[0][2])
		d.MoveTo(ax, ay)
		for _, pt := range face[1:] {
			bx, by := p.point(pt[0], pt[1], pt[2])
			d.LineTo(bx, by)
		}
		d.ClosePath()
		d.Stroke()
	}
}

func drawLine3(d *core.Drawing, p iso, x0, y0, z0, x1, y1, z1 float32) {
	ax, ay := p.point(x0, y0, z0)
	bx, by := p.point(x1, y1, z1)
	d.BeginPath()
	d.MoveTo(ax, ay)
	d.LineTo(bx, by)
	d.Stroke()
}

// faceQuad paints a rectangle on a building face. When zFace is true the
// rectangle lies at z = plane, otherwise at x = plane.
func faceQuad(d *core.Drawing, p iso, a0, y0, a1, y1, plane float32, zFace bool, color core.Color) {
	var pts [][2]float32
	if zFace {
		pts = [][2]float32{
			proj(p, a0, y0, plane), proj(p, a1, y0, plane),
			proj(p, a1, y1, plane), proj(p, a0, y1, plane),
		}
	} else {
		pts = [][2]float32{
			proj(p, plane, y0, a0), proj(p, plane, y0, a1),
			proj(p, plane, y1, a1), proj(p, plane, y1, a0),
		}
	}
	poly(d, pts, color)
}

func poly(d *core.Drawing, pts [][2]float32, color core.Color) {
	if len(pts) < 3 {
		return
	}
	d.SetFillColor(color)
	d.BeginPath()
	d.MoveTo(pts[0][0], pts[0][1])
	for _, pt := range pts[1:] {
		d.LineTo(pt[0], pt[1])
	}
	d.ClosePath()
	d.Fill()
}

func strokePoly(d *core.Drawing, pts [][2]float32) {
	if len(pts) < 2 {
		return
	}
	d.BeginPath()
	d.MoveTo(pts[0][0], pts[0][1])
	for _, pt := range pts[1:] {
		d.LineTo(pt[0], pt[1])
	}
	d.ClosePath()
	d.Stroke()
}

func drawGlow(d *core.Drawing, x, y, r float32, c core.Color, alpha float32) {
	if r <= 0 {
		return
	}
	g := core.CanvasRadial(x, y, 0, x, y, r,
		core.GradientStop{Offset: 0, Color: alphaColor(c, alpha)},
		core.GradientStop{Offset: 0.55, Color: alphaColor(c, alpha*0.35)},
		core.GradientStop{Offset: 1, Color: alphaColor(c, 0)})
	d.SetFillGradient(g)
	d.FillRect(x-r, y-r, 2*r, 2*r)
}

func roundRectFill(d *core.Drawing, x, y, w, h, r float32, c core.Color) {
	if w <= 0 || h <= 0 {
		return
	}
	d.SetFillColor(c)
	d.BeginPath()
	d.RoundRect(x, y, w, h, r)
	d.Fill()
}

func roundRectStroke(d *core.Drawing, x, y, w, h, r float32) {
	d.BeginPath()
	d.RoundRect(x, y, w, h, r)
	d.Stroke()
}

func alphaColor(c core.Color, alpha float32) core.Color {
	return core.RGBA(uint32(c)>>8, alpha)
}

func hash01(i int) float32 {
	x := uint32(i)*2654435761 + 0x9E3779B9
	x ^= x >> 13
	x *= 1274126177
	x ^= x >> 16
	return float32(x%1000) / 1000
}

func ellipsize(d *core.Drawing, s string, font core.Font, maxWidth float32) string {
	if d.MeasureText(s, font) <= maxWidth {
		return s
	}
	runes := []rune(s)
	for len(runes) > 1 {
		runes = runes[:len(runes)-1]
		candidate := string(runes) + "…"
		if d.MeasureText(candidate, font) <= maxWidth {
			return candidate
		}
	}
	return string(runes)
}

func max32(a, b float32) float32 {
	if a > b {
		return a
	}
	return b
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

// shade scales an sRGB color's channels toward black.
func shade(c core.Color, factor float32) core.Color {
	r := float32((c >> 24) & 0xFF)
	g := float32((c >> 16) & 0xFF)
	b := float32((c >> 8) & 0xFF)
	return core.RGB(uint32(min32(r*factor, 255))<<16 | uint32(min32(g*factor, 255))<<8 | uint32(min32(b*factor, 255)))
}

// sceneRepos picks at most eight sites so the city stays readable. The boss
// site and any focused site always keep a plot.
func sceneRepos(game Game, selected string) []GameRepo {
	repos := append([]GameRepo(nil), game.Repos...)
	if len(repos) <= 8 {
		return repos
	}
	repos = repos[:8]
	next := len(repos) - 1
	include := func(fullName string) {
		for _, repo := range repos {
			if repo.ID == fullName {
				return
			}
		}
		for _, repo := range game.Repos {
			if repo.ID == fullName && next >= 0 {
				repos[next] = repo
				next--
				return
			}
		}
	}
	if game.Boss != nil {
		for _, repo := range game.Repos {
			if matchesBoss(game.Boss, repo) {
				include(repo.ID)
				break
			}
		}
	}
	if selected != "" {
		include(selected)
	}
	return repos
}

// hitAt returns the site under a point. Hits are listed back to front as the sites are drawn, so the last one that contains the point is the one on top.
func hitAt(hits []cityHit, x, y float32) (string, bool) {
	for i := len(hits) - 1; i >= 0; i-- {
		hit := hits[i]
		if x >= hit.x0 && x <= hit.x1 && y >= hit.y0 && y <= hit.y1 {
			return hit.id, true
		}
	}
	return "", false
}

func buildingHit(p iso, b cityBuilding) cityHit {
	minX, minY := float32(1e9), float32(1e9)
	maxX, maxY := float32(-1e9), float32(-1e9)
	half := float32(1.65)
	top := b.height + 2.2
	for _, dx := range []float32{-half, half} {
		for _, dz := range []float32{-half, half} {
			for _, y := range []float32{0, top} {
				x, sy := p.point(b.bx+dx, y, b.bz+dz)
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if sy < minY {
					minY = sy
				}
				if sy > maxY {
					maxY = sy
				}
			}
		}
	}
	return cityHit{id: b.repo.ID, x0: minX, y0: minY, x1: maxX, y1: maxY}
}
