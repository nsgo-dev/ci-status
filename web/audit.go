package main

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func auditView(state *core.Signal[viewState], selected *core.Signal[string],
	wi0, wi1, wi2 *core.Signal[float64]) core.Node {
	return core.View{Children: []core.Node{
		sectionHead("审计", "发现",
			"不看总量，看异常：谁在吃掉大半、谁从没成功过、谁的单次时长在变长。每条发现都给出证据数字和下一步该查什么。",
			"按严重程度排序\n点任意一条看详情"),
		findingsList(state, selected),
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 14, Padding: core.Edges{Top: 20}},
			Children: []core.Node{
				whatIfPanel(state, wi0, wi1, wi2),
				neverSuccessPanel(state, selected),
			}},
	}}
}

func findingsList(state *core.Signal[viewState], selected *core.Signal[string]) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		current := state.Get()
		if current.snapshot == nil {
			return core.View{}
		}
		cards := make([]core.Node, 0, len(current.snapshot.Observatory.Findings))
		for index, finding := range current.snapshot.Observatory.Findings {
			finding := finding
			index := index
			cards = append(cards, core.View{Role: core.RoleButton, Label: finding.Title,
				OnPress: func(core.PressEvent) {
					if finding.Target != "" {
						selected.Set(finding.Target)
					}
				},
				Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignStart, Gap: 14,
					Padding: core.Symmetric(14, 16), Background: panel,
					Borders: core.Edges{Bottom: 1}, BorderColor: line2},
				Children: []core.Node{
					core.View{Style: core.Style{Padding: core.Symmetric(2, 8), CornerRadius: 3,
						Background: severityColor(finding.Severity), MinWidth: core.Pt(44), AlignItems: core.AlignCenter},
						Children: []core.Node{core.Text{Content: severityLabel(finding.Severity),
							Style: core.Style{Color: bg, FontSize: 10, FontWeight: core.FontWeightBold}}}},
					core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(320), MinWidth: core.Pt(200), Gap: 4},
						Children: []core.Node{
							core.Text{Content: fmt.Sprintf("%d. %s", index+1, finding.Title),
								Style: core.Style{Color: ink, FontSize: 15, FontWeight: core.FontWeightBold}},
							core.Text{Content: finding.Body, MaxLines: 3, Style: core.Style{Color: muted, FontSize: 12}},
							core.Text{Content: finding.Check, Style: core.Style{Color: faint, FontSize: 10, FontFamily: mono}},
						}},
					core.View{Style: core.Style{Width: core.Pt(130), AlignItems: core.AlignEnd, Gap: 1}, Children: []core.Node{
						core.Text{Content: finding.Evidence, Style: core.Style{Color: severityColor(finding.Severity),
							FontSize: 22, FontFamily: mono, FontWeight: core.FontWeightBold, TextAlign: core.TextAlignEnd}},
						core.Text{Content: finding.EvidenceCaption, Style: core.Style{Color: faint, FontSize: 9,
							TextAlign: core.TextAlignEnd}},
					}},
				}})
		}
		return core.View{Style: core.Style{Gap: 6}, Children: cards}
	})
}

func whatIfPanel(state *core.Signal[viewState], wi0, wi1, wi2 *core.Signal[float64]) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		current := state.Get()
		if current.snapshot == nil {
			return core.View{}
		}
		levers := current.snapshot.Observatory.WhatIf.Levers
		total := current.snapshot.Observatory.WhatIf.TotalHoursPerDay
		children := []core.Node{
			core.Text{Content: "假设推演 · 改一处，省多少", Style: core.Style{Color: ink, FontSize: 15, FontWeight: core.FontWeightBold}},
			core.Text{Content: "拖动滑杆，实时折算每天省下的 run 时长。", Style: core.Style{Color: muted, FontSize: 11}},
		}
		if len(levers) > 0 {
			children = append(children, sliderRow(levers[0].Name+" 触发频次减少", wi0, 0, 90, 5, func(value float64) string {
				return formatDecimal(value, 0) + "%"
			}))
		}
		if len(levers) > 1 {
			children = append(children, sliderRow(levers[1].Name+" 单次时长缩短", wi1, 0, 60, 1, func(value float64) string {
				return formatDecimal(value, 0) + " min"
			}))
		}
		if len(levers) > 2 {
			children = append(children, sliderRow(levers[2].Name+" 单次时长缩短", wi2, 0, 90, 5, func(value float64) string {
				return formatDecimal(value, 0) + "%"
			}))
		}
		save := 0.0
		if len(levers) > 0 {
			save += levers[0].HoursPerDay * wi0.Get() / 100
		}
		if len(levers) > 1 {
			save += levers[1].RunsPerDay * wi1.Get() / 60
		}
		if len(levers) > 2 {
			save += levers[2].HoursPerDay * wi2.Get() / 100
		}
		percent := 0.0
		if total > 0 {
			percent = save / total * 100
		}
		children = append(children,
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignEnd,
				JustifyContent: core.JustifySpaceBetween, Gap: 12, Padding: core.Edges{Top: 14}}, Children: []core.Node{
				core.Text{TestID: "whatif-save", Content: formatDecimal(save, 1) + " h",
					Style: core.Style{Color: phos, FontSize: 34, FontFamily: mono, FontWeight: core.FontWeightBold}},
				core.View{Style: core.Style{Gap: 2, AlignItems: core.AlignEnd}, Children: []core.Node{
					core.Text{Content: fmt.Sprintf("每天可省 · 占全组织 %s%%", formatDecimal(percent, 1)),
						Style: core.Style{Color: muted, FontSize: 10, TextAlign: core.TextAlignEnd}},
					core.Text{Content: fmt.Sprintf("新总量约 %s h/天", formatDecimal(total-save, 0)),
						Style: core.Style{Color: ink, FontSize: 10, TextAlign: core.TextAlignEnd}},
				}},
			}},
			core.View{Role: core.RoleButton, Label: "重置", OnPress: func(core.PressEvent) {
				wi0.Set(0)
				wi1.Set(0)
				wi2.Set(0)
			}, Style: core.Style{AlignSelf: core.AlignStart, Padding: core.Symmetric(4, 12),
				BorderWidth: 1, BorderColor: line2, CornerRadius: 5}, Children: []core.Node{
				core.Text{Content: "重置", Style: core.Style{Color: muted, FontSize: 10}},
			}},
		)
		return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(420), MinWidth: core.Pt(300),
			Padding: core.All(18), Background: panel, BorderWidth: 1, BorderColor: line2, Gap: 10}, Children: children}
	})
}

func sliderRow(label string, value *core.Signal[float64], min, max, step float64,
	format func(float64) string) core.Node {
	return core.View{Style: core.Style{Gap: 2, Padding: core.Edges{Top: 8}}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
			core.Text{Content: label, Style: core.Style{Color: muted, FontSize: 11}},
			core.Text{ContentFunc: func() string { return format(value.Get()) },
				Style: core.Style{Color: ink, FontSize: 11, FontFamily: mono}},
		}},
		ui.Slider{Value: value.Get, OnChange: value.Set, Min: min, Max: max, Step: step, Label: label},
	}}
}

func neverSuccessPanel(state *core.Signal[viewState], selected *core.Signal[string]) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		current := state.Get()
		if current.snapshot == nil {
			return core.View{}
		}
		var target Finding
		found := false
		for _, finding := range current.snapshot.Observatory.Findings {
			if finding.Severity == "crit" {
				target = finding
				found = true
				break
			}
		}
		body := "窗口内没有从未成功的 CI。"
		children := []core.Node{
			core.Text{Content: "从未成功过的 CI", Style: core.Style{Color: ink, FontSize: 15, FontWeight: core.FontWeightBold}},
		}
		if found {
			body = target.Body
			children = append(children,
				core.Text{Content: body, MaxLines: 4, Style: core.Style{Color: muted, FontSize: 11}},
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignEnd, Gap: 18}, Children: []core.Node{
					core.Text{Content: evid(target, "0"), Style: core.Style{Color: phos, FontSize: 26, FontFamily: mono, FontWeight: core.FontWeightBold}},
					core.Text{Content: "成功", Style: core.Style{Color: faint, FontSize: 9}},
					core.Text{Content: evid(target, "1"), Style: core.Style{Color: red, FontSize: 26, FontFamily: mono, FontWeight: core.FontWeightBold}},
					core.Text{Content: "失败", Style: core.Style{Color: faint, FontSize: 9}},
				}},
				core.Text{Content: "消耗未计入总量；先修好，再谈成本。", Style: core.Style{Color: muted, FontSize: 10}},
				core.View{Role: core.RoleButton, Label: "在解剖图里看它", OnPress: func(core.PressEvent) {
					selected.Set(target.Target)
				}, Style: core.Style{AlignSelf: core.AlignStart, Padding: core.Symmetric(4, 12),
					BorderWidth: 1, BorderColor: line2, CornerRadius: 5}, Children: []core.Node{
					core.Text{Content: "查看目标 →", Style: core.Style{Color: phos, FontSize: 10}},
				}},
			)
		} else {
			children = append(children, core.Text{Content: body, MaxLines: 4, Style: core.Style{Color: muted, FontSize: 11}})
		}
		return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(300), MinWidth: core.Pt(260),
			Padding: core.All(18), Background: panel, BorderWidth: 1, BorderColor: line2, Gap: 8}, Children: children}
	})
}

func evid(finding Finding, part string) string {
	if finding.Evidence == "" {
		return "—"
	}
	switch part {
	case "0":
		if index := indexByte(finding.Evidence, '/'); index >= 0 {
			return trimSpace(finding.Evidence[:index])
		}
	case "1":
		if index := indexByte(finding.Evidence, '/'); index >= 0 {
			return trimSpace(finding.Evidence[index+1:])
		}
	}
	return "—"
}

func indexByte(text string, b byte) int {
	for i := 0; i < len(text); i++ {
		if text[i] == b {
			return i
		}
	}
	return -1
}

func trimSpace(text string) string {
	start, end := 0, len(text)
	for start < end && (text[start] == ' ' || text[start] == '\t' || text[start] == '\n') {
		start++
	}
	for end > start && (text[end-1] == ' ' || text[end-1] == '\t' || text[end-1] == '\n') {
		end--
	}
	return text[start:end]
}
