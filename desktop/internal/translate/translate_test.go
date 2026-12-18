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
