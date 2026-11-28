package main

import (
	"math"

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
		MinWidth:     280,
		MaxWidth:     w,
		MaxHeight:    h,
		Focusable:    false,
		Hidden:       true,
		Shadow:       true,
		CornerRadius: 12,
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
	dark := false
	if c != nil {
		dark = mygo.Theme.IsDark()
	}
	colors := theme.Palette(dark)
	bg := ui.Hex(colors.Background)
	text := ui.Hex(colors.Text)
	label := ui.Hex(colors.Label)
	subtle := ui.Hex(colors.Subtle)
	line := ui.Hex(colors.Line)
	pres := mode.Present(a.cfg.Mode)
	markFill := ui.Hex(colors.OnlineFill)
	markText := ui.Hex(colors.OnlineText)
	if pres.ID == mode.Local {
		markFill = ui.Hex(colors.LocalFill)
		markText = ui.Hex(colors.LocalText)
	}
	c.Root().Background(ui.Transparent)
	root := ui.Column(c).Fill().Padding(14).Gap(8).Background(bg).Radius(12)
	root.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.panelTitle()).FontSize(15).Bold().TextColor(text).Grow(1)
			ui.Row(c).Padding(3, 8).Radius(999).Background(markFill).Children(func() {
				ui.Text(c, pres.Corner).FontSize(12).TextColor(markText)
			})
		})
		ui.Box(c).Height(1).FillWidth().Background(line)
		content := func() {
			ui.Column(c).Gap(8).Selectable().Children(func() {
				a.panelBody(c, text, label, subtle)
			})
		}
		if a.panelScrolls() {
			ui.Scroll(c).MaxHeight(420).Children(content)
		} else {
			content()
		}
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Text(c, a.panelFooter(pres)).FontSize(12).TextColor(label).Grow(1)
			ui.Button(c, "关闭").OnClick(func() {
				if a.fly != nil {
					a.fly.Close()
				}
			})
		})
	})
}

func (a *app) panelBody(c *ui.Context, text, label, subtle ui.Color) {
	showOriginal := a.panel.full && a.panel.original != "" && (a.panel.phase == phaseResult || a.panel.phase == phaseLoading || a.panel.phase == phaseError)
	if showOriginal {
		ui.Text(c, "原文").FontSize(12).TextColor(label)
		ui.Column(c).Padding(8).Radius(8).Background(subtle).Children(func() {
			ui.Text(c, a.panel.original).Font("monospace").FontSize(13).TextColor(text)
		})
	} else if a.panel.original != "" && a.panel.phase != phaseConcealed {
		ui.Text(c, a.panel.original).Font("monospace").FontSize(13).TextColor(label)
	}
	if showOriginal && a.panel.phase == phaseResult {
		ui.Text(c, "译文").FontSize(12).TextColor(label)
	}
	color := text
	if a.panel.phase == phaseError {
		color = ui.Hex(theme.Palette(mygo.Theme.IsDark()).Error)
	}
	if a.panel.body != "" {
		ui.Text(c, a.panel.body).FontSize(14).TextColor(color)
	}
	if a.panel.detail != "" {
		ui.Text(c, a.panel.detail).FontSize(12).TextColor(label)
	}
	if a.panel.phase == phasePermission {
		ui.Button(c, "打开辅助功能设置").OnClick(func() { a.openPrivacy() })
	}
}

func (a *app) panelScrolls() bool {
	return a.panel.full && len(a.panel.original) > 180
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
		return "未翻译"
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
		return "没有读取隐藏内容"
	}
	return pres.Channel + "  ·  Esc 关闭"
}
