package main

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Xuzeipan/silta/desktop/internal/config"
	"github.com/Xuzeipan/silta/desktop/internal/naming"
	"github.com/Xuzeipan/silta/desktop/internal/theme"
	"github.com/egoist/mygo/ui"
)

func TestNamingKeyboard(t *testing.T) {
	a := &app{dir: t.TempDir(), cfg: config.Default()}
	n := &namingWindow{kind: "函数", format: "camelCase"}
	closed := 0
	w := ui.NewTester(func(c *ui.Context) { n.view(c, a, func() { closed++ }) }, 600, 470)
	w.Key(0, ui.KeyEnter)
	if n.message == "" || n.cancel != nil {
		t.Fatal("empty input submitted", w.Texts())
	}
	w.Type("获取用户")
	if n.input != "获取用户" {
		t.Fatal(n.input)
	}
	n.items = []naming.Candidate{{Name: "Get User"}, {Name: "Fetch User"}, {Name: "Load User"}}
	w.Frame()
	if !w.HasText("getUser") {
		t.Fatal(w.Texts())
	}
	w.Key(0, ui.KeyDown)
	if n.selected != 1 {
		t.Fatal(n.selected)
	}
	w.Key(0, ui.KeyEnter)
	if w.Clipboard() != "fetchUser" || closed != 1 {
		t.Fatal(w.Clipboard(), closed)
	}
}

func TestNamingEditCancelsAndEscapePreservesClipboard(t *testing.T) {
	a := &app{dir: t.TempDir(), cfg: config.Default()}
	n := &namingWindow{kind: "变量", format: "camelCase"}
	closed := false
	w := ui.NewTester(func(c *ui.Context) { n.view(c, a, func() { closed = true }) }, 600, 470)
	w.SetClipboard("old")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n.cancel = cancel
	w.Type("用户名")
	if ctx.Err() == nil {
		t.Fatal("edit did not cancel pending request")
	}
	w.Key(0, ui.KeyEscape)
	if !closed || w.Clipboard() != "old" {
		t.Fatal(closed, w.Clipboard())
	}
}

func TestNamingLocalFormatAndType(t *testing.T) {
	a := &app{dir: t.TempDir(), cfg: config.Default()}
	n := &namingWindow{kind: "变量", format: "camelCase", items: []naming.Candidate{{Name: "User Name", Explanation: "用户名称"}}}
	w := ui.NewTester(func(c *ui.Context) { n.view(c, a, func() {}) }, 600, 470)
	w.SetDark(true)
	if err := w.Click("snake"); err != nil {
		t.Fatal(err, w.Texts())
	}
	if !w.HasText("user_name") || n.cancel != nil {
		t.Fatal(w.Texts())
	}
	w.Key(ui.Cmd, ui.Key4)
	if !w.HasText("user-name") || n.format != "kebab-case" {
		t.Fatal(n.format, w.Texts())
	}
	for _, label := range []string{"变量", "页面"} {
		if err := w.Click(label); err != nil {
			t.Fatal(err, w.Texts())
		}
	}
	cfg, err := config.Load(a.dir)
	if err != nil || cfg.NamingType != "页面" || n.format != "PascalCase" || len(n.items) != 0 {
		t.Fatal(err, cfg.NamingType, n.format, w.Texts())
	}
}

func TestFlyoutBriefFullAndCopy(t *testing.T) {
	a := &app{
		dir: t.TempDir(),
		cfg: config.Default(),
		panel: panel{
			phase:    phaseResult,
			full:     false,
			original: "context.DeadlineExceeded",
			body:     "上下文超时：操作未能在规定时间内完成。",
		},
	}
	w := ui.NewTester(a.floatView, 390, 174)
	w.SetDark(true)
	if !w.HasText("context.DeadlineExceeded") || !w.HasText("本地") {
		t.Fatal(w.Texts())
	}
	if err := w.Click("复制译文"); err != nil {
		t.Fatal(err, w.Texts())
	}
	if w.Clipboard() != a.panel.body || !a.copiedFlyout {
		t.Fatalf("clipboard = %q, copied = %v", w.Clipboard(), a.copiedFlyout)
	}

	a.panel = panel{
		phase:    phaseResult,
		full:     true,
		original: "line 1\nline 2\nline 3",
		body:     "多行译文内容",
	}
	w.Frame()
	if !w.HasText("全文翻译 · 3 行") || !w.HasText("多行译文内容") {
		t.Fatal(w.Texts())
	}
}

func TestSettingsSidebarAndPaletteSwitch(t *testing.T) {
	cfg := config.Default()
	a := &app{
		dir:         t.TempDir(),
		cfg:         cfg,
		draft:       cfg,
		settingsTab: "general",
	}
	w := ui.NewTester(a.settingsView, 680, 500)
	w.SetDark(true)
	if !w.HasText("全局快捷键") {
		t.Fatal(w.Texts())
	}
	if err := w.Click("命名与偏好"); err != nil {
		t.Fatal(err, w.Texts())
	}
	if a.settingsTab != "prefs" || !w.HasText("界面配色") {
		t.Fatalf("tab=%q texts=%v", a.settingsTab, w.Texts())
	}
	if err := w.Click("北欧松苔"); err != nil {
		t.Fatal(err, w.Texts())
	}
	if a.cfg.Theme != theme.Moss {
		t.Fatalf("theme = %q, want %q", a.cfg.Theme, theme.Moss)
	}
	loaded, err := config.Load(a.dir)
	if err != nil || loaded.Theme != theme.Moss {
		t.Fatalf("persisted theme = %q, err = %v", loaded.Theme, err)
	}
}

func TestRenderSnapshots(t *testing.T) {
	outDir := os.Getenv("SILTA_SNAP_DIR")
	if outDir == "" {
		t.Skip("set SILTA_SNAP_DIR to export visual snapshots")
	}
	save := func(name string, view func(*ui.Context), width, height int, dark bool) {
		w := ui.NewTester(view, width, height)
		w.SetScale(2)
		w.SetDark(dark)
		w.Advance(600 * time.Millisecond)
		w.Frame()
		f, err := os.Create(filepath.Join(outDir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, w.Image()); err != nil {
			t.Fatal(err)
		}
	}

	cfg := config.Default()
	cfg.Ollama.Model = "qwen2.5:7b"
	a := &app{dir: t.TempDir(), cfg: cfg, draft: cfg, settingsTab: "general"}

	n := &namingWindow{
		input:  "获取当前用户的订单列表",
		kind:   "函数",
		format: "camelCase",
		items: []naming.Candidate{
			{Name: "Get Current User Orders", Explanation: "语义直接清晰，适合业务服务层或接口封装"},
			{Name: "Fetch User Order List", Explanation: "强调从远端接口或数据源异步拉取列表"},
			{Name: "Load Current Orders", Explanation: "更简洁，适合页面初始化或状态加载动作"},
		},
	}
	save("naming-dark", func(c *ui.Context) { n.view(c, a, func() {}) }, 640, 470, true)
	save("naming-light", func(c *ui.Context) { n.view(c, a, func() {}) }, 640, 470, false)

	a.panel = panel{
		phase:    phaseResult,
		full:     false,
		original: "context.DeadlineExceeded",
		body:     "上下文超时：操作未能在 context 设定的截止时间内完成。",
	}
	save("flyout-brief-dark", a.floatView, 390, 174, true)

	a.panel = panel{
		phase:    phaseResult,
		full:     true,
		original: "panic: runtime error: invalid memory address or nil pointer dereference\ngoroutine 42 [running]:\nsilta/internal/order.(*Service).Fetch(0x0, ...)",
		body:     "运行时恐慌：空指针解引用。协程 42 调用 order.(*Service).Fetch 时接收者指针为 nil (0x0)，通常是服务未初始化所致。",
	}
	save("flyout-full-dark", a.floatView, 480, 320, true)

	save("settings-general-dark", a.settingsView, 680, 524, true)
	a.settingsTab = "models"
	save("settings-models-dark", a.settingsView, 680, 524, true)
	a.settingsTab = "prefs"
	save("settings-prefs-light", a.settingsView, 680, 524, false)
}
