// Package provider contains the small set of online provider presets Silta
// can configure without asking for a base URL.
package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Preset struct {
	ID      string
	Name    string
	BaseURL string
	Hint    string
	Local   bool
}

var Presets = []Preset{
	{ID: "openai", Name: "OpenAI", BaseURL: "https://api.openai.com/v1", Hint: "OpenAI API"},
	{ID: "deepseek", Name: "DeepSeek", BaseURL: "https://api.deepseek.com", Hint: "DeepSeek API"},
	{ID: "kimi", Name: "Kimi", BaseURL: "https://api.moonshot.cn/v1", Hint: "Moonshot / Kimi API"},
	{ID: "zhipu", Name: "智谱 GLM", BaseURL: "https://open.bigmodel.cn/api/paas/v4", Hint: "智谱 OpenAI 兼容接口"},
	{ID: "qwen", Name: "通义千问", BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1", Hint: "阿里云 DashScope"},
	{ID: "siliconflow", Name: "硅基流动", BaseURL: "https://api.siliconflow.cn/v1", Hint: "SiliconFlow API"},
	{ID: "openrouter", Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1", Hint: "OpenRouter API"},
	{ID: "magpie", Name: "Magpie（本机网关）", BaseURL: "http://127.0.0.1:3425/v1", Hint: "使用 Magpie 已配置的供应商和模型", Local: true},
	{ID: "custom", Name: "自定义 OpenAI 兼容接口", Hint: "需要填写 Base URL"},
}

func ByID(id string) Preset {
	for _, p := range Presets {
		if p.ID == id {
			return p
		}
	}
	return Presets[0]
}

func ByName(name string) Preset {
	for _, p := range Presets {
		if p.Name == name {
			return p
		}
	}
	return Presets[0]
}

// ByBaseURL finds a preset whose endpoint matches baseURL, ignoring trailing slashes.
func ByBaseURL(baseURL string) (Preset, bool) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return Preset{}, false
	}
	for _, p := range Presets {
		if p.BaseURL != "" && strings.TrimRight(p.BaseURL, "/") == baseURL {
			return p, true
		}
	}
	return Preset{}, false
}

func IDs() []string {
	ids := make([]string, 0, len(Presets))
	for _, p := range Presets {
		ids = append(ids, p.ID)
	}
	return ids
}

func Names() []string {
	names := make([]string, 0, len(Presets))
	for _, p := range Presets {
		names = append(names, p.Name)
	}
	return names
}

func Index(id string) int {
	for i, p := range Presets {
		if p.ID == id {
			return i
		}
	}
	return 0
}

func ByIndex(i int) Preset {
	if i < 0 || i >= len(Presets) {
		return Presets[0]
	}
	return Presets[i]
}

type modelResponse struct {
	Data []struct {
		ID string `json:"id"`
	} `json:"data"`
}

// Models fetches the OpenAI-compatible model list for a preset.
func Models(ctx context.Context, client *http.Client, p Preset, baseURL, key string) ([]string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = p.BaseURL
	}
	if baseURL == "" {
		return nil, errors.New("请填写接口地址")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("接口地址无效")
	}
	if key = strings.TrimSpace(key); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Silta/0.2")
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("无法连接供应商")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("供应商返回 HTTP %d", resp.StatusCode)
	}
	var out modelResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, errors.New("供应商返回的模型列表格式无法识别")
	}
	seen := make(map[string]bool)
	models := make([]string, 0, len(out.Data))
	for _, item := range out.Data {
		id := strings.TrimSpace(item.ID)
		if id != "" && !seen[id] {
			seen[id] = true
			models = append(models, id)
		}
	}
	if len(models) == 0 {
		return nil, errors.New("供应商没有返回可用模型")
	}
	return models, nil
}
