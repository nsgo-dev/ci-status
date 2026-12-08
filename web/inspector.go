package main

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func inspectorPanel(state *core.Signal[viewState], selected *core.Signal[string], view *core.Signal[string],
	mode *core.Signal[string], filter *core.Signal[string], search *core.Signal[string]) core.Node {
	content := core.Dynamic(func(cx *core.Scope) core.Node {
		current := state.Get()
		if current.snapshot == nil {
			return core.View{}
		}
		entry, ok := entryByID(current.snapshot.Observatory, selected.Get())
		if !ok {
			return core.View{Style: core.Style{Padding: core.All(12)}, Children: []core.Node{
				core.Text{Content: "点一个气泡、发现或台账行，查看详情。",
					Style: core.Style{Color: muted, FontSize: 11}},
			}}
		}
		metrics := []core.Node{}
		metric := func(label, value string) core.Node {
			return core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween,
				Borders: core.Edges{Bottom: 1}, BorderColor: line, Padding: core.Symmetric(6, 0)}, Children: []core.Node{
				core.Text{Content: label, Style: core.Style{Color: muted, FontSize: 10}},
				core.Text{Content: value, Style: core.Style{Color: ink, FontSize: 11, FontFamily: mono}},
			}}
		}
		if entry.Kind != "plat" {
			metrics = append(metrics, metric("runs / 天", formatDecimal(entry.RunsPerDay, 1)))
		}
		metrics = append(metrics, metric("时长 / 天", formatDecimal(entry.HoursPerDay, 1)+" h"))
		if entry.AverageMinutes != nil && entry.HoursPerDay > 0 {
			metrics = append(metrics, metric("单次时长", "~"+formatDecimal(*entry.AverageMinutes, 0)+" min"))
		}
		if entry.SuccessRate != nil {
			metrics = append(metrics, metric("成功率", formatRate(entry.SuccessRate)))
		}
		share := func(label string, percent float64, color core.Color) core.Node {
			return core.View{Style: core.Style{Gap: 2, Padding: core.Edges{Top: 6}}, Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
					core.Text{Content: label, Style: core.Style{Color: muted, FontSize: 9}},
					core.Text{Content: formatDecimal(percent, 1) + "%", Style: core.Style{Color: ink, FontSize: 10, FontFamily: mono}},
				}},
				core.View{Style: core.Style{Height: core.Pt(6), Background: panel2, CornerRadius: 3}, Children: []core.Node{
					core.View{Style: core.Style{Height: core.Pt(6), CornerRadius: 3, Background: color,
						Width: core.Pct(float32(sharePercent(percent, 100)))}},
				}},
			}}
		}
		noteText := "时长与次数占比基于窗口内已完成 run。"
		switch entry.Kind {
		case "flow":
			noteText = "单次时长来自 run 起止时间；时长占比为窗口内该 workflow 的 run 时长份额。"
		case "repo":
			noteText = "仓库视角汇总其 CI workflow；具体结构在解剖图里按工作流查看。"
		case "plat":
			noteText = "平台占比由 job 名称与 runner 名称推断；job 为抽样，时长偏小。"
		}
		button := func(label string, press func()) core.Node {
			return core.View{Role: core.RoleButton, Label: label, OnPress: func(core.PressEvent) { press() },
				Style: core.Style{Padding: core.Symmetric(5, 10), BorderWidth: 1, BorderColor: line2,
					CornerRadius: 5, AlignItems: core.AlignCenter}, Children: []core.Node{
					core.Text{Content: label, Style: core.Style{Color: phos, FontSize: 10}},
				}}
		}
		children := []core.Node{
			core.Text{TestID: "inspector-name", Content: entry.Name, Style: core.Style{Color: ink, FontSize: 18,
				FontWeight: core.FontWeightBold}},
			core.Text{Content: kindLabel(entry.Kind) + " · " + entry.Project,
				Style: core.Style{Color: muted, FontSize: 10, FontFamily: mono}},
		}
		children = append(children, core.View{Style: core.Style{Gap: 0, Padding: core.Edges{Top: 8}}, Children: metrics})
		children = append(children, share("时长占全组织", entry.ShareHours, phos))
		if entry.ShareRuns != nil {
			children = append(children, share("次数占全组织", *entry.ShareRuns, teal))
		}
		children = append(children,
			core.Text{Content: noteText, MaxLines: 4, Style: core.Style{Color: faint, FontSize: 10, Padding: core.Edges{Top: 8}}},
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, Padding: core.Edges{Top: 8}},
				Children: []core.Node{
					button("在解剖图里定位", func() {
						if entry.Kind == "flow" {
							mode.Set("flows")
						} else {
							mode.Set("repos")
						}
						view.Set("anatomy")
					}),
					button("在台账里查看", func() {
						switch entry.Kind {
						case "repo", "flow", "plat":
							filter.Set(entry.Kind)
						default:
							filter.Set("all")
						}
						search.Set(entry.Name)
						view.Set("ledger")
					}),
				}},
		)
		return core.View{Style: core.Style{Gap: 6, Padding: core.All(14)}, Children: children}
	})
	return core.View{Style: core.Style{Width: core.Pt(308), Height: core.Pct(100), Background: panel,
		Borders: core.Edges{Left: 1}, BorderColor: line}, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.All(12), Borders: core.Edges{Bottom: 1}, BorderColor: line},
			Children: []core.Node{core.Text{Content: "INSPECTOR · 检查器",
				Style: core.Style{Color: faint, FontSize: 10, FontFamily: mono}}}},
		ui.ScrollView{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
			ContentStyle: core.Style{Width: core.Pct(100)}, Children: []core.Node{content}},
		core.View{Style: core.Style{Padding: core.All(10), Borders: core.Edges{Top: 1}, BorderColor: line},
			Children: []core.Node{core.Text{ContentFunc: func() string {
				current := state.Get()
				if current.snapshot == nil {
					return ""
				}
				return fmt.Sprintf("WINDOW %s — %s · 7D",
					current.snapshot.Observatory.From.UTC().Format("01-02"),
					current.snapshot.Observatory.To.UTC().Format("01-02"))
			}, Style: core.Style{Color: faint, FontSize: 9, FontFamily: mono}}}},
	}}
}
