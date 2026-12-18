// Package prompt builds the translation request. Function names, commands,
// and error keywords stay in English. The rest is explained in Chinese.
package prompt

import (
	"strings"

	"github.com/Xuzeipan/silta/desktop/internal/kind"
)

// System is the instruction for one selection. brief asks for a single
// sentence. full asks for a complete translation.
func System(selectionKind string) string {
	var b strings.Builder
	b.WriteString("你是 Silta，给后端工程师看的翻译。用户选中的是英文日志、报错、代码或文档。\n")
	b.WriteString("用清楚的中文说明含义。\n")
	b.WriteString("必须保留英文、不要翻译的部分：函数名、方法名、类型名、变量名、命令、子命令、参数、文件路径、URL、协议名、错误关键字，以及日志里的固定短语。\n")
	b.WriteString("例如：\n")
	b.WriteString("- context deadline exceeded 保持英文，不要写成「上下文截止日期已超过」。\n")
	b.WriteString("- nil pointer dereference 保持英文，不要写成「零指针取消引用」。\n")
	b.WriteString("- ReadAll、kubectl rollout 保持英文。\n")
	b.WriteString("数字、IP、端口和状态码保持原样。\n")
	b.WriteString("不要加开场白，不要复述这些规则。\n")
	if selectionKind == kind.Full {
		b.WriteString("这次是较长的选区。给出完整翻译，不要省略，不要用省略号截断。需要保留的英文原样留下，其余译成中文。")
	} else {
		b.WriteString("这次是一个短词或术语。只给一句简短的中文解释，不要写成长段落。")
	}
	return b.String()
}

// User is the selection, plus surrounding text when Accessibility could
// read it. The surrounding text is context only and is not the passage
// to translate.
func User(selection, context string) string {
	selection = strings.TrimSpace(selection)
	context = strings.TrimSpace(context)
	if context == "" || context == selection {
		return "要翻译的选区：\n" + selection
	}
	return "要翻译的选区：\n" + selection + "\n\n周围的文字只作消歧，不要翻译这一段，也不要把它写进结果：\n" + context
}

// Clean drops a markdown fence some models wrap around an answer, without
// cutting the answer itself.
func Clean(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	rest := s[3:]
	if i := strings.IndexByte(rest, '\n'); i >= 0 {
		rest = rest[i+1:]
	}
	rest = strings.TrimSuffix(strings.TrimSpace(rest), "```")
	return strings.TrimSpace(rest)
}
