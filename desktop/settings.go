package main

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Xuzeipan/silta/desktop/internal/mode"
	"github.com/Xuzeipan/silta/desktop/internal/naming"
	"github.com/Xuzeipan/silta/desktop/internal/ollama"
	"github.com/Xuzeipan/silta/desktop/internal/provider"
	"github.com/Xuzeipan/silta/desktop/internal/theme"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *app) openSettings() {
	a.resetSettingsDraft()
	a.modeIndex = modeIndex(a.cfg.Mode)
	a.paletteIndex = theme.Index(a.cfg.Theme)
	if a.settingsTab == "" {
		a.settingsTab = "general"
	}
	a.settingsErr = ""
	a.settingsSaved = false
	a.refreshOllama()
	if a.settings != nil && !a.settings.IsDestroyed() {
		a.settings.Show()
		a.settings.Focus()
		return
	}
	a.settings = mygo.NewWindow(mygo.WindowOptions{
		Title:          "Silta 设置",
		Width:          680,
		Height:         524,
		MinWidth:       600,
		MinHeight:      460,
		UseContentSize: true,
		Content:        ui.View(a.settingsView),
	})
	win := a.settings
	win.OnClosed(func() {
		if a.settings == win {
			a.invalidateOnlineDiscovery()
			a.settings = nil
		}
	})
}

func (a *app) settingsView(c *ui.Context) {
	p := a.applyTheme(c)
	if a.settingsTab == "" {
		a.settingsTab = "general"
	}

	ui.Column(c).Fill().Background(ui.Hex(p.Background)).Children(func() {
		// Main split: native MyGo Sidebar + right scrollable detail pane
		ui.Row(c).Grow(1).FillWidth().Children(func() {
			ui.Sidebar(c.Key("settings-nav"), &a.settingsTab, func() {
				ui.SidebarItem(c, "general", nil, "通用与快捷键")
				ui.SidebarItem(c, "models", nil, "模型与服务")
				ui.SidebarItem(c, "prefs", nil, "命名与偏好")
				ui.SidebarItem(c, "about", nil, "关于 Silta")
			}).Width(188).FillHeight().Background(ui.Hex(p.Sidebar)).Padding(12, 10)

			ui.Divider(c)

			ui.Scroll(c).Grow(1).FillHeight().Children(func() {
				ui.Column(c).Key("settings-pane-" + a.settingsTab).FillWidth().Padding(24).Gap(22).
					Transition(ui.ElementTransition{
						Duration: 170 * time.Millisecond,
						Ease:     ui.EaseOut,
						Enter:    &ui.Motion{Y: 5, Opacity: 0},
					}).Children(func() {
					switch a.settingsTab {
					case "models":
						a.settingsModelsTab(c, p)
					case "prefs":
						a.settingsPrefsTab(c, p)
					case "about":
						a.settingsAboutTab(c, p)
					default:
						a.settingsGeneralTab(c, p)
					}
				})
			})
		})

		ui.Divider(c)

		// Sticky bottom action footer
		a.settingsFooter(c, p)
	})
}

func (a *app) settingsGeneralTab(c *ui.Context, p theme.Colors) {
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		settingsHeading(c, "全局快捷键", "修改后点击右下角「保存更改」生效，两个入口快捷键保持独立。", p)
		sectionCard(c, p, 14, func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "划词翻译").FontSize(13).FontWeight(500).TextColor(ui.Hex(p.Text)).Grow(1)
					shortcutKeycaps(c, a.draft.Shortcut, p)
				})
				if ui.TextInput(c.Key("shortcut"), &a.draft.Shortcut).FillWidth().Placeholder("Option+Cmd+T").Changed() {
					a.settingsSaved = false
					a.settingsErr = ""
				}
			})

			ui.Divider(c)

			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, "智能命名").FontSize(13).FontWeight(500).TextColor(ui.Hex(p.Text)).Grow(1)
					shortcutKeycaps(c, a.draft.NamingShortcut, p)
				})
				if ui.TextInput(c.Key("naming-shortcut"), &a.draft.NamingShortcut).FillWidth().Placeholder("Option+Cmd+N").Changed() {
					a.settingsSaved = false
					a.settingsErr = ""
				}
			})
		})
	})

	ui.Column(c).FillWidth().Gap(12).Children(func() {
		if runtime.GOOS == "linux" {
			settingsHeading(c, "Linux 剪贴板模式", "这一版不从其他应用里直接读取选区。", p)
			sectionCard(c, p, 8, func() {
				ui.Text(c, "先在其他应用里复制英文，再按快捷键即可翻译剪贴板上的文字。默认 Option+Cmd+T 在 Linux 上对应 Alt+Super+T，可按桌面环境自行调整。").
					FontSize(12).LineHeight(1.68).TextColor(ui.Hex(p.Label)).Wrap()
			})
			return
		}

		settingsHeading(c, "系统权限", "用于读取光标选区与避让下一行代码，不抢占编辑器焦点。", p)
		sectionCard(c, p, 12, func() {
			trusted := accessibilityTrusted()
			dotColor := ui.Hex(p.Accent)
			statusTitle := "macOS 辅助功能权限 · 尚未授权"
			statusDesc := "请在「系统设置 → 隐私与安全性 → 辅助功能」中勾选 Silta（开发模式为 Silta Dev）。授权后如仍读不到，请退出重开一次。"
			if trusted {
				dotColor = ui.Hex(p.LocalDot)
				statusTitle = "macOS 辅助功能权限 · 已授权"
				statusDesc = "已可正常读取选区内容与屏幕矩形坐标。"
			}
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						ui.Box(c).Size(7, 7).Radius(999).Background(dotColor)
						ui.Text(c, statusTitle).FontSize(13).FontWeight(500).TextColor(ui.Hex(p.Text))
					})
					ui.Text(c, statusDesc).FontSize(12).LineHeight(1.65).TextColor(ui.Hex(p.Label)).Wrap()
				})
				if ui.Button(c.Key("open-privacy"), "打开系统设置").Clicked() {
					a.openPrivacy()
				}
			})
		})
	})
}

func (a *app) settingsModelsTab(c *ui.Context, p theme.Colors) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Column(c).Grow(1).Gap(4).Children(func() {
			ui.Text(c, "模型与服务").FontSize(14).FontWeight(600).TextColor(ui.Hex(p.Text))
			ui.Text(c, "翻译与命名共用配置，本地失败不回退在线。").FontSize(12).TextColor(ui.Hex(p.Label)).Wrap()
		})
		if ui.Segmented(c.Key("mode"), &a.modeIndex, "本地 Ollama", "在线接口").Label("模型模式").Changed() {
			a.setMode(indexMode(a.modeIndex))
		}
	})

	pres := mode.Present(a.cfg.Mode)
	if pres.ID == mode.Local {
		sectionCard(c, p, 14, func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Box(c).Size(7, 7).Radius(999).Background(ui.Hex(p.LocalDot))
				ui.Text(c, "本地 Ollama（当前启用）").FontSize(13).FontWeight(600).TextColor(ui.Hex(p.Text)).Grow(1)
				ui.Text(c, "数据不离开本机").FontSize(12).TextColor(ui.Hex(p.Muted))
			})
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				ui.Text(c, "接口地址").FontSize(12).TextColor(ui.Hex(p.Label))
				if ui.TextInput(c.Key("ollama-url"), &a.draft.Ollama.BaseURL).FillWidth().Placeholder("http://127.0.0.1:11434/v1").Changed() {
					a.settingsSaved = false
					a.settingsErr = ""
				}
			})
			ui.Row(c).FillWidth().Gap(12).Children(func() {
				ui.Column(c).Grow(1).Gap(6).Children(func() {
					ui.Text(c, "主模型名称").FontSize(12).TextColor(ui.Hex(p.Label))
					if ui.TextInput(c.Key("ollama-model"), &a.draft.Ollama.Model).FillWidth().Placeholder("qwen2.5:7b").Changed() {
						a.settingsSaved = false
						a.settingsErr = ""
					}
				})
				ui.Column(c).Grow(1).Gap(6).Children(func() {
					ui.Text(c, "命名专用快模型（可选）").FontSize(12).TextColor(ui.Hex(p.Label))
					if ui.TextInput(c.Key("ollama-naming-model"), &a.draft.Ollama.NamingModel).FillWidth().Placeholder("留空沿用主模型").Changed() {
						a.settingsSaved = false
						a.settingsErr = ""
					}
				})
			})
			ui.Divider(c)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Gap(3).Children(func() {
					ui.Text(c, "命名关闭深度思考").FontSize(13).FontWeight(500).TextColor(ui.Hex(p.Text))
					ui.Text(c, "对思考模型传 think=false，加快本地出词").FontSize(12).TextColor(ui.Hex(p.Label)).Wrap()
				})
				if ui.Switch(c.Key("ollama-naming-low-think"), &a.draft.NamingLowThink).Changed() {
					a.settingsSaved = false
					a.settingsErr = ""
				}
			})
			if a.ollamaMissing {
				ui.Column(c).FillWidth().Padding(12, 14).Radius(8).
					Background(ui.Hex(p.Background)).Border(1, ui.Hex(p.Border)).Children(func() {
					ui.Text(c, ollama.Guide).Font("monospace").FontSize(12).LineHeight(1.6).TextColor(ui.Hex(p.Label)).Wrap()
				})
			}
		})
		return
	}

	sectionCard(c, p, 14, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Box(c).Size(7, 7).Radius(999).Background(ui.Hex(p.OnlineDot))
			ui.Text(c, "OpenAI 兼容接口（当前启用）").FontSize(13).FontWeight(600).TextColor(ui.Hex(p.Text)).Grow(1)
			ui.Text(c, "不绑定特定服务商").FontSize(12).TextColor(ui.Hex(p.Muted))
		})
		selectedProviderName := provider.ByID(a.draft.Online.Provider).Name
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, "供应商").FontSize(12).TextColor(ui.Hex(p.Label))
			if ui.Select(c.Key("online-provider"), &selectedProviderName, provider.Names()).FillWidth().Changed() {
				selected := provider.ByName(selectedProviderName)
				a.setOnlineProvider(selected.ID)
				a.settingsSaved = false
				a.settingsErr = ""
			}
			selected := provider.ByID(a.draft.Online.Provider)
			if selected.ID == "custom" {
				if ui.TextInput(c.Key("online-url"), &a.draft.Online.BaseURL).FillWidth().Placeholder("https://api.example.com/v1").Changed() {
					a.onlineTargetChanged()
					a.settingsSaved = false
					a.settingsErr = ""
				}
			} else {
				ui.Text(c, selected.BaseURL).Font("monospace").FontSize(11).TextColor(ui.Hex(p.Muted)).Selectable().Wrap()
			}
		})
		ui.Row(c).FillWidth().Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				ui.Text(c, "模型名").FontSize(12).TextColor(ui.Hex(p.Label))
				model := a.draft.Online.Model
				models := a.onlineModels
				if len(models) > 0 {
					if ui.Select(c.Key("online-model-select"), &model, models).FillWidth().Changed() {
						a.draft.Online.Model = model
						a.settingsSaved = false
					}
				} else if ui.TextInput(c.Key("online-model"), &a.draft.Online.Model).FillWidth().Placeholder("点击右侧获取模型").Changed() {
					a.invalidateOnlineDiscovery()
					a.settingsSaved = false
					a.settingsErr = ""
				}
			})
			ui.Column(c).Grow(1).Gap(6).Children(func() {
				ui.Text(c, "API Key（仅存本机）").FontSize(12).TextColor(ui.Hex(p.Label))
				placeholder := "sk-…"
				if a.draft.Online.Provider == "magpie" {
					placeholder = "Magpie 网关无需填写"
				}
				if ui.TextInput(c.Key("online-key"), &a.draft.Online.APIKey).FillWidth().Password().Placeholder(placeholder).Changed() {
					a.onlineCredentialsChanged()
					a.settingsSaved = false
					a.settingsErr = ""
				}
			})
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
			if ui.Button(c.Key("fetch-online-models"), "获取模型").Clicked() {
				a.discoverOnlineModels()
			}
			if a.discovering {
				ui.Text(c, "正在获取模型…").FontSize(12).TextColor(ui.Hex(p.Label))
			} else if a.discoverErr != "" {
				color := p.Label
				if strings.Contains(a.discoverErr, "失败") || strings.Contains(a.discoverErr, "无法") || strings.Contains(a.discoverErr, "HTTP") {
					color = p.Error
				}
				ui.Text(c, a.discoverErr).FontSize(12).TextColor(ui.Hex(color)).Wrap()
			}
		})
		ui.Divider(c)
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, "命名专用快模型（可选，留空沿用主模型）").FontSize(12).TextColor(ui.Hex(p.Label))
			if len(a.onlineModels) > 0 {
				const inheritLabel = "沿用主模型"
				opts := make([]string, 0, len(a.onlineModels)+2)
				opts = append(opts, inheritLabel)
				opts = append(opts, a.onlineModels...)
				cur := strings.TrimSpace(a.draft.Online.NamingModel)
				if cur == "" {
					cur = inheritLabel
				} else if !slices.Contains(opts, cur) {
					opts = append(opts, cur)
				}
				if ui.Select(c.Key("online-naming-model-select"), &cur, opts).FillWidth().Changed() {
					if cur == inheritLabel {
						a.draft.Online.NamingModel = ""
					} else {
						a.draft.Online.NamingModel = cur
					}
					a.settingsSaved = false
					a.settingsErr = ""
				}
			} else if ui.TextInput(c.Key("online-naming-model"), &a.draft.Online.NamingModel).FillWidth().Placeholder("例如 deepseek/deepseek-flash 或 gpt-4o-mini").Changed() {
				a.settingsSaved = false
				a.settingsErr = ""
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, "命名降低思考深度").FontSize(13).FontWeight(500).TextColor(ui.Hex(p.Text))
				ui.Text(c, "优先速度，传 reasoning_effort=low（不支持时自动兼容）").FontSize(12).TextColor(ui.Hex(p.Label)).Wrap()
			})
			if ui.Switch(c.Key("online-naming-low-think"), &a.draft.NamingLowThink).Changed() {
				a.settingsSaved = false
				a.settingsErr = ""
			}
		})
	})
}

func (a *app) settingsPrefsTab(c *ui.Context, p theme.Colors) {
	dark := c.Theme().Dark

	ui.Column(c).FillWidth().Gap(12).Children(func() {
		settingsHeading(c, "界面配色", "三套 OKLCH 配色均自动跟随系统浅色或深色外观，切换立即生效。", p)
		ui.Row(c).FillWidth().Gap(10).Children(func() {
			for i, id := range theme.Palettes {
				swatch := theme.PaletteFor(id, dark)
				active := theme.Normalize(a.cfg.Theme) == id
				borderColor := ui.Hex(p.Border)
				bgColor := ui.Hex(p.Subtle)
				if active {
					borderColor = ui.Hex(p.Accent)
					bgColor = ui.Hex(p.Surface)
				}
				btn := ui.ButtonBase(c.Key("palette-"+id)).Grow(1).Padding(12, 14).Radius(10).
					Background(bgColor).Border(1, borderColor)
				if btn.Clicked() {
					a.setPalette(id)
				}
				btn.Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Box(c).Size(12, 12).Radius(999).Background(ui.Hex(swatch.Accent))
						ui.Text(c, theme.PaletteLabels[i]).FontSize(13).FontWeight(500).TextColor(ui.Hex(p.Text)).Grow(1)
						if active {
							ui.Text(c, "✓").FontSize(12).Bold().TextColor(ui.Hex(p.Accent))
						}
					})
				})
			}
		})
	})

	ui.Column(c).FillWidth().Gap(12).Children(func() {
		settingsHeading(c, "智能命名偏好", "与命令面板上次选择保持双向同步。", p)
		sectionCard(c, p, 12, func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Text(c, "默认命名类型").FontSize(13).FontWeight(500).TextColor(ui.Hex(p.Text))
					ui.Text(c, "打开智能命名面板时自动选中的类型").FontSize(12).TextColor(ui.Hex(p.Label))
				})
				selectedType := effectiveNamingType(a.draft.NamingType)
				if ui.Select(c.Key("pref-naming-type"), &selectedType, naming.Types).Width(140).Changed() {
					a.draft.NamingType = selectedType
					a.settingsSaved = false
					a.settingsErr = ""
				}
			})
		})
	})
}

func (a *app) settingsAboutTab(c *ui.Context, p theme.Colors) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(14).Children(func() {
		ui.Row(c).Size(48, 48).Center().Radius(12).Background(ui.Hex(p.AccentSoft)).Children(func() {
			ui.Text(c, "S").Font("monospace").FontSize(20).Bold().TextColor(ui.Hex(p.AccentSoftText))
		})
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, "Silta · v"+appVersion).FontSize(15).FontWeight(600).TextColor(ui.Hex(p.Text))
			ui.Text(c, "芬兰语意为「桥」，面向开发者的菜单栏翻译与智能命名工具").FontSize(12).TextColor(ui.Hex(p.Label)).Wrap()
		})
	})

	sectionCard(c, p, 10, func() {
		a.updateView(c, p)
		ui.Divider(c)
		ui.Text(c, "纯 Go 与 MyGo 原生构建，无 WebView，浮层采用非激活面板，不抢占编辑器光标。").
			FontSize(12).LineHeight(1.68).TextColor(ui.Hex(p.Label)).Wrap()
		ui.Text(c, "密码管理器 Concealed 剪贴板自动跳过；本地 Ollama 模式失败时绝不静默改走在线接口。").
			FontSize(12).LineHeight(1.68).TextColor(ui.Hex(p.Label)).Wrap()
		ui.Divider(c)
		ui.Text(c, filepath.Join(a.dir, "config.json")).Font("monospace").FontSize(12).TextColor(ui.Hex(p.Text)).Selectable().Wrap()
	})
}

func effectiveNamingType(v string) string {
	if slices.Contains(naming.Types, v) {
		return v
	}
	return "变量"
}

func (a *app) isSettingsDirty() bool {
	d := a.draft.Normalized()
	c := a.cfg.Normalized()
	d.NamingType = effectiveNamingType(d.NamingType)
	c.NamingType = effectiveNamingType(c.NamingType)
	return d != c
}

func (a *app) settingsFooter(c *ui.Context, p theme.Colors) {
	dirty := a.isSettingsDirty()
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Padding(12, 24).Background(ui.Hex(p.Subtle)).Children(func() {
		switch {
		case a.settingsErr != "":
			ui.Text(c, a.settingsErr).FontSize(12).TextColor(ui.Hex(p.Error)).Grow(1).Wrap()
		case dirty:
			ui.Text(c, "有未保存的更改").FontSize(12).FontWeight(500).TextColor(ui.Hex(p.Accent)).Grow(1)
		case a.settingsSaved:
			ui.Text(c, "✓ 已保存设置").FontSize(12).FontWeight(500).TextColor(ui.Hex(p.LocalText)).Grow(1)
		default:
			ui.Text(c, "所有配置与密钥仅保存在本机（0600）").FontSize(12).TextColor(ui.Hex(p.Muted)).Grow(1)
		}

		if dirty {
			if ui.Button(c.Key("reset-draft"), "还原").Clicked() {
				a.resetSettingsDraft()
				a.modeIndex = modeIndex(a.cfg.Mode)
				a.paletteIndex = theme.Index(a.cfg.Theme)
				a.settingsErr = ""
				a.settingsSaved = false
			}
		}
		if ui.PrimaryButton(c.Key("save-draft"), "保存更改").Clicked() {
			a.saveDraft()
		}
	})
}

func settingsHeading(c *ui.Context, title, subtitle string, p theme.Colors) {
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(ui.Hex(p.Text))
		if subtitle != "" {
			ui.Text(c, subtitle).FontSize(12).LineHeight(1.6).TextColor(ui.Hex(p.Label)).Wrap()
		}
	})
}
