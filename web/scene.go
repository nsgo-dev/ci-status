package main

import (
	"math"
	"sort"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

type cityHit struct {
	id     string
	x0, y0 float32
	x1, y1 float32
}

type cityScene struct {
	mu   sync.Mutex
	hits []cityHit
}

// cityCanvas draws the isometric construction site behind the HUD.
func cityCanvas(ui *gameUI) core.Node {
	scene := &cityScene{}
	return core.Canvas{TestID: "city-scene", Label: "CI 建造场景：每栋楼是一个仓库，地面是近 7 天运行热力图",
		Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0),
			Width: core.Pct(100), Height: core.Pct(100)},
		Draw: func(d *core.Drawing, size core.Size) {
			game := gameData(ui)
			hits := drawCity(d, size, game, ui.selected.Get(), ui.anim.Get())
			scene.mu.Lock()
			scene.hits = hits
			scene.mu.Unlock()
		},
		OnPress: func(event core.PressEvent) {
			x, y := float32(event.Position.X), float32(event.Position.Y)
			scene.mu.Lock()
			defer scene.mu.Unlock()
			for _, hit := range scene.hits {
				if x >= hit.x0 && x <= hit.x1 && y >= hit.y0 && y <= hit.y1 {
					ui.selected.Set(hit.id)
					return
				}
			}
		}}
}

type building struct {
	repo   GameRepo
	cx, cy float32
	w, dep float32
	h      float32
	index  int
}

func drawCity(d *core.Drawing, size core.Size, game Game, selected string, anim int) []cityHit {
	w, h := float32(size.Width), float32(size.Height)
	if w <= 0 || h <= 0 {
		return nil
	}
	d.SetFillColor(gBg)
	d.FillRect(0, 0, w, h)

	// Cool rim light behind the skyline.
	glow := core.CanvasRadial(w*0.5, h*0.54, 20, w*0.5, h*0.54, w*0.62,
		core.GradientStop{Offset: 0, Color: core.RGBA(0x1F6FEB, 0.10)},
		core.GradientStop{Offset: 0.55, Color: core.RGBA(0x0D1117, 0)},
		core.GradientStop{Offset: 1, Color: core.RGBA(0x0D1117, 0)})
	d.SetFillGradient(glow)
	d.FillRect(0, 0, w, h)

	drawHeatGround(d, w, h, game)

	// Headquarters sits behind the sites.
	hqX, hqY := w*0.5, h*0.40
	drawTower(d, hqX, hqY, 80, 40, 100, gGreenD, gGreen, gGreenDD, game.Initials, "总部", 0)

	repos := sceneRepos(game, selected)
	positions := [][2]float32{
		{0.300, 0.545}, {0.405, 0.510}, {0.595, 0.510}, {0.700, 0.545},
		{0.300, 0.705}, {0.405, 0.735}, {0.595, 0.735}, {0.700, 0.705},
	}
	buildings := make([]building, 0, len(repos))
	for i, repo := range repos {
		pos := positions[i%len(positions)]
		buildings = append(buildings, building{
			repo: repo, cx: w * pos[0], cy: h * pos[1],
			w: 58, dep: 28, h: 36 + float32(repo.Level)*10, index: i,
		})
	}
	sort.SliceStable(buildings, func(i, j int) bool { return buildings[i].cy < buildings[j].cy })

	hits := make([]cityHit, 0, len(buildings))
	for _, b := range buildings {
		drawBuilding(d, b, selected == b.repo.ID, anim)
		hits = append(hits, cityHit{id: b.repo.ID,
			x0: b.cx - b.w*0.9, x1: b.cx + b.w*0.9,
			y0: b.cy - b.h - 70, y1: b.cy + b.dep})
	}
	return hits
}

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
			if repo.Name == game.Boss.Repo {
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

func drawHeatGround(d *core.Drawing, w, h float32, game Game) {
	cx, baseY := w*0.5, h*0.77
	tileW, tileH := float32(10), float32(5)
	if w < 900 {
		tileW, tileH = 8, 4
	}
	// Platform slab.
	slabW := float32(26) * tileW
	d.SetFillColor(core.RGB(0x11161D))
	d.BeginPath()
	d.MoveTo(cx, baseY-slabW*0.18)
	d.LineTo(cx+slabW, baseY+slabW*0.18)
	d.LineTo(cx, baseY+slabW*0.54)
	d.LineTo(cx-slabW, baseY+slabW*0.18)
	d.ClosePath()
	d.Fill()
	d.SetStrokeColor(core.RGB(0x30363D))
	d.SetLineWidth(1)
	d.Stroke()

	heat := game.Heat
	max := 1
	for _, day := range heat {
		for _, value := range day {
			if value > max {
				max = value
			}
		}
	}
	for day := 0; day < len(heat); day++ {
		for hour := 0; hour < len(heat[day]); hour++ {
			value := heat[day][hour]
			x := cx + float32(hour-12)*tileW + float32(day-3)*tileW*0.45
			y := baseY + float32(hour-12)*tileH*0.9 - float32(day-3)*tileH*0.6 + 12
			col := heatColor(value, max)
			d.SetFillColor(col)
			d.BeginPath()
			d.MoveTo(x, y-tileH)
			d.LineTo(x+tileW*0.62, y)
			d.LineTo(x, y+tileH)
			d.LineTo(x-tileW*0.62, y)
			d.ClosePath()
			d.Fill()
		}
	}
}

func heatColor(value, max int) core.Color {
	if value <= 0 {
		return core.RGB(0x161B22)
	}
	ratio := float64(value) / float64(max)
	switch {
	case ratio < 0.15:
		return core.RGB(0x0E4429)
	case ratio < 0.35:
		return core.RGB(0x006D32)
	case ratio < 0.65:
		return core.RGB(0x26A641)
	default:
		return core.RGB(0x39D353)
	}
}

func drawBuilding(d *core.Drawing, b building, selected bool, anim int) {
	accent := hexColor(b.repo.Accent)
	left := shade(accent, 0.42)
	right := shade(accent, 0.62)
	top := shade(accent, 0.95)
	x, y, ww, dep, hh := b.cx, b.cy, b.w, b.dep, b.h

	// Ground shadow.
	d.SetFillColor(core.RGBA(0x010409, 0.45))
	d.BeginPath()
	d.MoveTo(x, y-dep*0.4)
	d.LineTo(x+ww*0.72, y+dep*0.1)
	d.LineTo(x, y+dep*0.6)
	d.LineTo(x-ww*0.72, y+dep*0.1)
	d.ClosePath()
	d.Fill()

	drawTower(d, x, y, ww, dep, hh, left, right, top, b.repo.Name, fmtLevel(b.repo.Level), b.index)

	// Roof status light.
	status := statusOf(b.repo)
	light := statusColor(status)
	d.SetFillColor(light)
	d.BeginPath()
	d.Arc(x, y-hh-dep*0.18, 5, 0, float32(2*math.Pi), false)
	d.Fill()

	if selected {
		d.SetStrokeColor(accent)
		d.SetLineWidth(2.5)
		d.BeginPath()
		d.MoveTo(x, y+dep*0.55)
		d.LineTo(x+ww*0.78, y+dep*0.02)
		d.LineTo(x, y-hh-dep*0.55)
		d.LineTo(x-ww*0.78, y+dep*0.02)
		d.ClosePath()
		d.Stroke()
	}

	// Smoke and fire.
	switch status {
	case "failure":
		for i := 0; i < 3; i++ {
			fx := x + float32(i-1)*10
			fy := y - hh - dep*0.35 - float32((anim+i*3)%4)*3
			d.SetFillColor(core.RGBA(0xF85149, 0.85))
			d.BeginPath()
			d.MoveTo(fx, fy-10)
			d.LineTo(fx+6, fy)
			d.LineTo(fx-6, fy)
			d.ClosePath()
			d.Fill()
			d.SetFillColor(core.RGBA(0xE3B341, 0.9))
			d.BeginPath()
			d.MoveTo(fx, fy-5)
			d.LineTo(fx+3, fy)
			d.LineTo(fx-3, fy)
			d.ClosePath()
			d.Fill()
		}
	case "running":
		// A worker walks a beam over the roof.
		span := float32(18)
		phase := float32((anim*2)%8) / 7
		if phase > 0.5 {
			phase = 1 - phase
		}
		wx := x - span/2 + phase*span
		wy := y - hh - dep*0.42
		d.SetStrokeColor(core.RGBA(0xE3B341, 0.55))
		d.SetLineWidth(1.5)
		d.BeginPath()
		d.MoveTo(x-span, wy)
		d.LineTo(x+span, wy)
		d.Stroke()
		d.SetFillColor(gYellow)
		d.BeginPath()
		d.Arc(wx, wy-4, 3, 0, float32(2*math.Pi), false)
		d.Fill()
		d.SetFillColor(gYellow)
		d.FillRect(wx-2, wy-2, 4, 7)
	}

	drawTag(d, x, y-hh-dep*0.75, b.repo, selected)
}

func drawTower(d *core.Drawing, x, y, ww, dep, hh float32, left, right, top core.Color, name, level string, index int) {
	lx, ly := x-ww*0.5, y
	rx, ry := x+ww*0.5, y
	ty := y - hh

	// Left face.
	d.SetFillColor(left)
	d.BeginPath()
	d.MoveTo(lx, ly)
	d.LineTo(x, y+dep*0.5)
	d.LineTo(x, y+dep*0.5-hh)
	d.LineTo(lx, y-hh)
	d.ClosePath()
	d.Fill()
	// Right face.
	d.SetFillColor(right)
	d.BeginPath()
	d.MoveTo(rx, ry)
	d.LineTo(x, y+dep*0.5)
	d.LineTo(x, y+dep*0.5-hh)
	d.LineTo(rx, y-hh)
	d.ClosePath()
	d.Fill()
	// Top face.
	d.SetFillColor(top)
	d.BeginPath()
	d.MoveTo(x, ty-dep*0.5)
	d.LineTo(rx, ty)
	d.LineTo(x, ty+dep*0.5)
	d.LineTo(lx, ty)
	d.ClosePath()
	d.Fill()

	// Face outlines.
	d.SetStrokeColor(core.RGBA(0xF0F6FC, 0.18))
	d.SetLineWidth(1)
	d.BeginPath()
	d.MoveTo(lx, ly)
	d.LineTo(x, y+dep*0.5)
	d.LineTo(rx, ry)
	d.Stroke()
	d.BeginPath()
	d.MoveTo(lx, ly-hh)
	d.LineTo(x, y+dep*0.5-hh)
	d.LineTo(rx, ry-hh)
	d.Stroke()

	// Windows on the right face.
	windows := int(hh / 18)
	if windows > 5 {
		windows = 5
	}
	for row := 0; row < windows; row++ {
		for col := 0; col < 3; col++ {
			wx := x + 8 + float32(col)*11
			wy := y - hh + 12 + float32(row)*16
			d.SetFillColor(core.RGBA(0xF0F6FC, 0.22))
			d.FillRect(wx, wy, 6, 8)
		}
	}

	// The headquarters carries the organization's initials on its face.
	if level == "总部" && name != "" {
		d.SetFillColor(core.RGBA(0xF0F6FC, 0.88))
		d.SetTextAlign(core.TextAlignCenter)
		d.SetTextBaseline(core.BaselineMiddle)
		d.FillText(name, x, y-hh*0.55, core.Font{Family: "Rubik", Size: 20, Weight: core.FontWeightBold})
	}
	// Rooftop label.
	if name != "" {
		font := core.Font{Family: "Rubik", Size: 10, Weight: core.FontWeightBold}
		d.SetTextAlign(core.TextAlignCenter)
		d.SetTextBaseline(core.BaselineMiddle)
		tw := d.MeasureText(name, font)
		pad := float32(7)
		labelW := tw + pad*2 + 22
		lx0 := x - labelW/2
		ly0 := ty - dep*0.5 - 18
		d.SetFillColor(core.RGBA(0x0D1117, 0.88))
		d.RoundRect(lx0, ly0, labelW, 18, 9)
		d.Fill()
		d.SetStrokeColor(core.RGBA(0xF0F6FC, 0.22))
		d.SetLineWidth(1)
		d.RoundRect(lx0, ly0, labelW, 18, 9)
		d.Stroke()
		d.SetFillColor(gInk)
		d.FillText(name, x-6, ly0+9, font)
		d.SetFillColor(gYellow)
		d.SetTextAlign(core.TextAlignRight)
		d.FillText(level, lx0+labelW-5, ly0+9, core.Font{Family: "Rubik", Size: 8, Weight: core.FontWeightBold})
		d.SetTextAlign(core.TextAlignCenter)
	}
}

func drawTag(d *core.Drawing, x, y float32, repo GameRepo, selected bool) {
	accent := hexColor(repo.Accent)
	d.SetTextAlign(core.TextAlignCenter)
	d.SetTextBaseline(core.BaselineMiddle)

	segments := 14
	barW := float32(92)
	x0 := x - barW/2
	for i := 0; i < segments; i++ {
		c := core.RGB(0x30363D)
		if i < len(repo.History) {
			switch repo.History[i] {
			case "success":
				c = gGreen
			case "failure":
				c = gRed
			case "other":
				c = gDim
			}
		}
		d.SetFillColor(c)
		d.FillRect(x0+float32(i)*(barW/float32(segments))+0.5, y+12, barW/float32(segments)-1, 4)
	}
	if selected {
		d.SetStrokeColor(accent)
		d.SetLineWidth(1)
		d.BeginPath()
		d.RoundRect(x0-4, y+8, barW+8, 12, 4)
		d.Stroke()
	}
}

func fmtLevel(level int) string {
	switch level {
	case 1:
		return "LV1"
	case 2:
		return "LV2"
	case 3:
		return "LV3"
	case 4:
		return "LV4"
	case 5:
		return "LV5"
	default:
		return "LV6"
	}
}

// shade scales an sRGB color's channels toward black.
func shade(c core.Color, factor float32) core.Color {
	r := float32((c >> 24) & 0xFF)
	g := float32((c >> 16) & 0xFF)
	b := float32((c >> 8) & 0xFF)
	return core.RGB(uint32(r*factor)<<16 | uint32(g*factor)<<8 | uint32(b*factor))
}
