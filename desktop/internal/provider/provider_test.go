package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestModelsUsesBearerAndDeduplicates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer sk-test" {
			t.Fatalf("authorization = %q", got)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"a"},{"id":"a"},{"id":" b "}]}`))
	}))
	defer srv.Close()
	got, err := Models(context.Background(), srv.Client(), Preset{ID: "test"}, srv.URL+"/v1", "sk-test")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("models = %#v", got)
	}
}

func TestByBaseURLMatchesPresetIgnoringTrailingSlash(t *testing.T) {
	got, ok := ByBaseURL(" https://api.deepseek.com/// ")
	if !ok || got.ID != "deepseek" || got.BaseURL != "https://api.deepseek.com" {
		t.Fatalf("preset = %#v, matched = %t", got, ok)
	}
	if _, ok := ByBaseURL("https://gateway.example.com/v1"); ok {
		t.Fatal("custom target matched a preset")
	}
}

func TestMagpiePreset(t *testing.T) {
	p := ByID("magpie")
	if !p.Local || p.BaseURL != "http://127.0.0.1:3425/v1" {
		t.Fatalf("magpie preset = %#v", p)
	}
}
