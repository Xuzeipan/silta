package main

import (
	"strings"

	"github.com/Xuzeipan/silta/desktop/internal/mode"
	"github.com/Xuzeipan/silta/desktop/internal/theme"
	"github.com/egoist/mygo/ui"
)

// applyTheme configures MyGo's native ui.Theme for the current frame from
// Silta's selected OKLCH-calibrated palette and system dark/light appearance.
// Every built-in MyGo widget (Sidebar, Segmented, Select, TextInput, Button,
// Spinner, Divider, Badge) inherits these tokens automatically.
func (a *app) applyTheme(c *ui.Context) theme.Colors {
	dark := false
	if c != nil && c.Theme() != nil {
		dark = c.Theme().Dark
	}
	p := theme.PaletteFor(a.cfg.Theme, dark)
	if c == nil {
		return p
	}
	var base *ui.Theme
	if dark {
		base = ui.DarkTheme()
	} else {
		base = ui.LightTheme()
	}
	t := *base
	t.Background = ui.Hex(p.Background)
	t.Surface = ui.Hex(p.Surface)
	t.SurfaceHover = ui.Hex(p.SurfaceHover)
	t.SurfacePressed = ui.Hex(p.SurfacePressed)
	t.Border = ui.Hex(p.Border)
	t.Text = ui.Hex(p.Text)
	t.TextMuted = ui.Hex(p.Label)
	t.Accent = ui.Hex(p.Accent)
	t.AccentHover = ui.Hex(p.AccentHover)
	t.AccentPressed = ui.Hex(p.AccentPressed)
	t.AccentText = ui.Hex(p.AccentText)
	t.InactiveAccent = ui.Hex(p.SurfacePressed)
	t.Danger = ui.Hex(p.Error)
	t.Success = ui.Hex(p.LocalDot)
	t.Focus = ui.Hex(p.Accent)
	t.Radius = 8
	t.Spacing = 4
	t.FontSize = 13
	c.SetTheme(&t)
	return p
}

// modeBadge draws a quiet status pill (colored dot + mode label) shared by the
// translation flyout and the naming command palette.
func modeBadge(c *ui.Context, pres mode.Presentation, p theme.Colors) {
	fill := ui.Hex(p.OnlineFill)
	dot := ui.Hex(p.OnlineDot)
	fg := ui.Hex(p.OnlineText)
	if pres.ID == mode.Local {
		fill = ui.Hex(p.LocalFill)
		dot = ui.Hex(p.LocalDot)
		fg = ui.Hex(p.LocalText)
	}
	ui.Row(c).AlignItems(ui.Center).Gap(6).Padding(4, 10).Radius(999).Background(fill).Children(func() {
		ui.Box(c).Size(6, 6).Radius(999).Background(dot)
		ui.Text(c, pres.Corner).FontSize(12).FontWeight(500).TextColor(fg)
	})
}

// kbdChip draws a crisp monospace keycap pill for keyboard hints and shortcuts.
func kbdChip(c *ui.Context, label string, p theme.Colors) {
	ui.Row(c).AlignItems(ui.Center).Padding(2, 6).Radius(6).
		Background(ui.Hex(p.Surface)).Border(1, ui.Hex(p.Border)).Children(func() {
		ui.Text(c, label).Font("monospace").FontFeatures("tnum").FontSize(11).TextColor(ui.Hex(p.Label))
	})
}

// shortcutKeycaps renders an accelerator string such as "Option+Cmd+T" as a
// row of individual keycap chips.
func shortcutKeycaps(c *ui.Context, raw string, p theme.Colors) {
	parts := strings.Split(raw, "+")
	ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			kbdChip(c, formatKeycapToken(part), p)
		}
	})
}

func formatKeycapToken(part string) string {
	switch strings.ToLower(part) {
	case "option", "alt":
		return "⌥"
	case "cmd", "command", "cmdorctrl":
		return "⌘"
	case "ctrl", "control":
		return "⌃"
	case "shift":
		return "⇧"
	case "super", "meta":
		return "⌘"
	default:
		return strings.ToUpper(part)
	}
}

// sectionCard draws a consistent inset card with concentric 10px radius and
// 16px padding.
func sectionCard(c *ui.Context, p theme.Colors, gap float32, fn func()) {
	ui.Column(c).FillWidth().Padding(16).Gap(gap).Radius(10).
		Background(ui.Hex(p.Subtle)).Border(1, ui.Hex(p.Border)).Children(fn)
}
