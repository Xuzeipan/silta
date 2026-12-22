package translate

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Xuzeipan/silta/desktop/internal/mode"
)

func TestLocalFailureDoesNotCallOnline(t *testing.T) {
	var onlineHits atomic.Int32
	online := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		onlineHits.Add(1)
		_, _ = io.Copy(io.Discard, r.Body)
		writeChat(w, "online result")
	}))
	defer online.Close()

	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		http.Error(w, "model failed", http.StatusInternalServerError)
	}))
	defer local.Close()

	secret := "INTERNAL-LOG-context deadline exceeded"
	_, err := Translate(context.Background(), online.Client(), Request{
		Mode:   mode.Local,
		Local:  Endpoint{BaseURL: local.URL + "/v1", Model: "qwen2.5:7b"},
		Online: Endpoint{BaseURL: online.URL + "/v1", Model: "m", APIKey: "sk-test"},
		System: "sys",
		User:   secret,
	})
	if err == nil {
		t.Fatal("expected local error")
	}
	if onlineHits.Load() != 0 {
		t.Fatalf("online endpoint was called %d times", onlineHits.Load())
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "sk-test") {
		t.Fatalf("error leaked request material: %s", err)
	}
	if !strings.Contains(err.Error(), "没有改用在线") {
		t.Fatalf("error should say it stayed local: %s", err)
	}
	if strings.Contains(err.Error(), "在线接口返回") {
		t.Fatalf("error describes the online API: %s", err)
	}
}

func TestOnlineDoesNotCallLocal(t *testing.T) {
	var localHits atomic.Int32
	local := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		localHits.Add(1)
		writeChat(w, "local result")
	}))
	defer local.Close()
	online := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "sk-test") {
			t.Errorf("request body contains the api key")
		}
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		writeChat(w, "```text\n操作在规定时限内没有完成。\n```")
	}))
	defer online.Close()

	got, err := Translate(context.Background(), online.Client(), Request{
		Mode:   mode.Online,
		Local:  Endpoint{BaseURL: local.URL + "/v1", Model: "qwen"},
		Online: Endpoint{BaseURL: online.URL + "/v1", Model: "m", APIKey: "sk-test"},
		System: "sys",
		User:   "context deadline exceeded",
	})
	if err != nil {
		t.Fatal(err)
	}
	if localHits.Load() != 0 {
		t.Fatalf("local endpoint was called %d times", localHits.Load())
	}
	if got != "操作在规定时限内没有完成。" {
		t.Fatalf("got %q", got)
	}
}

func TestMissingLocalConfigDoesNotDial(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()
	_, err := Translate(context.Background(), srv.Client(), Request{
		Mode:  mode.Local,
		Local: Endpoint{BaseURL: srv.URL, Model: ""},
		User:  "ReadAll",
	})
	if err == nil || hits.Load() != 0 {
		t.Fatalf("err=%v hits=%d", err, hits.Load())
	}
}

func writeChat(w http.ResponseWriter, content string) {
	w.Header().Set("Content-Type", "application/json")
	b, _ := json.Marshal(content)
	_, _ = io.WriteString(w, `{"choices":[{"message":{"content":`+string(b)+`}}]}`)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestStreamSSEAndFallbacks(t *testing.T) {
	// 1. Standard SSE streaming with reasoning_effort -> 400 fallback retry without reasoning_effort.
	var calls int
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		raw, _ := io.ReadAll(r.Body)
		if calls == 1 {
			if !strings.Contains(string(raw), `"reasoning_effort":"low"`) || !strings.Contains(string(raw), `"stream":true`) {
				t.Errorf("unexpected first payload: %s", string(raw))
			}
			return &http.Response{
				StatusCode: http.StatusBadRequest,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"error":"unsupported parameter"}`)),
			}, nil
		}
		if strings.Contains(string(raw), `"reasoning_effort"`) {
			t.Errorf("retry payload should omit reasoning_effort: %s", string(raw))
		}
		sse := strings.Join([]string{
			`data: {"choices":[{"delta":{"content":"["}}]}`,
			`data: {"choices":[{"delta":{"content":"{\"name\":\"Get User\"}"}}]}`,
			`data: {"choices":[{"delta":{"content":"]"}}]}`,
			`data: [DONE]`,
			``,
		}, "\n")
		h := make(http.Header)
		h.Set("Content-Type", "text/event-stream")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     h,
			Body:       io.NopCloser(strings.NewReader(sse)),
		}, nil
	})}

	var deltas []string
	got, err := Stream(context.Background(), client, Request{
		Mode:            mode.Online,
		Online:          Endpoint{BaseURL: "https://api.example.com/v1", Model: "fast", APIKey: "sk-test"},
		System:          "sys",
		User:            "user",
		MaxTokens:       260,
		ReasoningEffort: "low",
	}, func(d string) { deltas = append(deltas, d) })
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(deltas) != 3 || got != `[{"name":"Get User"}]` {
		t.Fatalf("calls=%d deltas=%v got=%q", calls, deltas, got)
	}

	// 2. Non-SSE JSON response fallback + local Ollama think=false.
	var sawThinkFalse bool
	localClient := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		sawThinkFalse = strings.Contains(string(raw), `"think":false`)
		h := make(http.Header)
		h.Set("Content-Type", "application/json")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     h,
			Body:       io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"plain result"}}]}`)),
		}, nil
	})}
	deltas = nil
	got, err = Stream(context.Background(), localClient, Request{
		Mode:          mode.Local,
		Local:         Endpoint{BaseURL: "http://127.0.0.1:11434/v1", Model: "qwen3:8b"},
		System:        "sys",
		User:          "user",
		OllamaNoThink: true,
	}, func(d string) { deltas = append(deltas, d) })
	if err != nil || !sawThinkFalse || got != "plain result" || len(deltas) != 1 {
		t.Fatalf("err=%v think=%v got=%q deltas=%v", err, sawThinkFalse, got, deltas)
	}
}
