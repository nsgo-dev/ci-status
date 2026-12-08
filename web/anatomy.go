package main

import (
	"fmt"
	"sort"

	"github.com/nsgo-dev/nsgo/core"
)

func anatomyView(state *core.Signal[viewState], mode *core.Signal[string], selected *core.Signal[string]) core.Node {
	items := func() []Entry {
		current := state.Get()
		if current.snapshot == nil {
			return nil
		}
		entries := current.snapshot.Observatory.Anatomy[mode.Get()]
		filtered := make([]Entry, 0, len(entries))
		for _, entry := range entries {
			if entry.RunsPerDay > 0 {
				filtered = append(filtered, entry)
			}
		}
		sort.Slice(filtered, func(i, j int) bool { return filtered[i].HoursPerDay > filtered[j].HoursPerDay })
		return filtered
	}
	bubbles := core.Each(items, func(entry Entry) string { return entry.ID },
		func(cx *core.Scope, item func() Entry, index func() int) core.Node {
			return anatomyBubble(item, index, selected)
		})
	chart := core.View{Style: core.Style{Height: core.Pt(520), Position: core.Relative}, Children: []core.Node{
		core.SVGView{SVG: core.MustParseSVG([]byte(anatomySVG())),
			Style: core.Style{Width: core.Pct(100), Height: core.Pct(100)}},
		bubbles,
	}}
	return core.View{Children: []core.Node{
		sectionHead("频率 × 时长", "解剖",
			"横轴是每天跑多少次，纵轴是每次跑多久（对数刻度），气泡面积表示每天消耗的时长。右上角是黑洞，左上角是长尾，右下角是调度压力。",
			"RUNS/DAY × MIN/RUN\nLOG–LOG"),
		core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Edges{Bottom: 18}}, Children: []core.Node{
			toggleChip("按仓库", "repos", "anatomy-repos", mode),
			toggleChip("按工作流", "flows", "anatomy-flows", mode),
		}},
		core.View{Style: core.Style{BorderWidth: 1, BorderColor: line2, Background: panel}, Children: []core.Node{
			instrumentHead("RUNS/DAY × MIN/RUN ·", "LOG–LOG", "气泡面积 ∝ 时长/天"),
			chart,
		}},
		anatomyBars(items, selected),
		note("点气泡查看详情。气泡沉在底部且呈红色，表示时长未知或为零，位置不代表快。"),
	}}
}

func toggleChip(label, value, testID string, mode *core.Signal[string]) core.Node {
	return core.View{TestID: testID, Role: core.RoleButton, Label: label, OnPress: func(core.PressEvent) { mode.Set(value) },
		StyleFunc: func() core.Style {
			active := mode.Get() == value
			background, border := bg, line2
			if active {
				background, border = phos, phos
			}
			return core.Style{Padding: core.Symmetric(5, 14), CornerRadius: 999, Background: background,
				BorderWidth: 1, BorderColor: border}
		},
		Children: []core.Node{core.Text{Content: label, StyleFunc: func() core.Style {
			color := muted
			if mode.Get() == value {
				color = bg
			}
			return core.Style{Color: color, FontSize: 11, FontWeight: core.FontWeightSemibold}
		}}}}
}

func anatomyBubble(item func() Entry, index func() int, selected *core.Signal[string]) core.Node {
	return core.View{TestID: "bubble-" + item().ID, Role: core.RoleButton, Label: item().Name,
		OnPress: func(core.PressEvent) { selected.Set(item().ID) },
		Tooltip: infoTip(
			tipText(func() string { return item().Name }),
			tipText(func() string {
				minutes := 0.0
				if item().AverageMinutes != nil {
					minutes = *item().AverageMinutes
				}
				return fmt.Sprintf("%s/天 · %s · %s", formatInt(item().RunsPerDay),
					formatDecimal(minutes, 0)+" min", formatDecimal(item().HoursPerDay, 1)+" h/天")
			}),
		),
		StyleFunc: func() core.Style {
			entry := item()
			left, top, diameter := anatomyPosition(entry)
			color := entryKindColor(entry, index())
			style := core.Style{Position: core.Absolute, Left: core.Pct(float32(left)),
				Top: core.Pct(float32(top)), Width: core.Pt(core.Points(diameter)), Height: core.Pt(core.Points(diameter)),
				CornerRadius: core.Points(diameter / 2), Background: color,
				BorderWidth: 1, BorderColor: color}
			if entry.HoursPerDay == 0 {
				style.Background = core.RGBA(0xff5d43, 0.25)
			}
			if selected.Get() == entry.ID {
				style.BorderWidth = 3
				style.BorderColor = ink
			}
			return style
		}}
}

func anatomyPosition(entry Entry) (left, top, diameter float64) {
	left, top, diameter, _ = anatomyPoint(entry)
	return left, top, diameter
}

func anatomyBars(items func() []Entry, selected *core.Signal[string]) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		entries := items()
		if len(entries) > 6 {
			entries = entries[:6]
		}
		rows := make([]core.Node, 0, len(entries))
		maxHours := 0.0
		for _, entry := range entries {
			if entry.HoursPerDay > maxHours {
				maxHours = entry.HoursPerDay
			}
		}
		for index, entry := range entries {
			entry := entry
			index := index
			rows = append(rows, core.View{Role: core.RoleButton, Label: entry.Name,
				OnPress: func(core.PressEvent) { selected.Set(entry.ID) },
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 12,
					Padding: core.Symmetric(8, 0), Borders: core.Edges{Bottom: 1}, BorderColor: line},
				Children: []core.Node{
					core.View{Style: core.Style{Width: core.Pt(190), Gap: 1}, Children: []core.Node{
						core.Text{Content: entry.Name, MaxLines: 1, Style: core.Style{Color: ink, FontSize: 12, FontWeight: core.FontWeightSemibold}},
						core.Text{Content: fmt.Sprintf("%s · %s/天", entry.Project, formatInt(entry.RunsPerDay)),
							Style: core.Style{Color: faint, FontSize: 9, FontFamily: mono}},
					}},
					core.View{Style: core.Style{FlexGrow: 1, Height: core.Pt(8), Background: panel2, CornerRadius: 4},
						Children: []core.Node{core.View{Style: core.Style{Height: core.Pt(8), CornerRadius: 4,
							Background: entryKindColor(entry, index),
							Width:      core.Pct(float32(sharePercent(entry.HoursPerDay, maxHours)))}}}},
					core.Text{Content: fmt.Sprintf("%s h/天 · %s%%", formatDecimal(entry.HoursPerDay, 1),
						formatDecimal(entry.ShareHours, 1)), Style: core.Style{Color: muted, FontSize: 9,
						FontFamily: mono, Width: core.Pt(130), TextAlign: core.TextAlignEnd}},
				}})
		}
		return core.View{Style: core.Style{Padding: core.Edges{Top: 18}, Gap: 0}, Children: rows}
	})
}

func sharePercent(value, max float64) float64 {
	if max <= 0 {
		return 0
	}
	percent := value / max * 100
	if percent > 100 {
		return 100
	}
	return percent
}
