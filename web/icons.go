package main

import (
	"math"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
)

func iconBox(size core.Points) core.Style {
	return core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.Shrink(0)}
}

// checkCircle is a filled circle with the check cut out in the page colour.
func checkCircle(size core.Points, color core.Color) core.Node {
	return core.Canvas{Style: iconBox(size), Draw: func(d *core.Drawing, box core.Size) {
		s := float32(box.Width)
		d.SetFillColor(color)
		d.BeginPath()
		d.Arc(s/2, s/2, s/2, 0, 2*math.Pi, false)
		d.Fill()
		d.SetStrokeColor(gBg)
		d.SetLineWidth(s * 0.14)
		d.SetLineCap(core.CapRound)
		d.BeginPath()
		d.MoveTo(s*0.28, s*0.52)
		d.LineTo(s*0.44, s*0.68)
		d.LineTo(s*0.73, s*0.37)
		d.Stroke()
	}}
}

// crossCircle is a filled circle with a cross cut out in the page colour.
func crossCircle(size core.Points, color core.Color) core.Node {
	return core.Canvas{Style: iconBox(size), Draw: func(d *core.Drawing, box core.Size) {
		s := float32(box.Width)
		d.SetFillColor(color)
		d.BeginPath()
		d.Arc(s/2, s/2, s/2, 0, 2*math.Pi, false)
		d.Fill()
		d.SetStrokeColor(gBg)
		d.SetLineWidth(s * 0.14)
		d.SetLineCap(core.CapRound)
		d.BeginPath()
		d.MoveTo(s*0.34, s*0.34)
		d.LineTo(s*0.66, s*0.66)
		d.MoveTo(s*0.66, s*0.34)
		d.LineTo(s*0.34, s*0.66)
		d.Stroke()
	}}
}

// openRing is an empty circle for a workflow or quest that has not run yet.
func openRing(size core.Points, color core.Color, width core.Points) core.Node {
	return core.Canvas{Style: iconBox(size), Draw: func(d *core.Drawing, box core.Size) {
		s := float32(box.Width)
		w := float32(width)
		d.SetStrokeColor(color)
		d.SetLineWidth(w)
		d.BeginPath()
		d.Arc(s/2, s/2, s/2-w/2, 0, 2*math.Pi, false)
		d.Stroke()
	}}
}

// spinner is a faint ring with a quarter arc, the design's running mark.
func spinner(size core.Points, track, arc core.Color, width core.Points) core.Node {
	return core.Canvas{Style: iconBox(size), Draw: func(d *core.Drawing, box core.Size) {
		s := float32(box.Width)
		w := float32(width)
		r := s/2 - w/2
		d.SetStrokeColor(track)
		d.SetLineWidth(w)
		d.BeginPath()
		d.Arc(s/2, s/2, r, 0, 2*math.Pi, false)
		d.Stroke()
		d.SetStrokeColor(arc)
		d.SetLineCap(core.CapRound)
		d.BeginPath()
		d.Arc(s/2, s/2, r, -math.Pi/2, 0, false)
		d.Stroke()
	}}
}

// coin is the gold coin used beside the coin count.
func coin(size core.Points) core.Node {
	return core.Canvas{Style: iconBox(size), Draw: func(d *core.Drawing, box core.Size) {
		s := float32(box.Width)
		d.SetFillColor(gYellow)
		d.BeginPath()
		d.Arc(s/2, s/2, s/2, 0, 2*math.Pi, false)
		d.Fill()
		d.SetStrokeColor(core.RGB(0x9E6A03))
		d.SetLineWidth(s * 0.0875)
		d.BeginPath()
		d.Arc(s/2, s/2, s*0.275, 0, 2*math.Pi, false)
		d.Stroke()
	}}
}

// chevron points left, right, up or down at the given size and colour.
func chevron(name string, size core.Points, color core.Color) core.Node {
	var svg *core.SVG
	switch name {
	case "left":
		svg = lucide.ChevronLeft()
	case "up":
		svg = lucide.ChevronUp()
	case "down":
		svg = lucide.ChevronDown()
	default:
		svg = lucide.ChevronRight()
	}
	return core.Icon{SVG: svg, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), Color: color, FlexShrink: core.Shrink(0)}}
}

func eyeIcon(show bool, size core.Points, color core.Color) core.Node {
	svg := lucide.EyeOff()
	if show {
		svg = lucide.Eye()
	}
	return core.Icon{SVG: svg, Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), Color: color, FlexShrink: core.Shrink(0)}}
}

func closeIcon(size core.Points, color core.Color) core.Node {
	return core.Icon{SVG: lucide.X(), Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), Color: color, FlexShrink: core.Shrink(0)}}
}

func trophyIcon(size core.Points, color core.Color) core.Node {
	return core.Icon{SVG: lucide.Trophy(), Style: core.Style{Width: core.Pt(size), Height: core.Pt(size), Color: color, FlexShrink: core.Shrink(0)}}
}

// flameIcon is the filled combo flame.
func flameIcon(size core.Points, color core.Color) core.Node {
	return core.Canvas{Style: iconBox(size), Draw: func(d *core.Drawing, box core.Size) {
		s := float32(box.Width)
		d.SetFillColor(color)
		d.BeginPath()
		d.MoveTo(s*0.5, s*0.98)
		d.CubicTo(s*0.22, s*0.9, s*0.12, s*0.66, s*0.24, s*0.44)
		d.CubicTo(s*0.32, s*0.3, s*0.42, s*0.36, s*0.43, s*0.12)
		d.CubicTo(s*0.6, s*0.24, s*0.66, s*0.44, s*0.63, s*0.58)
		d.CubicTo(s*0.72, s*0.54, s*0.76, s*0.44, s*0.74, s*0.34)
		d.CubicTo(s*0.93, s*0.5, s*0.96, s*0.78, s*0.77, s*0.92)
		d.CubicTo(s*0.7, s*0.97, s*0.6, s*0.99, s*0.5, s*0.98)
		d.ClosePath()
		d.Fill()
	}}
}
