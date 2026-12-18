package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Xuzeipan/silta/desktop/internal/mode"
)

func TestSaveLoadRoundTripAndPermissions(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.Mode = mode.Online
	cfg.Online = Online{BaseURL: "https://api.example.com/v1", Model: "my-model", APIKey: "sk-example"}
	cfg.Ollama.Model = "qwen2.5:7b"
	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("perm = %o, want 600", info.Mode().Perm())
	}
	got, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.Mode != mode.Online || got.Online.APIKey != "sk-example" || got.Ollama.Model != "qwen2.5:7b" {
		t.Fatalf("%+v", got)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "sk-example") {
		t.Fatal("key was not stored")
	}
}

func TestMissingFileIsLocalDefault(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Mode != mode.Local || cfg.Shortcut != DefaultShortcut || cfg.Online.APIKey != "" {
		t.Fatalf("%+v", cfg)
	}
}

func TestValidateRejectsKeyInURL(t *testing.T) {
	cfg := Default()
	cfg.Online.BaseURL = "https://user:secret@api.example.com/v1"
	if err := Validate(cfg); err == nil {
		t.Fatal("expected rejection")
	}
	cfg = Default()
	cfg.Shortcut = "T"
	if err := Validate(cfg); err == nil {
		t.Fatal("expected bad shortcut")
	}
	cfg = Default()
	if err := Validate(cfg); err != nil {
		t.Fatal(err)
	}
}
