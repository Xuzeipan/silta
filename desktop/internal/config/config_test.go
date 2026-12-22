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

func TestLegacyOnlineConfigWithoutProviderInfersItsTarget(t *testing.T) {
	dir := t.TempDir()
	const customURL = "https://gateway.example.com/v1"
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"online":{"baseURL":"`+customURL+`","model":"legacy-model","apiKey":"sk-legacy"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Online.Provider != "custom" || cfg.Online.BaseURL != customURL {
		t.Fatalf("legacy target = (%q, %q), want custom %q", cfg.Online.Provider, cfg.Online.BaseURL, customURL)
	}
	if cfg.Online.Model != "legacy-model" || cfg.Online.APIKey != "sk-legacy" {
		t.Fatalf("legacy model or key was lost: %+v", cfg.Online)
	}
}

func TestNamedProviderAndBaseURLStayConsistent(t *testing.T) {
	cfg := Config{Online: Online{
		Provider: "deepseek",
		BaseURL:  "https://gateway.example.com/v1",
	}}
	got := cfg.Normalized()
	if got.Online.Provider != "custom" || got.Online.BaseURL != "https://gateway.example.com/v1" {
		t.Fatalf("provider and target disagree after normalization: %+v", got.Online)
	}
}

func TestNamingSettingsMigration(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(`{"shortcut":"Ctrl+Shift+T"}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(dir)
	if err != nil || cfg.NamingShortcut != DefaultNamingShortcut || cfg.Shortcut != "Ctrl+Shift+T" || cfg.Theme != "terracotta" {
		t.Fatal("legacy settings migration", err)
	}
	cfg.NamingShortcut = "ctrl+shift+t"
	if Validate(cfg) == nil {
		t.Fatal("duplicate shortcut accepted")
	}
	cfg.NamingShortcut = "Ctrl+Shift+N"
	cfg.NamingType = "函数"
	cfg.Theme = "brass"
	cfg.Online.NamingModel = "deepseek-flash"
	cfg.NamingLowThink = false
	if err := Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || got != cfg {
		t.Fatal("naming settings did not persist", err)
	}
}
