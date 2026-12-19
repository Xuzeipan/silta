package main

import (
	"runtime"

	"github.com/Xuzeipan/silta/desktop/internal/mode"
	"github.com/Xuzeipan/silta/desktop/internal/ollama"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *app) openSettings() {
	a.draft = a.cfg
	a.modeIndex = modeIndex(a.cfg.Mode)
	a.refreshOllama()
	if a.settings != nil && !a.settings.IsDestroyed() {
		a.settings.Show()
		a.settings.Focus()
		return
	}
	a.settings = mygo.NewWindow(mygo.WindowOptions{
		Title:          "Silta 设置",
		Width:          480,
		Height:         680,
		UseContentSize: true,
		Content:        ui.View(a.settingsView),
	})
	win := a.settings
	win.OnClosed(func() {
		if a.settings == win {
			a.settings = nil
		}
	})
}

func (a *app) settingsView(c *ui.Context) {
	t := c.Theme()
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).Padding(20).Gap(14).Children(func() {
			ui.Text(c, "Silta").FontSize(22).Bold()
			ui.Text(c, "菜单栏翻译。一个快捷键翻译当前选区，英文原文留在剪贴板，浮层不抢走光标。").TextColor(t.Text)

			ui.Text(c, "翻译快捷键").Bold()
			ui.TextInput(c.Key("shortcut"), &a.draft.Shortcut).Placeholder("Option+Cmd+T")
			ui.Text(c, "现在是 "+prettyShortcut(a.cfg.Shortcut)+"。保存后生效。只有这一个翻译快捷键。").FontSize(12).TextColor(t.Text)

			ui.Text(c, "命名快捷键").Bold()
			ui.TextInput(c.Key("naming-shortcut"), &a.draft.NamingShortcut).Placeholder("Option+Cmd+N")
			ui.Text(c, "翻译与命名共用以下模型设置。").FontSize(12)
			ui.Text(c, "模型模式").Bold()
			if ui.Segmented(c.Key("mode"), &a.modeIndex, "本地", "在线").Changed() {
				a.setMode(indexMode(a.modeIndex))
			}
			pres := mode.Present(a.cfg.Mode)
			ui.Text(c, "当前是"+pres.Tray+"。菜单栏和浮层角标都显示「"+pres.Corner+"」。").FontSize(12).TextColor(t.Text)
			if pres.ID == mode.Local && a.ollamaMissing {
				ui.Text(c, ollama.Guide).TextColor(t.Text)
			}

			ui.Text(c, "Ollama").Bold()
			ui.Text(c, "地址").FontSize(12).TextColor(t.Text)
			ui.TextInput(c.Key("ollama-url"), &a.draft.Ollama.BaseURL).Placeholder("http://127.0.0.1:11434/v1")
			ui.Text(c, "模型名").FontSize(12).TextColor(t.Text)
			ui.TextInput(c.Key("ollama-model"), &a.draft.Ollama.Model).Placeholder("qwen2.5:7b")
			ui.Text(c, "本地模式只连接这里。Ollama 没启动或模型加载失败时，浮层显示错误，不会改用在线接口。").FontSize(12).TextColor(t.Text)

			ui.Text(c, "在线接口").Bold()
			ui.Text(c, "OpenAI 兼容的地址、模型和密钥，由你自己填写，不绑定某一家。").FontSize(12).TextColor(t.Text)
			ui.TextInput(c.Key("online-url"), &a.draft.Online.BaseURL).Placeholder("https://api.example.com/v1")
			ui.TextInput(c.Key("online-model"), &a.draft.Online.Model).Placeholder("模型名")
			ui.TextInput(c.Key("online-key"), &a.draft.Online.APIKey).Password().Placeholder("密钥只写在本机配置里")

			if a.settingsErr != "" {
				ui.Text(c, a.settingsErr).TextColor(t.Danger)
			}
			if ui.PrimaryButton(c, "保存").Clicked() {
				a.saveDraft()
			}

			if runtime.GOOS == "linux" {
				ui.Text(c, "Linux").Bold()
				ui.Text(c, "这一版不从其他应用里取选区。先复制英文，再按快捷键，浮层翻译剪贴板上的文字。默认快捷键 Option+Cmd+T 在 Linux 上是 Alt+Super+T。托盘菜单可以改快捷键和模式。本地模式失败时不会改用在线接口。").TextColor(t.Text)
			} else {
				ui.Text(c, "辅助功能").Bold()
				status := "尚未授权。没有它就读不到选区和选区在屏幕上的位置。"
				if accessibilityTrusted() {
					status = "已授权。"
				}
				ui.Text(c, status+" 系统设置 → 隐私与安全性 → 辅助功能，勾选 Silta（用 mygo dev 运行时，名字可能是 Silta Dev）。授权后如果仍读不到，退出再打开一次。").TextColor(t.Text)
				if ui.Button(c, "打开辅助功能设置").Clicked() {
					a.openPrivacy()
				}
			}

			ui.Text(c, "关于").Bold()
			ui.Text(c, "Silta 在芬兰语里是「桥」。这一版给徐泽鹏在自己的 Mac 上试用。浮层是 MyGo 的 Flyout，在 Mac 上是不激活的面板。隐藏的剪贴板（密码管理器的 Concealed 标记）不会被翻译。截图翻译、插件和历史列表不在这一版里。").FontSize(12).TextColor(t.Text)
		})
	})
}
