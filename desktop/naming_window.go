package main

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/Xuzeipan/silta/desktop/internal/config"
	"github.com/Xuzeipan/silta/desktop/internal/mode"
	"github.com/Xuzeipan/silta/desktop/internal/naming"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type namingWindow struct {
	win                 *mygo.Window
	input, kind, format string
	items               []naming.Candidate
	selected            int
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
		Title: "Silta · 智能命名", Width: 540, Height: 510, UseContentSize: true,
		Content: ui.View(func(c *ui.Context) { n.view(c, a, func() { n.win.Close() }) }),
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

func (n *namingWindow) view(c *ui.Context, a *app, closeWindow func()) {
	t := c.Theme()
	c.OnWindowShortcut(0, ui.KeyEscape, closeWindow)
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
	ui.Column(c).Fill().Padding(18).Gap(12).Children(func() {
		ui.Row(c).Gap(10).Children(func() {
			ui.Text(c, "智能命名").Bold().FontSize(20).Grow(1)
			ui.Text(c, mode.Present(a.cfg.Mode).Corner)
		})
		ui.Text(c, "描述用途，确认后发送给当前模型。").FontSize(13)
		entry := ui.TextInput(c.Key("intent"), &n.input).FillWidth().AutoFocus().Placeholder("例如，获取当前用户的订单列表")
		entry.OnTextKey(func(k ui.TextKey) bool { return k.Mods == 0 && n.move(k.Key) })
		if entry.Changed() {
			n.clear()
		}
		ui.Row(c).Gap(8).Children(func() {
			if ui.Select(c.Key("kind"), &n.kind, naming.Types).Width(125).Changed() {
				n.clear()
				n.format = naming.DefaultFormat(n.kind)
				a.cfg.NamingType = n.kind
				a.draft.NamingType = n.kind
				if config.Save(a.dir, a.cfg) != nil {
					n.message = "未能保存命名偏好。"
				}
			}
			ui.Select(c.Key("format"), &n.format, naming.Formats).Grow(1)
			label := "生成"
			if n.cancel != nil {
				label = "生成中…"
			} else if len(n.items) > 0 {
				label = "重新生成"
			} else if n.message != "" {
				label = "重试"
			}
			if ui.PrimaryButton(c, label).Clicked() {
				n.generate(a)
			}
		})
		if entry.Submitted() {
			submit()
		}
		if n.message != "" {
			ui.Text(c, n.message).TextColor(t.Danger).Wrap()
		}
		if len(n.items) > 0 {
			c.OnWindowShortcut(0, ui.KeyEnter, submit)
			c.OnWindowShortcut(0, ui.KeyDown, func() { n.move(ui.KeyDown) })
			c.OnWindowShortcut(0, ui.KeyUp, func() { n.move(ui.KeyUp) })
		}
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for i, item := range n.items {
					row := ui.Row(c.Key(strconv.Itoa(i))).FillWidth().Padding(10).Gap(8)
					if i == n.selected {
						row = row.Background(t.SurfacePressed)
					}
					row.Children(func() {
						ui.Column(c).Grow(1).Gap(3).Children(func() {
							ui.Text(c, item.Format(n.format)).Bold().Wrap()
							ui.Text(c, item.Explanation).FontSize(13).Wrap()
						})
						if i == 0 {
							ui.Text(c, "推荐").FontSize(12)
						}
						if ui.Button(c, "复制").Clicked() {
							copyAt(i)
						}
					})
				}
			})
		})
		ui.Text(c, "↑ ↓ 选择    Enter 生成或复制    Esc 取消").FontSize(12)
	})
}
