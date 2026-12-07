package main

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const refreshInterval = 30 * time.Second

var (
	pageBG   = core.RGB(0x231b2c)
	cardBG   = core.RGB(0x17121d)
	cardLine = core.RGB(0x2e2638)
	ink      = core.RGB(0xf5f2f8)
	mutedInk = core.RGB(0xa79fb2)
	green    = core.RGB(0x7ee2a8)
	orange   = core.RGB(0xff8a66)
	yellow   = core.RGB(0xf2e05c)
	purple   = core.RGB(0xa78bfa)
	grayCard = core.RGB(0xb7bcb4)
	darkInk  = core.RGB(0x1c1722)
)

type viewState struct {
	snapshot *Snapshot
	err      string
	loading  bool
}

func main() {
	nsgo.Run(func(cx *core.Scope) core.Node {
		return Root(cx, NewHTTPClient(apiBaseURL()))
	}, nsgo.WindowSize(1280, 1000))
}

// Root builds the dashboard once and keeps its bindings on state, data, and
// the selected time window.
func Root(cx *core.Scope, source Source) core.Node {
	state := core.NewSignal(cx, viewState{loading: true})
	window := core.NewSignal(cx, 1)
	selected := core.NewSignal(cx, int64(0))
	clock := core.NewSignal(cx, time.Now())
	var tickClock func()
	tickClock = func() {
		clock.Set(time.Now())
		cx.AfterFunc(time.Second, tickClock)
	}
	cx.AfterFunc(time.Second, tickClock)

	var load func()
	load = func() {
		days := window.Get()
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			snapshot, err := source.Load(ctx, days)
			cx.Post(func() {
				current := state.Get()
				current.loading = false
				if err != nil {
					current.err = err.Error()
				} else {
					current.snapshot = &snapshot
					current.err = ""
				}
				state.Set(current)
				cx.AfterFunc(refreshInterval, load)
			})
		}()
	}
	cx.AfterFunc(time.Millisecond, load)

	page := core.Dynamic(func(cx *core.Scope) core.Node {
		if cx.Env().Window().Width >= 1000 {
			return compactPage(cx, state, load, clock, window, selected)
		}
		return scrollPage(cx, state, load, clock, window)
	})
	return core.View{
		Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Position: core.Relative,
			Background: pageBG, Color: ink},
		Children: []core.Node{page, projectDrawer(cx, state, selected)},
	}
}

func scrollPage(cx *core.Scope, state *core.Signal[viewState], load func(), clock *core.Signal[time.Time], window *core.Signal[int]) core.Node {
	return ui.ScrollView{
		Style:        core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
		ContentStyle: core.Style{Width: core.Pct(100)},
		Children: []core.Node{
			core.View{
				Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(1320), AlignSelf: core.AlignCenter,
					Padding: core.Symmetric(26, 22), Gap: 18},
				Children: []core.Node{
					header(state, window, load, clock),
					core.Show{
						When: func() bool { return state.Get().snapshot != nil },
						Then: func(cx *core.Scope) core.Node { return dashboard(cx, state, load) },
						Else: func(cx *core.Scope) core.Node { return waiting(cx, state, load) },
					},
				},
			},
		},
	}
}

func compactPage(cx *core.Scope, state *core.Signal[viewState], load func(), clock *core.Signal[time.Time],
	window *core.Signal[int], selected *core.Signal[int64]) core.Node {
	return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100), Padding: core.Symmetric(14, 18), Gap: 10},
		Children: []core.Node{
			header(state, window, load, clock),
			core.Show{
				When: func() bool { return state.Get().snapshot != nil },
				Then: func(cx *core.Scope) core.Node { return compactBody(cx, state, selected) },
				Else: func(cx *core.Scope) core.Node { return waiting(cx, state, load) },
			},
		}}
}

func compactBody(cx *core.Scope, state *core.Signal[viewState], selected *core.Signal[int64]) core.Node {
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinHeight: core.Pt(0), Gap: 10},
		Children: []core.Node{
			core.Dynamic(func(cx *core.Scope) core.Node {
				current := state.Get()
				if current.snapshot == nil {
					return core.View{}
				}
				return compactStats(current.snapshot.Status)
			}),
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 10, Height: core.Pt(334), AlignItems: core.AlignStretch},
				Children: []core.Node{
					core.View{Style: core.Style{FlexGrow: 2, FlexBasis: core.Pt(620), MinWidth: core.Pt(320), MinHeight: core.Pt(0)},
						Children: []core.Node{compactExecutions(cx, state)}},
					core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(300), MinWidth: core.Pt(250), MinHeight: core.Pt(0)},
						Children: []core.Node{compactRail(state)}},
				}},
			projectsGrid(cx, state, selected),
		}}
}

func compactStats(status StatusResponse) core.Node {
	card := func(color core.Color, title, value, subtitle, testID string) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(220), MinWidth: core.Pt(180),
			Padding: core.All(12), Background: color, CornerRadius: 14, Gap: 2}, Children: []core.Node{
			core.Text{Content: title, Style: core.Style{Color: darkInk, FontSize: 11}},
			core.Text{Content: value, TestID: testID, Style: core.Style{Color: darkInk, FontSize: 28, FontWeight: core.FontWeightSemibold}},
			core.Text{Content: subtitle, MaxLines: 1, Style: core.Style{Color: darkInk, FontSize: 9}},
		}}
	}
	successColor := orange
	if rate := status.Totals.SuccessRate; rate != nil {
		switch {
		case *rate >= 0.99:
			successColor = green
		case *rate >= 0.95:
			successColor = yellow
		}
	}
	window := windowLabel(status.WindowDays)
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 10}, Children: []core.Node{
		card(successColor, "Success Rate", formatRate(status.Totals.SuccessRate),
			fmt.Sprintf("%s passed · %s failed · %s", formatCount(status.Totals.Success), formatCount(status.Totals.Failure), window), "success-rate"),
		card(orange, "Failed Builds", formatCount(status.Totals.Failure),
			fmt.Sprintf("across %s completed runs", formatCount(status.Totals.Total)), "failed-builds"),
		card(yellow, "Avg. Duration", formatDuration(status.Totals.AverageSeconds),
			fmt.Sprintf("Max %s · %s", formatDuration(status.Totals.MaxSeconds), status.Totals.MaxWorkflow), "avg-duration"),
	}}
}

func compactExecutions(cx *core.Scope, state *core.Signal[viewState]) core.Node {
	allRuns := func() []RunInfo {
		current := state.Get()
		if current.snapshot == nil {
			return nil
		}
		return current.snapshot.Runs
	}
	listRuns := func() []RunInfo {
		runs := allRuns()
		if len(runs) > 5 {
			return runs[:5]
		}
		return runs
	}
	reveal := core.NewSignal(cx, -1)
	startReveal(cx, reveal)
	rows := core.Each(listRuns, func(run RunInfo) string {
		return run.Project + "/" + strconv.FormatInt(run.RunID, 10)
	}, func(cx *core.Scope, item func() RunInfo, _ func() int) core.Node {
		return compactExecutionRow(cx, item, allRuns)
	})
	return core.View{Style: core.Style{Background: cardBG, BorderWidth: 1, BorderColor: cardLine, Padding: core.All(12),
		CornerRadius: 14, Gap: 4, Height: core.Pct(100)}, Children: []core.Node{
		core.Text{Content: "Recent CI Executions", Style: core.Style{Color: ink, FontSize: 15, FontWeight: core.FontWeightSemibold}},
		core.Text{Content: "Latest 30 completed runs · duration", Style: mutedText()},
		durationStrip(allRuns, reveal),
		rows,
	}}
}

func compactExecutionRow(cx *core.Scope, item func() RunInfo, allRuns func() []RunInfo) core.Node {
	return core.View{TestID: "execution-" + strconv.FormatInt(item().RunID, 10),
		Tooltip: infoTip(
			tipText(func() string {
				run := item()
				meta := run.Project + " · " + branchLabel(run)
				if run.PRNumber != nil {
					meta += fmt.Sprintf(" · #%d", *run.PRNumber)
				}
				return meta
			}),
			tipText(func() string { return item().Workflow + " · " + conclusionLabel(item().Conclusion) }),
			tipText(func() string {
				text, _ := durationDelta(item(), allRuns())
				if text == "" {
					return "Duration " + formatDuration(runDuration(item()))
				}
				return "Duration " + formatDuration(runDuration(item())) + " · " + text
			}),
			tipText(func() string { return formatTimestamp(item().CreatedAt) + " UTC" }),
		),
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Padding: core.Symmetric(5, 0),
			Borders: core.Edges{Bottom: 1}, BorderColor: cardLine}, Children: []core.Node{
			core.View{StyleFunc: func() core.Style {
				return core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 4,
					Background: toneColor(conclusionTone(item().Conclusion))}
			}},
			core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 1}, Children: []core.Node{
				core.Text{ContentFunc: func() string {
					if title := item().Title; title != "" {
						return title
					}
					return item().Workflow
				}, MaxLines: 1, Style: core.Style{Color: ink, FontSize: 12, FontWeight: core.FontWeightSemibold}},
				core.Text{ContentFunc: func() string { return item().Project + " · " + item().Workflow },
					MaxLines: 1, Style: core.Style{Color: mutedInk, FontSize: 8, FontFamily: ui.Mono}},
			}},
			core.View{Style: core.Style{AlignItems: core.AlignEnd, Gap: 1}, Children: []core.Node{
				core.Text{ContentFunc: func() string { return formatDuration(runDuration(item())) },
					Style: core.Style{Color: ink, FontSize: 10}},
				core.Text{TestID: "delta-" + strconv.FormatInt(item().RunID, 10),
					ContentFunc: func() string { text, _ := durationDelta(item(), allRuns()); return text },
					StyleFunc: func() core.Style {
						_, color := durationDelta(item(), allRuns())
						return core.Style{Color: color, FontSize: 8}
					}},
			}},
			core.Text{ContentFunc: func() string { return relativeTime(item().CreatedAt, time.Now()) },
				Style: core.Style{Color: mutedInk, FontSize: 9}},
		}}
}

func compactRail(state *core.Signal[viewState]) core.Node {
	card := func(background core.Color, children ...core.Node) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, Padding: core.All(11), Background: background,
			CornerRadius: 12, Gap: 3}, Children: children}
	}
	return core.View{Style: core.Style{Gap: 8, Height: core.Pct(100)}, Children: []core.Node{
		core.Dynamic(func(cx *core.Scope) core.Node {
			current := state.Get()
			if current.snapshot == nil {
				return core.View{}
			}
			snapshot := current.snapshot
			total := len(snapshot.Projects)
			synced := 0
			now := time.Now()
			for _, project := range snapshot.Projects {
				if project.LastSync != nil && now.Sub(project.LastSync.At) <= 30*time.Minute {
					synced++
				}
			}
			percent := 0
			if total > 0 {
				percent = synced * 100 / total
			}
			return card(purple,
				core.Text{Content: "Ingestion Progress", Style: core.Style{Color: ink, FontSize: 10}},
				core.Text{Content: fmt.Sprintf("%d%%", percent), TestID: "ingestion-percent",
					Style: core.Style{Color: ink, FontSize: 24, FontWeight: core.FontWeightSemibold}},
				core.View{Style: core.Style{Height: core.Pt(5), Background: core.RGBA(0x0b0b0b, 0.55), CornerRadius: 3},
					Children: []core.Node{core.View{Style: core.Style{Height: core.Pt(5), CornerRadius: 3,
						Width: core.Pct(float32(percent)), Background: ink}}}},
				core.Text{Content: fmt.Sprintf("%d of %d projects · 30m", synced, total), Style: core.Style{Color: core.RGBA(0xffffff, 0.78), FontSize: 8}},
			)
		}),
		core.Dynamic(func(cx *core.Scope) core.Node {
			current := state.Get()
			if current.snapshot == nil {
				return core.View{}
			}
			status := current.snapshot.Status
			return card(grayCard,
				core.Text{Content: "Records Fetched", Style: core.Style{Color: darkInk, FontSize: 10}},
				core.Text{Content: formatCount(status.StoredRuns), TestID: "stored-runs",
					Style: core.Style{Color: darkInk, FontSize: 22, FontWeight: core.FontWeightSemibold}},
				core.Text{Content: "runs stored in PostgreSQL", Style: core.Style{Color: darkInk, FontSize: 8}},
			)
		}),
		core.Dynamic(func(cx *core.Scope) core.Node {
			current := state.Get()
			if current.snapshot == nil {
				return core.View{}
			}
			status := current.snapshot.Status
			last := "No sync yet"
			if status.LastSync != nil {
				last = "Last: " + relativeTime(status.LastSync.At, time.Now())
			}
			return card(cardBG,
				core.Text{Content: "Sync Frequency", Style: core.Style{Color: ink, FontSize: 10}},
				core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
					syncChip("Auto", true), syncChip("5m", false), syncChip("30s", false),
				}},
				core.Text{Content: last, Style: core.Style{Color: mutedInk, FontSize: 8}},
			)
		}),
		core.Dynamic(func(cx *core.Scope) core.Node {
			current := state.Get()
			if current.snapshot == nil {
				return core.View{}
			}
			status := current.snapshot.Status
			return card(cardBG,
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
					core.View{Style: core.Style{Width: core.Pt(9), Height: core.Pt(9), CornerRadius: 5, Background: toneColor(overallTone(status.Overall))}},
					core.Text{Content: overallTitle(status.Overall), TestID: "overall",
						Style: core.Style{Color: ink, FontSize: 13, FontWeight: core.FontWeightSemibold}},
				}},
				core.Text{Content: fmt.Sprintf("%d projects · %d CI workflows", status.Projects, status.Workflows),
					Style: core.Style{Color: mutedInk, FontSize: 8}},
			)
		}),
	}}
}

func projectsGrid(cx *core.Scope, state *core.Signal[viewState], selected *core.Signal[int64]) core.Node {
	items := func() []ProjectInfo {
		current := state.Get()
		if current.snapshot == nil {
			return nil
		}
		return current.snapshot.Projects
	}
	tiles := core.Each(items, func(project ProjectInfo) int64 { return project.ID },
		func(cx *core.Scope, item func() ProjectInfo, _ func() int) core.Node {
			return projectTile(cx, item, selected)
		})
	return core.View{Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Gap: 6}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, JustifyContent: core.JustifySpaceBetween,
			AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			core.Text{Content: "Projects · CI workflows only", Style: core.Style{Color: ink, FontSize: 14, FontWeight: core.FontWeightSemibold}},
			legend(),
		}},
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 8, AlignItems: core.AlignStart}, Children: []core.Node{tiles}},
	}}
}

func projectTile(cx *core.Scope, item func() ProjectInfo, selected *core.Signal[int64]) core.Node {
	id := item().ID
	return core.View{TestID: fmt.Sprintf("project-tile-%d", id), Role: core.RoleButton, Label: item().FullName,
		OnPress: func(core.PressEvent) { selected.Set(id) },
		Tooltip: infoTip(
			tipText(func() string { return item().FullName }),
			tipText(func() string {
				return formatRate(item().Stats.SuccessRate) + " success · " + formatCount(item().Stats.Total) + " runs"
			}),
			tipText(func() string {
				return fmt.Sprintf("%d CI workflows · last %s", len(item().Workflows), lastRunLabel(item()))
			}),
			tipText(func() string { return "Click for details" }),
		),
		Style: core.Style{FlexBasis: core.Pt(200), FlexGrow: 1, MaxWidth: core.Pt(230), Height: core.Pt(72), Padding: core.All(11),
			Background: cardBG, BorderWidth: 1, BorderColor: cardLine, CornerRadius: 12, Gap: 4},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
				core.Text{Content: item().FullName, MaxLines: 1,
					Style: core.Style{Color: ink, FontSize: 11, FontWeight: core.FontWeightSemibold, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}},
				core.View{StyleFunc: func() core.Style {
					return core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 4,
						Background: toneColor(projectTone(item().Stats))}
				}},
			}},
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignEnd, Gap: 6}, Children: []core.Node{
				core.Text{ContentFunc: func() string { return formatRate(item().Stats.SuccessRate) },
					Style: core.Style{Color: ink, FontSize: 20, FontWeight: core.FontWeightSemibold}},
				core.Text{ContentFunc: func() string { return formatCount(item().Stats.Total) + " runs" },
					Style: core.Style{Color: mutedInk, FontSize: 9}},
			}},
		}}
}

func lastRunLabel(project ProjectInfo) string {
	if project.LastRun == nil {
		return "no runs"
	}
	return relativeTime(project.LastRun.CreatedAt, time.Now())
}

func infoTip(children ...core.Node) core.Node {
	return core.View{Style: core.Style{Background: core.RGB(0xf5f2f8), Padding: core.Symmetric(6, 9),
		CornerRadius: 6, Gap: 2, MaxWidth: core.Pt(280)}, Children: children}
}

func tipText(text func() string) core.Node {
	return core.Text{ContentFunc: text, MaxLines: 1, Style: core.Style{Color: darkInk, FontSize: 10}}
}

func projectDrawer(cx *core.Scope, state *core.Signal[viewState], selected *core.Signal[int64]) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		id := selected.Get()
		if id == 0 {
			return core.View{}
		}
		current := state.Get()
		if current.snapshot == nil {
			return core.View{}
		}
		var chosen *ProjectInfo
		for i := range current.snapshot.Projects {
			if current.snapshot.Projects[i].ID == id {
				project := current.snapshot.Projects[i]
				chosen = &project
				break
			}
		}
		if chosen == nil {
			return core.View{}
		}
		item := func() ProjectInfo { return *chosen }
		return core.View{TestID: "project-drawer", Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0),
			Direction: core.Row, ZIndex: 20}, Children: []core.Node{
			core.View{OnPress: func(core.PressEvent) { selected.Set(0) },
				Style: core.Style{FlexGrow: 1, Background: core.RGBA(0x0b0b0b, 0.55)}},
			core.View{Style: core.Style{Width: core.Pt(560), MaxWidth: core.Pct(100), Height: core.Pct(100),
				Background: cardBG, Borders: core.Edges{Left: 1}, BorderColor: cardLine, Padding: core.All(14), Gap: 10},
				Children: []core.Node{
					core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter}, Children: []core.Node{
						core.Text{Content: item().FullName, Style: core.Style{Color: ink, FontSize: 15, FontWeight: core.FontWeightSemibold}},
						ui.Button{Text: "Close", OnPress: func() { selected.Set(0) }, Variant: ui.ButtonSecondary},
					}},
					ui.ScrollView{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
						ContentStyle: core.Style{Width: core.Pct(100), Padding: core.Edges{Right: 6}},
						Children:     []core.Node{projectCard(cx, item)}},
				}},
		}}
	})
}

func header(state *core.Signal[viewState], window *core.Signal[int], load func(), clock *core.Signal[time.Time]) core.Node {
	chip := func(label string) core.Node {
		return core.View{Style: core.Style{Padding: core.Symmetric(6, 12), Background: cardBG,
			CornerRadius: 999, BorderWidth: 1, BorderColor: cardLine}, Children: []core.Node{
			core.Text{Content: label, Style: core.Style{Color: mutedInk, FontSize: 12}},
		}}
	}
	return core.View{
		Style: core.Style{Direction: core.Row, Wrap: core.Wrap, JustifyContent: core.JustifySpaceBetween,
			AlignItems: core.AlignCenter, Gap: 12},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 10,
				FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)},
				Children: []core.Node{
					core.Text{Content: "CI Status", Role: core.RoleHeader, AccessibilityLevel: func() int { return 1 },
						Style: core.Style{Color: ink, FontSize: 24, FontWeight: core.FontWeightSemibold}},
					chip("GitHub: nsgo-dev"),
					chip("CI workflows only"),
				}},
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14}, Children: []core.Node{
				core.Text{TestID: "clock",
					ContentFunc: func() string { return "UTC " + clock.Get().UTC().Format("15:04:05") },
					Style:       core.Style{Color: mutedInk, FontSize: 11, FontFamily: ui.Mono}},
				core.Text{TestID: "updated",
					ContentFunc: func() string {
						current := state.Get()
						if current.snapshot == nil {
							return ""
						}
						return "Updated " + relativeTime(current.snapshot.FetchedAt, time.Now())
					},
					Style: core.Style{Color: mutedInk, FontSize: 12}},
				windowTabs(window, load),
			}},
		},
	}
}

func windowTabs(window *core.Signal[int], load func()) core.Node {
	tabs := []struct {
		label string
		days  int
	}{{"24h", 1}, {"7d", 7}, {"30d", 30}}
	children := make([]core.Node, 0, len(tabs))
	for _, tab := range tabs {
		days := tab.days
		children = append(children, core.View{
			Role: core.RoleButton, Label: tab.label + " window",
			OnPress: func(core.PressEvent) {
				if window.Get() != days {
					window.Set(days)
					load()
				}
			},
			StyleFunc: func() core.Style {
				background, color := cardBG, mutedInk
				if window.Get() == days {
					background, color = ink, darkInk
				}
				return core.Style{Padding: core.Symmetric(6, 13), Background: background,
					CornerRadius: 999, Color: color}
			},
			Children: []core.Node{core.Text{Content: tab.label, StyleFunc: func() core.Style {
				if window.Get() == days {
					return core.Style{Color: darkInk, FontSize: 12, FontWeight: core.FontWeightSemibold}
				}
				return core.Style{Color: mutedInk, FontSize: 12}
			}}},
		})
	}
	return core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: children}
}

func dashboard(cx *core.Scope, state *core.Signal[viewState], load func()) core.Node {
	return core.View{Style: core.Style{Width: core.Pct(100), Gap: 18}, Children: []core.Node{
		core.Show{When: func() bool { return state.Get().err != "" },
			Then: func(cx *core.Scope) core.Node { return refreshAlert(state, load) }},
		core.Dynamic(func(cx *core.Scope) core.Node {
			current := state.Get()
			if current.snapshot == nil {
				return core.View{}
			}
			return statCards(current.snapshot.Status)
		}),
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 18, AlignItems: core.AlignStretch},
			Children: []core.Node{
				core.View{Style: core.Style{FlexGrow: 2, FlexBasis: core.Pt(680), MinWidth: core.Pt(320)},
					Children: []core.Node{executionsCard(cx, state)}},
				core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(320), MinWidth: core.Pt(260), Gap: 12},
					Children: []core.Node{
						core.Dynamic(func(cx *core.Scope) core.Node {
							current := state.Get()
							if current.snapshot == nil {
								return core.View{}
							}
							return ingestionCard(current.snapshot)
						}),
						core.Dynamic(func(cx *core.Scope) core.Node {
							current := state.Get()
							if current.snapshot == nil {
								return core.View{}
							}
							return recordsCard(current.snapshot.Status)
						}),
						core.Dynamic(func(cx *core.Scope) core.Node {
							current := state.Get()
							if current.snapshot == nil {
								return core.View{}
							}
							return syncCard(current.snapshot.Status)
						}),
					}},
			}},
		core.Dynamic(func(cx *core.Scope) core.Node {
			current := state.Get()
			if current.snapshot == nil {
				return core.View{}
			}
			return bottomCards(current.snapshot.Status)
		}),
		projectsSection(cx, state),
		syncsSection(cx, state),
	}}
}

func statCards(status StatusResponse) core.Node {
	card := func(color core.Color, title, value, subtitle string, testID string) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(280), MinWidth: core.Pt(240),
			Padding: core.All(20), Background: color, CornerRadius: 18, Gap: 10}, Children: []core.Node{
			core.Text{Content: title, Style: core.Style{Color: darkInk, FontSize: 14}},
			core.Text{Content: value, TestID: testID,
				Style: core.Style{Color: darkInk, FontSize: 40, FontWeight: core.FontWeightSemibold}},
			core.Text{Content: subtitle, MaxLines: 2, Style: core.Style{Color: darkInk, FontSize: 12}},
		}}
	}
	window := windowLabel(status.WindowDays)
	successSubtitle := fmt.Sprintf("%s passed · %s failed · last %s",
		formatCount(status.Totals.Success), formatCount(status.Totals.Failure), window)
	failSubtitle := fmt.Sprintf("across %s completed CI runs", formatCount(status.Totals.Total))
	durationSubtitle := "No completed runs"
	if status.Totals.MaxSeconds != nil {
		workflow := status.Totals.MaxWorkflow
		if workflow == "" {
			workflow = "unknown workflow"
		}
		durationSubtitle = fmt.Sprintf("Max: %s (%s)", formatDuration(status.Totals.MaxSeconds), workflow)
	}
	successColor := orange
	if rate := status.Totals.SuccessRate; rate != nil {
		switch {
		case *rate >= 0.99:
			successColor = green
		case *rate >= 0.95:
			successColor = yellow
		}
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 14}, Children: []core.Node{
		card(successColor, "Success Rate", formatRate(status.Totals.SuccessRate), successSubtitle, "success-rate"),
		card(orange, "Failed Builds", formatCount(status.Totals.Failure), failSubtitle, "failed-builds"),
		card(yellow, "Avg. Duration", formatDuration(status.Totals.AverageSeconds), durationSubtitle, "avg-duration"),
	}}
}

func executionsCard(cx *core.Scope, state *core.Signal[viewState]) core.Node {
	allRuns := func() []RunInfo {
		current := state.Get()
		if current.snapshot == nil {
			return nil
		}
		return current.snapshot.Runs
	}
	listRuns := func() []RunInfo {
		runs := allRuns()
		if len(runs) > 8 {
			return runs[:8]
		}
		return runs
	}
	reveal := core.NewSignal(cx, -1)
	startReveal(cx, reveal)
	rows := core.Each(listRuns, func(run RunInfo) string {
		return run.Project + "/" + strconv.FormatInt(run.RunID, 10)
	}, func(cx *core.Scope, item func() RunInfo, _ func() int) core.Node {
		return executionRow(cx, item, allRuns)
	})
	return core.View{Style: darkCard(), Children: []core.Node{
		core.Text{Content: "Recent CI Executions", Style: cardTitle()},
		core.Text{Content: "Duration of the latest 30 completed runs · oldest to newest", Style: mutedText()},
		durationStrip(allRuns, reveal),
		core.Show{When: func() bool { return len(listRuns()) == 0 },
			Then: func(cx *core.Scope) core.Node {
				return core.Text{Content: "No CI runs have been ingested yet.", Style: mutedText()}
			}},
		rows,
	}}
}

func durationStrip(runs func() []RunInfo, reveal *core.Signal[int]) core.Node {
	recent := func() []RunInfo {
		all := runs()
		if len(all) > 30 {
			all = all[:30]
		}
		ordered := make([]RunInfo, len(all))
		for i := range all {
			ordered[len(all)-1-i] = all[i]
		}
		return ordered
	}
	return core.View{TestID: "recent-trend", Style: core.Style{Gap: 4}, Children: []core.Node{
		runDotMatrix(recent, reveal),
		core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
			core.Text{ContentFunc: func() string {
				all := recent()
				if len(all) == 0 {
					return ""
				}
				return relativeTime(all[0].CreatedAt, time.Now())
			}, Style: core.Style{Color: mutedInk, FontSize: 9, FontFamily: ui.Mono}},
			core.Text{ContentFunc: func() string {
				all := recent()
				if len(all) == 0 {
					return ""
				}
				return relativeTime(all[len(all)-1].CreatedAt, time.Now())
			}, Style: core.Style{Color: mutedInk, FontSize: 9, FontFamily: ui.Mono}},
		}},
	}}
}

func runDotMatrix(runs func() []RunInfo, reveal *core.Signal[int]) core.Node {
	const levels = 8
	columns := core.Each(runs, func(run RunInfo) string {
		return run.Project + "/" + strconv.FormatInt(run.RunID, 10)
	}, func(cx *core.Scope, item func() RunInfo, index func() int) core.Node {
		dots := make([]core.Node, levels)
		for slot := 0; slot < levels; slot++ {
			slot := slot
			dots[slot] = core.View{StyleFunc: func() core.Style {
				run := item()
				value := 0
				if run.DurationSec > 0 {
					max := maxRunDuration(runs())
					if max > 0 {
						value = dotLevel(float64(run.DurationSec), float64(max), levels)
					}
				}
				alpha := float32(0.02)
				if index() <= reveal.Get() {
					alpha = 0.10
					if levels-slot <= value {
						alpha = 0.88
					}
				}
				return core.Style{Width: core.Pt(6), Height: core.Pt(6), CornerRadius: 3,
					Background: core.RGBA(0xffffff, alpha),
					Transition: core.Transition{Duration: 250 * time.Millisecond, Easing: core.EaseOut,
						Properties: core.TransitionBackground}}
			}}
		}
		return core.View{Label: trendLabel(item()), Style: core.Style{Direction: core.Column, Gap: 2,
			FlexGrow: 1, MinWidth: core.Pt(6), AlignItems: core.AlignCenter, Padding: core.Symmetric(2, 0)},
			Children: dots}
	})
	return core.View{Style: core.Style{Direction: core.Row, Gap: 2, Height: core.Pt(64), Width: core.Pct(100), AlignItems: core.AlignEnd},
		Children: []core.Node{columns}}
}

func startReveal(cx *core.Scope, reveal *core.Signal[int]) {
	if reveal.Get() >= 0 {
		return
	}
	if ui.ReduceMotion(cx) {
		reveal.Set(60)
		return
	}
	reveal.Set(0)
	var step func()
	step = func() {
		n := reveal.Get()
		if n >= 40 {
			return
		}
		reveal.Set(n + 1)
		cx.AfterFunc(25*time.Millisecond, step)
	}
	cx.AfterFunc(25*time.Millisecond, step)
}

func dotLevel(value, max float64, levels int) int {
	if max <= 0 || value <= 0 {
		return 0
	}
	scaled := math.Log1p(value) / math.Log1p(max)
	level := 1 + int(scaled*float64(levels-1))
	if level > levels {
		level = levels
	}
	return level
}

func maxRunDuration(runs []RunInfo) int64 {
	max := int64(0)
	for _, run := range runs {
		if run.DurationSec > max {
			max = run.DurationSec
		}
	}
	return max
}

func trendLabel(run RunInfo) string {
	seconds := run.DurationSec
	return formatTimestamp(run.CreatedAt) + ": " + run.Project + " " + run.Workflow + ", " + formatDuration(&seconds)
}

func executionRow(cx *core.Scope, item func() RunInfo, allRuns func() []RunInfo) core.Node {
	return core.View{TestID: "execution-" + strconv.FormatInt(item().RunID, 10),
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14,
			Padding: core.Symmetric(11, 0), Borders: core.Edges{Bottom: 1}, BorderColor: cardLine},
		Children: []core.Node{
			core.View{StyleFunc: func() core.Style {
				return core.Style{Width: core.Pt(10), Height: core.Pt(10), CornerRadius: 5,
					Background: toneColor(conclusionTone(item().Conclusion))}
			}},
			core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Gap: 3}, Children: []core.Node{
				core.Text{ContentFunc: func() string {
					if title := item().Title; title != "" {
						return title
					}
					if workflow := item().Workflow; workflow != "" {
						return workflow
					}
					return "(unnamed run)"
				}, MaxLines: 1, Style: core.Style{Color: ink, FontSize: 15, FontWeight: core.FontWeightSemibold}},
				core.Text{ContentFunc: func() string {
					run := item()
					meta := run.Project + " · " + branchLabel(run)
					if run.PRNumber != nil {
						meta += fmt.Sprintf(" · #%d", *run.PRNumber)
					}
					if run.Workflow != "" {
						meta += " · " + run.Workflow
					}
					return meta
				}, MaxLines: 1, Style: core.Style{Color: mutedInk, FontSize: 11, FontFamily: codeFont()}},
			}},
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 16}, Children: []core.Node{
				core.View{Style: core.Style{AlignItems: core.AlignEnd, Gap: 2}, Children: []core.Node{
					core.Text{ContentFunc: func() string { return formatDuration(runDuration(item())) },
						Style: core.Style{Color: ink, FontSize: 12}},
					core.Text{TestID: "delta-" + strconv.FormatInt(item().RunID, 10),
						ContentFunc: func() string {
							text, _ := durationDelta(item(), allRuns())
							return text
						},
						StyleFunc: func() core.Style {
							_, color := durationDelta(item(), allRuns())
							return core.Style{Color: color, FontSize: 9}
						}},
				}},
				core.Text{ContentFunc: func() string { return relativeTime(item().CreatedAt, time.Now()) },
					Style: core.Style{Color: mutedInk, FontSize: 12}},
			}},
		}}
}

func ingestionCard(snapshot *Snapshot) core.Node {
	total := len(snapshot.Projects)
	synced := 0
	now := time.Now()
	for _, project := range snapshot.Projects {
		if project.LastSync != nil && now.Sub(project.LastSync.At) <= 30*time.Minute {
			synced++
		}
	}
	percent := 0
	if total > 0 {
		percent = synced * 100 / total
	}
	return core.View{Style: core.Style{Padding: core.All(20), Background: purple, CornerRadius: 18, Gap: 10},
		Children: []core.Node{
			core.Text{Content: "Ingestion Progress", Style: core.Style{Color: ink, FontSize: 14}},
			core.Text{Content: fmt.Sprintf("%d%%", percent), TestID: "ingestion-percent",
				Style: core.Style{Color: ink, FontSize: 40, FontWeight: core.FontWeightSemibold}},
			core.View{Style: core.Style{Height: core.Pt(10), Background: core.RGBA(0x0b0b0b, 0.55),
				CornerRadius: 5, Width: core.Pct(100)}, Children: []core.Node{
				core.View{Style: core.Style{Height: core.Pt(10), CornerRadius: 5,
					Width: core.Pct(float32(percent)), Background: ink}},
			}},
			core.Text{Content: fmt.Sprintf("%d of %d projects synced in the last 30m", synced, total),
				Style: core.Style{Color: core.RGBA(0xffffff, 0.78), FontSize: 11}},
		}}
}

func recordsCard(status StatusResponse) core.Node {
	return core.View{Style: core.Style{Padding: core.All(20), Background: grayCard, CornerRadius: 18, Gap: 6},
		Children: []core.Node{
			core.Text{Content: "Records Fetched", Style: core.Style{Color: darkInk, FontSize: 14}},
			core.Text{Content: formatCount(status.StoredRuns), TestID: "stored-runs",
				Style: core.Style{Color: darkInk, FontSize: 34, FontWeight: core.FontWeightSemibold}},
			core.Text{Content: "CI runs stored in PostgreSQL", Style: core.Style{Color: darkInk, FontSize: 11}},
		}}
}

func syncCard(status StatusResponse) core.Node {
	last := "No sync yet"
	if status.LastSync != nil {
		last = "Last: " + relativeTime(status.LastSync.At, time.Now())
	}
	return core.View{Style: core.Style{Padding: core.All(20), Background: cardBG, CornerRadius: 18,
		BorderWidth: 1, BorderColor: cardLine, Gap: 10}, Children: []core.Node{
		core.Text{Content: "Sync Frequency", Style: core.Style{Color: ink, FontSize: 14}},
		core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: []core.Node{
			syncChip("Auto", true), syncChip("5m sync", false), syncChip("30s refresh", false),
		}},
		core.Text{Content: last, Style: core.Style{Color: mutedInk, FontSize: 11}},
	}}
}

func syncChip(label string, active bool) core.Node {
	background, color := cardLine, mutedInk
	if active {
		background, color = ink, darkInk
	}
	return core.View{Style: core.Style{Padding: core.Symmetric(4, 11), Background: background,
		CornerRadius: 999}, Children: []core.Node{
		core.Text{Content: label, Style: core.Style{Color: color, FontSize: 11}},
	}}
}

func bottomCards(status StatusResponse) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 14, AlignItems: core.AlignStretch},
		Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(240), Padding: core.All(20),
				Background: grayCard, CornerRadius: 18, Gap: 6}, Children: []core.Node{
				core.Text{Content: "Tracked Projects", Style: core.Style{Color: darkInk, FontSize: 14}},
				core.Text{Content: formatCount(status.Projects), Style: core.Style{Color: darkInk, FontSize: 34, FontWeight: core.FontWeightSemibold}},
				core.Text{Content: "public repositories", Style: core.Style{Color: darkInk, FontSize: 11}},
			}},
			core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(240), Padding: core.All(20),
				Background: purple, CornerRadius: 18, Gap: 6}, Children: []core.Node{
				core.Text{Content: "CI Workflows", Style: core.Style{Color: ink, FontSize: 14}},
				core.Text{Content: formatCount(status.Workflows), Style: core.Style{Color: ink, FontSize: 34, FontWeight: core.FontWeightSemibold}},
				core.Text{Content: "selected across projects", Style: core.Style{Color: core.RGBA(0xffffff, 0.78), FontSize: 11}},
			}},
			core.View{Style: core.Style{FlexGrow: 2, FlexBasis: core.Pt(320), Padding: core.All(20),
				Background: cardBG, CornerRadius: 18, BorderWidth: 1, BorderColor: cardLine, Gap: 10},
				Children: []core.Node{
					core.Text{Content: "Status Page", Style: core.Style{Color: mutedInk, FontSize: 12}},
					core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter,
						JustifyContent: core.JustifySpaceBetween, Gap: 10}, Children: []core.Node{
						core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 9}, Children: []core.Node{
							core.View{Style: core.Style{Width: core.Pt(10), Height: core.Pt(10), CornerRadius: 5,
								Background: toneColor(overallTone(status.Overall))}},
							core.Text{Content: overallTitle(status.Overall), TestID: "overall",
								Style: core.Style{Color: ink, FontSize: 17, FontWeight: core.FontWeightSemibold}},
						}},
						core.Text{Content: formatRate(status.Totals.SuccessRate) + " success · " + windowLabel(status.WindowDays),
							Style: core.Style{Color: mutedInk, FontSize: 12}},
					}},
				}},
		}}
}

func projectsSection(cx *core.Scope, state *core.Signal[viewState]) core.Node {
	items := func() []ProjectInfo {
		current := state.Get()
		if current.snapshot == nil {
			return nil
		}
		return current.snapshot.Projects
	}
	rows := core.Each(items, func(project ProjectInfo) int64 { return project.ID },
		func(cx *core.Scope, item func() ProjectInfo, _ func() int) core.Node {
			return projectCard(cx, item)
		})
	empty := core.Show{When: func() bool { return len(items()) == 0 },
		Then: func(cx *core.Scope) core.Node {
			return core.Text{Content: "No projects discovered yet.", Style: mutedText()}
		}}
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, JustifyContent: core.JustifySpaceBetween,
			AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
			core.Text{Content: "Projects · CI workflows only", Style: cardTitle()},
			legend(),
		}},
		empty,
		rows,
	}}
}

func legend() core.Node {
	item := func(label string, tone tone) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(9), Height: core.Pt(9), CornerRadius: 3,
				Background: toneColor(tone)}},
			core.Text{Content: label, Style: core.Style{Color: mutedInk, FontSize: 11}},
		}}
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 14,
		FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
		item("Good", toneGood), item("Degraded", toneWarning), item("Failed", toneCritical), item("No data", toneNone),
	}}
}

func projectCard(cx *core.Scope, item func() ProjectInfo) core.Node {
	id := item().ID
	open := core.NewSignal(cx, false)
	return core.View{TestID: fmt.Sprintf("project-%d", id), Style: core.Style{Background: cardBG,
		BorderWidth: 1, BorderColor: cardLine, CornerRadius: 18, Padding: core.All(18), Gap: 12},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 12,
				JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignStart}, Children: []core.Node{
				core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 3}, Children: []core.Node{
					ui.Link{Text: item().FullName, Href: "https://github.com/" + item().FullName,
						TestID: fmt.Sprintf("project-name-%d", id),
						Style: core.Style{Color: purple, FontSize: 16, FontWeight: core.FontWeightSemibold,
							FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}},
					core.Text{ContentFunc: func() string {
						project := item()
						meta := ""
						if project.Archived {
							meta += "Archived · "
						}
						if !project.Enabled {
							meta += "Disabled · "
						}
						if project.LastRun != nil {
							meta += "last CI run " + relativeTime(project.LastRun.CreatedAt, time.Now())
						} else {
							meta += "no CI runs yet"
						}
						return meta
					}, Style: core.Style{Color: mutedInk, FontSize: 11}},
				}},
				projectChip(item, id),
			}},
			workflowList(item, id),
			projectStats(item),
			projectBars(item),
			projectAxis(item),
			ui.Collapsible{Open: open.Get, OnOpenChange: open.Set, Text: "Daily data",
				TestID: fmt.Sprintf("daily-%d", id), Style: core.Style{Padding: core.Edges{Top: 2}},
				Content: dailyTable(item)},
		}}
}

func projectChip(item func() ProjectInfo, id int64) core.Node {
	return core.View{TestID: fmt.Sprintf("project-state-%d", id),
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7,
			Padding: core.Symmetric(4, 10), Background: cardLine, CornerRadius: 999}, Children: []core.Node{
			core.View{StyleFunc: func() core.Style {
				return core.Style{Width: core.Pt(9), Height: core.Pt(9), CornerRadius: 5,
					Background: toneColor(projectTone(item().Stats))}
			}},
			core.Text{ContentFunc: func() string {
				project := item()
				if project.Stats.Total == 0 {
					if len(project.Workflows) == 0 {
						return "No CI workflows"
					}
					return "No recent runs"
				}
				return toneLabel(projectTone(project.Stats))
			}, Style: core.Style{Color: ink, FontSize: 11}},
		}}
}

func workflowList(item func() ProjectInfo, id int64) core.Node {
	list := core.Each(func() []WorkflowInfo { return item().Workflows },
		func(workflow WorkflowInfo) int64 { return workflow.WorkflowID },
		func(cx *core.Scope, workflow func() WorkflowInfo, _ func() int) core.Node {
			open := core.NewSignal(cx, false)
			reveal := core.NewSignal(cx, -1)
			return core.View{TestID: fmt.Sprintf("workflow-%d-%d", id, workflow().WorkflowID),
				Style: core.Style{Gap: 4}, Children: []core.Node{
					core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 10,
						Padding: core.Symmetric(8, 12), Background: pageBG, CornerRadius: 10},
						Children: []core.Node{
							core.View{StyleFunc: func() core.Style {
								status := ""
								if workflow().LastRun != nil {
									status = workflow().LastRun.Conclusion
								}
								return core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4,
									Background: toneColor(conclusionTone(status))}
							}},
							core.Text{ContentFunc: func() string {
								if name := workflow().Name; name != "" {
									return name
								}
								return workflow().Path
							}, Style: core.Style{Color: ink, FontSize: 13, FontWeight: core.FontWeightSemibold}},
							core.Text{ContentFunc: func() string {
								workflowInfo := workflow()
								if workflowInfo.Stats.Total == 0 {
									if workflowInfo.LastRun == nil {
										return "No runs"
									}
									return "No runs in window · last " + relativeTime(workflowInfo.LastRun.CreatedAt, time.Now())
								}
								if workflowInfo.LastRun == nil {
									return "No runs"
								}
								return conclusionLabel(workflowInfo.LastRun.Conclusion)
							}, Style: core.Style{Color: mutedInk, FontSize: 11}},
							core.Text{ContentFunc: func() string {
								stats := workflow().Stats
								return formatRate(stats.SuccessRate) + " · " + formatCount(stats.Total) + " runs · " +
									formatDuration(stats.P50Seconds)
							}, Style: core.Style{Color: mutedInk, FontSize: 11}},
						}},
					ui.Collapsible{Open: open.Get,
						OnOpenChange: func(value bool) {
							open.Set(value)
							if value {
								startReveal(cx, reveal)
							}
						},
						Text:    "Duration & trend",
						Style:   core.Style{Padding: core.Edges{Left: 12}},
						Content: durationPanel(workflow, reveal)},
				}}
		})
	empty := core.Show{When: func() bool { return len(item().Workflows) == 0 },
		Then: func(cx *core.Scope) core.Node {
			return core.Text{Content: "No CI workflows detected for this project.",
				Style: core.Style{Color: mutedInk, FontSize: 11}}
		}}
	return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{
		core.Text{Content: "CI workflows", Style: core.Style{Color: mutedInk, FontSize: 10}},
		core.View{Style: core.Style{Gap: 6}, Children: []core.Node{empty, list}},
	}}
}

func durationPanel(workflow func() WorkflowInfo, reveal *core.Signal[int]) core.Node {
	dotMatrix := core.View{TestID: "dot-matrix", Style: core.Style{Direction: core.Row, Gap: 2, Height: core.Pt(64), Width: core.Pct(100), AlignItems: core.AlignEnd},
		Children: []core.Node{dayDotMatrix(func() []DurationDay { return workflow().DurationTrend }, reveal)}}

	components := core.Each(func() []JobComponent { return workflow().Components },
		func(component JobComponent) string { return component.Name },
		func(cx *core.Scope, component func() JobComponent, _ func() int) core.Node {
			return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
				core.Text{ContentFunc: func() string { return component().Name }, MaxLines: 1,
					Style: core.Style{Color: ink, FontSize: 12, FlexGrow: 1, MinWidth: core.Pt(100)}},
				core.View{Style: core.Style{Width: core.Pt(100), Height: core.Pt(6), Background: core.RGB(0x2a2334),
					CornerRadius: 3}, Children: []core.Node{
					core.View{StyleFunc: func() core.Style {
						return core.Style{Height: core.Pt(6), CornerRadius: 3, Background: purple,
							Width: core.Pct(componentWidth(component(), workflow().Components))}
					}},
				}},
				core.Text{ContentFunc: func() string {
					return "p50 " + formatDuration(component().P50Seconds) + " · avg " +
						formatDuration(component().AverageSeconds) + " · " +
						strconv.Itoa(component().Samples) + " runs"
				}, Style: core.Style{Color: mutedInk, FontSize: 9, Width: core.Pt(130), TextAlign: core.TextAlignEnd}},
			}}
		})
	jobs := core.Each(func() []JobInfo { return workflow().LatestJobs },
		func(job JobInfo) int64 { return job.JobID },
		func(cx *core.Scope, job func() JobInfo, _ func() int) core.Node {
			return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
				Padding: core.Symmetric(3, 0)}, Children: []core.Node{
				core.View{StyleFunc: func() core.Style {
					return core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 4,
						Background: toneColor(conclusionTone(job().Conclusion))}
				}},
				core.Text{ContentFunc: func() string { return job().Name }, MaxLines: 1,
					Style: core.Style{Color: ink, FontSize: 11, FlexGrow: 1, MinWidth: core.Pt(0)}},
				core.Text{ContentFunc: func() string { return jobDurationLabel(job()) },
					Style: core.Style{Color: mutedInk, FontSize: 10, Width: core.Pt(70), TextAlign: core.TextAlignEnd}},
			}}
		})
	return core.View{Style: core.Style{Gap: 8, Padding: core.All(12), Background: cardBG,
		BorderWidth: 1, BorderColor: cardLine, CornerRadius: 10}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
			core.Text{Content: "DURATION // 30D", Style: core.Style{Color: mutedInk, FontSize: 9, FontFamily: ui.Mono}},
			core.Text{Content: "MEDIAN · DOT HEIGHT", Style: core.Style{Color: mutedInk, FontSize: 9, FontFamily: ui.Mono}},
		}},
		dotMatrix,
		core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
			core.Text{ContentFunc: func() string {
				days := workflow().DurationTrend
				if len(days) == 0 {
					return ""
				}
				return formatDay(days[0].Date)
			}, Style: core.Style{Color: mutedInk, FontSize: 9}},
			core.Text{ContentFunc: func() string {
				days := workflow().DurationTrend
				if len(days) == 0 {
					return ""
				}
				return formatDay(days[len(days)-1].Date)
			}, Style: core.Style{Color: mutedInk, FontSize: 9}},
		}},
		core.Text{Content: "COMPONENTS // MEDIAN JOB", Style: core.Style{Color: mutedInk, FontSize: 10}},
		components,
		core.Text{Content: "LATEST RUN // JOBS", Style: core.Style{Color: mutedInk, FontSize: 10}},
		jobs,
	}}
}

func dayDotMatrix(days func() []DurationDay, reveal *core.Signal[int]) core.Node {
	const levels = 8
	columns := core.Each(days, func(day DurationDay) string { return day.Date },
		func(cx *core.Scope, day func() DurationDay, index func() int) core.Node {
			dots := make([]core.Node, levels)
			for slot := 0; slot < levels; slot++ {
				slot := slot
				dots[slot] = core.View{StyleFunc: func() core.Style {
					d := day()
					value := 0
					if d.P50Seconds != nil {
						max := maxDuration(days())
						if max > 0 {
							value = dotLevel(float64(*d.P50Seconds), float64(max), levels)
						}
					}
					alpha := float32(0.02)
					if index() <= reveal.Get() {
						alpha = 0.10
						if levels-slot <= value {
							alpha = 0.88
						}
					}
					return core.Style{Width: core.Pt(6), Height: core.Pt(6), CornerRadius: 3,
						Background: core.RGBA(0xffffff, alpha),
						Transition: core.Transition{Duration: 250 * time.Millisecond, Easing: core.EaseOut,
							Properties: core.TransitionBackground}}
				}}
			}
			return core.View{Label: durationLabel(day()), Style: core.Style{Direction: core.Column, Gap: 2,
				FlexGrow: 1, MinWidth: core.Pt(6), AlignItems: core.AlignCenter, Padding: core.Symmetric(2, 0)},
				Children: dots}
		})
	return core.View{Style: core.Style{Direction: core.Row, Gap: 2, Height: core.Pt(64), Width: core.Pct(100), AlignItems: core.AlignEnd},
		Children: []core.Node{columns}}
}

func durationLabel(day DurationDay) string {
	if day.Runs == 0 {
		return formatDay(day.Date) + ": no runs"
	}
	return formatDay(day.Date) + ": median " + formatDuration(day.P50Seconds) +
		", average " + formatDuration(day.AverageSeconds) + ", max " + formatDuration(day.MaxSeconds)
}

func maxDuration(days []DurationDay) int64 {
	max := int64(0)
	for _, day := range days {
		if day.P50Seconds != nil && *day.P50Seconds > max {
			max = *day.P50Seconds
		}
	}
	return max
}

func componentWidth(component JobComponent, components []JobComponent) float32 {
	max := int64(1)
	for _, other := range components {
		if other.P50Seconds != nil && *other.P50Seconds > max {
			max = *other.P50Seconds
		}
	}
	median := int64(1)
	if component.P50Seconds != nil {
		median = *component.P50Seconds
	}
	return float32(median) / float32(max) * 100
}

func durationDelta(run RunInfo, runs []RunInfo) (string, core.Color) {
	if run.DurationSec <= 0 {
		return "", mutedInk
	}
	var previous *RunInfo
	for i := range runs {
		candidate := runs[i]
		if candidate.Project != run.Project || candidate.Workflow != run.Workflow {
			continue
		}
		if candidate.RunID == run.RunID || !candidate.CreatedAt.Before(run.CreatedAt) || candidate.DurationSec <= 0 {
			continue
		}
		previous = &candidate
		break
	}
	if previous == nil {
		return "", mutedInk
	}
	delta := run.DurationSec - previous.DurationSec
	if delta == 0 {
		return "same as previous", mutedInk
	}
	amount := delta
	if amount < 0 {
		amount = -amount
	}
	if delta > 0 {
		return "▲ " + formatDuration(&amount) + " slower", orange
	}
	return "▼ " + formatDuration(&amount) + " faster", green
}

func jobDurationLabel(job JobInfo) string {
	if job.DurationSec > 0 {
		seconds := job.DurationSec
		return formatDuration(&seconds)
	}
	return conclusionLabel(job.Conclusion)
}

func projectStats(item func() ProjectInfo) core.Node {
	stat := func(label string, value func() string) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(150), MinWidth: core.Pt(120), Gap: 2},
			Children: []core.Node{
				core.Text{Content: label, Style: core.Style{Color: mutedInk, FontSize: 10}},
				core.Text{ContentFunc: value, Style: core.Style{Color: ink, FontSize: 17, FontWeight: core.FontWeightSemibold}},
			}}
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 12}, Children: []core.Node{
		stat("Success", func() string { return formatRate(item().Stats.SuccessRate) }),
		stat("Runs", func() string { return formatCount(item().Stats.Total) }),
		stat("Avg duration", func() string { return formatDuration(item().Stats.AverageSeconds) }),
		stat("P95 duration", func() string { return formatDuration(item().Stats.P95Seconds) }),
	}}
}

func projectBars(item func() ProjectInfo) core.Node {
	bars := core.Each(func() []DayBucket { return item().Daily },
		func(day DayBucket) string { return day.Date },
		func(cx *core.Scope, day func() DayBucket, _ func() int) core.Node {
			return core.View{Role: core.RoleImage, Label: barLabel(day()),
				StyleFunc: func() core.Style {
					d := day()
					return core.Style{Width: core.Pt(6), FlexGrow: 1, MinWidth: core.Pt(2), Height: core.Pt(24),
						CornerRadius: 4, Background: barColor(dailyTone(d.SuccessRate, d.Total))}
				}}
		})
	return core.View{Style: core.Style{Direction: core.Row, Gap: 2, Height: core.Pt(24), AlignItems: core.AlignStretch},
		Children: []core.Node{bars}}
}

func projectAxis(item func() ProjectInfo) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
		core.Text{ContentFunc: func() string {
			days := item().Daily
			if len(days) == 0 {
				return ""
			}
			return formatDay(days[0].Date)
		}, Style: core.Style{Color: mutedInk, FontSize: 10}},
		core.Text{ContentFunc: func() string {
			days := item().Daily
			if len(days) == 0 {
				return ""
			}
			return formatDay(days[len(days)-1].Date)
		}, Style: core.Style{Color: mutedInk, FontSize: 10}},
	}}
}

func dailyTable(item func() ProjectInfo) core.Node {
	columns := []column{
		{title: "Day", grow: 1},
		{title: "Runs", grow: 0.8, right: true},
		{title: "Passed", grow: 0.8, right: true},
		{title: "Failed", grow: 0.8, right: true},
		{title: "Pass rate", grow: 1, right: true},
	}
	rows := core.Each(func() []DayBucket { return item().Daily },
		func(day DayBucket) string { return day.Date },
		func(cx *core.Scope, day func() DayBucket, _ func() int) core.Node {
			return dataRow([]core.Node{
				cell(columns[0], func() string { return formatDay(day().Date) }, true),
				cell(columns[1], func() string { return strconv.Itoa(day().Total) }, false),
				cell(columns[2], func() string { return strconv.Itoa(day().Success) }, false),
				cell(columns[3], func() string { return strconv.Itoa(day().Failure) }, false),
				cell(columns[4], func() string { return formatRate(day().SuccessRate) }, false),
			})
		})
	return core.View{Children: []core.Node{headerRow(columns), rows}}
}

func syncsSection(cx *core.Scope, state *core.Signal[viewState]) core.Node {
	columns := []column{
		{title: "When", grow: 1.2},
		{title: "Target", grow: 1.7},
		{title: "Workflow", grow: 1.2},
		{title: "Kind", grow: 0.8},
		{title: "Status", grow: 1.0},
		{title: "Pages", grow: 0.6, right: true},
		{title: "Requests", grow: 0.7, right: true},
		{title: "Seen", grow: 0.7, right: true},
		{title: "New", grow: 0.6, right: true},
		{title: "Duration", grow: 0.7, right: true},
		{title: "Error", grow: 1.4},
	}
	syncs := func() []SyncRow {
		current := state.Get()
		if current.snapshot == nil {
			return nil
		}
		return current.snapshot.Syncs
	}
	rows := core.Each(syncs, func(sync SyncRow) int64 { return sync.ID },
		func(cx *core.Scope, item func() SyncRow, _ func() int) core.Node {
			target := item().Project
			if target == "" {
				target = "org discovery"
			}
			kind := "Runs"
			if item().Kind == "discovery" {
				kind = "Discovery"
			} else if item().Kind == "workflows" {
				kind = "Workflows"
			} else if item().Kind == "workflow" {
				kind = "Workflow"
			}
			return dataRow([]core.Node{
				cell(columns[0], func() string { return formatTimestamp(item().At) }, true),
				cell(columns[1], func() string { return target }, false),
				cell(columns[2], func() string { return item().Workflow }, true),
				cell(columns[3], func() string { return kind }, true),
				statusCell(columns[4], func() string { return item().Status }),
				cell(columns[5], func() string { return strconv.Itoa(item().Pages) }, false),
				cell(columns[6], func() string { return strconv.Itoa(item().Requests) }, false),
				cell(columns[7], func() string { return strconv.Itoa(item().RunsSeen) }, false),
				cell(columns[8], func() string { return strconv.Itoa(item().RunsInserted) }, false),
				cell(columns[9], func() string {
					if item().DurationMS <= 0 {
						return "—"
					}
					return fmt.Sprintf("%d ms", item().DurationMS)
				}, true),
				cell(columns[10], func() string {
					if item().Error == "" {
						return "—"
					}
					return item().Error
				}, true),
			})
		})
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, JustifyContent: core.JustifySpaceBetween,
			AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
			core.Text{Content: "Ingestion health", Style: cardTitle()},
			core.Text{Content: "Pull attempts, page budget, and stored rows",
				Style: core.Style{Color: mutedInk, FontSize: 11}},
		}},
		core.View{Style: core.Style{Background: cardBG, BorderWidth: 1, BorderColor: cardLine,
			CornerRadius: 18, Padding: core.All(16)}, Children: []core.Node{
			tableScroll(360, 1080, headerRow(columns), rows),
		}},
	}}
}

type column struct {
	title string
	grow  float32
	right bool
}

func headerRow(columns []column) core.Node {
	cells := make([]core.Node, len(columns))
	for i, col := range columns {
		cells[i] = core.Text{Content: col.title, MaxLines: 1,
			Style: core.Style{Color: mutedInk, FontSize: 10, FlexGrow: col.grow, MinWidth: core.Pt(0),
				FontWeight: core.FontWeightMedium, TextAlign: alignOf(col.right)}}
	}
	return core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(6, 0),
		Borders: core.Edges{Bottom: 1}, BorderColor: cardLine}, Children: cells}
}

func dataRow(cells []core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(7, 0),
		Borders: core.Edges{Bottom: 1}, BorderColor: cardLine}, Children: cells}
}

func cell(col column, value func() string, muted bool) core.Node {
	color := ink
	if muted {
		color = mutedInk
	}
	return core.Text{ContentFunc: value, MaxLines: 1,
		Style: core.Style{Color: color, FontSize: 12, FlexGrow: col.grow, MinWidth: core.Pt(0),
			TextAlign: alignOf(col.right)}}
}

func statusCell(col column, status func() string) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6,
		FlexGrow: col.grow, MinWidth: core.Pt(0)}, Children: []core.Node{
		core.View{StyleFunc: func() core.Style {
			return core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4,
				Background: toneColor(syncTone(status()))}
		}},
		core.Text{ContentFunc: func() string { return syncLabel(status()) }, MaxLines: 1,
			Style: core.Style{Color: ink, FontSize: 12}},
	}}
}

func tableScroll(height, minWidth core.Points, header, rows core.Node) core.Node {
	return ui.ScrollView{Horizontal: true, Style: core.Style{Height: core.Pt(height)},
		EdgeColor: func() core.Color { return cardBG },
		Children: []core.Node{
			core.View{Style: core.Style{MinWidth: core.Pt(minWidth)}, Children: []core.Node{header, rows}},
		}}
}

func waiting(cx *core.Scope, state *core.Signal[viewState], load func()) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		current := state.Get()
		if current.err == "" {
			return core.View{Style: core.Style{AlignItems: core.AlignCenter, Padding: core.All(60), Gap: 8}, Children: []core.Node{
				core.Text{Content: "Loading CI status…", Style: core.Style{Color: mutedInk, FontSize: 14}},
			}}
		}
		return core.View{Style: darkCard(), Children: []core.Node{
			core.Text{Content: "Unable to load CI status", TestID: "error-title",
				Style: core.Style{Color: ink, FontSize: 18, FontWeight: core.FontWeightSemibold}},
			core.Text{Content: current.err, TestID: "error", Style: core.Style{Color: mutedInk, FontSize: 12}},
			ui.Button{Text: "Retry", OnPress: load, Variant: ui.ButtonSecondary, Style: core.Style{AlignSelf: core.AlignStart}},
		}}
	})
}

func refreshAlert(state *core.Signal[viewState], load func()) core.Node {
	return core.View{Style: core.Style{Background: cardBG, BorderWidth: 1, BorderColor: orange,
		CornerRadius: 14, Padding: core.All(16), Gap: 8}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(10), Height: core.Pt(10), CornerRadius: 5, Background: orange}},
			core.Text{Content: "Refresh failed", TestID: "refresh-error-title",
				Style: core.Style{Color: ink, FontSize: 14, FontWeight: core.FontWeightSemibold}},
		}},
		core.Text{TestID: "refresh-error", ContentFunc: func() string { return state.Get().err },
			Style: core.Style{Color: mutedInk, FontSize: 12}},
		core.Text{Content: "Showing the last successful data.", Style: core.Style{Color: mutedInk, FontSize: 10}},
		ui.Button{Text: "Retry", OnPress: load, Variant: ui.ButtonSecondary, Style: core.Style{AlignSelf: core.AlignStart}},
	}}
}

func darkCard() core.Style {
	return core.Style{Background: cardBG, BorderWidth: 1, BorderColor: cardLine, Padding: core.All(18), CornerRadius: 18, Gap: 12}
}

func cardTitle() core.Style {
	return core.Style{Color: ink, FontSize: 18, FontWeight: core.FontWeightSemibold}
}

func mutedText() core.Style {
	return core.Style{Color: mutedInk, FontSize: 12}
}

func toneColor(t tone) core.Color {
	switch t {
	case toneGood:
		return green
	case toneWarning:
		return yellow
	case toneCritical:
		return orange
	case toneNeutral:
		return mutedInk
	default:
		return core.RGB(0x2a2334)
	}
}

func barColor(t tone) core.Color {
	return toneColor(t)
}

func overallTone(overall string) tone {
	switch overall {
	case "operational":
		return toneGood
	case "degraded":
		return toneWarning
	case "outage":
		return toneCritical
	default:
		return toneNeutral
	}
}

func overallTitle(overall string) string {
	switch overall {
	case "operational":
		return "All Systems Operational"
	case "degraded":
		return "Partial Degradation"
	case "outage":
		return "Major Outage"
	default:
		return "Awaiting Data"
	}
}

func windowLabel(days int) string {
	switch days {
	case 1:
		return "24h"
	case 7:
		return "7d"
	default:
		return "30d"
	}
}

func branchLabel(run RunInfo) string {
	if run.Branch != "" {
		return run.Branch
	}
	if run.SHA != "" {
		return shortSHA(run.SHA)
	}
	return "unknown branch"
}

func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func runDuration(run RunInfo) *int64 {
	seconds := run.DurationSec
	return &seconds
}

func alignOf(right bool) core.TextAlign {
	if right {
		return core.TextAlignEnd
	}
	return core.TextAlignStart
}

func codeFont() string {
	return ui.Mono
}

func barLabel(day DayBucket) string {
	if day.Total == 0 {
		return formatDay(day.Date) + ": no runs"
	}
	return fmt.Sprintf("%s: %d runs, %d passed, %d failed", formatDay(day.Date), day.Total, day.Success, day.Failure)
}
