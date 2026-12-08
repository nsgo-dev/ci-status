package main

import (
	"fmt"
	"math"
	"strings"
)

func pulseSVG(pulse Pulse) string {
	if len(pulse.Points) == 0 {
		return `<svg viewBox="0 0 1000 330"></svg>`
	}
	const (
		width, height = 1000.0, 330.0
		left, right   = 54.0, 18.0
		top, bottom   = 26.0, 36.0
	)
	innerW := width - left - right
	innerH := height - top - bottom
	maxY := math.Max(88, math.Ceil(pulse.Max*1.15/20)*20)
	x := func(i int) float64 { return left + innerW*float64(i)/float64(len(pulse.Points)-1) }
	y := func(value float64) float64 { return top + innerH*(1-value/maxY) }

	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 1000 330" xmlns="http://www.w3.org/2000/svg">`)
	for value := 0.0; value <= maxY; value += maxY / 4 {
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#1e2b20" stroke-width="1"/>`,
			left, width-right, y(value), y(value))
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#5c6d5a" font-size="11" font-family="JetBrains Mono" text-anchor="end">%.0f</text>`,
			left-9, y(value)+4, value)
	}
	for hour := 0; hour <= 24; hour += 3 {
		index := hour * 6
		if index >= len(pulse.Points) {
			index = len(pulse.Points) - 1
		}
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#5c6d5a" font-size="11" font-family="JetBrains Mono" text-anchor="middle">%02d:00</text>`,
			x(index), height-12, hour)
	}
	var line strings.Builder
	for i, value := range pulse.Points {
		if i > 0 {
			line.WriteString(" L")
		} else {
			line.WriteString("M")
		}
		fmt.Fprintf(&line, "%.1f %.1f", x(i), y(value))
	}
	fmt.Fprintf(&b, `<path d="%s L%.1f %.1f L%.1f %.1f Z" fill="#b6f34a" opacity="0.09"/>`,
		line.String(), x(len(pulse.Points)-1), y(0), x(0), y(0))
	fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="#b6f34a" stroke-width="2.4" stroke-linejoin="round"/>`, line.String())
	if index := peakIndex(pulse.Points); index >= 0 {
		peak := pulse.Points[index]
		fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="5" fill="#ffb02e"/>`, x(index), y(peak))
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#ffb02e" font-size="12" font-weight="700" font-family="JetBrains Mono" text-anchor="middle">峰值 %.0f</text>`,
			x(index), y(peak)-14, peak)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

func anatomySVG() string {
	const width, height = 1000.0, 520.0
	left, right, top, bottom := 66.0, 30.0, 34.0, 52.0
	innerW, innerH := width-left-right, height-top-bottom
	xMin, xMax := math.Log10(2), math.Log10(2500)
	yMin, yMax := math.Log10(2), math.Log10(460)
	x := func(runs float64) float64 {
		return left + innerW*(math.Log10(math.Max(2, runs))-xMin)/(xMax-xMin)
	}
	y := func(minutes float64) float64 {
		return top + innerH*(1-(math.Log10(math.Max(2, minutes))-yMin)/(yMax-yMin))
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg viewBox="0 0 1000 520" xmlns="http://www.w3.org/2000/svg">`)
	fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="#ff5d43" opacity="0.05"/>`,
		x(60), top, left+innerW-x(60), y(30)-top)
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#ff5d43" font-size="13" font-weight="700" text-anchor="end">黑洞区 · 又勤又久</text>`,
		left+innerW-12, top+24)
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#ffb02e" font-size="13" font-weight="700">长尾区 · 稀疏但漫长</text>`, left+12, top+24)
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#3fe0b0" font-size="13" font-weight="700" text-anchor="end">脉冲区 · 高频短跑</text>`,
		left+innerW-12, top+innerH-12)
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#5c6d5a" font-size="13" font-weight="700">背景区</text>`, left+12, top+innerH-12)
	for _, value := range []float64{5, 10, 50, 100, 500, 1000} {
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#1e2b20"/>`,
			x(value), x(value), top, top+innerH)
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#5c6d5a" font-size="11" font-family="JetBrains Mono" text-anchor="middle">%.0f</text>`,
			x(value), height-28, value)
	}
	for _, value := range []float64{5, 10, 30, 60, 120, 300} {
		fmt.Fprintf(&b, `<line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f" stroke="#1e2b20"/>`,
			left, left+innerW, y(value), y(value))
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#5c6d5a" font-size="11" font-family="JetBrains Mono" text-anchor="end">%.0f</text>`,
			left-10, y(value)+4, value)
	}
	fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" fill="#93a48f" font-size="12" text-anchor="middle">runs / 天（对数）</text>`,
		left+innerW/2, height-6)
	fmt.Fprintf(&b, `<text x="18" y="%.1f" fill="#93a48f" font-size="12" text-anchor="middle" transform="rotate(-90 18 %.1f)">单次分钟（对数）</text>`,
		top+innerH/2, top+innerH/2)
	b.WriteString(`</svg>`)
	return b.String()
}

func anatomyPoint(entry Entry) (left, top, diameter float64, ok bool) {
	const width, height = 1000.0, 520.0
	const leftMargin, rightMargin, topMargin, bottomMargin = 66.0, 30.0, 34.0, 52.0
	innerW, innerH := width-leftMargin-rightMargin, height-topMargin-bottomMargin
	xMin, xMax := math.Log10(2), math.Log10(2500)
	yMin, yMax := math.Log10(2), math.Log10(460)
	minutes := 2.6
	if entry.AverageMinutes != nil {
		minutes = *entry.AverageMinutes
	}
	x := leftMargin + innerW*(math.Log10(math.Max(2, entry.RunsPerDay))-xMin)/(xMax-xMin)
	y := topMargin + innerH*(1-(math.Log10(math.Max(2, minutes))-yMin)/(yMax-yMin))
	radius := math.Sqrt(math.Max(entry.HoursPerDay, 0.1)) * 3.6
	radius = math.Max(9, math.Min(52, radius))
	return x / width * 100, y / height * 100, radius * 2, true
}
