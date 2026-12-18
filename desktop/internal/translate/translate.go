// Package translate calls an OpenAI-compatible chat endpoint.
// Local and online are two configurations of the same call. A failure in
// local mode returns an error and does not try the online endpoint.
package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Xuzeipan/silta/desktop/internal/mode"
	"github.com/Xuzeipan/silta/desktop/internal/prompt"
)

// Endpoint is one OpenAI-compatible chat API. Key may be empty for Ollama.
type Endpoint struct {
	BaseURL string
	Model   string
	APIKey  string
}

// Request is one translation. Mode chooses the endpoint. The other
// endpoint is not contacted.
type Request struct {
	Mode    string
	Local   Endpoint
	Online  Endpoint
	System  string
	User    string
	Timeout time.Duration
}

// Failure is a translation error whose text is safe to show. It never
// includes the selection, the request body, or the API key.
type Failure struct {
	Mode   string
	Reason string
	Status int
}

func (f *Failure) Error() string {
	local := f.Mode != mode.Online
	switch f.Reason {
	case "config":
		if local {
			return "本地模式还没有填写 Ollama 的地址或模型。模式仍是本地，没有改用在线接口。"
		}
		return "在线模式需要在设置里填写接口地址、模型和密钥。没有改用本地。"
	case "connect":
		if local {
			return "无法连接本地 Ollama。模式仍是本地，没有改用在线接口。"
		}
		return "连不上在线接口。模式仍是在线，没有改用本地。"
	case "http":
		if local {
			return fmt.Sprintf("本地 Ollama 返回 HTTP %d。模式仍是本地，没有改用在线接口。", f.Status)
		}
		return fmt.Sprintf("在线接口返回 HTTP %d。模式仍是在线，没有改用本地。", f.Status)
	default:
		if local {
			return "本地 Ollama 没有完成翻译。模式仍是本地，没有改用在线接口。"
		}
		return "在线接口没有完成翻译。模式仍是在线，没有改用本地。"
	}
}

// Translate runs the one endpoint selected by req.Mode.
func Translate(ctx context.Context, client *http.Client, req Request) (string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	chosen := req.Mode
	ep := req.Local
	if chosen == mode.Online {
		ep = req.Online
	} else {
		chosen = mode.Local
	}
	if strings.TrimSpace(ep.BaseURL) == "" || strings.TrimSpace(ep.Model) == "" || (chosen == mode.Online && strings.TrimSpace(ep.APIKey) == "") {
		return "", &Failure{Mode: chosen, Reason: "config"}
	}
	timeout := req.Timeout
	if timeout <= 0 {
		if chosen == mode.Local {
			timeout = 90 * time.Second
		} else {
			timeout = 45 * time.Second
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	body, err := chat(ctx, client, ep, req.System, req.User)
	if err != nil {
		var fail *Failure
		if errors.As(err, &fail) {
			fail.Mode = chosen
			return "", fail
		}
		return "", &Failure{Mode: chosen, Reason: "connect"}
	}
	body = prompt.Clean(body)
	if body == "" {
		return "", &Failure{Mode: chosen, Reason: "empty"}
	}
	return body, nil
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func chat(ctx context.Context, client *http.Client, ep Endpoint, system, user string) (string, error) {
	payload, err := json.Marshal(chatRequest{
		Model: ep.Model,
		Messages: []chatMessage{
			{Role: "system", Content: system},
			{Role: "user", Content: user},
		},
		Temperature: 0.2,
	})
	if err != nil {
		return "", err
	}
	url := strings.TrimRight(strings.TrimSpace(ep.BaseURL), "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("User-Agent", "Silta/0.1")
	if key := strings.TrimSpace(ep.APIKey); key != "" {
		httpReq.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	// The body can echo the selection. It is decoded and then discarded.
	// Nothing here is written to a log.
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", &Failure{Reason: "http", Status: resp.StatusCode}
	}
	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", &Failure{Reason: "empty"}
	}
	if len(parsed.Choices) == 0 {
		return "", &Failure{Reason: "empty"}
	}
	return parsed.Choices[0].Message.Content, nil
}
