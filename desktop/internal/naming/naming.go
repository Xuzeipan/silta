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

func prepareRequest(req translate.Request, kind, input string) (translate.Request, error) {
	rule, ok := rules[kind]
	if !ok {
		return translate.Request{}, errors.New("请选择命名类型。")
	}
	req.User = strings.TrimSpace(input)
	if req.User == "" {
		return translate.Request{}, errors.New("请输入要命名的内容。")
	}
	// Compact high-signal prompt: asks for 3-4 focused picks with <=12-char
	// Chinese explanations to cut output token latency while keeping JSON schema.
	req.System = "你是编程命名助手。根据需求为「" + kind + "」（" + rule.hint + "）给出 3 到 4 个互不重复的英文候选，最推荐放第 1 位。" +
		"只输出 JSON 数组，每项含 name 和 explanation：name 是空格分隔的英文单词（仅字母、数字、空格，以字母开头）；" +
		"explanation 用不超过 12 字的简短中文说明含义。"
	if req.MaxTokens <= 0 {
		req.MaxTokens = 260
	}
	return req, nil
}

// Generate uses only the endpoint selected by req.Mode. The caller owns retries.
func Generate(ctx context.Context, client *http.Client, req translate.Request, kind, input string) ([]Candidate, error) {
	req, err := prepareRequest(req, kind, input)
	if err != nil {
		return nil, err
	}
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

// GenerateStream streams naming candidates from the selected endpoint, invoking
// onCandidate as soon as each valid JSON object completes in the SSE stream so
// the UI can render candidates one by one without waiting for the full array.
func GenerateStream(ctx context.Context, client *http.Client, req translate.Request, kind, input string, onCandidate func(Candidate)) ([]Candidate, error) {
	req, err := prepareRequest(req, kind, input)
	if err != nil {
		return nil, err
	}
	scanner := newCandidateScanner()
	body, err := translate.Stream(ctx, client, req, func(delta string) {
		scanner.Feed(delta, onCandidate)
	})
	if err != nil {
		var failure *translate.Failure
		if errors.As(err, &failure) && failure.Reason == "empty" {
			return nil, invalidResponse
		}
		return nil, err
	}
	if len(scanner.result) >= 3 {
		return scanner.result, nil
	}
	// Fallback parse of full body in case objects were not captured incrementally.
	parsed, perr := parse(body)
	if perr != nil {
		return nil, perr
	}
	for _, c := range parsed {
		if scanner.add(c) && onCandidate != nil {
			onCandidate(c)
		}
	}
	if len(scanner.result) < 3 {
		return nil, invalidResponse
	}
	return scanner.result, nil
}

var (
	validName       = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 _-]*$`)
	acronymBoundary = regexp.MustCompile(`([A-Z]+)([A-Z][a-z])`)
	wordBoundary    = regexp.MustCompile(`([a-z0-9])([A-Z])`)
	separators      = strings.NewReplacer("_", " ", "-", " ")
	invalidResponse = errors.New("模型未返回至少三个不同的英文名称及中文说明，请重试。")
)

func normalizeCandidate(c Candidate) (Candidate, string, bool) {
	c.Name = strings.TrimSpace(c.Name)
	c.Explanation = strings.TrimSpace(c.Explanation)
	if !validName.MatchString(c.Name) || !strings.ContainsFunc(c.Explanation, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		return Candidate{}, "", false
	}
	// Some models return identifiers even when prompted for words.
	name := acronymBoundary.ReplaceAllString(c.Name, "$1 $2")
	name = wordBoundary.ReplaceAllString(name, "$1 $2")
	c.Name = strings.Join(strings.Fields(separators.Replace(name)), " ")
	c.Name = c.Format(phrase)
	key := strings.ToLower(c.Format(camel))
	return c, key, true
}

func parse(body string) ([]Candidate, error) {
	var items []json.RawMessage
	if err := json.Unmarshal([]byte(body), &items); err != nil {
		return nil, invalidResponse
	}
	s := newCandidateScanner()
	for _, item := range items {
		var c Candidate
		if err := json.Unmarshal(item, &c); err != nil {
			continue
		}
		s.add(c)
		if len(s.result) == 5 {
			break
		}
	}
	if len(s.result) < 3 {
		return nil, invalidResponse
	}
	return s.result, nil
}

// candidateScanner incrementally extracts complete JSON objects from streaming
// text chunks, normalizing and deduplicating candidates on the fly.
type candidateScanner struct {
	depth    int
	inString bool
	escaped  bool
	buf      strings.Builder
	seen     map[string]bool
	result   []Candidate
}

func newCandidateScanner() *candidateScanner {
	return &candidateScanner{seen: make(map[string]bool)}
}

func (s *candidateScanner) add(raw Candidate) bool {
	if len(s.result) >= 5 {
		return false
	}
	c, key, ok := normalizeCandidate(raw)
	if !ok || s.seen[key] {
		return false
	}
	s.seen[key] = true
	s.result = append(s.result, c)
	return true
}

func (s *candidateScanner) Feed(chunk string, onCandidate func(Candidate)) {
	for i := 0; i < len(chunk); i++ {
		if len(s.result) >= 5 {
			return
		}
		ch := chunk[i]
		if s.depth == 0 {
			if ch == '{' {
				s.depth = 1
				s.inString = false
				s.escaped = false
				s.buf.Reset()
				s.buf.WriteByte(ch)
			}
			continue
		}
		s.buf.WriteByte(ch)
		if s.inString {
			if s.escaped {
				s.escaped = false
			} else if ch == '\\' {
				s.escaped = true
			} else if ch == '"' {
				s.inString = false
			}
			continue
		}
		switch ch {
		case '"':
			s.inString = true
		case '{':
			s.depth++
		case '}':
			s.depth--
			if s.depth == 0 {
				var c Candidate
				if json.Unmarshal([]byte(s.buf.String()), &c) == nil {
					if s.add(c) && onCandidate != nil {
						onCandidate(s.result[len(s.result)-1])
					}
				}
				s.buf.Reset()
			}
		}
	}
}
