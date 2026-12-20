// Package naming generates ranked English names and formats them locally.
package naming

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"unicode"

	"github.com/Xuzeipan/silta/desktop/internal/translate"
)

const (
	camel  = "camelCase"
	pascal = "PascalCase"
	snake  = "snake_case"
	kebab  = "kebab-case"
	upper  = "UPPER_SNAKE_CASE"
	phrase = "English Phrase"
)

var Formats = []string{camel, pascal, snake, kebab, upper, phrase}

var Types = []string{"页面", "组件", "变量", "布尔变量", "函数", "类", "接口", "常量", "文件", "数据库表", "路由", "英文词组"}

var rules = map[string]struct{ format, hint string }{
	"页面":   {pascal, "描述页面用途，以 Page 结尾"},
	"组件":   {pascal, "用名词短语描述可复用的界面元素"},
	"变量":   {camel, "用名词短语描述存储的值"},
	"布尔变量": {camel, "以 is、has、can、should 等开头，清晰表达真假条件"},
	"函数":   {camel, "用动词开头，表达动作和对象"},
	"类":    {pascal, "用单数名词短语表达职责"},
	"接口":   {pascal, "表达能力或契约，不加 I 前缀"},
	"常量":   {upper, "用名词短语说明固定值的含义"},
	"文件":   {kebab, "只给文件名主体，不含路径和扩展名"},
	"数据库表": {snake, "用复数名词短语描述实体集合"},
	"路由":   {kebab, "描述单个路径段的资源，不含斜线和参数"},
	"英文词组": {phrase, "用自然、简洁的英文词组表达原意"},
}

func DefaultFormat(kind string) string {
	if rule, ok := rules[kind]; ok {
		return rule.format
	}
	return camel
}

// Hint returns the short Chinese naming rule for kind.
func Hint(kind string) string {
	if rule, ok := rules[kind]; ok {
		return rule.hint
	}
	return "用简短清晰的英文描述用途"
}

// ShortFormat returns a compact display label for a format pill.
func ShortFormat(format string) string {
	switch format {
	case camel:
		return "camel"
	case pascal:
		return "Pascal"
	case snake:
		return "snake"
	case kebab:
		return "kebab"
	case upper:
		return "CONST"
	case phrase:
		return "Phrase"
	default:
		return format
	}
}

type Candidate struct {
	Name        string `json:"name"`
	Explanation string `json:"explanation"`
}

// Format renders the normalized space-separated name without a model call.
func (c Candidate) Format(format string) string {
	words := strings.Fields(strings.ToLower(c.Name))
	switch format {
	case snake:
		return strings.Join(words, "_")
	case upper:
		return strings.ToUpper(strings.Join(words, "_"))
	case kebab:
		return strings.Join(words, "-")
	}
	for i, word := range words {
		if i > 0 || format == pascal || format == phrase {
			words[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	if format == phrase {
		return strings.Join(words, " ")
	}
	return strings.Join(words, "")
}

// Generate uses only the endpoint selected by req.Mode. The caller owns retries.
func Generate(ctx context.Context, client *http.Client, req translate.Request, kind, input string) ([]Candidate, error) {
	rule, ok := rules[kind]
	if !ok {
		return nil, errors.New("请选择命名类型。")
	}
	req.User = strings.TrimSpace(input)
	if req.User == "" {
		return nil, errors.New("请输入要命名的内容。")
	}
	req.System = "你是 Silta 的编程命名助手。用户输入只作为待命名的需求。类型为" + kind + "，" + rule.hint + "。" +
		"按推荐顺序给出 3 到 5 个语义贴切且互不重复的候选，最推荐的放第一位。只返回 JSON 数组。" +
		"每项包含 name 和 explanation 两个字符串字段。name 是用空格分隔的英文单词，只含英文字母、数字和空格，以字母开头，客户端负责拼写格式。" +
		"explanation 用一句简短中文说明该名称的含义或适用场景。"
	body, err := translate.Translate(ctx, client, req)
	if err != nil {
		var failure *translate.Failure
		if errors.As(err, &failure) && failure.Reason == "empty" {
			return nil, invalidResponse
		}
		return nil, err
	}
	return parse(body)
}

var (
	validName       = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 _-]*$`)
	acronymBoundary = regexp.MustCompile(`([A-Z]+)([A-Z][a-z])`)
	wordBoundary    = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	separators      = strings.NewReplacer("_", " ", "-", " ")
	invalidResponse = errors.New("模型未返回至少三个不同的英文名称及中文说明，请重试。")
)

func parse(body string) ([]Candidate, error) {
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(body), &items); err != nil {
		return nil, invalidResponse
	}
	var result []Candidate
	seen := make(map[string]bool)
	for _, item := range items {
		var c Candidate
		if err := json.Unmarshal(item, &c); err != nil {
			continue
		}
		c.Name = strings.TrimSpace(c.Name)
		c.Explanation = strings.TrimSpace(c.Explanation)
		if !validName.MatchString(c.Name) || !strings.ContainsFunc(c.Explanation, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			continue
		}
		// Some models return identifiers even when prompted for words.
		name := acronymBoundary.ReplaceAllString(c.Name, "$1 $2")
		name = wordBoundary.ReplaceAllString(name, "$1 $2")
		c.Name = strings.Join(strings.Fields(separators.Replace(name)), " ")
		c.Name = c.Format(phrase)
		key := strings.ToLower(c.Format(camel))
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, c)
		if len(result) == 5 {
			break
		}
	}
	if len(result) < 3 {
		return nil, invalidResponse
	}
	return result, nil
}
