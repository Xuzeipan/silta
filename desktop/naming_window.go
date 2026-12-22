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

var sliderSpring = ui.Animation{
	Spring: ui.SpringOptions{
		Duration: 240 * time.Millisecond,
		Bounce:   0,
	},
}

type namingWindow struct {
	win                 *mygo.Window
	inputHandle         ui.Handle
	input, kind, format string
	items               []naming.Candidate
	selected            int
	hoveredRow          int // 1-based hovered candidate index; 0 means none
	sliderReady         bool
	generation          int
	pinned              bool
	fromCache           bool
	showHistory         bool
	pendingSelectAll    bool
	message             string
	cancel              context.CancelFunc
}

func (a *app) openNaming(prefill bool) {
	if a.names != nil && a.names.win != nil && !a.names.win.IsDestroyed() {
		n := a.names
		if prefill {
			if sel := strings.TrimSpace(namingSelection()); sel != "" && sel != strings.TrimSpace(n.input) {
				n.applyInput(a, sel)
			}
		}
		n.showHistory = false
		n.pendingSelectAll = true
		n.win.SetAlwaysOnTop(n.pinned)
		n.win.Show()
		n.win.Focus()
		n.win.Invalidate()
		return
	}

	n := &namingWindow{
		kind:   a.cfg.NamingType,
		pinned: true,
	}
	if !slices.Contains(naming.Types, n.kind) {
		n.kind = "变量"
	}
	n.format = naming.DefaultFormat(n.kind)
	if prefill {
		if sel := strings.TrimSpace(namingSelection()); sel != "" {
			n.applyInput(a, sel)
		}
	}
	n.pendingSelectAll = true
	a.names = n
	n.win = mygo.NewWindow(mygo.WindowOptions{
		Title:             "Silta · 智能命名",
		TitleBarStyle:     mygo.TitleBarHidden,
		HideWindowButtons: true,
		AlwaysOnTop:       true,
		Width:             640,
		Height:            470,
		MinWidth:          580,
		MinHeight:         400,
		UseContentSize:    true,
		Content:           ui.View(func(c *ui.Context) { n.view(c, a, n.hide) }),
	})
	n.win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			n.hide()
		}
	})
	n.win.OnClosed(func() {
		n.clear()
		if a.names == n {
			a.names = nil
		}
	})
	n.win.Focus()
}

func (n *namingWindow) cancelRequest() {
	if n.cancel != nil {
		n.cancel()
		n.cancel = nil
	}
}

// hide dismisses the command palette while preserving the current input and
// generated candidates in memory so reopening via shortcut costs zero tokens.
func (n *namingWindow) hide() {
	n.cancelRequest()
	n.showHistory = false
	if n.win != nil {
		n.win.Hide()
	}
}

func (n *namingWindow) clear() {
	n.cancelRequest()
	n.items = nil
	n.selected = 0
	n.hoveredRow = 0
	n.sliderReady = false
	n.fromCache = false
	n.message = ""
}

// applyInput updates the draft input and immediately restores cached results
// if this (kind, input) pair already exists in the session memory store.
func (n *namingWindow) applyInput(a *app, text string) {
	n.input = text
	n.clear()
	if rec, ok := a.namingCache.Lookup(n.kind, text); ok {
		n.restoreRecord(rec, true)
	}
}

func (n *namingWindow) restoreRecord(rec namingRecord, markCached bool) {
	n.cancelRequest()
	n.input = rec.input
	n.kind = rec.kind
	if slices.Contains(naming.Formats, rec.format) {
		n.format = rec.format
	} else {
		n.format = naming.DefaultFormat(rec.kind)
	}
	n.items = slices.Clone(rec.items)
	n.selected = 0
	n.hoveredRow = 0
	n.sliderReady = false
	n.generation++
	n.fromCache = markCached
	n.showHistory = false
	n.message = ""
}

func (a *app) resetNaming() {
	if a.names != nil {
		a.names.cancelRequest()
		if a.names.win != nil {
			a.names.win.Invalidate()
		}
	}
}

func (n *namingWindow) generate(a *app, force bool) {
	if n.cancel != nil {
		return
	}
	n.clear()
	n.showHistory = false
	input, kind := strings.TrimSpace(n.input), n.kind
	if input == "" {
		n.message = "请先输入要命名的内容。"
		return
	}
	if !force {
		if rec, ok := a.namingCache.Lookup(kind, input); ok {
			n.restoreRecord(rec, true)
			return
		}
	}
	req := a.namingModelRequest()
	ctx, cancel := context.WithCancel(context.Background())
	n.cancel = cancel
	n.generation++
	n.sliderReady = false
	go func() {
		items, err := naming.GenerateStream(ctx, nil, req, kind, input, func(cand naming.Candidate) {
			if ctx.Err() != nil || n.win == nil {
				return
			}
			n.win.Update(func() {
				if ctx.Err() != nil {
					return
				}
				n.items = append(n.items, cand)
			})
		})
		if ctx.Err() != nil {
			return
		}
		if n.win == nil {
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
			n.fromCache = false
			n.items = items
			a.namingCache.Save(namingRecord{
				input:  input,
				kind:   kind,
				format: n.format,
				items:  items,
			})
		})
	}()
}

func (n *namingWindow) move(key ui.Key) bool {
	if len(n.items) == 0 || n.showHistory {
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
	model := strings.TrimSpace(a.cfg.Ollama.NamingModel)
	if model == "" {
		model = strings.TrimSpace(a.cfg.Ollama.Model)
	}
	if pres.ID == mode.Online {
		model = strings.TrimSpace(a.cfg.Online.NamingModel)
		if model == "" {
			model = strings.TrimSpace(a.cfg.Online.Model)
		}
	}
	base := pres.Channel
	if model != "" {
		base = pres.Corner + " · " + model
	}
	if n.fromCache && len(n.items) > 0 {
		return base + " · 缓存"
	}
	return base
}

func (n *namingWindow) view(c *ui.Context, a *app, closeWindow func()) {
	p := a.applyTheme(c)
	pres := mode.Present(a.cfg.Mode)

	c.OnWindowShortcut(0, ui.KeyEscape, func() {
		if n.showHistory && len(n.items) > 0 {
			n.showHistory = false
			return
		}
		closeWindow()
	})
	c.OnWindowShortcut(ui.Cmd, ui.KeyR, func() { n.generate(a, true) })
	formatKeys := []ui.Key{ui.Key1, ui.Key2, ui.Key3, ui.Key4, ui.Key5, ui.Key6}
	for i, key := range formatKeys {
		if i < len(naming.Formats) {
			fmtName := naming.Formats[i]
			c.OnWindowShortcut(ui.Cmd, key, func() {
				n.setFormat(a, fmtName)
			})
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
		if len(n.items) > 0 && !n.showHistory {
			copyAt(n.selected)
		} else {
			n.generate(a, false)
		}
	}

	ui.Column(c).Fill().Background(ui.Hex(p.Background)).Children(func() {
		// 1. Draggable top command input bar (16px / 20px breathing room)
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(16, 20).DragWindow().Children(func() {
			ui.Text(c, "⌘").Font("monospace").FontSize(14).Bold().TextColor(ui.Hex(p.Accent))
			entry := ui.TextInputBase(c.Key("intent"), &n.input).
				Bind(&n.inputHandle).
				Grow(1).AutoFocus().FontSize(15).FontWeight(500).
				TextColor(ui.Hex(p.Text)).
				Placeholder("输入中文意图，回车生成英文命名…")
			entry.OnTextKey(func(k ui.TextKey) bool { return k.Mods == 0 && n.move(k.Key) })
			if n.pendingSelectAll {
				n.pendingSelectAll = false
				n.inputHandle.SelectAll(c)
			}
			if entry.Changed() {
				n.clear()
				n.showHistory = false
			}
			if entry.Submitted() {
				submit()
			}
			if strings.TrimSpace(n.input) != "" {
				clearBtn := ui.ButtonBase(c.Key("clear-input")).Size(22, 22).Center().Radius(999).
					Background(ui.Hex(p.Surface)).Tooltip("清空输入")
				if clearBtn.Clicked() {
					n.input = ""
					n.clear()
					n.showHistory = false
					n.inputHandle.Focus(c)
				}
				clearBtn.Children(func() {
					ui.Text(c, "×").FontSize(13).TextColor(ui.Hex(p.Muted))
				})
			}
			n.pinToggle(c, p)
			modeBadge(c, pres, p)
		})

		ui.Divider(c)

		// 2. Secondary control bar: Type select + gliding format pills + action CTA
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(10, 20).Background(ui.Hex(p.Subtle)).Children(func() {
			if ui.Select(c.Key("kind"), &n.kind, naming.Types).Width(104).Changed() {
				n.clear()
				n.showHistory = false
				n.format = naming.DefaultFormat(n.kind)
				a.cfg.NamingType = n.kind
				a.draft.NamingType = n.kind
				if config.Save(a.dir, a.cfg) != nil {
					n.message = "未能保存命名偏好。"
				} else if rec, ok := a.namingCache.Lookup(n.kind, n.input); ok {
					n.restoreRecord(rec, true)
				}
			}

			n.formatControl(c, a, p)

			ui.Box(c).Grow(1)

			label := "生成"
			forceRegen := false
			if n.cancel != nil {
				label = "生成中…"
			} else if len(n.items) > 0 {
				label = "重新生成"
				forceRegen = true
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
				n.generate(a, forceRegen)
			}
		})

		ui.Divider(c)

		if len(n.items) > 0 && !n.showHistory {
			c.OnWindowShortcut(0, ui.KeyEnter, submit)
			c.OnWindowShortcut(0, ui.KeyDown, func() { n.move(ui.KeyDown) })
			c.OnWindowShortcut(0, ui.KeyUp, func() { n.move(ui.KeyUp) })
		}

		// 3. Body: loading / error / recent history / empty guidance / candidate rows
		n.bodyView(c, a, pres, p, copyAt)

		ui.Divider(c)

		// 4. Footer status bar
		recent := a.namingCache.Recent()
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Padding(10, 20).Background(ui.Hex(p.Subtle)).Children(func() {
			ui.Text(c, n.activeModelLabel(a)).Font("monospace").FontSize(12).TextColor(ui.Hex(p.Muted)).MaxLines(1).Grow(1).Shrink(1)
			if len(recent) > 0 {
				histLabel := fmt.Sprintf("最近 %d", len(recent))
				if n.showHistory && len(n.items) > 0 {
					histLabel = "返回结果"
				}
				histBg := ui.Hex(p.Surface)
				histFg := ui.Hex(p.Label)
				if n.showHistory {
					histBg = ui.Hex(p.AccentSoft)
					histFg = ui.Hex(p.AccentSoftText)
				}
				histBtn := ui.ButtonBase(c.Key("toggle-history")).AlignItems(ui.Center).
					Padding(3, 9).Radius(6).Background(histBg).Border(1, ui.Hex(p.Border))
				if histBtn.Clicked() {
					n.showHistory = !n.showHistory
				}
				histBtn.Children(func() {
					ui.Text(c, histLabel).FontSize(11).FontWeight(500).TextColor(histFg)
				})
			}
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				keyHint(c, "↑↓", "选择", p)
				keyHint(c, "⌘1-6", "格式", p)
				keyHint(c, "↵", "复制", p)
				keyHint(c, "Esc", "收起", p)
			})
		})
	})
}

func (n *namingWindow) pinToggle(c *ui.Context, p theme.Colors) {
	bg := ui.Hex(p.Surface)
	fg := ui.Hex(p.Muted)
	border := ui.Hex(p.Border)
	tip := "点击置顶窗口，防止被其他应用遮挡"
	if n.pinned {
		bg = ui.Hex(p.AccentSoft)
		fg = ui.Hex(p.AccentSoftText)
		border = ui.Transparent
		tip = "已置顶：点击窗口外不会收起，按 Esc 隐藏"
	}
	btn := ui.ButtonBase(c.Key("pin-window")).AlignItems(ui.Center).Padding(4, 9).Radius(999).
		Background(bg).Border(1, border).Tooltip(tip)
	if btn.Clicked() {
		n.pinned = !n.pinned
		if n.win != nil {
			n.win.SetAlwaysOnTop(n.pinned)
		}
	}
	btn.Children(func() {
		ui.Text(c, "置顶").FontSize(11).FontWeight(500).TextColor(fg)
	})
}

func (n *namingWindow) formatControl(c *ui.Context, a *app, p theme.Colors) {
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
		n.setFormat(a, naming.Formats[selectedIdx])
	}
}

func (n *namingWindow) setFormat(a *app, format string) {
	n.format = format
	// Only successful generation may create a record or replace candidates.
	if n.cancel != nil || len(n.items) == 0 {
		return
	}
	if rec, ok := a.namingCache.Lookup(n.kind, n.input); ok {
		rec.format = format
		a.namingCache.Save(rec)
	}
}

func (n *namingWindow) bodyView(c *ui.Context, a *app, pres mode.Presentation, p theme.Colors, copyAt func(int)) {
	if n.cancel != nil && len(n.items) == 0 {
		ui.Column(c).Grow(1).FillWidth().Center().Padding(24).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
				ui.Spinner(c).TextColor(ui.Hex(p.Accent))
				ui.Text(c, "正在通过 "+pres.Channel+" 生成「"+n.kind+"」候选…").FontSize(13).TextColor(ui.Hex(p.Label))
			})
		})
		return
	}

	recent := a.namingCache.Recent()
	if n.showHistory && len(recent) > 0 {
		n.historyView(c, a, p, recent)
		return
	}

	if n.message != "" && len(n.items) == 0 {
		ui.Column(c).Grow(1).FillWidth().Padding(16, 20).Children(func() {
			ui.Column(c).FillWidth().Padding(16).Gap(10).Radius(10).
				Background(ui.Hex(p.ErrorFill)).Border(1, ui.Hex(p.Border)).Children(func() {
				ui.Text(c, n.message).FontSize(13).LineHeight(1.65).TextColor(ui.Hex(p.Error)).Wrap()
				ui.Row(c).Children(func() {
					if ui.Button(c.Key("retry-inline"), "重试生成").Clicked() {
						n.generate(a, true)
					}
				})
			})
		})
		return
	}

	if len(n.items) == 0 {
		if len(recent) > 0 {
			n.historyView(c, a, p, recent)
			return
		}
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
			list := ui.Column(c.Key(fmt.Sprintf("cand-list-%d", n.generation))).FillWidth().Gap(6)
			list.Children(func() {
				rows := make([]ui.Element, len(n.items))
				hoveredRow := 0
				for i := range n.items {
					rowKey := fmt.Sprintf("cand-%d-%d", n.generation, i)
					delay := time.Duration(i) * 35 * time.Millisecond
					if n.cancel != nil {
						delay = 0
					}
					row := ui.ButtonBase(c.Key(rowKey)).FillWidth().AlignItems(ui.Center).
						Padding(12, 16).Gap(14).Radius(10).
						Transition(ui.ElementTransition{
							Animation: &ui.Animation{
								Delay:  delay,
								Spring: ui.Smooth.Spring,
							},
							Enter: &ui.Motion{Y: 7, Opacity: 0},
						})
					if row.Hovered() {
						hoveredRow = i + 1
					}
					rows[i] = row
				}
				if hoveredRow != n.hoveredRow {
					n.hoveredRow = hoveredRow
					if hoveredRow > 0 {
						n.selected = hoveredRow - 1
					}
				}
				if n.selected < 0 || n.selected >= len(n.items) {
					n.selected = 0
				}

				listRect := list.LayoutBounds()
				targetRect := rows[n.selected].LayoutBounds()
				hasBounds := listRect.H > 0 && targetRect.H > 0

				var sliderY, sliderH float32
				if hasBounds {
					targetY := targetRect.Y - listRect.Y
					targetH := targetRect.H
					if !n.sliderReady {
						sliderY = list.Jump("sliderY", targetY)
						sliderH = list.Jump("sliderH", targetH)
						n.sliderReady = true
					} else {
						sliderY = list.AnimateTo("sliderY", targetY, sliderSpring)
						sliderH = list.AnimateTo("sliderH", targetH, sliderSpring)
					}
					// Single underlying highlight card at ZIndex(-1) inside list so it
					// glides cleanly underneath all rows and never covers row text.
					ui.Box(c.Key("cand-slider")).
						Absolute().Left(0).Right(0).Top(sliderY).Height(sliderH).ZIndex(-1).
						Radius(10).Background(ui.Hex(p.Surface)).Border(1, ui.Hex(p.Border))
				} else {
					c.Invalidate()
				}

				subtleColor := ui.Hex(p.Subtle)
				accentColor := ui.Hex(p.Accent)
				mutedColor := ui.Hex(p.Muted)
				accentTextColor := ui.Hex(p.AccentText)
				borderColor := ui.Hex(p.Border)
				accentSoftColor := ui.Hex(p.AccentSoft)
				accentSoftTextColor := ui.Hex(p.AccentSoftText)

				for i, item := range n.items {
					var glow float32
					if hasBounds {
						rr := rows[i].LayoutBounds()
						if rr.H > 0 {
							rowY := rr.Y - listRect.Y
							glow = coverageGlow(verticalCoverage(sliderY, sliderH, rowY, rr.H))
						}
					} else if i == n.selected {
						glow = 1
					}

					rows[i].Children(func() {
						if !hasBounds && i == n.selected {
							ui.Box(c.Key("cand-slider-init")).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(-1).
								Radius(10).Background(ui.Hex(p.Surface)).Border(1, borderColor)
						}

						// Index pill 1..5 smoothly sweeps in Oklab as the highlight box covers this row.
						numBg := subtleColor.MixOklab(accentColor, glow)
						numFg := mutedColor.MixOklab(accentTextColor, glow)
						numBorder := borderColor.MixOklab(accentColor.Alpha(0), glow)
						ui.Row(c).Size(24, 24).Center().Radius(6).Background(numBg).Border(1, numBorder).Children(func() {
							ui.Text(c, strconv.Itoa(i+1)).Font("monospace").FontFeatures("tnum").FontSize(12).FontWeight(600).TextColor(numFg)
						})

						// Identifier + explanation
						ui.Column(c).Grow(1).Gap(4).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
								ui.Text(c, item.Format(n.format)).Font("monospace").FontSize(14).FontWeight(600).
									TextColor(ui.Hex(p.Text)).Wrap()
								if i == 0 {
									ui.Row(c).AlignItems(ui.Center).Padding(2, 8).Radius(999).Background(accentSoftColor).Children(func() {
										ui.Text(c, "推荐").FontSize(11).FontWeight(500).TextColor(accentSoftTextColor)
									})
								}
							})
							if item.Explanation != "" {
								ui.Text(c, item.Explanation).FontSize(12).LineHeight(1.62).TextColor(ui.Hex(p.Label)).Wrap()
							}
						})

						// Right copy affordance follows the same physical coverage glow.
						actionText := "复制"
						if glow >= 0.5 {
							actionText = "↵ 复制"
						}
						actionBg := accentSoftColor.Alpha(glow)
						actionFg := mutedColor.MixOklab(accentSoftTextColor, glow)
						ui.Row(c).AlignItems(ui.Center).Padding(4, 10).Radius(6).Background(actionBg).Children(func() {
							ui.Text(c, actionText).FontSize(12).FontWeight(500).TextColor(actionFg)
						})
					})
					if rows[i].Clicked() {
						n.selected = i
						copyAt(i)
					}
				}
			})
			if n.cancel != nil {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(6, 16).Children(func() {
					ui.Spinner(c).TextColor(ui.Hex(p.Accent))
					ui.Text(c, "正在继续生成更多候选，可直接选择当前结果…").FontSize(12).TextColor(ui.Hex(p.Muted))
				})
			}
		})
	})
}

func (n *namingWindow) historyView(c *ui.Context, a *app, p theme.Colors, recent []namingRecord) {
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Padding(14, 16).Gap(8).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Padding(0, 4, 2, 4).Children(func() {
				ui.Text(c, "最近命名 · 本次运行内存缓存（点选恢复不消耗 Token）").FontSize(12).TextColor(ui.Hex(p.Muted)).Grow(1)
				clearAll := ui.ButtonBase(c.Key("clear-history")).Padding(2, 8).Radius(6)
				if clearAll.Clicked() {
					a.namingCache.Clear()
					n.showHistory = false
				}
				clearAll.Children(func() {
					ui.Text(c, "清空记录").FontSize(11).TextColor(ui.Hex(p.Muted))
				})
			})
			for i, rec := range recent {
				topName := ""
				if len(rec.items) > 0 {
					topName = rec.items[0].Format(rec.format)
				}
				row := ui.ButtonBase(c.Key(fmt.Sprintf("hist-%d-%s", i, rec.input))).
					FillWidth().AlignItems(ui.Center).Padding(10, 14).Gap(10).Radius(10).
					Background(ui.Hex(p.Subtle)).Border(1, ui.Hex(p.Border))
				if row.Clicked() {
					n.restoreRecord(rec, true)
				}
				row.Children(func() {
					ui.Row(c).AlignItems(ui.Center).Padding(2, 8).Radius(6).Background(ui.Hex(p.Surface)).Children(func() {
						ui.Text(c, rec.kind).FontSize(11).FontWeight(500).TextColor(ui.Hex(p.Label))
					})
					ui.Text(c, rec.input).FontSize(13).FontWeight(500).TextColor(ui.Hex(p.Text)).Grow(1).Wrap()
					if topName != "" {
						ui.Text(c, topName).Font("monospace").FontSize(12).TextColor(ui.Hex(p.AccentSoftText))
					}
				})
			}
		})
	})
}

func verticalCoverage(sliderY, sliderH, rowY, rowH float32) float32 {
	if rowH <= 0 || sliderH <= 0 {
		return 0
	}
	top := max(sliderY, rowY)
	bottom := min(sliderY+sliderH, rowY+rowH)
	if bottom <= top {
		return 0
	}
	c := (bottom - top) / rowH
	if c > 1 {
		return 1
	}
	return c
}

// coverageGlow maps geometric overlap [0.55, 0.96] through a smoothstep curve
// so a row's badge and copy affordance begin illuminating only once the sliding
// highlight box genuinely sweeps over the majority of the row, reaching full
// intensity as it settles over the row.
func coverageGlow(coverage float32) float32 {
	const lo, hi float32 = 0.55, 0.96
	if coverage <= lo {
		return 0
	}
	if coverage >= hi {
		return 1
	}
	t := (coverage - lo) / (hi - lo)
	return t * t * (3 - 2*t)
}

func keyHint(c *ui.Context, key, label string, p theme.Colors) {
	ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
		kbdChip(c, key, p)
		ui.Text(c, label).FontSize(11).TextColor(ui.Hex(p.Muted))
	})
}
