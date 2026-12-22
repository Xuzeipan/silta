package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/Xuzeipan/silta/desktop/internal/capture"
	"github.com/Xuzeipan/silta/desktop/internal/clip"
	"github.com/Xuzeipan/silta/desktop/internal/config"
	"github.com/Xuzeipan/silta/desktop/internal/kind"
	"github.com/Xuzeipan/silta/desktop/internal/mode"
	"github.com/Xuzeipan/silta/desktop/internal/ollama"
	"github.com/Xuzeipan/silta/desktop/internal/place"
	"github.com/Xuzeipan/silta/desktop/internal/prompt"
	"github.com/Xuzeipan/silta/desktop/internal/provider"
	"github.com/Xuzeipan/silta/desktop/internal/theme"
	"github.com/Xuzeipan/silta/desktop/internal/translate"
	"github.com/Xuzeipan/silta/desktop/internal/updater"
	"github.com/egoist/mygo"
)

const (
	phaseLoading     = "loading"
	phaseResult      = "result"
	phaseError       = "error"
	phaseConcealed   = "concealed"
	phaseEmpty       = "empty"
	phasePermission  = "permission"
	phaseUnsupported = "unsupported"
	phaseSwitched    = "switched"
)

// panel is what the flyout is showing. Mode labels are not stored here:
// the view reads the current mode, so the corner cannot drift from the
// menu bar.
type panel struct {
	phase    string
	full     bool
	original string
	body     string
	detail   string
}

type onlineTarget struct {
	providerID string
	baseURL    string
}

type app struct {
	dir            string
	cfg            config.Config
	draft          config.Config
	modeIndex      int
	paletteIndex   int
	settingsTab    string
	settingsErr    string
	settingsSaved  bool
	ollamaMissing  bool
	onlineModels   []string
	onlineTarget   onlineTarget
	discovering    bool
	discoverErr    string
	discoverSeq    int
	discoverCancel context.CancelFunc
	discoverMu     sync.Mutex

	tray       *mygo.Tray
	localItem  *mygo.MenuItem
	onlineItem *mygo.MenuItem
	anchor     *mygo.Window
	fly        *mygo.Window
	settings   *mygo.Window

	names          *namingWindow
	namingCache    namingStore
	quitting       bool
	updateRelease  updater.Release
	updateState    string
	updateError    string
	updateProgress float64
	updateCancel   context.CancelFunc
	panel          panel
	lastCapture    capture.Result
	copiedFlyout   bool
	job            int
	cancel         context.CancelFunc
	busy           bool
}

func newApp() *app { return &app{settingsTab: "general"} }

func (a *app) ready() {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Printf("silta: config directory: %v", err)
		dir = "."
	}
	a.dir = dir
	cfg, err := config.Load(dir)
	if err != nil {
		log.Printf("silta: config file could not be read, using defaults")
		cfg = config.Default()
	}
	a.cfg = cfg
	a.draft = cfg
	a.modeIndex = modeIndex(cfg.Mode)
	a.paletteIndex = theme.Index(cfg.Theme)
	a.refreshOllama()

	if err := a.bindShortcut(); err != nil {
		a.settingsErr = err.Error()
		log.Print(a.settingsErr)
	}
	a.makeTray()
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.quitting = true
	})
	mygo.Theme.OnUpdated(func() {
		if a.names != nil {
			a.names.win.Invalidate()
		}
		if a.fly != nil {
			a.fly.Invalidate()
		}
		if a.settings != nil {
			a.settings.Invalidate()
		}
	})
	a.checkForUpdate(true)
	if !accessibilityTrusted() && !a.cfg.PromptedPermission {
		a.cfg.PromptedPermission = true
		_ = config.Save(a.dir, a.cfg)
		promptTrust()
		a.openSettings()
	}
}

func (a *app) makeTray() {
	pres := mode.Present(a.cfg.Mode)
	var err error
	a.tray, err = mygo.NewTray(mygo.TrayOptions{
		Icon:           trayIcon(pres.ID == mode.Local),
		IconIsTemplate: true,
		ToolTip:        "Silta · " + pres.Tray,
	})
	if err != nil {
		log.Printf("silta: tray: %v", err)
		return
	}
	a.tray.SetTitle(pres.Tray)
	a.localItem = &mygo.MenuItem{
		Label: "本地", Type: mygo.MenuItemRadio, Checked: a.cfg.Mode == mode.Local,
		Click: func(*mygo.MenuItem, *mygo.Window) { a.setMode(mode.Local) },
	}
	a.onlineItem = &mygo.MenuItem{
		Label: "在线", Type: mygo.MenuItemRadio, Checked: a.cfg.Mode == mode.Online,
		Click: func(*mygo.MenuItem, *mygo.Window) { a.setMode(mode.Online) },
	}
	a.tray.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Label: "智能命名…", Click: func(*mygo.MenuItem, *mygo.Window) { a.openNaming(false) }},
		mygo.Separator(),
		a.localItem,
		a.onlineItem,
		mygo.Separator(),
		{Label: "设置…", Click: func(*mygo.MenuItem, *mygo.Window) { a.openSettings() }},
		{Label: "检查更新…", Click: func(*mygo.MenuItem, *mygo.Window) { a.checkForUpdate(false) }},
		{Label: "辅助功能权限…", Click: func(*mygo.MenuItem, *mygo.Window) { a.openPrivacy() }},
		mygo.Separator(),
		{Role: mygo.RoleQuit},
	}))
}

func (a *app) bindShortcut() error {
	mygo.GlobalShortcut.UnregisterAll()
	var errs []error
	if mygo.GlobalShortcut.Register(a.cfg.Shortcut, a.onShortcut) != nil {
		errs = append(errs, errors.New("翻译快捷键注册失败"))
	}
	if mygo.GlobalShortcut.Register(a.cfg.NamingShortcut, func() { a.openNaming(true) }) != nil {
		errs = append(errs, errors.New("命名快捷键注册失败，请检查快捷键冲突"))
	}
	return errors.Join(errs...)
}

func (a *app) onShortcut() {
	if a.busy {
		return
	}
	a.busy = true
	defer func() { a.busy = false }()
	primary := 0.0
	if d := mygo.Screen.PrimaryDisplay(); d.Bounds.Height > 0 {
		primary = float64(d.Bounds.Height)
	}
	a.present(grab(primary))
}

func (a *app) present(res capture.Result) {
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.job++
	id := a.job
	started := a.cfg.Mode
	a.copiedFlyout = false
	a.lastCapture = res
	switch res.Kind {
	case clip.Concealed:
		a.panel = panel{phase: phaseConcealed, body: "检测到密码管理器标记（ConcealedType）。Silta 不会读取、记录或发送这条内容，并已恢复原有剪贴板。"}
		a.openFlyout(res, 400, 176)
		return
	case capture.Permission:
		a.panel = panel{phase: phasePermission, body: "尚未获得辅助功能权限，读不到选中的文字。请在「系统设置 → 隐私与安全性 → 辅助功能」里勾选 Silta。"}
		a.openFlyout(res, 420, 224)
		return
	case capture.Unsupported:
		a.panel = panel{phase: phaseUnsupported, body: "这一版只在 macOS 上自动读取选区。"}
		a.openFlyout(res, 380, 168)
		return
	case clip.Empty:
		body := "没有读到选中的文字。在当前应用里选中英文，再按一次快捷键。"
		if runtime.GOOS == "linux" {
			body = "剪贴板是空的。在 Linux 上先复制要翻译的英文，再按快捷键。这一版不会从其他应用里直接取选区。"
		}
		a.panel = panel{phase: phaseEmpty, body: body}
		a.openFlyout(res, 400, 188)
		return
	}
	full := kind.Of(res.Text) == kind.Full
	w, h := placeSize(full, res.Text)
	a.panel = panel{phase: phaseLoading, full: full, original: res.Text, body: "正在翻译…"}
	a.openFlyout(res, w, h)
	req := a.modelRequest()
	req.System = prompt.System(kind.Of(res.Text))
	req.User = prompt.User(res.Text, res.Context)
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	fly := a.fly
	go func() {
		text, err := translate.Translate(ctx, nil, req)
		if fly == nil {
			return
		}
		fly.Update(func() {
			if a.job != id {
				return
			}
			if a.cfg.Mode != started {
				a.panel.phase = phaseSwitched
				a.panel.body = "模式已经切换。这一次的结果没有显示。再按快捷键，会只用现在的模式翻译。"
				a.panel.detail = ""
				return
			}
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				a.panel.phase = phaseError
				a.panel.body = err.Error()
				a.panel.detail = ""
				if started == mode.Local && a.ollamaMissing {
					a.panel.detail = ollama.Guide
				}
				return
			}
			a.panel.phase = phaseResult
			a.panel.body = text
			a.panel.detail = ""
		})
	}()
}

func placeSize(full bool, text string) (float64, float64) {
	return place.PanelSize(full, text)
}

func (a *app) retryFlyout() {
	if a.lastCapture.Text == "" {
		return
	}
	a.present(a.lastCapture)
}

func (a *app) setPalette(id string) {
	id = theme.Normalize(id)
	a.cfg.Theme = id
	a.draft.Theme = id
	a.paletteIndex = theme.Index(id)
	if err := config.Save(a.dir, a.cfg); err != nil {
		log.Printf("silta: could not save the theme")
	}
	a.invalidateAll()
}

func (a *app) invalidateAll() {
	if a.names != nil && a.names.win != nil {
		a.names.win.Invalidate()
	}
	if a.fly != nil {
		a.fly.Invalidate()
	}
	if a.settings != nil {
		a.settings.Invalidate()
	}
}

func (a *app) setMode(id string) {
	id = mode.Normalize(id)
	if id != a.cfg.Mode {
		a.resetNaming()
	}
	a.cfg.Mode = id
	a.draft.Mode = id
	a.modeIndex = modeIndex(id)
	if err := config.Save(a.dir, a.cfg); err != nil {
		log.Printf("silta: could not save the mode")
	}
	a.refreshOllama()
	a.syncChrome()
	a.invalidateAll()
}

func (a *app) syncChrome() {
	pres := mode.Present(a.cfg.Mode)
	if a.tray != nil {
		_ = a.tray.SetIcon(trayIcon(pres.ID == mode.Local), true)
		a.tray.SetTitle(pres.Tray)
		a.tray.SetToolTip("Silta · " + pres.Tray)
	}
	if a.localItem != nil {
		a.localItem.SetChecked(pres.ID == mode.Local)
	}
	if a.onlineItem != nil {
		a.onlineItem.SetChecked(pres.ID == mode.Online)
	}
}

func (a *app) refreshOllama() {
	_, ok := ollama.Find()
	a.ollamaMissing = !ok
}

func (a *app) saveDraft() {
	a.settingsSaved = false
	if err := config.Validate(a.draft); err != nil {
		a.settingsErr = err.Error()
		return
	}
	previous := a.cfg
	a.draft.Mode = mode.Normalize(indexMode(a.modeIndex))
	a.draft.Theme = theme.Normalize(theme.ByIndex(a.paletteIndex))
	a.cfg = a.draft.Normalized()
	a.draft = a.cfg
	changed := previous.Shortcut != a.cfg.Shortcut || previous.NamingShortcut != a.cfg.NamingShortcut
	if changed {
		if err := a.bindShortcut(); err != nil {
			a.cfg = previous
			_ = a.bindShortcut()
			a.settingsErr = err.Error()
			return
		}
	}
	if err := config.Save(a.dir, a.cfg); err != nil {
		a.cfg = previous
		if changed {
			_ = a.bindShortcut()
		}
		a.settingsErr = "设置没有保存。"
		return
	}
	a.resetNaming()
	a.settingsErr = ""
	a.settingsSaved = true
	a.refreshOllama()
	a.syncChrome()
	a.invalidateAll()
}

func (a *app) openPrivacy() {
	promptTrust()
	urls := []string{
		"x-apple.systempreferences:com.apple.settings.PrivacySecurity.extension?Privacy_Accessibility",
		"x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility",
	}
	var last error
	for _, u := range urls {
		if err := mygo.Shell.OpenExternal(u); err == nil {
			return
		} else {
			last = err
		}
	}
	if last != nil {
		a.settingsErr = "没有打开系统设置。请自己打开「隐私与安全性 → 辅助功能」，勾选 Silta。"
		if a.settings != nil {
			a.settings.Invalidate()
		}
	}
}

func modeIndex(id string) int {
	if id == mode.Online {
		return 1
	}
	return 0
}

func indexMode(i int) string {
	if i == 1 {
		return mode.Online
	}
	return mode.Local
}

func (a *app) modelRequest() translate.Request {
	cfg := a.cfg
	key := cfg.Online.APIKey
	if cfg.Online.Provider == "magpie" && key == "" {
		key = "magpie"
	}
	return translate.Request{
		Mode:   cfg.Mode,
		Local:  translate.Endpoint{BaseURL: cfg.Ollama.BaseURL, Model: cfg.Ollama.Model},
		Online: translate.Endpoint{BaseURL: cfg.Online.BaseURL, Model: cfg.Online.Model, APIKey: key},
	}
}

func (a *app) namingModelRequest() translate.Request {
	req := a.modelRequest()
	if m := strings.TrimSpace(a.cfg.Ollama.NamingModel); m != "" {
		req.Local.Model = m
	}
	if m := strings.TrimSpace(a.cfg.Online.NamingModel); m != "" {
		req.Online.Model = m
	}
	if a.cfg.NamingLowThink {
		req.OllamaNoThink = true
		req.ReasoningEffort = "low"
	}
	return req
}

func (a *app) resetSettingsDraft() {
	a.invalidateOnlineDiscovery()
	a.draft = a.cfg
	a.onlineTarget = onlineTarget{
		providerID: a.draft.Online.Provider,
		baseURL:    a.draft.Online.BaseURL,
	}
}

func (a *app) setOnlineProvider(id string) {
	selected := provider.ByID(id)
	baseURL := a.draft.Online.BaseURL
	if selected.BaseURL != "" {
		baseURL = selected.BaseURL
	}
	a.draft.Online.Provider = selected.ID
	a.draft.Online.BaseURL = baseURL
	a.onlineTargetChanged()
}

func (a *app) onlineTargetChanged() {
	target := onlineTarget{
		providerID: a.draft.Online.Provider,
		baseURL:    a.draft.Online.BaseURL,
	}
	if target == a.onlineTarget {
		return
	}
	a.onlineTarget = target
	a.draft.Online.APIKey = ""
	a.draft.Online.Model = ""
	a.draft.Online.NamingModel = ""
	a.invalidateOnlineDiscovery()
}

func (a *app) onlineCredentialsChanged() {
	a.invalidateOnlineDiscovery()
}

func (a *app) invalidateOnlineDiscovery() {
	a.discoverMu.Lock()
	a.discoverSeq++
	cancel := a.discoverCancel
	a.discoverCancel = nil
	a.discovering = false
	a.discoverMu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.onlineModels = nil
	a.discoverErr = ""
}

func (a *app) completeOnlineDiscovery(seq int, models []string, err error) bool {
	a.discoverMu.Lock()
	defer a.discoverMu.Unlock()
	if seq != a.discoverSeq {
		return false
	}
	a.discovering = false
	a.discoverCancel = nil
	if err != nil {
		a.discoverErr = err.Error()
		return true
	}
	if len(models) == 0 {
		a.discoverErr = "供应商没有返回可用模型"
		return true
	}
	a.onlineModels = models
	a.discoverErr = "已获取 " + fmt.Sprint(len(models)) + " 个模型"
	if a.draft.Online.Model == "" || !slices.Contains(models, a.draft.Online.Model) {
		a.draft.Online.Model = models[0]
	}
	return true
}

func (a *app) discoverOnlineModels() {
	if a.settings == nil || a.settings.IsDestroyed() {
		return
	}
	win := a.settings
	a.discoverMu.Lock()
	if a.discovering {
		a.discoverMu.Unlock()
		return
	}
	a.discovering = true
	a.discoverErr = ""
	a.discoverSeq++
	seq := a.discoverSeq
	ctx, cancel := context.WithCancel(context.Background())
	a.discoverCancel = cancel
	p := provider.ByID(a.draft.Online.Provider)
	base := a.draft.Online.BaseURL
	key := a.draft.Online.APIKey
	if p.ID == "magpie" && key == "" {
		key = "magpie"
	}
	a.discoverMu.Unlock()
	go func() {
		models, err := provider.Models(ctx, nil, p, base, key)
		if win.IsDestroyed() {
			return
		}
		win.Update(func() {
			a.completeOnlineDiscovery(seq, models, err)
		})
	}()
}
