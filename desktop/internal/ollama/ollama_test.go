package ollama

import "strings"
import "testing"

func TestFindUsesPathThenKnownLocations(t *testing.T) {
	path, ok := find(func(name string) (string, error) {
		if name == "ollama" {
			return "/custom/ollama", nil
		}
		return "", osErr("missing")
	}, func(string) bool { return false })
	if !ok || path != "/custom/ollama" {
		t.Fatalf("path lookup = %q %v", path, ok)
	}
	path, ok = find(func(string) (string, error) { return "", osErr("missing") }, func(p string) bool {
		return p == "/opt/homebrew/bin/ollama"
	})
	if !ok || path != "/opt/homebrew/bin/ollama" {
		t.Fatalf("known location = %q %v", path, ok)
	}
	if _, ok = find(func(string) (string, error) { return "", osErr("missing") }, func(string) bool { return false }); ok {
		t.Fatal("expected missing")
	}
}

func TestGuideDoesNotOfferOnline(t *testing.T) {
	if strings.Contains(Guide, "在线接口") && !strings.Contains(Guide, "不会改用在线接口") {
		t.Fatal(Guide)
	}
	if !strings.Contains(Guide, "不会改用在线接口") {
		t.Fatal("guide must say local mode stays local")
	}
	if !strings.Contains(Guide, "ollama pull") {
		t.Fatal(Guide)
	}
}

type osErr string

func (e osErr) Error() string { return string(e) }
