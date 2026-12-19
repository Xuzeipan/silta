package main

import (
	"context"
	"github.com/Xuzeipan/silta/desktop/internal/config"
	"github.com/Xuzeipan/silta/desktop/internal/naming"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestNamingKeyboard(t *testing.T) {
	a := &app{dir: t.TempDir(), cfg: config.Default()}
	n := &namingWindow{kind: "函数", format: "camelCase"}
	closed := 0
	w := ui.NewTester(func(c *ui.Context) { n.view(c, a, func() { closed++ }) }, 540, 510)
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
	w := ui.NewTester(func(c *ui.Context) { n.view(c, a, func() { closed = true }) }, 540, 510)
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
	n := &namingWindow{kind: "变量", format: "camelCase", items: []naming.Candidate{{Name: "User Name"}}}
	w := ui.NewTester(func(c *ui.Context) { n.view(c, a, func() {}) }, 540, 510)
	w.SetDark(true)
	for _, label := range []string{"camelCase", "snake_case"} {
		if err := w.Click(label); err != nil {
			t.Fatal(err, w.Texts())
		}
	}
	if !w.HasText("user_name") || n.cancel != nil {
		t.Fatal(w.Texts())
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
