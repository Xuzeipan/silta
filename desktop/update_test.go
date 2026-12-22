package main

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/Xuzeipan/silta/desktop/internal/updater"
)

func TestAppVersionMatchesBundle(t *testing.T) {
	data, err := os.ReadFile("mygo.json")
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct{ Version string }
	if err := json.Unmarshal(data, &cfg); err != nil || cfg.Version != appVersion || appVersion == "" {
		t.Fatalf("bundle=%q runtime=%q err=%v", cfg.Version, appVersion, err)
	}
}

func TestUpdateStates(t *testing.T) {
	a := newApp()
	a.finishUpdateCheck(updater.Release{}, false, nil, false)
	if a.updateState != "current" {
		t.Fatal(a.updateState)
	}
	a.finishUpdateCheck(updater.Release{TagName: "1.0.0"}, true, nil, false)
	if a.updateState != "available" || a.updateRelease.TagName != "1.0.0" {
		t.Fatal(a.updateState)
	}
	a.cancelUpdate()
	if a.updateState != "cancelled" {
		t.Fatal(a.updateState)
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.updateCancel, a.updateState = cancel, "downloading"
	a.cancelUpdate()
	if ctx.Err() == nil || a.updateCancel != nil {
		t.Fatal("download not cancelled")
	}
}
