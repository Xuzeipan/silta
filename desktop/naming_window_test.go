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

func TestNamingHoverSelectionSync(t *testing.T) {
	a := &app{dir: t.TempDir(), cfg: config.Default()}
	n := &namingWindow{
		kind:     "页面",
		format:   "PascalCase",
		selected: 2,
		items: []naming.Candidate{
			{Name: "Grand Dashboard Page", Explanation: "综合看板页面"},
			{Name: "Mega Data Board Page", Explanation: "大屏页面"},
			{Name: "Executive Overview Page", Explanation: "管理层展示页面"},
		},
	}
	closed := 0
	w := ui.NewTester(func(c *ui.Context) { n.view(c, a, func() { closed++ }) }, 640, 470)
	rowRect := func(text string) ui.Rect {
		r, ok := w.Find(text)
		if !ok {
			t.Fatalf("could not find %q in %v", text, w.Texts())
		}
		return r
	}
	assertActiveRow := func(step string, wantIdx int, wantLabel string) {
		t.Helper()
		if n.selected != wantIdx {
			t.Fatalf("%s: n.selected = %d, want %d", step, n.selected, wantIdx)
		}
		activeCount := 0
		for _, txt := range w.Texts() {
			if txt == "↵ 复制" {
				activeCount++
			}
		}
		if activeCount != 1 {
			t.Fatalf("%s: expected exactly 1 active indicator '↵ 复制', got %d: %v", step, activeCount, w.Texts())
		}
		activeBadge, ok := w.Find("↵ 复制")
		if !ok {
			t.Fatalf("%s: could not locate '↵ 复制'", step)
		}
		target := rowRect(wantLabel)
		dy := activeBadge.Y - target.Y
		if dy < -30 || dy > 30 {
			t.Fatalf("%s: '↵ 复制' at Y=%.1f does not align with %q at Y=%.1f", step, activeBadge.Y, wantLabel, target.Y)
		}
	}

	// Prime bounds and initial slider position at row 3 (index 2).
	w.Frame()
	assertActiveRow("initial row 3", 2, "ExecutiveOverviewPage")

	// Hover upward from row 3 (index 2) to row 2 (index 1):
	// On frame 0 of hover, n.selected updates immediately for Enter, while the
	// slider box is still covering row 3 so row 2 must NOT jump early.
	r2 := rowRect("MegaDataBoardPage")
	w.Move(r2.X+r2.W/2, r2.Y+r2.H/2)
	if n.selected != 1 {
		t.Fatalf("immediate hover up: n.selected = %d, want 1", n.selected)
	}
	if active, ok := w.Find("↵ 复制"); !ok || active.Y < r2.Y+30 {
		t.Fatalf("row 2 jumped prematurely before slider arrived: active=%+v r2=%+v", active, r2)
	}
	// Once the slider glides over row 2, row 2 illuminates cleanly.
	w.Advance(320 * time.Millisecond)
	w.Frame()
	assertActiveRow("hover up settled on row 2", 1, "MegaDataBoardPage")

	// Hover upward from row 2 (index 1) to row 1 (index 0).
	r1 := rowRect("GrandDashboardPage")
	w.Move(r1.X+r1.W/2, r1.Y+r1.H/2)
	if n.selected != 0 {
		t.Fatalf("immediate hover up to row 1: n.selected = %d, want 0", n.selected)
	}
	w.Advance(320 * time.Millisecond)
	w.Frame()
	assertActiveRow("hover up settled on row 1", 0, "GrandDashboardPage")

	// Hover downward from row 1 (index 0) back to row 2 (index 1).
	w.Move(r2.X+r2.W/2, r2.Y+r2.H/2)
	if n.selected != 1 {
		t.Fatalf("immediate hover down to row 2: n.selected = %d, want 1", n.selected)
	}
	w.Advance(320 * time.Millisecond)
	w.Frame()
	assertActiveRow("hover down settled on row 2", 1, "MegaDataBoardPage")

	// While mouse stays still on row 2, keyboard Down must move to row 3 and stick.
	w.Key(0, ui.KeyDown)
	w.Advance(320 * time.Millisecond)
	w.Frame()
	assertActiveRow("keyboard down while mouse stationary on row 2", 2, "ExecutiveOverviewPage")

	// Clicking row 2 copies its formatted identifier and closes the window.
	w.ClickAt(r2.X+r2.W/2, r2.Y+r2.H/2)
	if w.Clipboard() != "MegaDataBoardPage" || closed != 1 {
		t.Fatalf("click row 2: clipboard=%q closed=%d", w.Clipboard(), closed)
	}
}

func TestStreamingFormatNeverCachesPartialResults(t *testing.T) {
	a := &app{dir: t.TempDir(), cfg: config.Default()}
	n := &namingWindow{input: "用户", kind: "页面", format: "PascalCase", cancel: func() {}, items: []naming.Candidate{{Name: "User Page", Explanation: "用户页"}}}
	w := ui.NewTester(func(c *ui.Context) { n.view(c, a, n.hide) }, 640, 470)
	w.Key(ui.Cmd, ui.Key2)
	n.hide()
	if len(a.namingCache.Recent()) != 0 {
		t.Fatal("format switch cached a partial response")
	}
}

func TestNamingCacheHitAndHistoryRestore(t *testing.T) {
	a := &app{dir: t.TempDir(), cfg: config.Default()}
	cachedItems := []naming.Candidate{
		{Name: "Grand Dashboard Page", Explanation: "综合看板页面"},
		{Name: "Mega Data Board Page", Explanation: "大屏页面"},
		{Name: "Executive Overview Page", Explanation: "管理层页面"},
	}
	a.namingCache.Save(namingRecord{
		input:  "大屏看板",
		kind:   "页面",
		format: "PascalCase",
		items:  cachedItems,
	})
	a.namingCache.Save(namingRecord{
		input:  "用户是否已登录",
		kind:   "布尔变量",
		format: "camelCase",
		items: []naming.Candidate{
			{Name: "Is Logged In", Explanation: "是否已登录"},
			{Name: "Has Active Session", Explanation: "是否有有效会话"},
			{Name: "Is Authenticated", Explanation: "是否已通过认证"},
		},
	})

	n := &namingWindow{kind: "页面", format: "PascalCase", pinned: true}
	hidden := 0
	w := ui.NewTester(func(c *ui.Context) { n.view(c, a, func() { hidden++ }) }, 640, 470)

	// Empty state displays recent in-memory history.
	if !w.HasText("大屏看板") || !w.HasText("用户是否已登录") {
		t.Fatalf("expected recent history in empty view, got %v", w.Texts())
	}

	// Clicking a history record restores its candidates without making a model request.
	if err := w.Click("大屏看板"); err != nil {
		t.Fatal(err, w.Texts())
	}
	if n.cancel != nil || !n.fromCache || len(n.items) != 3 || !w.HasText("GrandDashboardPage") {
		t.Fatalf("history restore failed: cancel=%v cached=%v items=%d texts=%v", n.cancel, n.fromCache, len(n.items), w.Texts())
	}

	// Clearing input and typing the same query hits local memory cache on Enter (no model request).
	if err := w.Click("×"); err != nil {
		t.Fatal(err, w.Texts())
	}
	if n.input != "" || len(n.items) != 0 {
		t.Fatalf("clear button did not reset draft: input=%q items=%d", n.input, len(n.items))
	}
	w.Type("大屏看板")
	w.Key(0, ui.KeyEnter)
	if n.cancel != nil || !n.fromCache || len(n.items) != 3 {
		t.Fatalf("cache hit failed on Enter: cancel=%v cached=%v items=%d", n.cancel, n.fromCache, len(n.items))
	}

	// Toggle recent history from footer; first Esc returns to results, second Esc hides while keeping items.
	if err := w.Click("最近 2"); err != nil {
		t.Fatal(err, w.Texts())
	}
	if !n.showHistory {
		t.Fatal("expected history view to open")
	}
	w.Key(0, ui.KeyEscape)
	if n.showHistory || hidden != 0 {
		t.Fatalf("first Esc should close history overlay: showHistory=%v hidden=%d", n.showHistory, hidden)
	}
	w.Key(0, ui.KeyEscape)
	if hidden != 1 || len(n.items) != 3 || n.input != "大屏看板" {
		t.Fatalf("second Esc should hide while preserving results: hidden=%d items=%d input=%q", hidden, len(n.items), n.input)
	}

	// Pin button toggles always-on-top state.
	if err := w.Click("置顶"); err != nil {
		t.Fatal(err, w.Texts())
	}
	if n.pinned {
		t.Fatal("expected pin toggle to unpin")
	}
}

func TestNamingPartialStreamAllowsEarlyCopy(t *testing.T) {
	cfg := config.Default()
	cfg.Mode = "online"
	cfg.Online.Model = "group/never-stuck"
	cfg.Online.NamingModel = "deepseek/deepseek-flash"
	cfg.Online.APIKey = "sk-test"
	a := &app{dir: t.TempDir(), cfg: cfg}

	req := a.namingModelRequest()
	if req.Online.Model != "deepseek/deepseek-flash" || req.ReasoningEffort != "low" || !req.OllamaNoThink {
		t.Fatalf("unexpected namingModelRequest: %+v", req)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n := &namingWindow{
		input:  "获取用户订单",
		kind:   "函数",
		format: "camelCase",
		cancel: cancel,
		items:  []naming.Candidate{{Name: "Get User Orders", Explanation: "获取订单"}},
	}
	hidden := 0
	w := ui.NewTester(func(c *ui.Context) {
		n.view(c, a, func() {
			n.cancelRequest()
			hidden++
		})
	}, 640, 470)

	if !w.HasText("getUserOrders") || !w.HasText("正在继续生成更多候选，可直接选择当前结果…") {
		t.Fatalf("expected partial streamed candidate + inline spinner, got %v", w.Texts())
	}
	if !w.HasText("在线 · deepseek/deepseek-flash") {
		t.Fatalf("expected footer to display dedicated naming model, got %v", w.Texts())
	}
	w.Key(0, ui.KeyEnter)
	if w.Clipboard() != "getUserOrders" || hidden != 1 || ctx.Err() == nil {
		t.Fatalf("early copy during stream failed: clip=%q hidden=%d canceled=%v", w.Clipboard(), hidden, ctx.Err() != nil)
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

	// Verify hover-down sequence (0ms -> 55ms mid-flight -> 320ms settled) in Moss light theme.
	mossApp := &app{dir: t.TempDir(), cfg: config.Default()}
	mossApp.cfg.Theme = theme.Moss
	hn := &namingWindow{
		input: "大屏", kind: "页面", format: "camelCase", selected: 0,
		items: []naming.Candidate{
			{Name: "Dashboard Page", Explanation: "用于集中展示关键数据、指标和图表的大屏页面。"},
			{Name: "Overview Dashboard Page", Explanation: "适合展示整体运行情况和核心概览信息的大屏页面。"},
			{Name: "Data Visualization Page", Explanation: "适合以图表、地图等形式呈现数据的大屏页面。"},
		},
	}
	hw := ui.NewTester(func(c *ui.Context) { hn.view(c, mossApp, func() {}) }, 640, 470)
	hw.SetScale(2)
	hw.SetDark(false)
	hw.Advance(600 * time.Millisecond)
	hw.Frame()
	r2, _ := hw.Find("overviewDashboardPage")
	hw.Move(r2.X+r2.W/2, r2.Y+r2.H/2)
	writeImg := func(name string) {
		if f, err := os.Create(filepath.Join(outDir, name+".png")); err == nil {
			_ = png.Encode(f, hw.Image())
			_ = f.Close()
		}
	}
	writeImg("naming-glide-0ms")
	hw.Advance(55 * time.Millisecond)
	hw.Frame()
	writeImg("naming-glide-55ms")
	hw.Advance(65 * time.Millisecond)
	hw.Frame()
	writeImg("naming-glide-120ms")
	hw.Advance(240 * time.Millisecond)
	hw.Frame()
	writeImg("naming-glide-360ms")

	// Also snapshot the recent in-memory history view.
	mossApp.namingCache.Save(namingRecord{input: "大屏看板", kind: "页面", format: "PascalCase", items: hn.items})
	mossApp.namingCache.Save(namingRecord{
		input: "获取当前用户的订单列表", kind: "函数", format: "camelCase",
		items: []naming.Candidate{{Name: "Get Current User Orders", Explanation: "获取订单列表"}},
	})
	hn.showHistory = true
	hw.Frame()
	writeImg("naming-history-moss-light")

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
	a.cfg.Mode = "online"
	a.draft.Mode = "online"
	a.modeIndex = 1
	a.draft.Online.Provider = "magpie"
	a.draft.Online.Model = "group/never-stuck"
	a.draft.Online.NamingModel = "deepseek/deepseek-flash"
	save("settings-models-online-dark", a.settingsView, 680, 524, true)
	a.cfg.Mode = "local"
	a.draft.Mode = "local"
	a.modeIndex = 0
	a.settingsTab = "prefs"
	save("settings-prefs-light", a.settingsView, 680, 524, false)
}
