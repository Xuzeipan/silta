package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/Xuzeipan/silta/desktop/internal/capture"
	"github.com/Xuzeipan/silta/desktop/internal/mode"
	"github.com/Xuzeipan/silta/desktop/internal/place"
	"github.com/Xuzeipan/silta/desktop/internal/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// openFlyout puts a nonactivating MyGo flyout at the position Place chose.
// The flyout's anchor has to be a rectangle of a parent window, so a
// transparent click-through window sits at that screen point and the
// flyout hangs from its top edge with no gap. Focusable is false: on macOS
// the flyout is a nonactivating NSPanel and does not take the caret.
func (a *app) openFlyout(res capture.Result, width, height float64) {
	if a.anchor == nil {
		a.anchor = mygo.NewWindow(mygo.WindowOptions{
			Frameless:         true,
			Transparent:       true,
			AlwaysOnTop:       true,
			SkipTaskbar:       true,
			IgnoreMouseEvents: true,
			DisableResize:     true,
			DisableMinimize:   true,
			DisableMaximize:   true,
			DisableFullScreen: true,
			DisableShadow:     true,
			Hidden:            true,
			Width:             2,
			Height:            2,
			UseContentSize:    true,
			Content: ui.View(func(c *ui.Context) {
				c.Root().Background(ui.Transparent)
			}),
		})
	}
	pos := a.panelPosition(res, width, height)
	a.anchor.SetPosition(int(math.Round(pos.Left)), int(math.Round(pos.Top)))
	a.anchor.ShowInactive()
	if a.fly != nil {
		old := a.fly
		a.fly = nil
		old.Close()
	}
	w := int(math.Round(width))
	h := int(math.Round(height))
	panel := mygo.NewFlyout(mygo.FlyoutOptions{
		Parent:       a.anchor,
		Anchor:       mygo.Rectangle{X: 0, Y: 0, Width: 2, Height: 0},
		Placement:    mygo.PlacementBottomStart,
		Gap:          0,
		Width:        w,
		Height:       h,
		FitContent:   true,
		MinWidth:     300,
		MaxWidth:     w,
		MaxHeight:    h,
		Focusable:    false,
		Hidden:       true,
		Shadow:       true,
		CornerRadius: 16,
		Content:      ui.View(a.floatView),
	})
	a.fly = panel
	panel.OnClosed(func() {
		if a.fly == panel {
			a.fly = nil
			if a.anchor != nil {
				a.anchor.Hide()
			}
		}
	})
	// ShowInactive: the panel appears without becoming the key window.
	panel.ShowInactive()
}

func (a *app) panelPosition(res capture.Result, width, height float64) place.Point {
	sel, next := selectionBoxes(res)
	rect := mygo.Rectangle{
		X: int(math.Round(sel.Left)), Y: int(math.Round(sel.Top)),
		Width:  int(math.Max(1, math.Round(sel.Right-sel.Left))),
		Height: int(math.Max(1, math.Round(sel.Bottom-sel.Top))),
	}
	display := mygo.Screen.DisplayMatching(rect)
	area := display.WorkArea
	if area.Width <= 0 || area.Height <= 0 {
		area = display.Bounds
	}
	return place.Place(place.Input{
		Selection: sel,
		NextLine:  next,
		Width:     width,
		Height:    height,
		Bounds: place.Box{
			Left: float64(area.X), Top: float64(area.Y),
			Right: float64(area.X + area.Width), Bottom: float64(area.Y + area.Height),
		},
	})
}

func selectionBoxes(res capture.Result) (place.Box, *place.Box) {
	if res.HasBounds {
		sel := place.Box{
			Left: res.Bounds.X, Top: res.Bounds.Y,
			Right: res.Bounds.X + res.Bounds.W, Bottom: res.Bounds.Y + res.Bounds.H,
		}
		if res.NextLine == nil {
			return sel, nil
		}
		n := place.Box{
			Left: res.NextLine.X, Top: res.NextLine.Y,
			Right: res.NextLine.X + res.NextLine.W, Bottom: res.NextLine.Y + res.NextLine.H,
		}
		return sel, &n
	}
	cursor := mygo.Screen.CursorScreenPoint()
	sel := place.Box{
		Left: float64(cursor.X), Top: float64(cursor.Y),
		Right: float64(cursor.X) + 8, Bottom: float64(cursor.Y) + 4,
	}
	// No selection rectangle: stay above the caret so the panel does not
	// cover the next line of code.
	next := place.Box{Left: sel.Left, Top: sel.Bottom, Right: sel.Left + 420, Bottom: sel.Bottom + 22}
	return sel, &next
}

func (a *app) floatView(c *ui.Context) {
	p := a.applyTheme(c)
	pres := mode.Present(a.cfg.Mode)
	bg := ui.Hex(p.Background)
	subtle := ui.Hex(p.Subtle)
	border := ui.Hex(p.Border)
	text := ui.Hex(p.Text)
	label := ui.Hex(p.Label)
	muted := ui.Hex(p.Muted)

	c.Root().Background(ui.Transparent)
	root := ui.Column(c).Key("flyout-card").Fill().Background(bg).Radius(16).
		Border(1, border).Clip().TransformOrigin(0, 0).
		Transition(ui.ElementTransition{
			Duration: 180 * time.Millisecond,
			Ease:     ui.EaseOut,
			Enter:    &ui.Motion{Y: -5, Scale: 0.96, Opacity: 0},
		})
	root.Children(func() {
		// Top header bar (12px/18px breathing room)
		a.floatHeader(c, pres, p, text, label)
		ui.Divider(c)

		// Main content area (16px/18px breathing room, grows to keep footer pinned)
		content := func() {
			ui.Column(c).FillWidth().Padding(16, 18).Gap(14).Selectable().Children(func() {
				a.panelBody(c, pres, p, text, label)
			})
		}
		if a.panelScrolls() {
			ui.Scroll(c).Grow(1).MaxHeight(390).FillWidth().Children(content)
		} else {
			ui.Column(c).Grow(1).FillWidth().Children(content)
		}

		// Footer bar (10px/18px, subtle inset strip)
		if a.panel.phase != phaseLoading {
			ui.Divider(c)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).
				Padding(10, 18).Background(subtle).Children(func() {
				ui.Text(c, a.panelFooter(pres)).FontSize(12).TextColor(muted).Grow(1)
				if a.panel.phase == phaseResult && a.panel.body != "" {
					copyLabel := "复制译文"
					if a.copiedFlyout {
						copyLabel = "✓ 已复制"
					}
					if ui.Button(c.Key("copy-body"), copyLabel).Clicked() {
						c.WriteClipboardThen(a.panel.body, func(err error) {
							a.copiedFlyout = err == nil
						})
					}
				}
				if a.panel.phase == phaseError && a.lastCapture.Text != "" {
					if ui.Button(c.Key("retry"), "重试").Clicked() {
						a.retryFlyout()
					}
				}
				if ui.Button(c.Key("close"), "关闭").Clicked() {
					if a.fly != nil {
						a.fly.Close()
					}
				}
			})
		}
	})
}

func (a *app) floatHeader(c *ui.Context, pres mode.Presentation, p theme.Colors, text, label ui.Color) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(12, 18).Children(func() {
		switch {
		case !a.panel.full && a.panel.original != "" && (a.panel.phase == phaseResult || a.panel.phase == phaseLoading):
			// Brief mode: lead directly with the selected term instead of a generic heading.
			ui.Text(c, strings.TrimSpace(a.panel.original)).
				Font("monospace").FontSize(13).FontWeight(600).
				TextColor(text).Grow(1).Wrap()
			modeBadge(c, pres, p)

		case a.panel.full && (a.panel.phase == phaseResult || a.panel.phase == phaseLoading):
			// Full / log mode: mode badge + line count summary.
			modeBadge(c, pres, p)
			lines := countLines(a.panel.original)
			summary := "全文翻译"
			if lines > 1 {
				summary = fmt.Sprintf("全文翻译 · %d 行", lines)
			}
			ui.Text(c, summary).FontSize(12).FontWeight(500).TextColor(label).Grow(1)

		default:
			titleColor := text
			if a.panel.phase == phaseError {
				titleColor = ui.Hex(p.Error)
			}
			ui.Text(c, a.panelTitle()).FontSize(13).FontWeight(600).TextColor(titleColor).Grow(1)
			modeBadge(c, pres, p)
		}
	})
}

func (a *app) panelBody(c *ui.Context, pres mode.Presentation, p theme.Colors, text, label ui.Color) {
	if a.panel.phase == phaseLoading {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Padding(4, 0).Children(func() {
			ui.Spinner(c).TextColor(ui.Hex(p.Accent))
			ui.Text(c, "正在通过 "+pres.Channel+" 翻译…").FontSize(13).TextColor(label)
		})
		return
	}

	showOriginal := a.panel.full && a.panel.original != "" && (a.panel.phase == phaseResult || a.panel.phase == phaseError)
	if showOriginal {
		ui.Column(c).FillWidth().Padding(12, 14).Radius(10).
			Background(ui.Hex(p.Subtle)).Border(1, ui.Hex(p.Border)).Children(func() {
			ui.Text(c, a.panel.original).Font("monospace").FontSize(12).LineHeight(1.55).TextColor(label).Wrap()
		})
	} else if a.panel.original != "" && a.panel.phase == phaseError {
		ui.Text(c, a.panel.original).Font("monospace").FontSize(12).TextColor(label).Wrap()
	}

	bodyColor := text
	if a.panel.phase == phaseError {
		bodyColor = ui.Hex(p.Error)
	}
	if a.panel.body != "" {
		ui.Text(c, a.panel.body).FontSize(14).LineHeight(1.68).TextColor(bodyColor).Wrap()
	}

	if a.panel.detail != "" {
		ui.Column(c).FillWidth().Padding(12, 14).Radius(10).
			Background(ui.Hex(p.Subtle)).Border(1, ui.Hex(p.Border)).Children(func() {
			ui.Text(c, a.panel.detail).Font("monospace").FontSize(12).LineHeight(1.6).TextColor(label).Wrap()
		})
	}

	if a.panel.phase == phasePermission {
		ui.Row(c).Padding(4, 0, 0, 0).Children(func() {
			if ui.PrimaryButton(c, "打开辅助功能设置").Clicked() {
				a.openPrivacy()
			}
		})
	}
}

func (a *app) panelScrolls() bool {
	return a.panel.full && len(a.panel.original) > 160
}

func (a *app) panelTitle() string {
	switch a.panel.phase {
	case phaseResult:
		if a.panel.full {
			return "全文翻译"
		}
		return "简要说明"
	case phaseLoading:
		return "正在翻译"
	case phaseError:
		if a.cfg.Mode == mode.Online {
			return "在线翻译失败"
		}
		return "本地翻译失败"
	case phaseConcealed:
		return "已跳过隐藏剪贴板内容"
	case phasePermission:
		return "需要辅助功能权限"
	case phaseSwitched:
		return "模式已切换"
	case phaseUnsupported:
		return "无法读取选区"
	default:
		return "没有选区"
	}
}

func (a *app) panelFooter(pres mode.Presentation) string {
	if a.panel.phase == phaseConcealed {
		return "没有读取隐藏内容 · Esc 关闭"
	}
	if a.panel.phase == phaseResult && a.panel.full {
		return "原文已留在剪贴板 · Esc 关闭"
	}
	return pres.Channel + " · Esc 关闭"
}

func countLines(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}
