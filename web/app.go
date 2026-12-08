package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

var (
	bg     = core.RGB(0x070a08)
	panel  = core.RGB(0x0b100c)
	panel2 = core.RGB(0x0e1510)
	ink    = core.RGB(0xe8f0e4)
	muted  = core.RGB(0x93a48f)
	faint  = core.RGB(0x5c6d5a)
	line   = core.RGB(0x1e2b20)
	line2  = core.RGB(0x2c4030)
	phos   = core.RGB(0xb6f34a)
	teal   = core.RGB(0x3fe0b0)
	amber  = core.RGB(0xffb02e)
	red    = core.RGB(0xff5d43)
	blue   = core.RGB(0x6fc3ff)
	gray   = core.RGB(0x7d8b7a)
	mono   = "JetBrains Mono"
)

type viewState struct {
	snapshot *Snapshot
	err      string
}

func main() {
	nsgo.Run(func(cx *core.Scope) core.Node {
		return Root(cx, NewHTTPClient(apiBaseURL()))
	}, nsgo.WindowSize(1440, 900))
}

// Root builds the observatory shell and keeps its interaction state.
func Root(cx *core.Scope, source Source) core.Node {
	cx.SetTheme(observatoryTheme())
	cx.SetSubtreeAppearance(core.AppearanceDark)
	state := core.NewSignal(cx, viewState{})
	view := core.NewSignal(cx, "pulse")
	selected := core.NewSignal(cx, "")
	minute := core.NewSignal(cx, 600)
	playing := core.NewSignal(cx, false)
	anatomyMode := core.NewSignal(cx, "repos")
	ledgerFilter := core.NewSignal(cx, "all")
	ledgerSort := core.NewSignal(cx, "hours")
	ledgerSearch := core.NewSignal(cx, "")
	wi0 := core.NewSignal(cx, 0.0)
	wi1 := core.NewSignal(cx, 0.0)
	wi2 := core.NewSignal(cx, 0.0)

	var load func()
	load = func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			snapshot, err := source.Load(ctx)
			cx.Post(func() {
				current := state.Get()
				if err != nil {
					current.err = err.Error()
				} else {
					current.snapshot = &snapshot
					current.err = ""
					if selected.Get() == "" {
						if entry, ok := firstEntry(snapshot.Observatory); ok {
							selected.Set(entry.ID)
						}
					}
					if minute.Get() == 600 {
						if index := peakIndex(snapshot.Observatory.Pulse.Points); index >= 0 {
							minute.Set(index * 10)
						}
					}
				}
				state.Set(current)
				cx.AfterFunc(30*time.Second, load)
			})
		}()
	}
	cx.AfterFunc(time.Millisecond, load)

	var tick func()
	tick = func() {
		if !playing.Get() {
			return
		}
		next := minute.Get() + 10
		if next >= 1440 {
			next = 0
		}
		minute.Set(next)
		delay := 120 * time.Millisecond
		if ui.ReduceMotion(cx) {
			delay = 500 * time.Millisecond
		}
		cx.AfterFunc(delay, tick)
	}
	togglePlay := func() {
		if playing.Get() {
			playing.Set(false)
			return
		}
		playing.Set(true)
		cx.AfterFunc(120*time.Millisecond, tick)
	}

	main := mainPanel(state, view, minute, playing, togglePlay, selected, anatomyMode,
		wi0, wi1, wi2, ledgerFilter, ledgerSort, ledgerSearch)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		width := cx.Env().Window().Width
		switch {
		case width >= 1100:
			return core.View{Style: core.Style{Direction: core.Row, Width: core.Pct(100), Height: core.Pct(100),
				Background: bg, Color: ink, Position: core.Relative}, Children: []core.Node{
				rail(view), main,
				inspectorPanel(state, selected, view, anatomyMode, ledgerFilter, ledgerSearch),
			}}
		case width >= 820:
			return core.View{Style: core.Style{Direction: core.Row, Width: core.Pct(100), Height: core.Pct(100),
				Background: bg, Color: ink, Position: core.Relative}, Children: []core.Node{rail(view), main}}
		default:
			return core.View{Style: core.Style{Direction: core.Column, Width: core.Pct(100), Height: core.Pct(100),
				Background: bg, Color: ink, Position: core.Relative}, Children: []core.Node{main, bottomRail(view)}}
		}
	})
}

func mainPanel(state *core.Signal[viewState], view *core.Signal[string], minute *core.Signal[int],
	playing *core.Signal[bool], togglePlay func(), selected *core.Signal[string], anatomyMode *core.Signal[string],
	wi0, wi1, wi2 *core.Signal[float64], ledgerFilter, ledgerSort, ledgerSearch *core.Signal[string]) core.Node {
	return ui.ScrollView{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
		ContentStyle: core.Style{Width: core.Pct(100)},
		Children: []core.Node{core.View{Style: core.Style{Padding: core.Edges{Bottom: 70}, Gap: 0},
			Children: []core.Node{
				topbar(state),
				core.Show{
					When: func() bool { return state.Get().snapshot != nil },
					Then: func(cx *core.Scope) core.Node {
						return core.View{Style: core.Style{Gap: 0}, Children: []core.Node{
							readouts(state),
							core.Show{When: func() bool { return view.Get() == "pulse" },
								Then: func(cx *core.Scope) core.Node { return pulseView(state, minute, playing, togglePlay) }},
							core.Show{When: func() bool { return view.Get() == "anatomy" },
								Then: func(cx *core.Scope) core.Node { return anatomyView(state, anatomyMode, selected) }},
							core.Show{When: func() bool { return view.Get() == "audit" },
								Then: func(cx *core.Scope) core.Node { return auditView(state, selected, wi0, wi1, wi2) }},
							core.Show{When: func() bool { return view.Get() == "ledger" },
								Then: func(cx *core.Scope) core.Node {
									return ledgerView(state, ledgerFilter, ledgerSort, ledgerSearch, selected)
								}},
						}}
					},
					Else: func(cx *core.Scope) core.Node { return loadingOrError(state) },
				},
			}}},
	}
}

func bottomRail(view *core.Signal[string]) core.Node {
	items := []struct{ id, number, label string }{
		{"pulse", "01", "脉搏"}, {"anatomy", "02", "解剖"},
		{"audit", "03", "审计"}, {"ledger", "04", "台账"},
	}
	children := make([]core.Node, 0, len(items))
	for _, item := range items {
		item := item
		children = append(children, core.View{TestID: "nav-" + item.id, Role: core.RoleButton, Label: item.label,
			OnPress: func(core.PressEvent) { view.Set(item.id) },
			StyleFunc: func() core.Style {
				active := view.Get() == item.id
				s := core.Style{FlexGrow: 1, AlignItems: core.AlignCenter, Padding: core.Symmetric(10, 2),
					Borders: core.Edges{Right: 1}, BorderColor: line, Gap: 1}
				if active {
					s.Background = panel2
					s.Borders.Top = 3
					s.BorderColor = phos
				}
				return s
			},
			Children: []core.Node{
				core.Text{Content: item.number, StyleFunc: func() core.Style {
					c := faint
					if view.Get() == item.id {
						c = phos
					}
					return core.Style{Color: c, FontSize: 9, FontFamily: mono}
				}},
				core.Text{Content: item.label, StyleFunc: func() core.Style {
					c := muted
					if view.Get() == item.id {
						c = phos
					}
					return core.Style{Color: c, FontSize: 13, FontWeight: core.FontWeightBold}
				}},
			}})
	}
	return core.View{Style: core.Style{Direction: core.Row, Width: core.Pct(100), Background: panel,
		Borders: core.Edges{Top: 1}, BorderColor: line2}, Children: children}
}

func observatoryTheme() *core.Theme {
	theme := core.DefaultTheme().Clone()
	palette := core.Palette{
		Background: bg, Surface: panel, SurfaceHover: panel2, SurfacePressed: panel2,
		Border: line2, Text: ink, TextMuted: muted,
		Accent: phos, AccentHover: phos, AccentPressed: phos, AccentText: bg,
		Danger: red, Warning: amber, Success: phos,
		Selection: core.RGBA(0xb6f34a, 0.25), Focus: phos, Scrollbar: line2,
		Colors: map[string]core.Color{
			"line": line, "track": line2, "knob": ink, "accentFill": phos,
			"inset": panel2, "raised": panel, "field": panel2, "fieldBorder": line2,
			"faint": faint, "code": panel2, "info": blue, "warn": amber,
			"danger": red, "up": phos, "down": red,
		},
	}
	theme.Light = palette
	theme.Dark = palette
	theme.Mono = mono
	return theme
}

func rail(view *core.Signal[string]) core.Node {
	item := func(id, number, label, english string) core.Node {
		return core.View{TestID: "nav-" + id, Role: core.RoleButton, Label: label,
			OnPress: func(core.PressEvent) { view.Set(id) },
			StyleFunc: func() core.Style {
				active := view.Get() == id
				s := core.Style{Padding: core.Symmetric(16, 4), Gap: 2, AlignItems: core.AlignCenter,
					Background: panel, Borders: core.Edges{Bottom: 1}, BorderColor: line}
				if active {
					s.Background = panel2
					s.Borders.Left = 3
					s.BorderColor = phos
				}
				return s
			},
			Children: []core.Node{
				core.Text{Content: number, StyleFunc: func() core.Style {
					c := faint
					if view.Get() == id {
						c = phos
					}
					return core.Style{Color: c, FontSize: 10, FontFamily: mono}
				}},
				core.Text{Content: label, StyleFunc: func() core.Style {
					c := muted
					if view.Get() == id {
						c = phos
					}
					return core.Style{Color: c, FontSize: 14, FontWeight: core.FontWeightBold}
				}},
				core.Text{Content: english, Style: core.Style{Color: faint, FontSize: 8, FontFamily: mono}},
			}}
	}
	return core.View{Style: core.Style{Width: core.Pt(76), Height: core.Pct(100), Background: panel,
		Borders: core.Edges{Right: 1}, BorderColor: line}, Children: []core.Node{
		core.View{Style: core.Style{Padding: core.Symmetric(16, 4), AlignItems: core.AlignCenter,
			Borders: core.Edges{Bottom: 1}, BorderColor: line}, Children: []core.Node{
			core.Text{Content: "CI⌁", Style: core.Style{Color: phos, FontSize: 18, FontFamily: mono, FontWeight: core.FontWeightBold}},
			core.Text{Content: "OBSERVE", Style: core.Style{Color: faint, FontSize: 8, FontFamily: mono}},
		}},
		item("pulse", "01", "脉搏", "PULSE"),
		item("anatomy", "02", "解剖", "ANATOMY"),
		item("audit", "03", "审计", "AUDIT"),
		item("ledger", "04", "台账", "LEDGER"),
		core.View{Style: core.Style{FlexGrow: 1}},
		core.View{Style: core.Style{Padding: core.All(6), AlignItems: core.AlignCenter, Gap: 2}, Children: []core.Node{
			core.Text{Content: "● 实时", Style: core.Style{Color: phos, FontSize: 9, FontFamily: mono}},
			core.Text{Content: "7D", Style: core.Style{Color: faint, FontSize: 9, FontFamily: mono}},
		}},
	}}
}

func topbar(state *core.Signal[viewState]) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignBaseline,
		Gap: 22, Padding: core.Edges{Top: 20, Bottom: 16}, Borders: core.Edges{Bottom: 1}, BorderColor: line2},
		Children: []core.Node{
			core.Text{Content: "CI 观察台", Role: core.RoleHeader, AccessibilityLevel: func() int { return 1 },
				Style: core.Style{Color: ink, FontSize: 21, FontWeight: core.FontWeightBold}},
			core.Text{Content: "CI OBSERVATORY", Style: core.Style{Color: faint, FontSize: 10, FontFamily: mono}},
			core.View{Style: core.Style{Borders: core.Edges{Top: 1, Right: 1, Bottom: 1, Left: 1}, BorderColor: phos,
				Padding: core.Symmetric(1, 9), CornerRadius: 999}, Children: []core.Node{
				core.Text{Content: "实时数据", Style: core.Style{Color: phos, FontSize: 10, FontFamily: mono}},
			}},
			core.Text{TestID: "meta", ContentFunc: func() string {
				current := state.Get()
				if current.snapshot == nil {
					return ""
				}
				obs := current.snapshot.Observatory
				return fmt.Sprintf("%s · %s — %s · %d 仓库 / %d 活跃",
					obs.Org, obs.From.UTC().Format("01-02"), obs.To.UTC().Format("01-02"),
					obs.ReposTotal, obs.ReposActive)
			}, Style: core.Style{Color: muted, FontSize: 11, FontFamily: mono}},
			core.View{Style: core.Style{FlexGrow: 1}},
			core.Text{Content: "1–4 切换视角 · 空格 播放脉搏", Style: core.Style{Color: faint, FontSize: 10, FontFamily: mono}},
		}}
}

func readouts(state *core.Signal[viewState]) core.Node {
	cell := func(value string, label string, color core.Color, testID string) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(180), Padding: core.Symmetric(16, 18),
			Borders: core.Edges{Right: 1}, BorderColor: line, Gap: 3}, Children: []core.Node{
			core.Text{Content: value, TestID: testID, Style: core.Style{Color: color, FontSize: 34,
				FontFamily: mono, FontWeight: core.FontWeightBold}},
			core.Text{Content: label, Style: core.Style{Color: muted, FontSize: 10}},
		}}
	}
	return core.Dynamic(func(cx *core.Scope) core.Node {
		current := state.Get()
		if current.snapshot == nil {
			return core.View{}
		}
		readouts := current.snapshot.Observatory.Readouts
		return core.View{TestID: "readouts", Style: core.Style{Direction: core.Row, Wrap: core.Wrap,
			Borders: core.Edges{Top: 1, Right: 1, Bottom: 1, Left: 1}, BorderColor: line2,
			Background: panel, Margin: core.Edges{Top: 22}}, Children: []core.Node{
			cell("~"+formatInt(readouts.RunsPerDay), "workflow runs / 天", phos, "runs-per-day"),
			cell("~"+formatDecimal(readouts.HoursPerDay, 0)+" h",
				"runner 时长 / 天 · ≈"+formatDecimal(readouts.HoursPerDay/24, 0)+" 台机器", teal, "hours-per-day"),
			cell(formatDecimal(readouts.AverageConcurrency, 1), "24h 平均并发 run", ink, "avg-concurrency"),
			cell(strconv.Itoa(readouts.PeakConcurrency), "24h 峰值并发 run", amber, "peak-concurrency"),
		}}
	})
}

func loadingOrError(state *core.Signal[viewState]) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		current := state.Get()
		message := "正在读取观测数据…"
		if current.err != "" {
			message = "无法读取观测数据：" + current.err
		}
		return core.View{Style: core.Style{Padding: core.All(48), AlignItems: core.AlignCenter}, Children: []core.Node{
			core.Text{Content: message, Style: core.Style{Color: muted, FontSize: 13}},
		}}
	})
}

func infoTip(children ...core.Node) core.Node {
	return core.View{Style: core.Style{Background: ink, Padding: core.Symmetric(6, 9),
		CornerRadius: 6, Gap: 2, MaxWidth: core.Pt(280)}, Children: children}
}

func tipText(text func() string) core.Node {
	return core.Text{ContentFunc: text, MaxLines: 1, Style: core.Style{Color: bg, FontSize: 10}}
}

func firstEntry(obs Observatory) (Entry, bool) {
	if flows := obs.Anatomy["flows"]; len(flows) > 0 {
		return flows[0], true
	}
	if repos := obs.Anatomy["repos"]; len(repos) > 0 {
		return repos[0], true
	}
	return Entry{}, false
}

func peakIndex(points []float64) int {
	index, value := -1, -1.0
	for i, point := range points {
		if point > value {
			index, value = i, point
		}
	}
	return index
}

func formatInt(value float64) string {
	rounded := int64(value + 0.5)
	text := strconv.FormatInt(rounded, 10)
	if len(text) <= 3 {
		return text
	}
	var parts []string
	for len(text) > 3 {
		parts = append([]string{text[len(text)-3:]}, parts...)
		text = text[:len(text)-3]
	}
	parts = append([]string{text}, parts...)
	return strings.Join(parts, ",")
}

func formatDecimal(value float64, digits int) string {
	text := strconv.FormatFloat(value, 'f', digits, 64)
	return strings.TrimSuffix(text, ".")
}

func entryByID(obs Observatory, id string) (Entry, bool) {
	for _, entry := range obs.Ledger {
		if entry.ID == id {
			return entry, true
		}
	}
	return Entry{}, false
}

func kindLabel(kind string) string {
	switch kind {
	case "repo":
		return "仓库"
	case "flow":
		return "工作流"
	case "plat":
		return "Runner 平台"
	default:
		return kind
	}
}

func entryKindColor(entry Entry, index int) core.Color {
	if entry.Kind == "plat" {
		return blue
	}
	if entry.HoursPerDay == 0 {
		return red
	}
	colors := []core.Color{phos, teal, amber, blue, red, gray}
	return colors[index%len(colors)]
}

func severityColor(severity string) core.Color {
	switch severity {
	case "crit":
		return red
	case "high":
		return amber
	case "med":
		return blue
	case "low":
		return gray
	default:
		return muted
	}
}

func severityLabel(severity string) string {
	switch severity {
	case "crit":
		return "严重"
	case "high":
		return "高"
	case "med":
		return "中"
	case "low":
		return "低"
	default:
		return severity
	}
}

func sectionHead(title, highlight, description, side string) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignBaseline,
		Gap: 20, Padding: core.Edges{Top: 34, Bottom: 20}}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, Gap: 2}, Children: []core.Node{
			core.Text{Content: title, Style: core.Style{Color: ink, FontSize: 32, FontWeight: core.FontWeightBold}},
			core.Text{Content: highlight, Style: core.Style{Color: phos, FontSize: 32, FontWeight: core.FontWeightBold}},
		}},
		core.Text{Content: description, MaxLines: 4, Style: core.Style{Color: muted, FontSize: 13,
			FlexGrow: 1, FlexBasis: core.Pt(320), MinWidth: core.Pt(200)}},
		core.Text{Content: side, Style: core.Style{Color: faint, FontSize: 10, FontFamily: mono,
			TextAlign: core.TextAlignEnd}},
	}}
}

func instrumentHead(left, bold, right string) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, JustifyContent: core.JustifySpaceBetween,
		AlignItems: core.AlignCenter, Gap: 12, Padding: core.Symmetric(8, 12), Borders: core.Edges{Bottom: 1},
		BorderColor: line}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
			core.Text{Content: left, Style: core.Style{Color: muted, FontSize: 10, FontFamily: mono}},
			core.Text{Content: bold, Style: core.Style{Color: ink, FontSize: 10, FontFamily: mono, FontWeight: core.FontWeightBold}},
		}},
		core.Text{Content: right, Style: core.Style{Color: faint, FontSize: 10, FontFamily: mono}},
	}}
}

func note(content string) core.Node {
	return core.Text{Content: content, MaxLines: 4, Style: core.Style{Color: muted, FontSize: 11, Padding: core.Edges{Top: 10}}}
}
