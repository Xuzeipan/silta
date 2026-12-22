package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Xuzeipan/silta/desktop/internal/config"
	"github.com/Xuzeipan/silta/desktop/internal/provider"
)

func TestOnlineTargetChangesClearCredentialsAndModels(t *testing.T) {
	cfg := config.Default()
	cfg.Online = config.Online{
		Provider:    "openai",
		BaseURL:     provider.ByID("openai").BaseURL,
		Model:       "gpt-old",
		NamingModel: "gpt-fast-old",
		APIKey:      "sk-old",
	}
	a := &app{
		cfg:          cfg,
		draft:        cfg,
		onlineTarget: onlineTarget{providerID: cfg.Online.Provider, baseURL: cfg.Online.BaseURL},
		onlineModels: []string{"gpt-old"},
		discovering:  true,
		discoverSeq:  4,
	}

	a.setOnlineProvider("deepseek")
	if a.draft.Online.Provider != "deepseek" || a.draft.Online.BaseURL != provider.ByID("deepseek").BaseURL {
		t.Fatalf("provider target = (%q, %q)", a.draft.Online.Provider, a.draft.Online.BaseURL)
	}
	if a.draft.Online.APIKey != "" || a.draft.Online.Model != "" || a.draft.Online.NamingModel != "" {
		t.Fatalf("old target settings survived provider switch: %+v", a.draft.Online)
	}
	if a.discovering || len(a.onlineModels) != 0 || a.discoverSeq != 5 {
		t.Fatalf("discovery was not invalidated: discovering=%t models=%v seq=%d", a.discovering, a.onlineModels, a.discoverSeq)
	}
	if a.completeOnlineDiscovery(4, []string{"stale-model"}, nil) {
		t.Fatal("stale provider response was accepted")
	}

	a.draft.Online.APIKey = "sk-new"
	a.onlineCredentialsChanged()
	if a.draft.Online.APIKey != "sk-new" {
		t.Fatalf("new API key was cleared: %q", a.draft.Online.APIKey)
	}
	if a.completeOnlineDiscovery(5, []string{"stale-credential-model"}, nil) {
		t.Fatal("stale credential response was accepted")
	}

	a.draft.Online.Model = "deepseek-old-model"
	a.draft.Online.NamingModel = "deepseek-old-fast-model"
	urlRequestSeq := a.discoverSeq
	a.draft.Online.BaseURL = "https://gateway.example.com/v1"
	a.onlineTargetChanged()
	if a.completeOnlineDiscovery(urlRequestSeq, []string{"stale-url-model"}, nil) {
		t.Fatal("stale URL response was accepted")
	}
	if a.draft.Online.APIKey != "" || a.draft.Online.Model != "" || a.draft.Online.NamingModel != "" {
		t.Fatalf("old target settings survived URL edit: %+v", a.draft.Online)
	}
	if a.onlineTarget.baseURL != "https://gateway.example.com/v1" {
		t.Fatalf("tracked target = %#v", a.onlineTarget)
	}
}

func TestLegacyCustomTargetIsUsedByModelRequest(t *testing.T) {
	dir := t.TempDir()
	const customURL = "https://gateway.example.com/v1"
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"online":{"baseURL":"`+customURL+`","model":"legacy-model","apiKey":"sk-legacy"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	req := (&app{cfg: cfg}).modelRequest()
	if cfg.Online.Provider != "custom" || req.Online.BaseURL != customURL {
		t.Fatalf("display target %q does not match request target %q", cfg.Online.Provider, req.Online.BaseURL)
	}
}

func TestReopeningSettingsInvalidatesPendingModelDiscovery(t *testing.T) {
	cfg := config.Default()
	cfg.Online = config.Online{
		Provider:    "custom",
		BaseURL:     "https://gateway.example.com/v1",
		Model:       "saved-model",
		NamingModel: "saved-fast-model",
		APIKey:      "sk-saved",
	}
	a := &app{
		cfg:          cfg,
		draft:        cfg,
		onlineTarget: onlineTarget{providerID: "custom", baseURL: "https://unsaved.example.com/v1"},
		onlineModels: []string{"old-list"},
		discovering:  true,
		discoverSeq:  12,
	}
	a.draft.Online.BaseURL = "https://unsaved.example.com/v1"

	a.resetSettingsDraft()
	if a.draft != cfg {
		t.Fatalf("draft was not reset to saved settings: %+v", a.draft.Online)
	}
	if a.discovering || len(a.onlineModels) != 0 || a.discoverSeq != 13 {
		t.Fatalf("discovery was not invalidated: discovering=%t models=%v seq=%d", a.discovering, a.onlineModels, a.discoverSeq)
	}
	if a.completeOnlineDiscovery(12, []string{"stale-model"}, nil) {
		t.Fatal("response from before settings reopen was accepted")
	}
	if a.draft.Online.Model != "saved-model" {
		t.Fatalf("stale response replaced saved draft model: %q", a.draft.Online.Model)
	}
}
