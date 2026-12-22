// Package config stores Silta's settings in a file the user owns.
// The API key lives only in that file. Callers must not log the struct.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/Xuzeipan/silta/desktop/internal/mode"
	"github.com/Xuzeipan/silta/desktop/internal/provider"
	"github.com/Xuzeipan/silta/desktop/internal/theme"
)

const (
	// DefaultShortcut is ⌥⌘T, the only translation shortcut.
	DefaultShortcut       = "Option+Cmd+T"
	DefaultNamingShortcut = "Option+Cmd+N"
	// DefaultOllamaBase is Ollama's OpenAI-compatible endpoint.
	DefaultOllamaBase = "http://127.0.0.1:11434/v1"
	DefaultOnlineBase = "https://api.openai.com/v1"
	fileName          = "config.json"
)

// Online is the user-supplied OpenAI-compatible endpoint.
type Online struct {
	Provider    string `json:"provider"`
	BaseURL     string `json:"baseURL"`
	Model       string `json:"model"`
	NamingModel string `json:"namingModel,omitempty"`
	APIKey      string `json:"apiKey"`
}

// Ollama is the local endpoint. It is not an online fallback.
type Ollama struct {
	BaseURL     string `json:"baseURL"`
	Model       string `json:"model"`
	NamingModel string `json:"namingModel,omitempty"`
}

// Config is everything the settings window edits.
type Config struct {
	NamingShortcut     string `json:"namingShortcut"`
	NamingType         string `json:"namingType"`
	NamingLowThink     bool   `json:"namingLowThink"`
	Shortcut           string `json:"shortcut"`
	Mode               string `json:"mode"`
	Theme              string `json:"theme,omitempty"`
	Online             Online `json:"online"`
	Ollama             Ollama `json:"ollama"`
	PromptedPermission bool   `json:"promptedPermission"`
}

// Default is a local-mode config with no API key.
func Default() Config {
	return Config{
		Shortcut:       DefaultShortcut,
		NamingShortcut: DefaultNamingShortcut,
		NamingLowThink: true,
		Mode:           mode.Local,
		Theme:          theme.Terracotta,
		Ollama:         Ollama{BaseURL: DefaultOllamaBase},
		Online:         Online{Provider: "openai", BaseURL: DefaultOnlineBase},
	}
}

// Load reads dir/config.json. A missing file returns Default.
func Load(dir string) (Config, error) {
	cfg := Default()
	b, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Default(), err
	}
	var stored struct {
		Online *struct {
			Provider *string `json:"provider"`
		} `json:"online"`
	}
	if err := json.Unmarshal(b, &stored); err != nil {
		return Default(), err
	}
	if stored.Online != nil && stored.Online.Provider == nil {
		cfg.Online.Provider = ""
	}
	cfg = cfg.Normalized()
	return cfg, nil
}

// Save writes dir/config.json with mode 0600. dir is created as 0700.
func Save(dir string, cfg Config) error {
	cfg = cfg.Normalized()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0o700); err != nil && !os.IsPermission(err) {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	path := filepath.Join(dir, fileName)
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(b)
	cerr := f.Close()
	if werr != nil {
		_ = os.Remove(tmp)
		return werr
	}
	if cerr != nil {
		_ = os.Remove(tmp)
		return cerr
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// Normalized returns the settings as they will be stored and used.
func (c Config) Normalized() Config {
	c.NamingShortcut = strings.TrimSpace(c.NamingShortcut)
	if c.NamingShortcut == "" {
		c.NamingShortcut = DefaultNamingShortcut
	}
	c.Mode = mode.Normalize(c.Mode)
	c.Theme = theme.Normalize(c.Theme)
	c.Shortcut = strings.TrimSpace(c.Shortcut)
	if c.Shortcut == "" {
		c.Shortcut = DefaultShortcut
	}
	c.Ollama.BaseURL = strings.TrimSpace(c.Ollama.BaseURL)
	if c.Ollama.BaseURL == "" {
		c.Ollama.BaseURL = DefaultOllamaBase
	}
	c.Ollama.Model = strings.TrimSpace(c.Ollama.Model)
	c.Ollama.NamingModel = strings.TrimSpace(c.Ollama.NamingModel)
	c.Online.BaseURL = strings.TrimSpace(c.Online.BaseURL)
	c.Online.Provider = strings.TrimSpace(c.Online.Provider)
	if c.Online.Provider == "" {
		if c.Online.BaseURL == "" {
			c.Online.Provider = "openai"
		} else if preset, ok := provider.ByBaseURL(c.Online.BaseURL); ok {
			c.Online.Provider = preset.ID
			c.Online.BaseURL = preset.BaseURL
		} else {
			c.Online.Provider = "custom"
		}
	}
	if c.Online.Provider != "custom" {
		preset := provider.ByID(c.Online.Provider)
		if preset.ID != c.Online.Provider {
			if matching, ok := provider.ByBaseURL(c.Online.BaseURL); ok {
				c.Online.Provider = matching.ID
			} else {
				c.Online.Provider = "custom"
			}
		}
		if c.Online.Provider != "custom" {
			preset = provider.ByID(c.Online.Provider)
			if c.Online.BaseURL == "" {
				c.Online.BaseURL = preset.BaseURL
			} else if matching, ok := provider.ByBaseURL(c.Online.BaseURL); !ok || matching.ID != c.Online.Provider {
				c.Online.Provider = "custom"
			} else {
				c.Online.BaseURL = preset.BaseURL
			}
		}
	}
	c.Online.Model = strings.TrimSpace(c.Online.Model)
	c.Online.NamingModel = strings.TrimSpace(c.Online.NamingModel)
	c.Online.APIKey = strings.TrimSpace(c.Online.APIKey)
	return c
}

// Validate reports a problem the settings window should show, or nil.
// It refuses to store a key inside a base URL.
func Validate(cfg Config) error {
	cfg = cfg.Normalized()
	if err := ValidateShortcut(cfg.Shortcut); err != nil {
		return err
	}
	if err := ValidateShortcut(cfg.NamingShortcut); err != nil {
		return fmt.Errorf("命名快捷键有误，%w", err)
	}
	if strings.EqualFold(cfg.Shortcut, cfg.NamingShortcut) {
		return errors.New("翻译与命名需要不同的快捷键")
	}
	if err := validateBase(cfg.Ollama.BaseURL, "Ollama 地址"); err != nil {
		return err
	}
	if cfg.Online.BaseURL != "" {
		if err := validateBase(cfg.Online.BaseURL, "在线接口地址"); err != nil {
			return err
		}
	}
	return nil
}

// ValidateShortcut accepts MyGo accelerator syntax, such as Option+Cmd+T.
func ValidateShortcut(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return errors.New("请填写快捷键，例如 Option+Cmd+T")
	}
	parts := strings.Split(s, "+")
	if len(parts) < 2 {
		return fmt.Errorf("快捷键格式不对，例如 Option+Cmd+T")
	}
	mods := map[string]bool{
		"cmd": true, "command": true, "ctrl": true, "control": true,
		"alt": true, "option": true, "shift": true, "cmdorctrl": true,
		"super": true, "meta": true,
	}
	for _, p := range parts[:len(parts)-1] {
		if !mods[strings.ToLower(strings.TrimSpace(p))] {
			return fmt.Errorf("不认识的修饰键 %q", strings.TrimSpace(p))
		}
	}
	key := strings.TrimSpace(parts[len(parts)-1])
	if key == "" {
		return errors.New("快捷键缺少按键")
	}
	return nil
}

func validateBase(raw, label string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("%s需要是 http 或 https 地址", label)
	}
	if u.User != nil {
		return fmt.Errorf("%s只填写地址，密钥写在密钥一栏", label)
	}
	return nil
}
