package naming

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Xuzeipan/silta/desktop/internal/mode"
	"github.com/Xuzeipan/silta/desktop/internal/translate"
)

func TestFormats(t *testing.T) {
	expected := map[string]string{
		"页面": "PascalCase", "组件": "PascalCase", "变量": "camelCase", "布尔变量": "camelCase",
		"函数": "camelCase", "类": "PascalCase", "接口": "PascalCase", "常量": "UPPER_SNAKE_CASE",
		"文件": "kebab-case", "数据库表": "snake_case", "路由": "kebab-case", "英文词组": "English Phrase",
	}
	for _, kind := range Types {
		got := DefaultFormat(kind)
		if got != expected[kind] || !slices.Contains(Formats, got) {
			t.Errorf("default for %q: %q", kind, got)
		}
		delete(expected, kind)
	}
	if len(expected) > 0 {
		t.Fatalf("missing types: %v", expected)
	}
	c := Candidate{Name: "Is Logged In"}
	var got []string
	for _, f := range Formats {
		got = append(got, c.Format(f))
	}
	want := []string{"isLoggedIn", "IsLoggedIn", "is_logged_in", "is-logged-in", "IS_LOGGED_IN", "Is Logged In"}
	if !slices.Equal(got, want) {
		t.Errorf("formats = %v", got)
	}
}

const answer = `[
{"name":"HTTPServer2","explanation":" 服务端 "},
{"name":"http_server2","explanation":"重复"},
{"name":"HTTP-Server2","explanation":"重复"},
{"name":"http server 2","explanation":"重复"},
{"name":"../file","explanation":"错误"},
{"name":"2file","explanation":"错误"},
{"name":"中文","explanation":"错误"},
{"name":"missing","explanation":"no explanation"},
{"name":123},
{"name":"webServer","explanation":"网站服务"},
{"name":"request handler","explanation":"请求处理"}
]`

func TestParse(t *testing.T) {
	got, err := parse(answer)
	want := []Candidate{{"Http Server2", "服务端"}, {"Web Server", "网站服务"}, {"Request Handler", "请求处理"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("parse = %v, %v", got, err)
	}
	more := strings.TrimSuffix(answer, "]") + `,{"name":"four","explanation":"四"},{"name":"five","explanation":"五"},{"name":"six","explanation":"六"}]`
	got, err = parse(more)
	if err != nil || len(got) != 5 || got[4].Name != "Five" {
		t.Fatalf("expected first five, got %v, %v", got, err)
	}
	for _, invalid := range []string{"secret", "[]", "{}", strings.Replace(answer, "webServer", "request-handler", 1)} {
		if names, err := parse(invalid); err != invalidResponse || names != nil {
			t.Errorf("unexpected response: %v, %v", names, err)
		}
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGenerateStreamEmitsCandidatesIncrementally(t *testing.T) {
	chunks := []string{
		"```json\n[",
		`{"name":"getCurrentUserOrders","expla`,
		`nation":"服务层查询订单"},`,
		`{"name":"get_current_user_orders","explanation":"重复项"},`,
		`{"name":"fetchUserOrders","explanation":"远端接口拉取"},`,
		`{"name":"loadUserOrders","explanation":"页面加载数据"}`,
		"]\n```",
	}
	var sse strings.Builder
	for _, ch := range chunks {
		b, _ := json.Marshal(ch)
		sse.WriteString(`data: {"choices":[{"delta":{"content":` + string(b) + `}}]}` + "\n")
	}
	sse.WriteString("data: [DONE]\n")

	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		h := make(http.Header)
		h.Set("Content-Type", "text/event-stream")
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     h,
			Body:       io.NopCloser(strings.NewReader(sse.String())),
		}, nil
	})}

	var streamed []Candidate
	req := translate.Request{
		Mode:   mode.Online,
		Online: translate.Endpoint{BaseURL: "https://api.example.com/v1", Model: "fast", APIKey: "sk-test"},
	}
	got, err := GenerateStream(t.Context(), client, req, "函数", "获取当前用户的订单列表", func(c Candidate) {
		streamed = append(streamed, c)
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(streamed) != 3 || len(got) != 3 {
		t.Fatalf("streamed=%v got=%v", streamed, got)
	}
	if streamed[0].Format("camelCase") != "getCurrentUserOrders" || streamed[1].Format("camelCase") != "fetchUserOrders" || streamed[2].Format("camelCase") != "loadUserOrders" {
		t.Fatalf("unexpected candidates: %v", streamed)
	}
}

func TestGenerateIsolationAndRetry(t *testing.T) {
	for _, chosen := range []string{mode.Local, mode.Online} {
		t.Run(chosen, func(t *testing.T) {
			var calls atomic.Int32
			selected := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var body struct{ Messages []struct{ Content string } }
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || len(body.Messages) != 2 ||
					!strings.Contains(body.Messages[0].Content, "布尔变量") || body.Messages[1].Content != "是否登录" {
					t.Errorf("unexpected request: %+v, %v", body, err)
				}
				switch calls.Add(1) {
				case 1:
					http.Error(w, "secret", 503)
					return
				case 2:
					return
				}
				content := "```json\n" + answer + "\n```"
				json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": content}}}})
			}))
			defer selected.Close()
			other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Error("contacted unselected endpoint")
			}))
			defer other.Close()
			req := translate.Request{Mode: chosen, Local: translate.Endpoint{BaseURL: selected.URL, Model: "local"}, Online: translate.Endpoint{BaseURL: other.URL, Model: "online", APIKey: "secret"}}
			if chosen == mode.Online {
				req.Local.BaseURL, req.Online.BaseURL = other.URL, selected.URL
			}
			for _, pair := range [][2]string{{"布尔变量", " "}, {"未知", "内容"}} {
				if _, err := Generate(t.Context(), nil, req, pair[0], pair[1]); err == nil {
					t.Error("accepted invalid input")
				}
			}
			generate := func() ([]Candidate, error) { return Generate(t.Context(), nil, req, "布尔变量", " 是否登录 ") }
			if _, err := generate(); err == nil || strings.Contains(err.Error(), "secret") || calls.Load() != 1 {
				t.Fatalf("failure = %v, calls = %d", err, calls.Load())
			}
			if _, err := generate(); err != invalidResponse {
				t.Fatalf("empty response = %v", err)
			}
			if got, err := generate(); err != nil || len(got) != 3 || calls.Load() != 3 {
				t.Fatalf("retry = %v, %v", got, err)
			}
		})
	}
}
