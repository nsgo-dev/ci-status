package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	uikit "github.com/nsgo-dev/nsgo/ui"
)

var (
	gBg      = core.RGB(0x0D1117)
	gSurface = core.RGB(0x161B22)
	gPanel   = core.RGBA(0x0D1117, 0.94)
	gBorder  = core.RGB(0x30363D)
	gLine    = core.RGB(0x21262D)
	gTrack   = core.RGB(0x21262D)
	gInk     = core.RGB(0xE6EDF3)
	gMuted   = core.RGB(0x9198A1)
	gFaint   = core.RGB(0x6E7681)
	gDim     = core.RGB(0x484F58)
	gGreen   = core.RGB(0x3FB950)
	gGreenD  = core.RGB(0x238636)
	gGreenDD = core.RGB(0x0E4429)
	gYellow  = core.RGB(0xE3B341)
	gAmber   = core.RGB(0xD29922)
	gRed     = core.RGB(0xF85149)
	gRedSoft = core.RGB(0xFF7B72)
	gBlue    = core.RGB(0x4493F8)
	gPurple  = core.RGB(0xAB7DF8)
	gGame    = "Rubik, Noto Sans SC, -apple-system, BlinkMacSystemFont, sans-serif"
	gMono    = "SFMono-Regular, Menlo, Consolas, monospace"
)

type gameUI struct {
	cx       *core.Scope
	state    *core.Signal[viewState]
	selected *core.Signal[string]
	left     *core.Signal[bool]
	right    *core.Signal[bool]
	bottom   *core.Signal[bool]
	hud      *core.Signal[bool]
	anim     *core.Signal[int]
	clock    *core.Signal[int]
}

// GameRoot builds the single-screen construction game over the live CI data.
func GameRoot(cx *core.Scope, source Source) core.Node {
	cx.SetTheme(gameTheme())
	cx.SetSubtreeAppearance(core.AppearanceDark)
	ui := &gameUI{
		cx:       cx,
		state:    core.NewSignal(cx, viewState{}),
		selected: core.NewSignal(cx, ""),
		left:     core.NewSignal(cx, true),
		right:    core.NewSignal(cx, true),
		bottom:   core.NewSignal(cx, true),
		hud:      core.NewSignal(cx, true),
		anim:     core.NewSignal(cx, 0),
		clock:    core.NewSignal(cx, 0),
	}

	var load func()
	load = func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			snapshot, err := source.Load(ctx)
			cx.Post(func() {
				current := ui.state.Get()
				if err != nil {
					current.err = err.Error()
				} else {
					current.snapshot = &snapshot
					current.err = ""
				}
				ui.state.Set(current)
				cx.AfterFunc(30*time.Second, load)
			})
		}()
	}
	cx.AfterFunc(time.Millisecond, load)

	var tick func()
	tick = func() {
		ui.anim.Set(ui.anim.Get() + 1)
		delay := 2200 * time.Millisecond
		if ui.Reduce() {
			delay = 5 * time.Second
		}
		cx.AfterFunc(delay, tick)
	}
	cx.AfterFunc(2200*time.Millisecond, tick)
	cx.AfterFunc(time.Second, func() { ui.clock.Set(ui.clock.Get() + 1) })

	return core.Dynamic(func(cx *core.Scope) core.Node {
		width := cx.Env().Window().Width
		return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100),
			Background: gBg, Color: gInk, Position: core.Relative, Overflow: core.Hidden},
			Children: []core.Node{
				cityCanvas(ui),
				core.Show{When: func() bool { return ui.hud.Get() }, Then: func(cx *core.Scope) core.Node {
					return gameHUD(cx, ui, width)
				}, Else: func(cx *core.Scope) core.Node {
					return hiddenHUD(ui)
				}},
				loadNotice(ui),
			}}
	})
}

// Reduce reports the platform's reduced-motion setting.
func (u *gameUI) Reduce() bool { return uikit.ReduceMotion(u.cx) }

func gameHUD(cx *core.Scope, ui *gameUI, width core.Points) core.Node {
	wide := width >= 1180
	children := []core.Node{
		gameTop(cx, ui, width),
		gameMid(cx, ui, width),
	}
	children = append(children, core.Show{
		When: func() bool { return wide && ui.bottom.Get() },
		Then: func(cx *core.Scope) core.Node { return gameBottom(ui) },
		Else: func(cx *core.Scope) core.Node {
			if !wide {
				return core.View{}
			}
			return collapsedBottom(ui)
		},
	})
	return core.View{Style: core.Style{Width: core.Pct(100), Height: core.Pct(100),
		Direction: core.Column, Gap: 12, Padding: core.Edges{Top: 16, Right: 20, Bottom: 18, Left: 20},
		PointerEvents: core.PointerEventsNone}, Children: children}
}

func loadNotice(ui *gameUI) core.Node {
	state := ui.state.Get()
	if state.snapshot != nil && state.err == "" {
		return core.View{}
	}
	message := "正在读取 CI 数据…"
	color := gMuted
	if state.err != "" {
		message = "无法读取观测数据：" + state.err
		color = gRedSoft
	}
	return core.View{Style: core.Style{Position: core.Absolute, Top: core.Pct(44), Right: core.Pt(0), Left: core.Pt(0),
		AlignItems: core.AlignCenter, PointerEvents: core.PointerEventsNone}, Children: []core.Node{
		core.View{Style: panelStyle(12).Merge(core.Style{Padding: core.Symmetric(10, 18), PointerEvents: core.PointerEventsAuto}), Children: []core.Node{
			core.Text{Content: message, Style: core.Style{Color: color, FontSize: 13}},
		}},
	}}
}

func hiddenHUD(ui *gameUI) core.Node {
	return core.View{Style: core.Style{Position: core.Absolute, Top: core.Pt(16), Right: core.Pt(20),
		Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, PointerEvents: core.PointerEventsNone},
		Children: []core.Node{
			core.Text{ContentFunc: func() string { return gameClockText(ui) },
				Style: core.Style{Color: core.RGBA(0x9198A1, 0.8), FontSize: 12, FontFamily: gGame}},
			ghostButton("show-hud", "显示界面", "👁", func() { ui.hud.Set(true) }, true),
		}}
}

func gameTop(cx *core.Scope, ui *gameUI, width core.Points) core.Node {
	game := gameData(ui)
	small := width < 1080
	left := orgCard(game, small)
	center := gameTitle(game, width)
	right := clockCard(cx, ui, game, width >= 900)
	if small {
		left = compactOrg(game)
	}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignStart, Gap: 12,
		Width: core.Pct(100), PointerEvents: core.PointerEventsNone},
		Children: []core.Node{left, center, right}}
}

func orgCard(game Game, small bool) core.Node {
	if game.Org == "" {
		game.Org = "ci"
		game.Initials = "CI"
	}
	if game.Level < 1 {
		game.Level = 1
	}
	xpPct := 0.0
	if game.Level >= 6 {
		xpPct = 1
	} else {
		xpPct = float64(game.XP-(game.Level-1)*144) / 144
		if xpPct < 0 {
			xpPct = 0
		}
		if xpPct > 1 {
			xpPct = 1
		}
	}
	avatar := core.View{Style: core.Style{Width: core.Pt(58), Height: core.Pt(58), CornerRadius: 16,
		Gradients:  []core.Gradient{core.LinearGradient(160, gGreenD, gGreenDD)},
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Position: core.Relative,
		BorderWidth: 1, BorderColor: core.RGBA(0xF0F6FC, 0.15)},
		Children: []core.Node{
			core.Text{Content: game.Initials, Style: core.Style{Color: gInk, FontSize: 22, FontWeight: core.FontWeightBold, FontFamily: gGame}},
			core.View{Style: core.Style{Position: core.Absolute, Right: core.Pt(-6), Bottom: core.Pt(-6),
				MinWidth: core.Pt(22), Height: core.Pt(22), Padding: core.Symmetric(0, 5), CornerRadius: 999,
				Background: gYellow, BorderWidth: 2, BorderColor: gBg, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
				Children: []core.Node{core.Text{Content: fmt.Sprint(game.Level), Style: core.Style{Color: gBg, FontSize: 11, FontWeight: core.FontWeightBold}}}},
		}}
	details := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, Gap: 10}, Children: []core.Node{
			core.Text{Content: game.Org, Style: core.Style{Color: gInk, FontSize: 20, FontWeight: core.FontWeightBold, FontFamily: gGame}},
			core.Text{Content: fmt.Sprintf("LV %d · %s", game.Level, rankName(game.Level)),
				Style: core.Style{Color: gYellow, FontSize: 12, FontWeight: core.FontWeightSemibold}},
		}},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, Height: core.Pt(8), CornerRadius: 999, Background: gTrack, Overflow: core.Hidden},
				Children: []core.Node{core.View{Style: core.Style{Height: core.Pct(100), Width: core.Pct(float32(xpPct * 100)),
					CornerRadius: 999, Gradients: []core.Gradient{core.LinearGradient(90, gGreenD, gGreen)}}}}},
			core.Text{Content: fmt.Sprintf("%d XP", game.XP), Style: core.Style{Color: gMuted, FontSize: 12}},
		}},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			pill(fmt.Sprintf("● %d", game.Coins), gYellow, core.RGBA(0xE3B341, 0.12)),
			pill(fmt.Sprintf("连击 ×%d", game.Combo), comboColor(game.Combo), comboBG(game.Combo)),
		}},
	}
	if small {
		details = details[:1]
	}
	return core.View{Style: panelStyle(14).Merge(core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 14,
		Padding: core.Edges{Top: 12, Right: 18, Bottom: 12, Left: 12}, PointerEvents: core.PointerEventsAuto}), Children: append([]core.Node{avatar},
		core.View{Style: core.Style{Direction: core.Column, Gap: 7, MinWidth: core.Pt(200)}, Children: details})}
}

func compactOrg(game Game) core.Node {
	return core.View{Style: panelStyle(14).Merge(core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
		Padding: core.Symmetric(10, 14), PointerEvents: core.PointerEventsAuto}),
		Children: []core.Node{
			core.Text{Content: game.Initials, Style: core.Style{Color: gGreen, FontSize: 16, FontWeight: core.FontWeightBold}},
			core.Text{Content: game.Org, Style: core.Style{Color: gInk, FontSize: 15, FontWeight: core.FontWeightBold}},
			pill(fmt.Sprintf("LV%d", game.Level), gYellow, core.RGBA(0xE3B341, 0.12)),
		}}
}

func gameTitle(game Game, width core.Points) core.Node {
	title := []core.Node{
		core.Text{Content: "CI 建造大作战", Style: core.Style{Color: gInk, FontSize: 30, FontWeight: core.FontWeightBold,
			LetterSpacing: 1.4, FontFamily: gGame}},
		core.Text{Content: "GitHub Actions · " + game.Org, Style: core.Style{Color: gMuted, FontSize: 12, LetterSpacing: 1}},
	}
	if game.Boss != nil {
		boss := game.Boss
		pct := boss.HP
		title = append(title, core.View{Style: core.Style{Width: core.Pct(100), MaxWidth: core.Pt(380),
			Padding: core.Edges{Top: 10, Right: 14, Bottom: 11, Left: 14}, CornerRadius: 14,
			Gradients:   []core.Gradient{core.LinearGradient(180, core.RGBA(0x400E0E, 0.95), core.RGBA(0x240A0A, 0.95))},
			BorderWidth: 1, BorderColor: core.RGBA(0xF85149, 0.7), Gap: 7, PointerEvents: core.PointerEventsAuto},
			Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter}, Children: []core.Node{
					core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
						pill("BOSS", gBg, gRed),
						core.Text{Content: boss.Name + " · " + boss.Repo, Style: core.Style{Color: gRedSoft, FontSize: 16, FontWeight: core.FontWeightBold}},
					}},
					core.Text{Content: fmt.Sprintf("HP %d", boss.HP), Style: core.Style{Color: gRedSoft, FontSize: 13, FontWeight: core.FontWeightBold}},
				}},
				bar(float32(pct)/100, 10, gRed, core.RGB(0x3D1D1D)),
				core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
					core.Text{Content: "盘踞在 " + boss.Workflow + " · main", Style: core.Style{Color: gRedSoft, FontSize: 12}},
					core.Text{Content: "修好它就能恢复绿色", Style: core.Style{Color: gRedSoft, FontSize: 12}},
				}},
			}})
	} else if game.PeaceSince != nil {
		title = append(title, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
			Padding: core.Symmetric(5, 14), CornerRadius: 999, Background: core.RGBA(0x0D1117, 0.85),
			BorderWidth: 1, BorderColor: core.RGBA(0x2EA043, 0.6), PointerEvents: core.PointerEventsAuto},
			Children: []core.Node{
				core.Text{Content: "✓", Style: core.Style{Color: gGreen, FontSize: 13, FontWeight: core.FontWeightBold}},
				core.Text{Content: "和平时期", Style: core.Style{Color: gGreen, FontSize: 13, FontWeight: core.FontWeightBold}},
				core.Text{Content: "所有仓库的 main 都是绿的 · 已持续 " + fmtSpan(time.Since(*game.PeaceSince)),
					Style: core.Style{Color: gGreen, FontSize: 13}},
			}})
	}
	gap := core.Points(10)
	if width < 1080 {
		gap = 6
	}
	return core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Column,
		AlignItems: core.AlignCenter, Gap: gap, TextAlign: core.TextAlignCenter}, Children: title}
}

func clockCard(cx *core.Scope, ui *gameUI, game Game, showLinks bool) core.Node {
	children := []core.Node{
		core.Text{ContentFunc: func() string { return gameClockText(ui) },
			Style: core.Style{Color: gInk, FontSize: 26, FontWeight: core.FontWeightMedium, FontVariant: core.FontTabularNums}},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 4, Background: gGreen}},
			core.Text{Content: "LIVE · 实时数据", Style: core.Style{Color: gMuted, FontSize: 12}},
		}},
	}
	if showLinks {
		children = append(children, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
			core.Text{Content: "在 GitHub 打开 " + game.Org, Style: core.Style{Color: gBlue, FontSize: 12},
				OnPress: func(core.PressEvent) {
					if game.Org != "" {
						cx.OpenURL("https://github.com/"+game.Org, nil)
					}
				}},
			ghostButton("hide-hud", "隐藏界面", "👁", func() { ui.hud.Set(false) }, false),
		}})
	}
	return core.View{Style: panelStyle(14).Merge(core.Style{Direction: core.Column, AlignItems: core.AlignEnd, Gap: 6,
		Padding: core.Edges{Top: 12, Right: 16, Bottom: 12, Left: 16}, PointerEvents: core.PointerEventsAuto}), Children: children}
}

func gameMid(cx *core.Scope, ui *gameUI, width core.Points) core.Node {
	children := []core.Node{
		core.Show{
			When: func() bool { return width >= 1080 && ui.left.Get() },
			Then: func(cx *core.Scope) core.Node { return repoPanel(ui) },
			Else: func(cx *core.Scope) core.Node {
				if width < 1080 {
					return core.View{}
				}
				return collapsedLeft(ui)
			},
		},
		coreCenter(cx, ui, width),
		core.Show{
			When: func() bool { return width >= 1240 && ui.right.Get() },
			Then: func(cx *core.Scope) core.Node { return eventPanel(ui) },
			Else: func(cx *core.Scope) core.Node {
				if width < 1240 {
					return core.View{}
				}
				return collapsedRight(ui)
			},
		},
	}
	return core.View{Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0), Direction: core.Row,
		AlignItems: core.AlignStretch, Gap: 14, PointerEvents: core.PointerEventsNone}, Children: children}
}

func repoPanel(ui *gameUI) core.Node {
	game := gameData(ui)
	rows := core.Each(func() []GameRepo { return gameData(ui).Repos }, func(repo GameRepo) string { return repo.ID },
		func(cx *core.Scope, repo func() GameRepo, index func() int) core.Node {
			return repoRow(ui, repo())
		})
	return core.View{Style: panelStyle(14).Merge(core.Style{FlexBasis: core.Pt(292), FlexShrink: core.Shrink(0), Width: core.Pt(292),
		MaxHeight: core.Pct(100), Direction: core.Column, Overflow: core.Hidden,
		PointerEvents: core.PointerEventsAuto}), Children: []core.Node{
		panelHeader("工地", fmt.Sprintf("%d", len(game.Repos)), "血条 = 最近 14 次",
			func() { ui.left.Set(false) }, "‹", "collapse-left"),
		uikit.ScrollView{Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)}, ContentStyle: core.Style{Width: core.Pct(100)}, Children: []core.Node{rows}},
		core.Text{Content: "点列表或场景里的工地看详情 · ×N = 连续成功",
			Style: core.Style{Color: gMuted, FontSize: 12, Padding: core.Symmetric(9, 14),
				BorderColors: core.EdgeColors{Top: gLine}, BorderWidth: 0, Background: core.Transparent}},
	}}
}

func repoRow(ui *gameUI, repo GameRepo) core.Node {
	status := statusOf(repo)
	color := statusColor(status)
	return core.View{TestID: "repo-" + repo.Name, Role: core.RoleButton, Label: repo.Name,
		OnPress: func(core.PressEvent) { ui.selected.Set(repo.ID) },
		StyleFunc: func() core.Style {
			selected := ui.selected.Get() == repo.ID
			s := core.Style{Direction: core.Row, Width: core.Pct(100), Padding: core.Edges{Top: 8, Right: 12, Bottom: 8, Left: 0},
				Borders: core.Edges{Bottom: 1}, BorderColor: gLine}
			if selected {
				s.Background = core.RGBA(0x161B22, 0.95)
				s.Borders.Left = 3
				s.BorderColors.Left = hexColor(repo.Accent)
			}
			return s
		},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Column, Gap: 5, FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 7}, Children: []core.Node{
					core.Text{Content: glyph(status), Style: core.Style{Color: color, FontSize: 13, FontWeight: core.FontWeightBold}},
					core.Text{Content: repo.Name, MaxLines: 1, Style: core.Style{Color: gInk, FontSize: 14, FontWeight: core.FontWeightSemibold, FlexShrink: core.Shrink(1)}},
					pill(fmt.Sprintf("LV%d", repo.Level), gYellow, core.RGBA(0xE3B341, 0.14)),
					core.Show{When: func() bool { return repo.Boss }, Then: func(cx *core.Scope) core.Node {
						return pill("BOSS", gRedSoft, core.RGBA(0xF85149, 0.16))
					}},
					core.View{Style: core.Style{FlexGrow: 1}},
					core.Text{Content: fmt.Sprintf("×%d", repo.Streak), Style: core.Style{Color: streakColor(repo.Streak), FontSize: 12, FontWeight: core.FontWeightSemibold}},
				}},
				healthBar(repo.History),
			}},
		}}
}

func healthBar(history []string) core.Node {
	segments := make([]core.Node, 0, 14)
	for i := 0; i < 14; i++ {
		c := gTrack
		if i < len(history) {
			switch history[i] {
			case "success":
				c = gGreen
			case "failure":
				c = gRed
			case "other":
				c = gDim
			}
		}
		if i >= len(history) {
			c = gBorder
		}
		segments = append(segments, core.View{Style: core.Style{FlexGrow: 1, Height: core.Pt(5), CornerRadius: 3, Background: c}})
	}
	return core.View{Style: core.Style{Direction: core.Row, Gap: 2, Width: core.Pct(100)}, Children: segments}
}

func panelHeader(title, count, note string, collapse func(), glyph, testID string) core.Node {
	children := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignBaseline, Gap: 6}, Children: []core.Node{
			core.Text{Content: title, Style: core.Style{Color: gInk, FontSize: 15, FontWeight: core.FontWeightBold}},
			core.Text{Content: "· " + count, Style: core.Style{Color: gMuted, FontSize: 15}},
		}},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			core.Text{Content: note, Style: core.Style{Color: gMuted, FontSize: 12}},
			iconButton(glyph, "collapse panel", collapse, testID),
		}},
	}
	return core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter,
		Padding: core.Symmetric(10, 14), Borders: core.Edges{Bottom: 1}, BorderColor: gLine}, Children: children}
}

func coreCenter(cx *core.Scope, ui *gameUI, width core.Points) core.Node {
	game := gameData(ui)
	top := latestToast(game)
	bottom := []core.Node{}
	bottom = append(bottom, core.Show{
		When: func() bool { return findRepo(gameData(ui), ui.selected.Get()) != nil },
		Then: func(cx *core.Scope) core.Node {
			repo := findRepo(gameData(ui), ui.selected.Get())
			if repo == nil {
				return core.View{}
			}
			return focusCard(cx, ui, *repo, gameData(ui))
		},
	})
	bottom = append(bottom, legendPill(width))
	return core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0),
		Direction: core.Column, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter, Gap: 12},
		Children: []core.Node{
			core.View{Style: core.Style{MinHeight: core.Pt(62), JustifyContent: core.JustifyCenter, AlignItems: core.AlignCenter,
				PointerEvents: core.PointerEventsNone}, Children: []core.Node{top}},
			core.View{Style: core.Style{Width: core.Pct(100), MinHeight: core.Pt(0), Direction: core.Column,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyEnd, Gap: 10}, Children: bottom},
		}}
}

func latestToast(game Game) core.Node {
	if len(game.Events) == 0 {
		return core.View{}
	}
	event := game.Events[0]
	color := statusColor(event.Conclusion)
	kicker := "最新施工"
	title := event.Repo + " / " + event.Workflow + " " + conclusionZh(event.Conclusion)
	sub := fmt.Sprintf("%s · %s", event.Branch, fmtAgo(event.CreatedAt))
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 12,
		Padding: core.Edges{Top: 8, Right: 20, Bottom: 8, Left: 8}, CornerRadius: 999,
		Background: core.RGBA(0x0D1117, 0.95), BorderWidth: 1, BorderColor: color,
		PointerEvents: core.PointerEventsAuto}, Children: []core.Node{
		core.View{Style: core.Style{Width: core.Pt(38), Height: core.Pt(38), CornerRadius: 19, Background: core.RGBA(0xF85149, 0.18),
			BorderWidth: 2, BorderColor: color, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			Children: []core.Node{core.Text{Content: glyph(event.Conclusion), Style: core.Style{Color: color, FontSize: 18, FontWeight: core.FontWeightBold}}}},
		core.View{Style: core.Style{Direction: core.Column, Gap: 1}, Children: []core.Node{
			core.Text{Content: kicker, Style: core.Style{Color: color, FontSize: 11, FontWeight: core.FontWeightBold, LetterSpacing: 1}},
			core.Text{Content: title, Style: core.Style{Color: gInk, FontSize: 16, FontWeight: core.FontWeightBold}},
			core.Text{Content: sub, Style: core.Style{Color: gMuted, FontSize: 12}},
		}},
	}}
}

func legendPill(width core.Points) core.Node {
	items := []string{"地面 = 近 7 天热力图", "楼层 = 等级", "工人 = 运行中", "着火 = 失败", "BUG = main 红了"}
	children := make([]core.Node, 0, len(items))
	for _, item := range items {
		children = append(children, core.Text{Content: item, Style: core.Style{Color: gMuted, FontSize: 12}})
	}
	if width < 1180 {
		children = children[:3]
	}
	return core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, JustifyContent: core.JustifyCenter,
		AlignItems: core.AlignCenter, RowGap: 4, ColumnGap: 16, Padding: core.Symmetric(6, 14), CornerRadius: 999,
		Background: core.RGBA(0x0D1117, 0.78), BorderWidth: 1, BorderColor: gLine,
		PointerEvents: core.PointerEventsAuto}, Children: children}
}

func focusCard(cx *core.Scope, ui *gameUI, repo GameRepo, game Game) core.Node {
	accent := hexColor(repo.Accent)
	status := statusOf(repo)
	children := []core.Node{
		core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, MinWidth: core.Pt(0)}, Children: []core.Node{
				core.Text{Content: "工地", Style: core.Style{Color: gMuted, FontSize: 12, FontWeight: core.FontWeightSemibold}},
				core.Text{Content: repo.Name, MaxLines: 1, Style: core.Style{Color: gInk, FontSize: 19, FontWeight: core.FontWeightBold}},
				pill(fmt.Sprintf("LV%d", repo.Level), gYellow, core.RGBA(0xE3B341, 0.14)),
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5}, Children: []core.Node{
					core.View{Style: core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 4, Background: statusColor(status)}},
					core.Text{Content: statusZh(status), Style: core.Style{Color: statusColor(status), FontSize: 12}},
				}},
			}},
			iconButton("✕", "close details", func() { ui.selected.Set("") }, "close-focus"),
		}},
	}
	if repo.Boss && game.Boss != nil {
		children = append(children, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8,
			Padding: core.Symmetric(7, 10), CornerRadius: 10, Background: core.RGBA(0xF85149, 0.12),
			BorderWidth: 1, BorderColor: core.RGBA(0xF85149, 0.45), PointerEvents: core.PointerEventsAuto},
			Children: []core.Node{
				pill("BOSS", gBg, gRed),
				core.Text{Content: fmt.Sprintf("%s 盘踞在这里 · HP %d · 修好它", game.Boss.Name, game.Boss.HP),
					Style: core.Style{Color: core.RGB(0xFFA198), FontSize: 12}},
			}})
	}
	stats := []core.Node{
		statBox("近 14 次成功率", fmt.Sprintf("%.0f%%", repo.Rate*100), rateColor(repo.Rate)),
		statBox("平均耗时", fmtDur(int64(repo.AverageSeconds)), gInk),
		statBox("连续成功", fmt.Sprintf("×%d", repo.Streak), gYellow),
		statBox("在场工人", fmt.Sprint(repo.Running), gAmber),
	}
	children = append(children, core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: stats})

	levelPct := 0.0
	if repo.Level >= 6 {
		levelPct = 1
	} else {
		levelPct = float64(repo.XP-(repo.Level-1)*144) / 144
	}
	levelText := fmt.Sprintf("距 LV%d 还差 %d 次成功", repo.Level+1, maxInt(0, 12-repo.OKTotal%12))
	if repo.Level >= 6 {
		levelText = "已达最高等级"
	}
	children = append(children, core.View{Style: core.Style{Direction: core.Column, Gap: 5}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
			core.Text{Content: levelText, Style: core.Style{Color: gMuted, FontSize: 12}},
			core.Text{Content: fmt.Sprintf("累计成功 %d 次", repo.OKTotal), Style: core.Style{Color: gMuted, FontSize: 12}},
		}},
		bar(float32(levelPct), 7, gYellow, gTrack),
	}})

	flows := make([]core.Node, 0, len(repo.Workflows))
	for _, flow := range repo.Workflows {
		flows = append(flows, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4, Background: statusColor(flow.State)}},
			core.Text{Content: flow.Name, MaxLines: 1, Style: core.Style{Color: gInk, FontSize: 13, FlexGrow: 1}},
			core.Text{Content: fmtDur(flow.DurationSec), Style: core.Style{Color: gMuted, FontSize: 12}},
		}})
	}
	logs := make([]core.Node, 0, len(repo.Recent))
	for _, run := range repo.Recent {
		if len(logs) >= 4 {
			break
		}
		logs = append(logs, core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8, MinWidth: core.Pt(0), Overflow: core.Hidden}, Children: []core.Node{
			core.View{Style: core.Style{Width: core.Pt(8), Height: core.Pt(8), CornerRadius: 4, Background: statusColor(run.Conclusion)}},
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
				core.Text{Content: run.Workflow, MaxLines: 1, Style: core.Style{Color: gInk, FontSize: 12, FontWeight: core.FontWeightSemibold}},
				core.Text{Content: run.Branch, MaxLines: 1, Style: core.Style{Color: gBlue, FontSize: 12, FontFamily: gMono}},
				core.Text{Content: run.Title, MaxLines: 1, Style: core.Style{Color: gMuted, FontSize: 12, FlexShrink: core.Shrink(1)}},
			}},
			core.Text{Content: fmtDur(run.DurationSec), Style: core.Style{Color: statusColor(run.Conclusion), FontSize: 12, FontWeight: core.FontWeightSemibold}},
		}})
	}
	children = append(children, core.View{Style: core.Style{Direction: core.Row, Wrap: core.Wrap, ColumnGap: 18, RowGap: 12}, Children: []core.Node{
		core.View{Style: core.Style{FlexBasis: core.Pt(180), FlexGrow: 1, Direction: core.Column, Gap: 4}, Children: append([]core.Node{
			core.Text{Content: "流水线", Style: core.Style{Color: gMuted, FontSize: 12, FontWeight: core.FontWeightSemibold}}}, flows...)},
		core.View{Style: core.Style{FlexBasis: core.Pt(260), FlexGrow: 2, Direction: core.Column, Gap: 4}, Children: append([]core.Node{
			core.Text{Content: "最近施工记录", Style: core.Style{Color: gMuted, FontSize: 12, FontWeight: core.FontWeightSemibold}}}, logs...)},
	}})
	children = append(children, core.Text{Content: "在 GitHub 查看 " + repo.Name + " 的 Actions", Style: core.Style{Color: gBlue, FontSize: 12},
		OnPress: func(core.PressEvent) { cx.OpenURL("https://github.com/"+repo.FullName+"/actions", nil) }})

	body := core.View{Style: core.Style{Direction: core.Column, Gap: 12, Width: core.Pct(100)}, Children: children}
	return core.View{TestID: "focus-card", Style: panelStyle(14).Merge(core.Style{Width: core.Pt(540), MaxWidth: core.Pct(100), MaxHeight: core.Pct(100),
		Padding: core.Edges{Top: 14, Right: 16, Bottom: 14, Left: 16}, Borders: core.Edges{Top: 3}, BorderColors: core.EdgeColors{Top: accent}, PointerEvents: core.PointerEventsAuto}),
		Children: []core.Node{uikit.ScrollView{Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)},
			ContentStyle: core.Style{Width: core.Pct(100)}, Children: []core.Node{body}}}}
}

func statBox(label, value string, color core.Color) core.Node {
	return core.View{Style: core.Style{FlexGrow: 1, Direction: core.Column, Gap: 2, Padding: core.Symmetric(8, 10),
		CornerRadius: 10, Background: gSurface}, Children: []core.Node{
		core.Text{Content: label, Style: core.Style{Color: gMuted, FontSize: 11}},
		core.Text{Content: value, Style: core.Style{Color: color, FontSize: 18, FontWeight: core.FontWeightBold, FontVariant: core.FontTabularNums}},
	}}
}

func eventPanel(ui *gameUI) core.Node {
	game := gameData(ui)
	rows := core.Each(func() []GameEvent { return gameData(ui).Events }, func(event GameEvent) string {
		return fmt.Sprintf("%d/%s", event.CreatedAt.UnixNano(), event.Workflow)
	}, func(cx *core.Scope, event func() GameEvent, index func() int) core.Node {
		e := event()
		color := statusColor(e.Conclusion)
		accent := eventAccent(game, e.Repo)
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10,
			Padding: core.Edges{Top: 8, Right: 14, Bottom: 8, Left: 12}, Borders: core.Edges{Bottom: 1}, BorderColor: gLine},
			Children: []core.Node{
				core.View{Style: core.Style{Width: core.Pt(26), Height: core.Pt(26), CornerRadius: 13, Background: accent,
					AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Position: core.Relative}, Children: []core.Node{
					core.Text{Content: initialOf(e.Repo), Style: core.Style{Color: gBg, FontSize: 12, FontWeight: core.FontWeightBold}},
					core.View{Style: core.Style{Position: core.Absolute, Right: core.Pt(-4), Bottom: core.Pt(-4), Width: core.Pt(14), Height: core.Pt(14),
						CornerRadius: 7, Background: gBg, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{
						core.Text{Content: glyph(e.Conclusion), Style: core.Style{Color: color, FontSize: 10, FontWeight: core.FontWeightBold}},
					}},
				}},
				core.View{Style: core.Style{Direction: core.Column, Gap: 2, FlexGrow: 1, MinWidth: core.Pt(0)}, Children: []core.Node{
					core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 4, MinWidth: core.Pt(0), Overflow: core.Hidden}, Children: []core.Node{
						core.Text{Content: e.Repo, MaxLines: 1, Style: core.Style{Color: gInk, FontSize: 13, FontWeight: core.FontWeightSemibold}},
						core.Text{Content: conclusionZh(e.Conclusion), Style: core.Style{Color: color, FontSize: 12}},
						core.Text{Content: e.Workflow, MaxLines: 1, Style: core.Style{Color: gInk, FontSize: 13, FlexShrink: core.Shrink(1)}},
					}},
					core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5, MinWidth: core.Pt(0), Overflow: core.Hidden}, Children: []core.Node{
						core.Text{Content: e.Branch, MaxLines: 1, Style: core.Style{Color: gBlue, FontSize: 12, FontFamily: gMono}},
						core.Text{Content: "· " + e.Title, MaxLines: 1, Style: core.Style{Color: gMuted, FontSize: 12, FlexShrink: core.Shrink(1)}},
					}},
				}},
				core.View{Style: core.Style{Direction: core.Column, AlignItems: core.AlignEnd, Gap: 2}, Children: []core.Node{
					core.Text{Content: fmtDur(e.DurationSec), Style: core.Style{Color: color, FontSize: 13, FontWeight: core.FontWeightBold}},
					core.Text{Content: fmtAgo(e.CreatedAt), Style: core.Style{Color: gMuted, FontSize: 11}},
				}},
			}}
	})
	return core.View{Style: panelStyle(14).Merge(core.Style{FlexBasis: core.Pt(344), FlexShrink: core.Shrink(0), Width: core.Pt(344),
		MaxHeight: core.Pct(100), Direction: core.Column, Overflow: core.Hidden,
		PointerEvents: core.PointerEventsAuto}), Children: []core.Node{
		panelHeader("任务日志", "runs", "LIVE", func() { ui.right.Set(false) }, "›", "collapse-right"),
		uikit.ScrollView{Style: core.Style{FlexGrow: 1, MinHeight: core.Pt(0)}, ContentStyle: core.Style{Width: core.Pct(100)}, Children: []core.Node{rows}},
	}}
}

func gameBottom(ui *gameUI) core.Node {
	game := gameData(ui)
	return core.View{Style: core.Style{Direction: core.Row, Gap: 12, Width: core.Pct(100), PointerEvents: core.PointerEventsNone}, Children: []core.Node{
		questCard(ui, game),
		statCard("今日运行", fmt.Sprint(game.RunsToday), fmt.Sprintf("成功率 %.0f%% · 中位 %s", game.SuccessRate*100, fmtDur(game.MedianSeconds)), rateColor(game.SuccessRate)),
		statCard("施工中", fmt.Sprint(game.Running), fmt.Sprintf("排队 %d · CI 纪录 %s", game.Queued, fmtDur(game.BestBuild)), gAmber),
		statCard("最高连击", fmt.Sprintf("×%d", game.BestCombo), fmt.Sprintf("已击杀 BUG %d 只", game.Kills), gYellow),
	}}
}

func questCard(ui *gameUI, game Game) core.Node {
	quests := game.Quests
	for len(quests) < 4 {
		quests = append(quests, GameQuest{Title: "—"})
	}
	pair := func(a, b GameQuest) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, Gap: 20, Width: core.Pct(100)}, Children: []core.Node{questRow(a), questRow(b)}}
	}
	done := 0
	for _, quest := range game.Quests {
		if quest.Done {
			done++
		}
	}
	return core.View{Style: panelStyle(14).Merge(core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Column, Gap: 10,
		Padding: core.Edges{Top: 12, Right: 16, Bottom: 12, Left: 16}, PointerEvents: core.PointerEventsAuto}),
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter}, Children: []core.Node{
				core.Text{Content: "每日任务", Style: core.Style{Color: gInk, FontSize: 15, FontWeight: core.FontWeightBold}},
				core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10}, Children: []core.Node{
					core.Text{Content: fmt.Sprintf("已完成 %d/4 · 0 点刷新", done), Style: core.Style{Color: gMuted, FontSize: 12}},
					iconButton("⌄", "collapse daily quests", func() { ui.bottom.Set(false) }, "collapse-bottom"),
				}},
			}},
			pair(quests[0], quests[1]),
			pair(quests[2], quests[3]),
		}}
}

func questRow(quest GameQuest) core.Node {
	pct := 0.0
	if quest.Goal > 0 {
		pct = float64(quest.Current) / float64(quest.Goal)
	}
	if pct > 1 {
		pct = 1
	}
	color := gGreen
	if quest.Done {
		color = gYellow
	}
	prefix := "○"
	if quest.Done {
		prefix = "✓"
	}
	return core.View{Style: core.Style{FlexGrow: 1, MinWidth: core.Pt(0), Direction: core.Column, Gap: 5}, Children: []core.Node{
		core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6, MinWidth: core.Pt(0)}, Children: []core.Node{
				core.Text{Content: prefix, Style: core.Style{Color: color, FontSize: 12}},
				core.Text{Content: quest.Title, MaxLines: 1, Style: core.Style{Color: gInk, FontSize: 13}},
			}},
			core.Text{Content: fmt.Sprintf("%d", quest.Reward), Style: core.Style{Color: gYellow, FontSize: 12, FontWeight: core.FontWeightBold}},
		}},
		core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 8}, Children: []core.Node{
			core.View{Style: core.Style{FlexGrow: 1, Height: core.Pt(6), CornerRadius: 999, Background: gTrack, Overflow: core.Hidden}, Children: []core.Node{
				core.View{Style: core.Style{Height: core.Pct(100), Width: core.Pct(float32(pct * 100)), CornerRadius: 999, Background: color}},
			}},
			core.Text{Content: fmt.Sprintf("%d/%d", quest.Current, quest.Goal), Style: core.Style{Color: gMuted, FontSize: 12, MinWidth: core.Pt(40), TextAlign: core.TextAlignRight}},
		}},
	}}
}

func statCard(label, value, sub string, color core.Color) core.Node {
	return core.View{Style: panelStyle(14).Merge(core.Style{Width: core.Pt(190), FlexShrink: core.Shrink(0), Direction: core.Column, Gap: 5,
		Padding: core.Edges{Top: 12, Right: 16, Bottom: 12, Left: 16}, PointerEvents: core.PointerEventsAuto}),
		Children: []core.Node{
			core.Text{Content: label, Style: core.Style{Color: gMuted, FontSize: 12}},
			core.Text{Content: value, Style: core.Style{Color: color, FontSize: 30, FontWeight: core.FontWeightBold, FontVariant: core.FontTabularNums}},
			core.Text{Content: sub, Style: core.Style{Color: gMuted, FontSize: 12}},
		}}
}

func collapsedBottom(ui *gameUI) core.Node {
	game := gameData(ui)
	done := 0
	for _, quest := range game.Quests {
		if quest.Done {
			done++
		}
	}
	return core.View{Style: core.Style{JustifyContent: core.JustifyCenter, PointerEvents: core.PointerEventsNone}, Children: []core.Node{
		core.View{Style: panelStyle(999).Merge(core.Style{Direction: core.Row, Wrap: core.Wrap, JustifyContent: core.JustifyCenter, Gap: 14,
			Padding: core.Symmetric(8, 18), CornerRadius: 999, PointerEvents: core.PointerEventsAuto}),
			OnPress: func(core.PressEvent) { ui.bottom.Set(true) }, Children: []core.Node{
				core.Text{Content: "⌃", Style: core.Style{Color: gInk, FontSize: 14}},
				core.Text{Content: fmt.Sprintf("每日任务 %d/4", done), Style: core.Style{Color: gMuted, FontSize: 13}},
				core.Text{Content: fmt.Sprintf("今日运行 %d", game.RunsToday), Style: core.Style{Color: gInk, FontSize: 13}},
				core.Text{Content: fmt.Sprintf("成功率 %.0f%%", game.SuccessRate*100), Style: core.Style{Color: rateColor(game.SuccessRate), FontSize: 13}},
				core.Text{Content: fmt.Sprintf("施工中 %d", game.Running), Style: core.Style{Color: gAmber, FontSize: 13}},
				core.Text{Content: fmt.Sprintf("最高连击 ×%d", game.BestCombo), Style: core.Style{Color: gYellow, FontSize: 13}},
			}},
	}}
}

func collapsedLeft(ui *gameUI) core.Node {
	game := gameData(ui)
	dots := make([]core.Node, 0, len(game.Repos))
	for _, repo := range game.Repos {
		dots = append(dots, core.View{Style: core.Style{Width: core.Pt(9), Height: core.Pt(9), CornerRadius: 5,
			Background: statusColor(statusOf(repo)), BorderWidth: 2, BorderColor: gBg}})
	}
	return core.View{TestID: "expand-left", Role: core.RoleButton, Style: panelStyle(12).Merge(core.Style{Width: core.Pt(38), Padding: core.Symmetric(12, 0), Direction: core.Column,
		AlignItems: core.AlignCenter, Gap: 10, PointerEvents: core.PointerEventsAuto}),
		OnPress: func(core.PressEvent) { ui.left.Set(true) }, Children: append([]core.Node{
			core.Text{Content: "›", Style: core.Style{Color: gInk, FontSize: 14}},
			core.Text{Content: "工\n地", Style: core.Style{Color: gInk, FontSize: 12, FontWeight: core.FontWeightBold, TextAlign: core.TextAlignCenter}},
		}, dots...)}
}

func collapsedRight(ui *gameUI) core.Node {
	game := gameData(ui)
	return core.View{TestID: "expand-left", Role: core.RoleButton, Style: panelStyle(12).Merge(core.Style{Width: core.Pt(38), Padding: core.Symmetric(12, 0), Direction: core.Column,
		AlignItems: core.AlignCenter, Gap: 10, PointerEvents: core.PointerEventsAuto}),
		OnPress: func(core.PressEvent) { ui.right.Set(true) }, Children: []core.Node{
			core.Text{Content: "‹", Style: core.Style{Color: gInk, FontSize: 14}},
			core.Text{Content: "任\n务", Style: core.Style{Color: gInk, FontSize: 12, FontWeight: core.FontWeightBold, TextAlign: core.TextAlignCenter}},
			core.View{Style: core.Style{Width: core.Pt(7), Height: core.Pt(7), CornerRadius: 4, Background: gGreen}},
			pill(fmt.Sprint(game.Running), gYellow, core.RGBA(0xD29922, 0.18)),
		}}
}

func hexColor(s string) core.Color {
	c, err := core.ParseColor(s)
	if err != nil {
		return gMuted
	}
	return c
}

func pill(text string, fg, bg core.Color) core.Node {
	return core.View{Style: core.Style{Padding: core.Symmetric(1, 7), CornerRadius: 6, Background: bg,
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}, Children: []core.Node{
		core.Text{Content: text, Style: core.Style{Color: fg, FontSize: 11, FontWeight: core.FontWeightBold}},
	}}
}

func bar(pct float32, height core.Points, fg, track core.Color) core.Node {
	if pct < 0 {
		pct = 0
	}
	if pct > 1 {
		pct = 1
	}
	children := []core.Node{}
	if pct > 0 {
		children = append(children, core.View{Style: core.Style{Height: core.Pct(100), Width: core.Pct(pct * 100), CornerRadius: 999, Background: fg}})
	}
	return core.View{Style: core.Style{Height: core.Pt(height), CornerRadius: 999, Background: track, Overflow: core.Hidden}, Children: children}
}

func iconButton(glyph, label string, action func(), testID string) core.Node {
	return core.View{TestID: testID, Role: core.RoleButton, Label: label, Style: core.Style{Width: core.Pt(26), Height: core.Pt(26), CornerRadius: 8, BorderWidth: 1,
		BorderColor: gBorder, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		OnPress: func(core.PressEvent) { action() }, Children: []core.Node{
			core.Text{Content: glyph, Style: core.Style{Color: gMuted, FontSize: 12}}}}
}

func ghostButton(testID, label, glyph string, action func(), round bool) core.Node {
	style := core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 5, Height: core.Pt(26),
		Padding: core.Symmetric(0, 9), BorderWidth: 1, BorderColor: gBorder, CornerRadius: 999}
	if round {
		style.Width = core.Pt(40)
		style.Height = core.Pt(40)
		style.CornerRadius = 20
		style.JustifyContent = core.JustifyCenter
	}
	return core.View{TestID: testID, Role: core.RoleButton, Label: label, Style: style, OnPress: func(core.PressEvent) { action() }, Children: []core.Node{
		core.Text{Content: glyph, Style: core.Style{Color: gMuted, FontSize: 12}},
		core.Text{Content: label, Style: core.Style{Color: gMuted, FontSize: 12}},
	}}
}

func panelStyle(radius core.Points) core.Style {
	return core.Style{Background: gPanel, BorderWidth: 1, BorderColor: gBorder, CornerRadius: radius,
		ShadowColor: core.RGBA(0x010409, 0.55), ShadowOffset: core.Point{X: 0, Y: 10}, ShadowRadius: 18}
}

func gameData(ui *gameUI) Game {
	state := ui.state.Get()
	if state.snapshot == nil {
		return Game{}
	}
	return state.snapshot.Observatory.Game
}

func findRepo(game Game, id string) *GameRepo {
	for i := range game.Repos {
		if game.Repos[i].ID == id {
			return &game.Repos[i]
		}
	}
	return nil
}

func statusOf(repo GameRepo) string {
	if repo.Running > 0 {
		return "running"
	}
	if repo.Boss {
		return "failure"
	}
	if len(repo.History) > 0 {
		return repo.History[len(repo.History)-1]
	}
	return "idle"
}

func statusColor(status string) core.Color {
	switch status {
	case "success":
		return gGreen
	case "failure":
		return gRed
	case "running":
		return gAmber
	case "other", "cancelled", "skipped":
		return gMuted
	default:
		return gDim
	}
}

func glyph(status string) string {
	switch status {
	case "success":
		return "✓"
	case "failure":
		return "✕"
	case "running":
		return "◌"
	default:
		return "•"
	}
}

func conclusionZh(status string) string {
	switch status {
	case "success":
		return "成功"
	case "failure":
		return "失败"
	case "cancelled":
		return "取消"
	case "skipped":
		return "跳过"
	case "running", "in_progress":
		return "施工中"
	default:
		return "完成"
	}
}

func statusZh(status string) string {
	switch status {
	case "running":
		return "施工中"
	case "failure":
		return "着火"
	case "success":
		return "正常"
	default:
		return "待机"
	}
}

func streakColor(streak int) core.Color {
	if streak >= 8 {
		return gYellow
	}
	if streak > 0 {
		return gGreen
	}
	return gMuted
}

func comboColor(combo int) core.Color {
	if combo >= 8 {
		return gYellow
	}
	return gMuted
}

func comboBG(combo int) core.Color {
	if combo >= 8 {
		return core.RGBA(0xE3B341, 0.16)
	}
	return core.RGBA(0x6E7681, 0.16)
}

func rateColor(rate float64) core.Color {
	switch {
	case rate >= 0.9:
		return gGreen
	case rate >= 0.7:
		return gYellow
	default:
		return gRed
	}
}

func rankName(level int) string {
	switch level {
	case 1:
		return "见习工"
	case 2:
		return "包工头"
	case 3:
		return "项目经理"
	case 4:
		return "总工程师"
	case 5:
		return "首席架构"
	default:
		return "传说建造者"
	}
}

func fmtDur(seconds int64) string {
	if seconds <= 0 {
		return "—"
	}
	m, s := seconds/60, seconds%60
	if m > 0 {
		return fmt.Sprintf("%dm %02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func fmtSpan(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	seconds := int64(d.Seconds())
	if seconds < 60 {
		return fmt.Sprintf("%d 秒", seconds)
	}
	if seconds < 3600 {
		return fmt.Sprintf("%d 分钟", seconds/60)
	}
	return fmt.Sprintf("%d 小时 %d 分", seconds/3600, (seconds%3600)/60)
}

func fmtAgo(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	d := time.Since(t)
	if d < 45*time.Second {
		return "刚刚"
	}
	if d < time.Hour {
		return fmt.Sprintf("%d 分钟前", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%d 小时前", int(d.Hours()))
	}
	return fmt.Sprintf("%d 天前", int(d.Hours()/24))
}

func fmtClock(t time.Time) string {
	return t.Format("15:04:05")
}

func gameClockText(ui *gameUI) string {
	_ = ui.clock.Get()
	return fmtClock(time.Now())
}

func eventAccent(game Game, repo string) core.Color {
	for _, item := range game.Repos {
		if item.Name == repo {
			return hexColor(item.Accent)
		}
	}
	return gMuted
}

func initialOf(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "?"
	}
	return strings.ToUpper(string([]rune(name)[0]))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func gameTheme() *core.Theme {
	theme := core.DefaultTheme().Clone()
	palette := core.Palette{
		Background: gBg, Surface: gSurface, SurfaceHover: gLine, SurfacePressed: gLine,
		Border: gBorder, Text: gInk, TextMuted: gMuted,
		Accent: gBlue, AccentHover: gBlue, AccentPressed: gBlue, AccentText: gBg,
		Danger: gRed, Warning: gAmber, Success: gGreen,
		Selection: core.RGBA(0x4493F8, 0.25), Focus: gBlue, Scrollbar: gBorder,
		Colors: map[string]core.Color{
			"line": gLine, "track": gTrack, "knob": gInk, "accentFill": gBlue,
			"inset": gSurface, "raised": gPanel, "field": gSurface, "fieldBorder": gBorder,
			"faint": gFaint, "code": gSurface, "info": gBlue, "warn": gAmber,
			"danger": gRed, "up": gGreen, "down": gRed,
		},
	}
	theme.Light = palette
	theme.Dark = palette
	theme.Mono = "SFMono-Regular"
	return theme
}
