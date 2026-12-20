package main

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Xuzeipan/silta/desktop/internal/config"
	"github.com/Xuzeipan/silta/desktop/internal/mode"
	"github.com/Xuzeipan/silta/desktop/internal/naming"
	"github.com/Xuzeipan/silta/desktop/internal/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type namingFormatThumb struct{}
type namingRowSlider struct{}

type namingWindow struct {
	win                 *mygo.Window
	input, kind, format string
	items               []naming.Candidate
	selected            int
	generation          int
	message             string
	cancel              context.CancelFunc
}

func (a *app) openNaming(prefill bool) {
	if a.names != nil {
		a.names.win.Show()
		a.names.win.Focus()
		return
	}
	n := &namingWindow{kind: a.cfg.NamingType}
	if !slices.Contains(naming.Types, n.kind) {
		n.kind = "变量"
	}
	n.format = naming.DefaultFormat(n.kind)
	if prefill {
		n.input = strings.TrimSpace(namingSelection())
	}
	a.names = n
	n.win = mygo.NewWindow(mygo.WindowOptions{
		Title:             "Silta · 智能命名",
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
		Width:             640,
		Height:            470,
		MinWidth:          580,
		MinHeight:         400,
		UseContentSize:    true,
		Content:           ui.View(func(c *ui.Context) { n.view(c, a, func() { n.win.Close() }) }),
	})
	n.win.OnClosed(func() {
		n.clear()
		if a.names == n {
			a.names = nil
		}
	})
	n.win.Focus()
}

func (n *namingWindow) clear() {
	if n.cancel != nil {
		n.cancel()
		n.cancel = nil
	}
	n.items = nil
	n.selected = 0
	n.message = ""
}

func (a *app) resetNaming() {
	if a.names != nil {
		a.names.clear()
		a.names.win.Invalidate()
	}
}

func (n *namingWindow) generate(a *app) {
	if n.cancel != nil {
		return
	}
	n.clear()
	input, kind := strings.TrimSpace(n.input), n.kind
	if input == "" {
		n.message = "请先输入要命名的内容。"
		return
	}
	req := a.modelRequest()
	ctx, cancel := context.WithCancel(context.Background())
	n.cancel = cancel
	go func() {
		items, err := naming.Generate(ctx, nil, req, kind, input)
		if ctx.Err() != nil {
			return
		}
		n.win.Update(func() {
			if ctx.Err() != nil {
				return
			}
			cancel()
			n.cancel = nil
			if err != nil {
				n.message = err.Error()
				return
			}
			n.generation++
			n.items = items
		})
	}()
}

func (n *namingWindow) move(key ui.Key) bool {
	if len(n.items) == 0 {
		return false
	}
	switch key {
	case ui.KeyUp:
		n.selected = (n.selected + len(n.items) - 1) % len(n.items)
	case ui.KeyDown:
		n.selected = (n.selected + 1) % len(n.items)
	default:
		return false
	}
	return true
}

func (n *namingWindow) formatIndex() int {
	if idx := slices.Index(naming.Formats, n.format); idx >= 0 {
		return idx
	}
	return 0
}

func (n *namingWindow) activeModelLabel(a *app) string {
	pres := mode.Present(a.cfg.Mode)
	model := strings.TrimSpace(a.cfg.Ollama.Model)
	if pres.ID == mode.Online {
		model = strings.TrimSpace(a.cfg.Online.Model)
	}
	if model == "" {
		return pres.Channel
	}
	return pres.Corner + " · " + model
}

func (n *namingWindow) view(c *ui.Context, a *app, closeWindow func()) {
	p := a.applyTheme(c)
	pres := mode.Present(a.cfg.Mode)

	c.OnWindowShortcut(0, ui.KeyEscape, closeWindow)
	c.OnWindowShortcut(ui.Cmd, ui.KeyR, func() { n.generate(a) })
	formatKeys := []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6}
	for i, key := range formatKeys {
		if i < len(naming.Formats) {
			fmtName := naming.Formats[i]
			c.OnWindowShortcut(ui.Cmd, key, func() { n.format = fmtName })
		}
	}

	copyAt := func(i int) {
		c.WriteClipboardThen(n.items[i].Format(n.format), func(err error) {
			if err != nil {
				n.message = "复制失败，请重试。"
				return
			}
			closeWindow()
		})
	}
	submit := func() {
		if len(n.items) > 0 {
			copyAt(n.selected)
		} else {
			n.generate(a)
		}
	}

	ui.Column(c).Fill().Background(ui.Hex(p.Background)).Children(func() {
		// 1. Draggable top command input bar (16px / 20px breathing room)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(16, 20).DragWindow().Children(func() {
			ui.Text(c, "⌘").Font("monospace").FontSize(14).Bold().TextColor(ui.Hex(p.Accent))
			entry := ui.TextInputBase(c.Key("intent"), &n.input).
				Grow(1).AutoFocus().FontSize(15).FontWeight(500).
				TextColor(ui.Hex(p.Text)).
				Placeholder("输入中文意图，回车生成英文命名…")
			entry.OnTextKey(func(k ui.TextKey) bool { return k.Mods == 0 && n.move(k.Key) })
			if entry.Changed() {
				n.clear()
			}
			if entry.Submitted() {
				submit()
			}
			modeBadge(c, pres, p)
		})

		ui.Divider(c)

		// 2. Secondary control bar: Type select + gliding format pills + action CTA
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(10, 20).Background(ui.Hex(p.Subtle)).Children(func() {
			if ui.Select(c.Key("kind"), &n.kind, naming.Types).Width(104).Changed() {
				n.clear()
				n.format = naming.DefaultFormat(n.kind)
				a.cfg.NamingType = n.kind
				a.draft.NamingType = n.kind
				if config.Save(a.dir, a.cfg) != nil {
					n.message = "未能保存命名偏好。"
				}
			}

			n.formatControl(c, p)

			ui.Box(c).Grow(1)

			label := "生成"
			if n.cancel != nil {
				label = "生成中…"
			} else if len(n.items) > 0 {
				label = "重新生成"
			} else if n.message != "" {
				label = "重试"
			}
			var action ui.Element
			if len(n.items) > 0 {
				action = ui.Button(c.Key("generate"), label)
			} else {
				action = ui.PrimaryButton(c.Key("generate"), label)
			}
			if action.Clicked() {
				n.generate(a)
			}
		})

		ui.Divider(c)

		if len(n.items) > 0 {
			c.OnWindowShortcut(0, ui.KeyEnter, submit)
			c.OnWindowShortcut(0, ui.KeyDown, func() { n.move(ui.KeyDown) })
			c.OnWindowShortcut(0, ui.KeyUp, func() { n.move(ui.KeyUp) })
		}

		// 3. Body: loading / error / empty guidance / staggered candidate rows
		n.bodyView(c, a, pres, p, copyAt)

		ui.Divider(c)

		// 4. Footer status bar
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(10, 20).Background(ui.Hex(p.Subtle)).Children(func() {
			ui.Text(c, n.activeModelLabel(a)).Font("monospace").FontSize(12).TextColor(ui.Hex(p.Muted)).Grow(1)
			ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
				keyHint(c, "↑↓", "选择", p)
				keyHint(c, "⌘1-6", "格式", p)
				keyHint(c, "↵", "复制", p)
				keyHint(c, "Esc", "关闭", p)
			})
		})
	})
}

func (n *namingWindow) formatControl(c *ui.Context, p theme.Colors) {
	selectedIdx := n.formatIndex()
	seg := ui.SegmentedBase(c.Key("format"), &selectedIdx, len(naming.Formats))
	seg.Track.AlignItems(ui.Center).Gap(2).Padding(3).Radius(9).
		Background(ui.Hex(p.Surface)).Border(1, ui.Hex(p.Border)).
		Label("命名格式").
		Children(func() {
			for i, f := range naming.Formats {
				active := i == selectedIdx
				textColor := ui.Hex(p.Muted)
				weight := 500
				if active {
					textColor = ui.Hex(p.Text)
					weight = 600
				}
				seg.Segment(i).AlignItems(ui.Center).Padding(4, 7).Radius(6).
					Tooltip(f + " (⌘" + strconv.Itoa(i+1) + ")").
					Children(func() {
						if active {
							ui.Box(c.Key("fmt-thumb")).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(-1).
								Radius(6).Background(ui.Hex(p.Background)).Border(1, ui.Hex(p.Border)).
								Transition(ui.ElementTransition{
									Match:     namingFormatThumb{},
									Animation: &ui.Snappy,
								})
						}
						ui.Text(c, naming.ShortFormat(f)).FontSize(12).FontWeight(weight).TextColor(textColor)
					})
			}
		})
	if seg.Track.Changed() && selectedIdx >= 0 && selectedIdx < len(naming.Formats) {
		n.format = naming.Formats[selectedIdx]
	}
}

func (n *namingWindow) bodyView(c *ui.Context, a *app, pres mode.Presentation, p theme.Colors, copyAt func(int)) {
	if n.cancel != nil {
		ui.Column(c).Grow(1).FillWidth().Center().Padding(24).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Spinner(c).TextColor(ui.Hex(p.Accent))
				ui.Text(c, "正在通过 "+pres.Channel+" 生成「"+n.kind+"」候选…").FontSize(13).TextColor(ui.Hex(p.Label))
			})
		})
		return
	}

	if n.message != "" && len(n.items) == 0 {
		ui.Column(c).Grow(1).FillWidth().Padding(16, 20).Children(func() {
			ui.Column(c).FillWidth().Padding(16).Gap(10).Radius(10).
				Background(ui.Hex(p.ErrorFill)).Border(1, ui.Hex(p.Border)).Children(func() {
				ui.Text(c, n.message).FontSize(13).LineHeight(1.65).TextColor(ui.Hex(p.Error)).Wrap()
				ui.Row(c).Children(func() {
					if ui.Button(c.Key("retry-inline"), "重试生成").Clicked() {
						n.generate(a)
					}
				})
			})
		})
		return
	}

	if len(n.items) == 0 {
		ui.Column(c).Grow(1).FillWidth().Center().Padding(28, 36).Gap(8).Children(func() {
			ui.Text(c, n.kind+" · 默认 "+naming.DefaultFormat(n.kind)).FontSize(13).FontWeight(600).TextColor(ui.Hex(p.Text))
			ui.Text(c, naming.Hint(n.kind)+"。输入中文描述后按回车生成 3 至 5 个候选，格式切换全部在本机完成。").
				FontSize(12).LineHeight(1.68).TextColor(ui.Hex(p.Label)).TextAlign(ui.Center).Wrap()
		})
		return
	}

	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(12).Gap(6).Children(func() {
			if n.message != "" {
				ui.Row(c).FillWidth().Padding(10, 14).Radius(8).
					Background(ui.Hex(p.ErrorFill)).Border(1, ui.Hex(p.Border)).Children(func() {
					ui.Text(c, n.message).FontSize(12).TextColor(ui.Hex(p.Error)).Wrap()
				})
			}
			for i, item := range n.items {
				selected := i == n.selected
				rowKey := fmt.Sprintf("cand-%d-%d", n.generation, i)
				row := ui.ButtonBase(c.Key(rowKey)).FillWidth().AlignItems(ui.Center).
					Padding(12, 16).Gap(14).Radius(10).
					Transition(ui.ElementTransition{
						Animation: &ui.Animation{
							Delay:  time.Duration(i) * 35 * time.Millisecond,
							Spring: ui.Smooth.Spring,
						},
						Enter: &ui.Motion{Y: 7, Opacity: 0},
					})
				if row.Hovered() {
					n.selected = i
				}
				if row.Clicked() {
					n.selected = i
					copyAt(i)
				}
				row.Children(func() {
					if selected {
						ui.Box(c.Key("cand-slider")).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(-1).
							Radius(10).Background(ui.Hex(p.Surface)).Border(1, ui.Hex(p.Border)).
							Transition(ui.ElementTransition{
								Match:     namingRowSlider{},
								Animation: &ui.Snappy,
							})
					}

					// Index pill 1..5
					numBg := ui.Hex(p.Subtle)
					numFg := ui.Hex(p.Muted)
					numBorder := ui.Hex(p.Border)
					if selected {
						numBg = ui.Hex(p.Accent)
						numFg = ui.Hex(p.AccentText)
						numBorder = ui.Transparent
					}
					ui.Row(c).Size(24, 24).Center().Radius(6).Background(numBg).Border(1, numBorder).Children(func() {
						ui.Text(c, strconv.Itoa(i+1)).Font("monospace").FontFeatures("tnum").FontSize(12).FontWeight(600).TextColor(numFg)
					})

					// Identifier + explanation
					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
							ui.Text(c, item.Format(n.format)).Font("monospace").FontSize(14).FontWeight(600).
								TextColor(ui.Hex(p.Text)).Wrap()
							if i == 0 {
								ui.Row(c).AlignItems(ui.Center).Padding(2, 8).Radius(999).Background(ui.Hex(p.AccentSoft)).Children(func() {
									ui.Text(c, "推荐").FontSize(11).FontWeight(500).TextColor(ui.Hex(p.AccentSoftText))
								})
							}
						})
						if item.Explanation != "" {
							ui.Text(c, item.Explanation).FontSize(12).LineHeight(1.62).TextColor(ui.Hex(p.Label)).Wrap()
						}
					})

					// Right copy affordance
					actionText := "复制"
					actionBg := ui.Transparent
					actionFg := ui.Hex(p.Muted)
					if selected {
						actionText = "↵ 复制"
						actionBg = ui.Hex(p.AccentSoft)
						actionFg = ui.Hex(p.AccentSoftText)
					}
					ui.Row(c).AlignItems(ui.Center).Padding(4, 10).Radius(6).Background(actionBg).Children(func() {
						ui.Text(c, actionText).FontSize(12).FontWeight(500).TextColor(actionFg)
					})
				})
			}
		})
	})
}

func keyHint(c *ui.Context, key, label string, p theme.Colors) {
	ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
		kbdChip(c, key, p)
		ui.Text(c, label).FontSize(11).TextColor(ui.Hex(p.Muted))
	})
}
