package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/Xuzeipan/silta/desktop/internal/theme"
	"github.com/Xuzeipan/silta/desktop/internal/updater"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const appVersion = "0.3.0"

func (a *app) showUpdates() {
	a.settingsTab = "about"
	if a.settings == nil || a.settings.IsDestroyed() {
		a.openSettings()
	} else {
		a.settings.Show()
		a.settings.Focus()
		a.settings.Invalidate()
	}
}

func (a *app) checkForUpdate(silent bool) {
	if !silent {
		a.showUpdates()
	}
	if a.updateState == "checking" || a.updateState == "downloading" || a.updateState == "installing" {
		return
	}
	a.updateState, a.updateError = "checking", ""
	a.invalidateAll()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		release, found, err := updater.Check(ctx, nil, appVersion)
		mygo.RunOnMain(func() {
			if !a.quitting && a.updateState == "checking" {
				a.finishUpdateCheck(release, found, err, silent)
			}
		})
	}()
}

func (a *app) finishUpdateCheck(release updater.Release, found bool, err error, silent bool) {
	if err != nil {
		a.updateState = "error"
		a.updateError = "检查更新失败：" + err.Error()
		log.Printf("silta: update check: %v", err)
	} else if !found {
		a.updateState = "current"
		a.updateError = ""
	} else {
		a.updateRelease = release
		a.updateState = "available"
		a.updateError = ""
		// Never reset an open settings draft when a startup check completes.
		if silent && a.settings == nil {
			a.showUpdates()
		}
	}
	a.invalidateAll()
}

func (a *app) startUpdate() {
	if a.updateState != "available" || a.updateRelease.TagName == "" {
		return
	}
	asset, err := updater.SelectAsset(a.updateRelease, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		a.updateState, a.updateError = "error", "下载更新失败："+err.Error()
		a.invalidateAll()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.updateCancel = cancel
	a.updateState, a.updateError, a.updateProgress = "downloading", "", 0
	a.invalidateAll()
	go func() {
		defer cancel()
		last := -1
		path, err := updater.Download(ctx, nil, asset, func(done, total int64) {
			if total <= 0 || int(done*100/total) == last {
				return
			}
			last = int(done * 100 / total)
			mygo.RunOnMain(func() {
				if ctx.Err() == nil && a.updateState == "downloading" {
					a.updateProgress = float64(done) / float64(total)
					a.invalidateAll()
				}
			})
		})
		if err != nil {
			mygo.RunOnMain(func() {
				if ctx.Err() != nil {
					a.updateState, a.updateError = "cancelled", "已取消更新"
				} else {
					a.updateState, a.updateError = "error", "下载更新失败："+err.Error()
				}
				a.updateCancel = nil
				a.invalidateAll()
			})
			return
		}
		exe, exeErr := os.Executable()
		if exeErr != nil {
			mygo.RunOnMain(func() {
				a.updateState, a.updateError = "error", "更新失败：无法定位当前程序"
				a.updateCancel = nil
				a.invalidateAll()
			})
			_ = os.Remove(path)
			return
		}
		install := false
		mygo.RunOnMain(func() {
			a.updateCancel = nil
			if ctx.Err() != nil || a.quitting {
				a.updateState = "cancelled"
				a.invalidateAll()
				return
			}
			install = true
			a.updateState = "installing"
			a.updateProgress = 1
			a.invalidateAll()
		})
		if !install {
			_ = os.Remove(path)
			return
		}
		if err := updater.Install(path, exe, os.Getpid()); err != nil {
			mygo.RunOnMain(func() {
				a.updateState, a.updateError = "error", "安装更新失败："+err.Error()
				a.updateCancel = nil
				a.invalidateAll()
			})
			_ = os.Remove(path)
			return
		}
		// Install has already extracted the payload into its own staging directory.
		_ = os.Remove(path)
		mygo.RunOnMain(func() {
			a.updateCancel = nil
			a.quitting = true
			mygo.App.Quit()
		})
	}()
}

func (a *app) cancelUpdate() {
	if a.updateCancel != nil {
		a.updateCancel()
		a.updateCancel = nil
	}
	if a.updateState == "available" || a.updateState == "checking" {
		a.updateState = "cancelled"
		a.updateError = "已取消更新"
		a.invalidateAll()
	}
}

func (a *app) updateView(c *ui.Context, p theme.Colors) {
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		switch a.updateState {
		case "checking":
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Spinner(c).TextColor(ui.Hex(p.Accent))
				ui.Text(c, "正在检查新版本…").FontSize(12).TextColor(ui.Hex(p.Label))
			})
		case "available":
			ui.Text(c, fmt.Sprintf("发现新版本 v%s", a.updateRelease.TagName)).FontSize(13).FontWeight(600).TextColor(ui.Hex(p.Accent))
			if a.updateRelease.Name != "" {
				ui.Text(c, a.updateRelease.Name).FontSize(12).TextColor(ui.Hex(p.Label)).Wrap()
			}
			ui.Text(c, "更新会下载对应平台安装包，安装完成后自动重启。你的配置和 API Key 会保留在本机。").FontSize(12).LineHeight(1.55).TextColor(ui.Hex(p.Label)).Wrap()
			ui.Row(c).Gap(10).Children(func() {
				if ui.PrimaryButton(c.Key("update-install"), "下载并安装").Clicked() {
					a.startUpdate()
				}
				if ui.Button(c.Key("update-cancel"), "稍后").Clicked() {
					a.cancelUpdate()
				}
			})
		case "downloading":
			ui.Text(c, "正在下载更新…").FontSize(13).FontWeight(600).TextColor(ui.Hex(p.Text))
			ui.Progress(c, a.updateProgress).FillWidth()
			ui.Text(c, fmt.Sprintf("已完成 %.0f%%", a.updateProgress*100)).FontSize(12).TextColor(ui.Hex(p.Label))
			if ui.Button(c.Key("update-cancel-download"), "取消下载").Clicked() {
				a.cancelUpdate()
			}
		case "installing":
			ui.Text(c, "正在安装更新，完成后会自动重启…").FontSize(13).TextColor(ui.Hex(p.Label))
			ui.Progress(c, 1).FillWidth()
		case "current":
			ui.Text(c, "当前已是最新版本。").FontSize(12).TextColor(ui.Hex(p.Label))
			if ui.Button(c.Key("update-again"), "再次检查").Clicked() {
				a.checkForUpdate(false)
			}
		case "cancelled":
			ui.Text(c, "已取消更新，当前版本继续运行。").FontSize(12).TextColor(ui.Hex(p.Label))
			if ui.Button(c.Key("update-retry-cancel"), "重新检查").Clicked() {
				a.checkForUpdate(false)
			}
		case "error":
			ui.Text(c, a.updateError).FontSize(12).TextColor(ui.Hex(p.Error)).Wrap()
			if ui.Button(c.Key("update-retry-error"), "重试").Clicked() {
				a.checkForUpdate(false)
			}
		default:
			if ui.Button(c.Key("update-check"), "检查更新").Clicked() {
				a.checkForUpdate(false)
			}
		}
		if a.updateState == "available" && strings.TrimSpace(a.updateRelease.Body) != "" {
			ui.Text(c, a.updateRelease.Body).FontSize(11).LineHeight(1.5).TextColor(ui.Hex(p.Muted)).Wrap()
		}
	})
}
