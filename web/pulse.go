package main

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func pulseView(state *core.Signal[viewState], minute *core.Signal[int], playing *core.Signal[bool], togglePlay func()) core.Node {
	_ = state
	obs := func() Observatory {
		current := state.Get()
		if current.snapshot == nil {
			return Observatory{}
		}
		return current.snapshot.Observatory
	}
	initial := ObservablePulse(state)
	chart := core.View{Style: core.Style{Height: core.Pt(330), Position: core.Relative}, Children: []core.Node{
		core.SVGView{SVG: core.MustParseSVG([]byte(pulseSVG(initial))),
			Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}},
		core.View{StyleFunc: func() core.Style {
			x, _, _ := pulseCursor(obs().Pulse, minute.Get())
			return core.Style{Position: core.Absolute, Left: core.Pct(float32(x * 100)),
				Top: core.Pct(float32(26.0 / 330 * 100)), Width: core.Pt(1),
				Height:     core.Pct(float32((330 - 26 - 36) / 330 * 100)),
				Background: core.RGBA(0xe8f0e4, 0.55)}
		}},
	}}
	controls := core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter,
		Gap: 14, Padding: core.Symmetric(12, 14), Borders: core.Edges{Top: 1}, BorderColor: line}, Children: []core.Node{
		core.View{Role: core.RoleButton, Label: "播放或暂停时间轴", OnPress: func(core.PressEvent) {
			togglePlay()
		}, Style: core.Style{Width: core.Pt(34), Height: core.Pt(28), CornerRadius: 6, BorderWidth: 1,
			BorderColor: line2, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			Children: []core.Node{core.Text{ContentFunc: func() string {
				if playing.Get() {
					return "❚❚"
				}
				return "▶"
			}, Style: core.Style{Color: phos, FontSize: 12}}}},
		core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(180)}, Children: []core.Node{
			ui.Slider{Value: func() float64 { return float64(minute.Get()) }, OnChange: func(value float64) {
				minute.Set(int(value))
			}, Min: 0, Max: 1439, Step: 10, Label: "一天中的时刻", TestID: "pulse-slider"},
		}},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			core.Text{TestID: "pulse-clock", ContentFunc: func() string { return clockText(minute.Get()) },
				Style: core.Style{Color: ink, FontSize: 12, FontFamily: mono, FontWeight: core.FontWeightBold}},
			core.Text{ContentFunc: func() string {
				value, label := pulseReadout(obs().Pulse, minute.Get())
				return fmt.Sprintf("示意并发 %s · %s", formatDecimal(value, 1), label)
			}, Style: core.Style{Color: muted, FontSize: 10, FontFamily: mono}},
		}},
	}}

	return core.View{Style: core.Style{}, Children: []core.Node{
		sectionHead("一天的", "脉搏",
			"按已同步 run 的起止时间重建的 24 小时并发曲线。拖动时间轴查看均值与峰值之间的落差；峰值时刻来自实际重叠区间。",
			"CONCURRENCY · 已同步 run\n24H · 10 分钟粒度"),
		core.View{Style: core.Style{BorderWidth: 1, BorderColor: line2, Background: panel}, Children: []core.Node{
			instrumentHead("CONCURRENCY /", "并发 run", "24H · 来自 run 区间"),
			chart,
			controls,
		}},
		lanesView(state, minute),
		note("泳道按窗口内耗时最高的 workflow 抽样展示 run 起始点与时长；宽度表示单次时长，颜色表示结论。" +
			"抽样来自已同步 run，不是全量。"),
	}}
}

func ObservablePulse(state *core.Signal[viewState]) Pulse {
	current := state.Get()
	if current.snapshot == nil {
		return Pulse{}
	}
	return current.snapshot.Observatory.Pulse
}

func lanesView(state *core.Signal[viewState], minute *core.Signal[int]) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		current := state.Get()
		if current.snapshot == nil {
			return core.View{}
		}
		lanes := current.snapshot.Observatory.Pulse.Lanes
		rows := make([]core.Node, 0, len(lanes))
		for _, lane := range lanes {
			rows = append(rows, laneRow(lane, minute))
		}
		return core.View{TestID: "pulse-lanes", Style: core.Style{Gap: 2, Padding: core.Edges{Top: 14}},
			Children: rows}
	})
}

func laneRow(lane Lane, minute *core.Signal[int]) core.Node {
	ticks := make([]core.Node, 0, len(lane.Runs))
	for index, run := range lane.Runs {
		index, run := index, run
		color := phos
		if lane.Fail {
			color = red
		} else if run.Conclusion == "failure" {
			color = red
		} else if run.Conclusion != "success" {
			color = faint
		}
		width := run.Duration * 100
		if width < 0.15 {
			width = 0.15
		}
		ticks = append(ticks, core.View{Style: core.Style{Position: core.Absolute,
			Left: core.Pct(float32(run.Start * 100)), Width: core.Pct(float32(width)), MinWidth: core.Pt(2),
			Top: core.Pt(7), Height: core.Pt(6), Background: color, CornerRadius: 1}})
		_ = index
	}
	cursor := core.View{StyleFunc: func() core.Style {
		return core.Style{Position: core.Absolute, Left: core.Pct(float32(float64(minute.Get()) / 1440 * 100)),
			Top: core.Pt(0), Width: core.Pt(1), Height: core.Pct(100), Background: core.RGBA(0xe8f0e4, 0.45)}
	}}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 10,
		Padding: core.Symmetric(4, 0), Borders: core.Edges{Bottom: 1}, BorderColor: line}, Children: []core.Node{
		core.View{Style: core.Style{Width: core.Pt(170), Gap: 1}, Children: []core.Node{
			core.Text{Content: lane.Name, MaxLines: 1, Style: core.Style{Color: ink, FontSize: 11, FontWeight: core.FontWeightSemibold}},
			core.Text{Content: lane.Project, MaxLines: 1, Style: core.Style{Color: faint, FontSize: 9, FontFamily: mono}},
		}},
		core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(200), Height: core.Pt(20), Background: panel2,
			CornerRadius: 2, Position: core.Relative, MinWidth: core.Pt(160)}, Children: append(ticks, cursor)},
		core.Text{Content: fmt.Sprintf("%s/天 · %s", formatInt(lane.RunsPerDay),
			hoursLabel(lane.HoursPerDay, lane.Fail)), Style: core.Style{Color: muted, FontSize: 9,
			FontFamily: mono, Width: core.Pt(120), TextAlign: core.TextAlignEnd}},
	}}
}

func hoursLabel(hours float64, fail bool) string {
	if fail && hours == 0 {
		return "0 成功"
	}
	return formatDecimal(hours, 1) + " h"
}

func clockText(minute int) string {
	return fmt.Sprintf("%02d:%02d", minute/60, minute%60)
}

func pulseReadout(pulse Pulse, minute int) (float64, string) {
	if len(pulse.Points) == 0 {
		return 0, "无数据"
	}
	index := minute / 10
	if index >= len(pulse.Points) {
		index = len(pulse.Points) - 1
	}
	value := pulse.Points[index]
	max := pulse.Max
	label := "低谷"
	switch {
	case max > 0 && value >= max*0.7:
		label = "峰值区"
	case max > 0 && value >= max*0.4:
		label = "爬坡"
	case value >= 2:
		label = "平稳"
	}
	return value, label
}

func pulseCursor(pulse Pulse, minute int) (x, y, value float64) {
	if len(pulse.Points) == 0 {
		return 0.054, 0, 0
	}
	index := minute / 10
	if index >= len(pulse.Points) {
		index = len(pulse.Points) - 1
	}
	value = pulse.Points[index]
	maxY := 88.0
	if pulse.Max*1.15 > maxY {
		maxY = float64(int(pulse.Max*1.15/20+0.999)) * 20
	}
	x = (54.0 + (1000-54-18)*float64(index)/float64(len(pulse.Points)-1)) / 1000
	_ = y
	return x, 0, value
}
