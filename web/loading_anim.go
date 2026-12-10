package main

import (
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// The loading card's construction loop: a crane lowers four floors onto a plot one by one, each floor's windows light up after it lands, a flag goes up on the roof, and the building fades for the next round.
const (
	buildFloors     = 4
	buildFloorH     = float32(0.5)
	buildFirstLand  = float32(0.7) // seconds into the loop the first floor lands
	buildFloorEvery = float32(0.75)
	buildDrop       = float32(0.55) // seconds a floor takes to come down
	buildFlagAt     = buildFirstLand + buildFloors*buildFloorEvery
	buildFadeAt     = buildFlagAt + 1.0
	buildLoop       = buildFadeAt + 0.45
)

// loadingTime is the loop time a frame count stands for; reduced motion holds the finished building.
func loadingTime(frame int, reduce bool) float32 {
	if reduce {
		return buildFadeAt - 0.01
	}
	t := float32(frame) / sceneFPS
	return t - buildLoop*float32(math.Floor(float64(t/buildLoop)))
}

// floorDrop is how far above its resting place floor i is at loop time t, 0 once it has landed, and whether it is in the air yet.
func floorDrop(i int, t float32) (lift float32, shown bool) {
	land := buildFirstLand + float32(i)*buildFloorEvery
	start := land - buildDrop
	if t < start {
		return 0, false
	}
	if t >= land {
		return 0, true
	}
	return 2.4 * (1 - easeOutCubic((t-start)/buildDrop)), true
}

// easeOutCubic slows a floor down as the crane sets it on the one below, without overshooting into it.
func easeOutCubic(x float32) float32 {
	x = 1 - x
	return 1 - x*x*x
}

// loadingBuild draws the construction loop; failed stops it half built with the crane's warning light on.
func loadingBuild(ui *gameUI, failed bool) core.Node {
	return core.Canvas{Label: "工地施工中", Style: core.Style{Width: core.Pt(176), Height: core.Pt(132)},
		Draw: func(d *core.Drawing, box core.Size) {
			frame, reduce := ui.anim.Get(), ui.Reduce()
			drawLoadingBuild(d, float32(box.Width), float32(box.Height), loadingTime(frame, reduce), frame, failed)
		}}
}

func drawLoadingBuild(d *core.Drawing, w, h, t float32, frame int, failed bool) {
	p := makeIso(30, w/2-10, h*0.74, 0.78)
	floors := buildFloors
	if failed {
		t = buildFirstLand + buildFloorEvery + 0.01
		floors = 2
	}

	// Plot: a slab with a faint grid and a soft glow under the building.
	drawBox(d, p, 0, -0.16, 0, 2.6, 0.16, 2.6, core.RGB(0x2A3442), core.RGB(0x1B222C), core.RGB(0x151B23))
	d.SetStrokeColor(core.RGBA(0x4493F8, 0.35))
	d.SetLineWidth(1)
	boxEdges(d, p, 0, -0.16, 0, 2.6, 0.16, 2.6)
	d.SetStrokeColor(core.RGBA(0x4493F8, 0.14))
	d.SetLineWidth(1)
	for _, v := range []float32{-0.65, 0, 0.65} {
		drawLine3(d, p, v, 0, -1.3, v, 0, 1.3)
		drawLine3(d, p, -1.3, 0, v, 1.3, 0, v)
	}

	fade := float32(1)
	if !failed && t > buildFadeAt {
		fade = 1 - (t-buildFadeAt)/(buildLoop-buildFadeAt)
	}

	// Crane behind the building: mast, jib reaching over the plot, and the cable to the floor on its way down.
	mx, mz := float32(1.05), float32(-1.05)
	mastTop := float32(buildFloors)*buildFloorH + 1.9
	d.SetStrokeColor(gAmber)
	d.SetLineWidth(2)
	drawLine3(d, p, mx, 0, mz, mx, mastTop, mz)
	d.SetLineWidth(1)
	for y := float32(0.3); y < mastTop; y += 0.45 {
		drawLine3(d, p, mx-0.08, y, mz, mx+0.08, y+0.3, mz)
	}
	d.SetLineWidth(2)
	drawLine3(d, p, mx+0.35, mastTop, mz+0.35, -0.2, mastTop, 0.2)
	drawBox(d, p, mx+0.4, mastTop-0.2, mz+0.4, 0.3, 0.2, 0.3, shade(gAmber, 1.1), gAmber, shade(gAmber, 0.7))
	beacon := core.RGBA(0xF85149, 0.35)
	if failed && frame/12%2 == 0 || !failed && frame/16%2 == 0 {
		beacon = core.RGB(0xF85149)
	}
	poly(d, circlePts(proj(p, mx, mastTop+0.12, mz), 2.6), beacon)

	d.Save()
	d.SetAlpha(fade)
	for i := 0; i < floors; i++ {
		lift, shown := floorDrop(i, t)
		if !shown {
			continue
		}
		y := float32(i)*buildFloorH + lift
		if lift > 0 {
			d.SetStrokeColor(core.RGBA(0xE6EDF3, 0.5))
			d.SetLineWidth(1)
			drawLine3(d, p, 0, y+buildFloorH, 0, 0, mastTop, 0)
		}
		drawBox(d, p, 0, y, 0, 1.3, buildFloorH-0.04, 1.3, core.RGB(0x5BA4FF), core.RGB(0x2F6FC4), core.RGB(0x24569A))
		// Windows light up a moment after the floor lands, left to right.
		land := buildFirstLand + float32(i)*buildFloorEvery
		for k := 0; k < 3; k++ {
			lit := lift == 0 && t > land+0.08*float32(k+1)
			color := core.RGBA(0x0D1117, 0.55)
			if lit {
				color = core.RGB(0xF2CC60)
			}
			a0 := -0.5 + float32(k)*0.38
			faceQuad(d, p, a0, y+0.14, a0+0.24, y+0.34, 0.651, true, color)
			faceQuad(d, p, a0, y+0.14, a0+0.24, y+0.34, 0.651, false, shade(color, 0.85))
		}
	}
	if !failed && t > buildFlagAt {
		top := float32(buildFloors) * buildFloorH
		drawBox(d, p, 0, top, 0, 1.36, 0.08, 1.36, core.RGB(0x79C0FF), core.RGB(0x388BFD), core.RGB(0x1F6FEB))
		rise := min32((t-buildFlagAt)/0.35, 1)
		d.SetStrokeColor(gInk)
		d.SetLineWidth(1.5)
		drawLine3(d, p, 0.4, top+0.08, 0.4, 0.4, top+0.08+0.8*rise, 0.4)
		flagY := top + 0.08 + 0.8*rise
		wave := float32(math.Sin(float64(t)*9)) * 0.04
		poly(d, [][2]float32{proj(p, 0.4, flagY, 0.4), proj(p, 0.4, flagY-0.26, 0.4), proj(p, 0.4-0.42, flagY-0.13+wave, 0.4)}, gGreen)
		// A few sparks burst once the flag is up.
		if since := t - buildFlagAt - 0.35; since > 0 && since < 0.6 {
			for k := 0; k < 6; k++ {
				angle := float64(k) * math.Pi / 3
				r := 0.3 + since*1.4
				sx, sy := p.point(0, top+0.6, 0)
				px := sx + float32(math.Cos(angle))*r*p.s*0.9
				py := sy + float32(math.Sin(angle))*r*p.s*0.6
				poly(d, circlePts([2]float32{px, py}, 2.2*(1-since/0.6)+0.4), core.RGBA(0xF2CC60, 1-since/0.6))
			}
		}
	}
	d.Restore()
}

// circlePts approximates a small circle as a polygon for poly.
func circlePts(c [2]float32, r float32) [][2]float32 {
	pts := make([][2]float32, 12)
	for i := range pts {
		a := float64(i) * 2 * math.Pi / 12
		pts[i] = [2]float32{c[0] + r*float32(math.Cos(a)), c[1] + r*float32(math.Sin(a))}
	}
	return pts
}

// loadingDots is the ellipsis after the waiting text, filling up and emptying; it holds full under reduced motion.
func loadingDots(ui *gameUI) string {
	if ui.Reduce() {
		return "…"
	}
	return strings.Repeat(".", ui.anim.Get()/9%4)
}
