package prompt

import "strings"
import "testing"

import "github.com/Xuzeipan/silta/desktop/internal/kind"

func TestSystemKeepsErrorKeywordsInEnglish(t *testing.T) {
	for _, k := range []string{kind.Brief, kind.Full} {
		s := System(k)
		for _, phrase := range []string{
			"context deadline exceeded",
			"nil pointer dereference",
			"ReadAll",
			"kubectl rollout",
			"「上下文截止日期已超过」",
			"「零指针取消引用」",
		} {
			if !strings.Contains(s, phrase) {
				t.Errorf("kind %s missing %q", k, phrase)
			}
		}
	}
	if !strings.Contains(System(kind.Brief), "一句") {
		t.Fatal("brief prompt should ask for one sentence")
	}
	if !strings.Contains(System(kind.Full), "完整翻译") || strings.Contains(System(kind.Full), "一句简短") {
		t.Fatal("full prompt should ask for a complete translation")
	}
}

func TestUserSeparatesContext(t *testing.T) {
	got := User("ReadAll", "io.ReadAll(resp.Body)")
	if !strings.Contains(got, "ReadAll") || !strings.Contains(got, "不要翻译这一段") {
		t.Fatal(got)
	}
	if strings.Contains(User("ReadAll", "ReadAll"), "不要翻译这一段") {
		t.Fatal("identical context should not be repeated as context")
	}
}

func TestCleanKeepsBody(t *testing.T) {
	got := Clean("```text\n操作在规定时限内没有完成。\n```")
	if got != "操作在规定时限内没有完成。" {
		t.Fatal(got)
	}
	plain := "dial tcp 仍是 connection refused。"
	if Clean(plain) != plain {
		t.Fatal(Clean(plain))
	}
}
