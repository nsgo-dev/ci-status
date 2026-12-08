package main

import (
	"sort"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func ledgerView(state *core.Signal[viewState], filter, sortBy, search *core.Signal[string],
	selected *core.Signal[string]) core.Node {
	tool := func(label, value string, signal *core.Signal[string]) core.Node {
		return core.View{Role: core.RoleButton, Label: label, OnPress: func(core.PressEvent) { signal.Set(value) },
			StyleFunc: func() core.Style {
				active := signal.Get() == value
				background, border := bg, line2
				if active {
					background, border = phos, phos
				}
				return core.Style{Padding: core.Symmetric(4, 12), CornerRadius: 999, Background: background,
					BorderWidth: 1, BorderColor: border}
			},
			Children: []core.Node{core.Text{Content: label, StyleFunc: func() core.Style {
				color := muted
				if signal.Get() == value {
					color = bg
				}
				return core.Style{Color: color, FontSize: 10, FontWeight: core.FontWeightSemibold}
			}}}}
	}
	rows := core.Dynamic(func(cx *core.Scope) core.Node {
		current := state.Get()
		if current.snapshot == nil {
			return core.View{}
		}
		entries := filterEntries(current.snapshot.Observatory.Ledger, filter.Get(), search.Get())
		sortEntries(entries, sortBy.Get())
		rendered := make([]core.Node, 0, len(entries))
		for _, entry := range entries {
			entry := entry
			avg := "—"
			if entry.AverageMinutes != nil && entry.HoursPerDay > 0 {
				avg = "~" + formatDecimal(*entry.AverageMinutes, 0) + " min"
			}
			runs := "—"
			if entry.Kind != "plat" {
				runs = formatInt(entry.RunsPerDay)
			}
			hours := "未计入"
			if entry.HoursPerDay > 0 {
				hours = formatDecimal(entry.HoursPerDay, 1)
			}
			rendered = append(rendered, core.View{Role: core.RoleButton, Label: entry.Name,
				OnPress: func(core.PressEvent) { selected.Set(entry.ID) },
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
					Padding: core.Symmetric(8, 6), Borders: core.Edges{Bottom: 1}, BorderColor: line},
				Children: []core.Node{
					core.View{Style: core.Style{FlexGrow: 2, FlexBasis: core.Pt(220), MinWidth: core.Pt(140), Gap: 1},
						Children: []core.Node{
							core.Text{Content: entry.Name, MaxLines: 1, Style: core.Style{Color: ink, FontSize: 12,
								FontWeight: core.FontWeightSemibold}},
							core.Text{Content: entry.Project, MaxLines: 1, Style: core.Style{Color: faint, FontSize: 9,
								FontFamily: mono}},
						}},
					core.View{Style: core.Style{Width: core.Pt(70)}, Children: []core.Node{
						core.Text{Content: kindLabel(entry.Kind), Style: core.Style{Color: muted, FontSize: 9,
							FontFamily: mono}},
					}},
					core.Text{Content: runs, Style: core.Style{Color: ink, FontSize: 10, FontFamily: mono,
						Width: core.Pt(70), TextAlign: core.TextAlignEnd}},
					core.Text{Content: hours, Style: core.Style{Color: ink, FontSize: 10, FontFamily: mono,
						Width: core.Pt(80), TextAlign: core.TextAlignEnd}},
					core.Text{Content: avg, Style: core.Style{Color: muted, FontSize: 10, FontFamily: mono,
						Width: core.Pt(90), TextAlign: core.TextAlignEnd}},
					core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(90), Height: core.Pt(7),
						Background: panel2, CornerRadius: 4}, Children: []core.Node{
						core.View{Style: core.Style{Height: core.Pt(7), CornerRadius: 4,
							Background: entryKindColor(entry, 0),
							Width:      core.Pct(float32(sharePercent(entry.ShareHours, 100)))}},
					}},
				}})
		}
		if len(rendered) == 0 {
			return core.Text{Content: "没有匹配的条目。换个关键词，或清除筛选。",
				Style: core.Style{Color: muted, FontSize: 11, Padding: core.Edges{Top: 12}}}
		}
		return core.View{Children: rendered}
	})
	return core.View{Children: []core.Node{
		sectionHead("原始", "台账",
			"所有聚合数字的出处。仓库、工作流、平台混排在一张表里，可搜索、筛选、排序；点任意一行看详情。",
			"口径：run 时长\n不含排队"),
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter,
			Gap: 12, Padding: core.Edges{Bottom: 14}}, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
				tool("全部", "all", filter), tool("仓库", "repo", filter),
				tool("工作流", "flow", filter), tool("平台", "plat", filter),
			}},
			core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(200), MinWidth: core.Pt(160)},
				Children: []core.Node{ui.Input{Value: search.Get, OnChange: search.Set,
					Placeholder: "搜索名称，如 codeql / macos", TestID: "ledger-search"}}},
			core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
				tool("时长", "hours", sortBy), tool("次数", "runs", sortBy),
				tool("单次", "avg", sortBy), tool("名称", "name", sortBy),
			}},
		}},
		core.View{Style: core.Style{Direction: core.Row, Gap: 10, Padding: core.Symmetric(6, 6),
			Borders: core.Edges{Bottom: 1}, BorderColor: line2}, Children: []core.Node{
			core.Text{Content: "名称", Style: core.Style{Color: faint, FontSize: 9, FontFamily: mono,
				FlexGrow: 2, FlexBasis: core.Pt(220), MinWidth: core.Pt(140)}},
			core.Text{Content: "类型", Style: core.Style{Color: faint, FontSize: 9, FontFamily: mono, Width: core.Pt(70)}},
			core.Text{Content: "runs/天", Style: core.Style{Color: faint, FontSize: 9, FontFamily: mono,
				Width: core.Pt(70), TextAlign: core.TextAlignEnd}},
			core.Text{Content: "runner-h/天", Style: core.Style{Color: faint, FontSize: 9, FontFamily: mono,
				Width: core.Pt(80), TextAlign: core.TextAlignEnd}},
			core.Text{Content: "单次", Style: core.Style{Color: faint, FontSize: 9, FontFamily: mono,
				Width: core.Pt(90), TextAlign: core.TextAlignEnd}},
			core.Text{Content: "时长占比", Style: core.Style{Color: faint, FontSize: 9, FontFamily: mono,
				FlexGrow: 1, FlexBasis: core.Pt(90)}},
		}},
		rows,
		core.View{Style: core.Style{Padding: core.Edges{Top: 24}, Gap: 4}, Children: []core.Node{
			core.Text{Content: "数据出处与偏差", Style: core.Style{Color: ink, FontSize: 11, FontWeight: core.FontWeightBold}},
			core.Text{ContentFunc: func() string {
				current := state.Get()
				if current.snapshot == nil {
					return ""
				}
				return current.snapshot.Observatory.Notes
			}, MaxLines: 6, Style: core.Style{Color: faint, FontSize: 10}},
		}},
	}}
}

func filterEntries(entries []Entry, filter, search string) []Entry {
	query := strings.ToLower(strings.TrimSpace(search))
	result := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		if filter != "all" && entry.Kind != filter {
			continue
		}
		if query != "" {
			text := strings.ToLower(entry.Name + " " + entry.Project + " " + entry.Sub)
			if !strings.Contains(text, query) {
				continue
			}
		}
		result = append(result, entry)
	}
	return result
}

func sortEntryList(entries []Entry, sortBy string) {
	switch sortBy {
	case "runs":
		sort.Slice(entries, func(i, j int) bool { return entries[i].RunsPerDay > entries[j].RunsPerDay })
	case "avg":
		sort.Slice(entries, func(i, j int) bool {
			left, right := 0.0, 0.0
			if entries[i].AverageMinutes != nil {
				left = *entries[i].AverageMinutes
			}
			if entries[j].AverageMinutes != nil {
				right = *entries[j].AverageMinutes
			}
			return left > right
		})
	case "name":
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	default:
		sort.Slice(entries, func(i, j int) bool { return entries[i].HoursPerDay > entries[j].HoursPerDay })
	}
}

func sortEntries(entries []Entry, sortBy string) {
	sortEntryList(entries, sortBy)
}
