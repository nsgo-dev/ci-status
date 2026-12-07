package main

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const refreshInterval = 30 * time.Second

var (
	statusGood     = core.RGB(0x0aac23)
	statusWarning  = core.RGB(0xfbb315)
	statusCritical = core.RGB(0xdc3c3d)
)

type viewState struct {
	snapshot *Snapshot
	err      string
	loading  bool
}

func main() {
	nsgo.Run(func(cx *core.Scope) core.Node {
		return Root(cx, NewHTTPClient(apiBaseURL()))
	}, nsgo.WindowSize(1080, 900))
}

// Root builds the page once and keeps its bindings on state and API data.
func Root(cx *core.Scope, source Source) core.Node {
	colors := ui.ColorsOf(cx)
	state := core.NewSignal(cx, viewState{loading: true})

	var load func()
	load = func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			snapshot, err := source.Load(ctx)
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

	return core.View{
		Style: core.Style{Width: core.Pct(100), Height: core.Pct(100),
			Background: colors.Background(), Color: colors.Text()},
		Children: []core.Node{
			ui.ScrollView{
				Style:        core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
				ContentStyle: core.Style{Width: core.Pct(100)},
				Children: []core.Node{
					core.View{
						Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(1080), AlignSelf: core.AlignCenter,
							Padding: core.Symmetric(28, 20), Gap: 20},
						Children: []core.Node{
							pageHeader(colors, state),
							core.Show{
								When: func() bool { return state.Get().snapshot != nil },
								Then: func(cx *core.Scope) core.Node { return pageBody(cx, colors, state, load) },
								Else: func(cx *core.Scope) core.Node { return waiting(cx, colors, state, load) },
							},
							pageFooter(colors),
						},
					},
				},
			},
		},
	}
}

func pageHeader(colors ui.Colors, state *core.Signal[viewState]) core.Node {
	return core.View{
		Style: core.Style{Direction: core.Row, Wrap: core.Wrap, JustifyContent: core.JustifySpaceBetween,
			AlignItems: core.AlignEnd, Gap: 12},
		Children: []core.Node{
			core.View{Style: core.Style{Gap: 2, MinWidth: core.Pt(0)}, Children: []core.Node{
				core.Text{Content: "CI Status", Role: core.RoleHeader, AccessibilityLevel: func() int { return 1 },
					Style: core.Style{FontSize: 28, FontWeight: core.FontWeightSemibold}},
				core.Text{Content: "GitHub Actions health for the tracked organization",
					Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)},
			}},
			core.Text{TestID: "updated",
				ContentFunc: func() string {
					current := state.Get()
					if current.snapshot == nil {
						return ""
					}
					return "Updated " + relativeTime(current.snapshot.FetchedAt, time.Now()) + " · auto refresh 30s"
				},
				Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		},
	}
}

func pageBody(cx *core.Scope, colors ui.Colors, state *core.Signal[viewState], load func()) core.Node {
	return core.View{Style: core.Style{Width: core.Pct(100), Gap: 20}, Children: []core.Node{
		core.Show{When: func() bool { return state.Get().err != "" },
			Then: func(cx *core.Scope) core.Node { return refreshAlert(colors, state, load) }},
		core.Dynamic(func(cx *core.Scope) core.Node {
			current := state.Get()
			if current.snapshot == nil {
				return core.View{}
			}
			return banner(colors, current.snapshot.Status)
		}),
		core.Dynamic(func(cx *core.Scope) core.Node {
			current := state.Get()
			if current.snapshot == nil {
				return core.View{}
			}
			return tiles(colors, current.snapshot.Status)
		}),
		projectsSection(cx, colors, state),
		runsSection(cx, colors, state),
		syncsSection(cx, colors, state),
	}}
}

func waiting(cx *core.Scope, colors ui.Colors, state *core.Signal[viewState], load func()) core.Node {
	return core.Dynamic(func(cx *core.Scope) core.Node {
		current := state.Get()
		if current.err == "" {
			return core.View{Style: core.Style{AlignItems: core.AlignCenter, Padding: core.All(48), Gap: 8}, Children: []core.Node{
				core.Text{Content: "Loading CI status…", Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)},
			}}
		}
		return core.View{Style: cardStyle(colors), Children: []core.Node{
			core.Text{Content: "Unable to load CI status", TestID: "error-title",
				Style: core.Style{FontSize: 18, FontWeight: core.FontWeightSemibold}},
			core.Text{Content: current.err, TestID: "error", Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)},
			ui.Button{Text: "Retry", OnPress: load, Variant: ui.ButtonSecondary, Style: core.Style{AlignSelf: core.AlignStart}},
		}}
	})
}

func refreshAlert(colors ui.Colors, state *core.Signal[viewState], load func()) core.Node {
	return core.View{Style: cardStyle(colors), Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(10), Height: core.Pt(10), CornerRadius: 5, Background: statusWarning}},
			core.Text{Content: "Refresh failed", TestID: "refresh-error-title", Style: ui.TypeTitle},
		}},
		core.Text{TestID: "refresh-error", ContentFunc: func() string { return state.Get().err },
			Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)},
		core.Text{Content: "Showing the last successful data.", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		ui.Button{Text: "Retry", OnPress: load, Variant: ui.ButtonSecondary, Style: core.Style{AlignSelf: core.AlignStart}},
	}}
}

func banner(colors ui.Colors, status StatusResponse) core.Node {
	title, description := overallCopy(status.Overall)
	tone := overallTone(status.Overall)
	return core.View{TestID: "banner", Style: cardStyle(colors), Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Wrap: core.Wrap, Gap: 14}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), CornerRadius: 6,
				Background: toneColor(colors, tone)}},
			core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(220), Gap: 2}, Children: []core.Node{
				core.Text{Content: title, TestID: "banner-title",
					Style: core.Style{FontSize: 22, FontWeight: core.FontWeightSemibold}},
				core.Text{Content: description, Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)},
			}},
			core.View{Style: core.Style{AlignItems: core.AlignEnd, Gap: 2}, Children: []core.Node{
				core.Text{Content: formatRate(status.Totals24h.SuccessRate),
					Style: core.Style{FontSize: 26, FontWeight: core.FontWeightSemibold}},
				core.Text{Content: fmt.Sprintf("success · %s runs · last 24h", formatCount(status.Totals24h.Total)),
					Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			}},
		}},
	}}
}

func tiles(colors ui.Colors, status StatusResponse) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 12}, Children: []core.Node{
		tile(colors, "Runs · 30d", formatCount(status.Totals30d.Total)),
		tile(colors, "Success · 30d", formatRate(status.Totals30d.SuccessRate)),
		tile(colors, "P50 duration · 30d", formatDuration(status.Totals30d.P50Seconds)),
		tile(colors, "P95 duration · 30d", formatDuration(status.Totals30d.P95Seconds)),
	}}
}

func tile(colors ui.Colors, label, value string) core.Node {
	return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(200), MinWidth: core.Pt(150),
		Padding: core.All(16), Background: colors.Surface(), BorderWidth: 1, BorderColor: colors.Border(),
		CornerRadius: 12, Gap: 4}, Children: []core.Node{
		core.Text{Content: label, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		core.Text{Content: value, Style: core.Style{FontSize: 26, FontWeight: core.FontWeightSemibold}},
	}}
}

func projectsSection(cx *core.Scope, colors ui.Colors, state *core.Signal[viewState]) core.Node {
	items := func() []ProjectInfo {
		current := state.Get()
		if current.snapshot == nil {
			return nil
		}
		return current.snapshot.Projects
	}
	rows := core.Each(items, func(project ProjectInfo) int64 { return project.ID },
		func(cx *core.Scope, item func() ProjectInfo, _ func() int) core.Node {
			return projectCard(cx, colors, item)
		})
	empty := core.Show{When: func() bool { return len(items()) == 0 },
		Then: func(cx *core.Scope) core.Node {
			return core.Text{Content: "No projects discovered yet.", Style: ui.TypeBody, StyleFunc: ui.Colored(colors.Muted)}
		}}
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, JustifyContent: core.JustifySpaceBetween,
			AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
			core.Text{Content: "Projects", Style: core.Style{FontSize: 18, FontWeight: core.FontWeightSemibold}},
			legend(colors),
		}},
		empty,
		rows,
	}}
}

func legend(colors ui.Colors) core.Node {
	item := func(label string, tone tone) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(10), Height: core.Pt(10), CornerRadius: 3,
				Background: toneColor(colors, tone)}},
			core.Text{Content: label, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		}}
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 14,
		FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}, Children: []core.Node{
		item("Good", toneGood), item("Degraded", toneWarning), item("Failed", toneCritical), item("No data", toneNone),
	}}
}

func projectCard(cx *core.Scope, colors ui.Colors, item func() ProjectInfo) core.Node {
	id := item().ID
	open := core.NewSignal(cx, false)
	return core.View{TestID: fmt.Sprintf("project-%d", id), Style: cardStyle(colors), Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 12,
			JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignStart}, Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1), MinWidth: core.Pt(0), Gap: 3}, Children: []core.Node{
				ui.Link{Text: item().FullName, Href: "https://github.com/" + item().FullName,
					TestID: fmt.Sprintf("project-name-%d", id),
					Style: core.Style{FontSize: 16, FontWeight: core.FontWeightSemibold,
						FlexShrink: core.Shrink(1), MinWidth: core.Pt(0)}},
				core.Text{TestID: fmt.Sprintf("project-meta-%d", id),
					ContentFunc: func() string {
						project := item()
						meta := ""
						if project.Archived {
							meta += "Archived · "
						}
						if !project.Enabled {
							meta += "Disabled · "
						}
						if project.LastRun != nil {
							meta += "last run " + relativeTime(project.LastRun.CreatedAt, time.Now())
						} else {
							meta += "no runs yet"
						}
						return meta
					},
					Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			}},
			projectChip(colors, item, id),
		}},
		projectStats(colors, item),
		projectBars(colors, item),
		projectAxis(colors, item),
		ui.Collapsible{Open: open.Get, OnOpenChange: open.Set, Text: "Daily data",
			TestID: fmt.Sprintf("daily-%d", id), Style: core.Style{Padding: core.Edges{Top: 4}},
			Content: dailyTable(colors, item)},
	}}
}

func projectChip(colors ui.Colors, item func() ProjectInfo, id int64) core.Node {
	return core.View{TestID: fmt.Sprintf("project-state-%d", id), Style: core.Style{Direction: core.Row,
		AlignItems: core.AlignCenter, Gap: 7, Padding: core.Symmetric(4, 10), Background: colors.Inset(),
		CornerRadius: 999, BorderWidth: 1, BorderColor: colors.Border()}, Children: []core.Node{
		core.View{StyleFunc: func() core.Style {
			return core.Style{Width: core.Pt(9), Height: core.Pt(9), CornerRadius: 5,
				Background: toneColor(colors, projectTone(item().Stats24h))}
		}},
		core.Text{ContentFunc: func() string {
			project := item()
			if project.Stats24h.Total == 0 {
				if project.Stats30d.Total > 0 {
					return "No recent runs"
				}
				return "No data"
			}
			return toneLabel(projectTone(project.Stats24h))
		}, Style: ui.TypeCaption},
	}}
}

func projectStats(colors ui.Colors, item func() ProjectInfo) core.Node {
	stat := func(label string, value func() string) core.Node {
		return core.View{Style: core.Style{FlexGrow: 1, FlexBasis: core.Pt(150), MinWidth: core.Pt(120), Gap: 2},
			Children: []core.Node{
				core.Text{Content: label, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
				core.Text{ContentFunc: value, Style: core.Style{FontSize: 17, FontWeight: core.FontWeightSemibold}},
			}}
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, Gap: 12}, Children: []core.Node{
		stat("Success · 30d", func() string { return formatRate(item().Stats30d.SuccessRate) }),
		stat("Runs · 30d", func() string { return formatCount(item().Stats30d.Total) }),
		stat("P50 duration", func() string { return formatDuration(item().Stats30d.P50Seconds) }),
		stat("P95 duration", func() string { return formatDuration(item().Stats30d.P95Seconds) }),
	}}
}

func projectBars(colors ui.Colors, item func() ProjectInfo) core.Node {
	bars := core.Each(func() []DayBucket { return item().Daily },
		func(day DayBucket) string { return day.Date },
		func(cx *core.Scope, day func() DayBucket, _ func() int) core.Node {
			return core.View{Role: core.RoleImage, Label: barLabel(day()),
				StyleFunc: func() core.Style {
					d := day()
					return core.Style{Width: core.Pt(6), FlexGrow: 1, MinWidth: core.Pt(2), Height: core.Pt(26),
						CornerRadius: 4, Background: toneColor(colors, dailyTone(d.SuccessRate, d.Total))}
				}}
		})
	return core.View{Style: core.Style{Direction: core.Row, Gap: 2, Height: core.Pt(26), AlignItems: core.AlignStretch},
		Children: []core.Node{bars}}
}

func projectAxis(colors ui.Colors, item func() ProjectInfo) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
		core.Text{ContentFunc: func() string {
			days := item().Daily
			if len(days) == 0 {
				return ""
			}
			return formatDay(days[0].Date)
		}, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		core.Text{ContentFunc: func() string {
			days := item().Daily
			if len(days) == 0 {
				return ""
			}
			return formatDay(days[len(days)-1].Date)
		}, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
	}}
}

func dailyTable(colors ui.Colors, item func() ProjectInfo) core.Node {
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
			return dataRow(colors, []core.Node{
				cell(colors, columns[0], func() string { return formatDay(day().Date) }, true),
				cell(colors, columns[1], func() string { return strconv.Itoa(day().Total) }, true),
				cell(colors, columns[2], func() string { return strconv.Itoa(day().Success) }, false),
				cell(colors, columns[3], func() string { return strconv.Itoa(day().Failure) }, false),
				cell(colors, columns[4], func() string { return formatRate(day().SuccessRate) }, false),
			})
		})
	return core.View{Children: []core.Node{headerRow(colors, columns), rows}}
}

func runsSection(cx *core.Scope, colors ui.Colors, state *core.Signal[viewState]) core.Node {
	columns := []column{
		{title: "When", grow: 1.0},
		{title: "Project", grow: 1.6},
		{title: "Workflow", grow: 1.7},
		{title: "Branch", grow: 1.2},
		{title: "Result", grow: 1.0},
		{title: "Duration", grow: 0.7, right: true},
	}
	runs := func() []RunInfo {
		current := state.Get()
		if current.snapshot == nil {
			return nil
		}
		return current.snapshot.Runs
	}
	rows := core.Each(runs, func(run RunInfo) string { return run.Project + "/" + strconv.FormatInt(run.RunID, 10) },
		func(cx *core.Scope, item func() RunInfo, _ func() int) core.Node {
			workflow := item().Workflow
			if workflow == "" {
				workflow = "(unnamed workflow)"
			}
			return dataRow(colors, []core.Node{
				cell(colors, columns[0], func() string { return relativeTime(item().CreatedAt, time.Now()) }, true),
				cell(colors, columns[1], func() string { return item().Project }, false),
				ui.Link{Text: workflow, Href: item().HTMLURL,
					Style: core.Style{FlexGrow: columns[2].grow, MinWidth: core.Pt(0)}},
				codeCell(colors, columns[3], func() string { return item().Branch }),
				resultCell(colors, columns[4], func() string { return item().Conclusion }),
				cell(colors, columns[5], func() string {
					duration := item().DurationSec
					return formatDuration(&duration)
				}, false),
			})
		})
	return section(colors, "Recent runs", "Latest 20 runs across all projects",
		tableScroll(colors, 720, 860, headerRow(colors, columns), rows))
}

func syncsSection(cx *core.Scope, colors ui.Colors, state *core.Signal[viewState]) core.Node {
	columns := []column{
		{title: "When", grow: 1.2},
		{title: "Target", grow: 1.8},
		{title: "Kind", grow: 0.8},
		{title: "Status", grow: 1.0},
		{title: "Pages", grow: 0.6, right: true},
		{title: "Requests", grow: 0.7, right: true},
		{title: "Seen", grow: 0.7, right: true},
		{title: "New", grow: 0.6, right: true},
		{title: "Updated", grow: 0.7, right: true},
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
			}
			return dataRow(colors, []core.Node{
				cell(colors, columns[0], func() string { return formatTimestamp(item().At) }, true),
				cell(colors, columns[1], func() string { return target }, false),
				cell(colors, columns[2], func() string { return kind }, false),
				statusCell(colors, columns[3], func() string { return item().Status }),
				cell(colors, columns[4], func() string { return strconv.Itoa(item().Pages) }, false),
				cell(colors, columns[5], func() string { return strconv.Itoa(item().Requests) }, false),
				cell(colors, columns[6], func() string { return strconv.Itoa(item().RunsSeen) }, false),
				cell(colors, columns[7], func() string { return strconv.Itoa(item().RunsInserted) }, false),
				cell(colors, columns[8], func() string { return strconv.Itoa(item().RunsUpdated) }, false),
				cell(colors, columns[9], func() string {
					if item().DurationMS <= 0 {
						return "—"
					}
					return fmt.Sprintf("%d ms", item().DurationMS)
				}, false),
				cell(colors, columns[10], func() string {
					if item().Error == "" {
						return "—"
					}
					return item().Error
				}, true),
			})
		})
	return section(colors, "Ingestion health", "Pull attempts, page budget, and stored rows",
		tableScroll(colors, 380, 1040, headerRow(colors, columns), rows))
}

func section(colors ui.Colors, title, subtitle string, content core.Node) core.Node {
	return core.View{Style: core.Style{Gap: 12}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, JustifyContent: core.JustifySpaceBetween,
			AlignItems: core.AlignCenter, Gap: 12}, Children: []core.Node{
			core.Text{Content: title, Style: core.Style{FontSize: 18, FontWeight: core.FontWeightSemibold}},
			core.Text{Content: subtitle, Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		}},
		core.View{Style: cardStyle(colors), Children: []core.Node{content}},
	}}
}

type column struct {
	title string
	grow  float32
	right bool
}

func headerRow(colors ui.Colors, columns []column) core.Node {
	cells := make([]core.Node, len(columns))
	for i, col := range columns {
		cells[i] = core.Text{Content: col.title, MaxLines: 1,
			Style: ui.TypeCaption.Merge(core.Style{FlexGrow: col.grow, MinWidth: core.Pt(0),
				FontWeight: core.FontWeightMedium, TextAlign: alignOf(col.right)}),
			StyleFunc: ui.Colored(colors.Muted)}
	}
	return core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(6, 0),
		Borders: core.Edges{Bottom: 1}, BorderColor: colors.Line()}, Children: cells}
}

func dataRow(colors ui.Colors, cells []core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Gap: 8, Padding: core.Symmetric(7, 0),
		Borders: core.Edges{Bottom: 1}, BorderColor: colors.Line()}, Children: cells}
}

func cell(colors ui.Colors, col column, value func() string, muted bool) core.Node {
	color := colors.Text
	if muted {
		color = colors.Muted
	}
	return core.Text{ContentFunc: value, MaxLines: 1,
		Style:     ui.TypeBody.Merge(core.Style{FlexGrow: col.grow, MinWidth: core.Pt(0), TextAlign: alignOf(col.right)}),
		StyleFunc: ui.Colored(color)}
}

func codeCell(colors ui.Colors, col column, value func() string) core.Node {
	return core.Text{ContentFunc: value, MaxLines: 1,
		Style:     ui.TypeCode.Merge(core.Style{FlexGrow: col.grow, MinWidth: core.Pt(0), TextAlign: alignOf(col.right)}),
		StyleFunc: ui.Colored(colors.Muted)}
}

func resultCell(colors ui.Colors, col column, conclusion func() string) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6,
		FlexGrow: col.grow, MinWidth: core.Pt(0)}, Children: []core.Node{
		core.View{StyleFunc: func() core.Style {
			return core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4,
				Background: toneColor(colors, conclusionTone(conclusion()))}
		}},
		core.Text{ContentFunc: func() string { return conclusionLabel(conclusion()) }, MaxLines: 1, Style: ui.TypeBody},
	}}
}

func statusCell(colors ui.Colors, col column, status func() string) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6,
		FlexGrow: col.grow, MinWidth: core.Pt(0)}, Children: []core.Node{
		core.View{StyleFunc: func() core.Style {
			return core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4,
				Background: toneColor(colors, syncTone(status()))}
		}},
		core.Text{ContentFunc: func() string { return syncLabel(status()) }, MaxLines: 1, Style: ui.TypeBody},
	}}
}

func tableScroll(colors ui.Colors, height, minWidth core.Points, header, rows core.Node) core.Node {
	return ui.ScrollView{Horizontal: true, Style: core.Style{Height: core.Pt(height)},
		Children: []core.Node{
			core.View{Style: core.Style{MinWidth: core.Pt(minWidth)}, Children: []core.Node{header, rows}},
		}}
}

func pageFooter(colors ui.Colors) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, JustifyContent: core.JustifySpaceBetween,
		Gap: 16, Padding: core.Edges{Top: 16}, Borders: core.Edges{Top: 1}, BorderColor: colors.Border()},
		Children: []core.Node{
			core.Text{Content: "Source: GitHub Actions REST API · public repositories only",
				Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
			core.Text{Content: "All times UTC", Style: ui.TypeCaption, StyleFunc: ui.Colored(colors.Muted)},
		}}
}

func cardStyle(colors ui.Colors) core.Style {
	return core.Style{Background: colors.Surface(), Color: colors.Text(), Padding: core.All(18), Gap: 12,
		BorderWidth: 1, BorderColor: colors.Border(), CornerRadius: 12}
}

func toneColor(colors ui.Colors, t tone) core.Color {
	switch t {
	case toneGood:
		return statusGood
	case toneWarning:
		return statusWarning
	case toneCritical:
		return statusCritical
	case toneNeutral:
		return colors.Muted()
	default:
		return colors.Inset()
	}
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

func overallCopy(overall string) (string, string) {
	switch overall {
	case "operational":
		return "All systems operational", "CI runs are completing normally."
	case "degraded":
		return "Partial degradation", "Some CI runs are failing across projects."
	case "outage":
		return "Major outage", "CI is failing across most projects."
	default:
		return "Awaiting data", "No completed runs have been ingested yet."
	}
}

func alignOf(right bool) core.TextAlign {
	if right {
		return core.TextAlignEnd
	}
	return core.TextAlignStart
}

func barLabel(day DayBucket) string {
	if day.Total == 0 {
		return formatDay(day.Date) + ": no runs"
	}
	return fmt.Sprintf("%s: %d runs, %d passed, %d failed", formatDay(day.Date), day.Total, day.Success, day.Failure)
}
