// Package translate calls an OpenAI-compatible chat endpoint.
// Local and online are two configurations of the same call. A failure in
// local mode returns an error and does not try the online endpoint.
package translate

import (
	"bufio"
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

// Request is one model call. Mode chooses the endpoint. The other endpoint is
// never contacted.
type Request struct {
	Mode            string
	Local           Endpoint
	Online          Endpoint
	System          string
	User            string
	Timeout         time.Duration
	MaxTokens       int
	ReasoningEffort string
	OllamaNoThink   bool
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

// Translate runs a non-streaming request against the endpoint selected by req.Mode.
func Translate(ctx context.Context, client *http.Client, req Request) (string, error) {
	chosen, ep, err := resolveEndpoint(req)
	if err != nil {
		return "", err
	}
	ctx, cancel := withDefaultTimeout(ctx, chosen, req.Timeout)
	defer cancel()
	body, err := chatWithRetry(ctx, client, chosen, ep, req, false, nil)
	if err != nil {
		return "", wrapErr(chosen, err)
	}
	body = prompt.Clean(body)
	if body == "" {
		return "", &Failure{Mode: chosen, Reason: "empty"}
	}
	return body, nil
}

// Stream runs an SSE streaming request against the endpoint selected by
// req.Mode, calling onDelta with each content chunk as it arrives. If the
// server ignores stream=true and returns a regular JSON completion, Stream
// transparently decodes it and delivers the body once via onDelta.
func Stream(ctx context.Context, client *http.Client, req Request, onDelta func(string)) (string, error) {
	chosen, ep, err := resolveEndpoint(req)
	if err != nil {
		return "", err
	}
	ctx, cancel := withDefaultTimeout(ctx, chosen, req.Timeout)
	defer cancel()
	body, err := chatWithRetry(ctx, client, chosen, ep, req, true, onDelta)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return "", context.Canceled
		}
		return "", wrapErr(chosen, err)
	}
	body = prompt.Clean(body)
	if body == "" {
		return "", &Failure{Mode: chosen, Reason: "empty"}
	}
	return body, nil
}

func resolveEndpoint(req Request) (string, Endpoint, error) {
	chosen := req.Mode
	ep := req.Local
	if chosen == mode.Online {
		ep = req.Online
	} else {
		chosen = mode.Local
	}
	if strings.TrimSpace(ep.BaseURL) == "" || strings.TrimSpace(ep.Model) == "" || (chosen == mode.Online && strings.TrimSpace(ep.APIKey) == "") {
		return "", Endpoint{}, &Failure{Mode: chosen, Reason: "config"}
	}
	return chosen, ep, nil
}

func withDefaultTimeout(ctx context.Context, chosen string, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		if chosen == mode.Local {
			timeout = 90 * time.Second
		} else {
			timeout = 45 * time.Second
		}
	}
	return context.WithTimeout(ctx, timeout)
}

func wrapErr(chosen string, err error) error {
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	var fail *Failure
	if errors.As(err, &fail) {
		fail.Mode = chosen
		return fail
	}
	return &Failure{Mode: chosen, Reason: "connect"}
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model           string        `json:"model"`
	Messages        []chatMessage `json:"messages"`
	Temperature     float64       `json:"temperature"`
	Stream          bool          `json:"stream,omitempty"`
	MaxTokens       int           `json:"max_tokens,omitempty"`
	ReasoningEffort string        `json:"reasoning_effort,omitempty"`
	Think           *bool         `json:"think,omitempty"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

type streamChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

func chatWithRetry(ctx context.Context, client *http.Client, chosen string, ep Endpoint, req Request, stream bool, onDelta func(string)) (string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	effort := ""
	if chosen == mode.Online {
		effort = strings.TrimSpace(req.ReasoningEffort)
	}
	var think *bool
	if chosen == mode.Local && req.OllamaNoThink {
		f := false
		think = &f
	}
	body, err := doChat(ctx, client, ep, req, stream, effort, think, onDelta)
	if err != nil {
		// Some OpenAI-compatible gateways reject reasoning_effort or think with
		// HTTP 400; retry once without optional speed hints so compatibility
		// never breaks.
		var fail *Failure
		if errors.As(err, &fail) && fail.Reason == "http" && fail.Status == http.StatusBadRequest && (effort != "" || think != nil) {
			return doChat(ctx, client, ep, req, stream, "", nil, onDelta)
		}
		return "", err
	}
	return body, nil
}

func doChat(ctx context.Context, client *http.Client, ep Endpoint, req Request, stream bool, effort string, think *bool, onDelta func(string)) (string, error) {
	payload, err := json.Marshal(chatRequest{
		Model: ep.Model,
		Messages: []chatMessage{
			{Role: "system", Content: req.System},
			{Role: "user", Content: req.User},
		},
		Temperature:     0.2,
		Stream:          stream,
		MaxTokens:       req.MaxTokens,
		ReasoningEffort: effort,
		Think:           think,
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
	if stream {
		httpReq.Header.Set("Accept", "text/event-stream, application/json")
	} else {
		httpReq.Header.Set("Accept", "application/json")
	}
	httpReq.Header.Set("User-Agent", "Silta/0.2")
	if key := strings.TrimSpace(ep.APIKey); key != "" {
		httpReq.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Drain and discard up to 64 KiB without logging any body content.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return "", &Failure{Reason: "http", Status: resp.StatusCode}
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if stream && strings.Contains(ct, "text/event-stream") {
		return readSSE(ctx, resp.Body, onDelta)
	}
	// Non-streaming JSON response (either stream=false or gateway ignored stream=true).
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	// Some gateways send SSE lines even without a text/event-stream header.
	if stream && bytes.HasPrefix(bytes.TrimSpace(raw), []byte("data:")) {
		return readSSE(ctx, bytes.NewReader(raw), onDelta)
	}
	var parsed chatResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", &Failure{Reason: "empty"}
	}
	if len(parsed.Choices) == 0 {
		return "", &Failure{Reason: "empty"}
	}
	content := parsed.Choices[0].Message.Content
	if onDelta != nil && content != "" {
		onDelta(content)
	}
	return content, nil
}

func readSSE(ctx context.Context, r io.Reader, onDelta func(string)) (string, error) {
	reader := bufio.NewReaderSize(io.LimitReader(r, 1<<20), 4096)
	var out strings.Builder
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "data:") {
				data := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
				if data == "[DONE]" {
					break
				}
				if data != "" {
					var chunk streamChunk
					if json.Unmarshal([]byte(data), &chunk) == nil && len(chunk.Choices) > 0 {
						delta := chunk.Choices[0].Delta.Content
						if delta == "" {
							delta = chunk.Choices[0].Message.Content
						}
						if delta != "" {
							out.WriteString(delta)
							if onDelta != nil {
								onDelta(delta)
							}
						}
					}
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return "", err
		}
	}
	return out.String(), nil
}
