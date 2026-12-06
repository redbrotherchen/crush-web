package web

import (
	"bytes"
	"html"
	"html/template"
	"strings"

	"github.com/eeljoe/crush-web/internal/crushapi"
	"github.com/yuin/goldmark"
)

// renderMarkdown 用 goldmark 默认配置渲染 markdown:不启用 raw HTML,
// 消息里的 <script> 等原始标签被中性化为 `<!-- raw HTML omitted -->`
// (块级整体省略、行内仅保留内层文本),绝不进入 DOM 执行;渲染后给
// 链接统一追加 target="_blank" rel="noopener"(简单字符串替换,见
// T08 ticket)。返回值为 template.HTML,由调用方(模板)直接输出。
func renderMarkdown(s string) template.HTML {
	var buf bytes.Buffer
	if err := goldmark.Convert([]byte(s), &buf); err != nil {
		// 默认配置下 Convert 不会失败;兜底按纯文本转义输出,仍安全。
		return template.HTML(html.EscapeString(s))
	}
	out := strings.ReplaceAll(buf.String(), `<a href="`, `<a target="_blank" rel="noopener" href="`)
	return template.HTML(out)
}

// partKind 把线上 part 信封({“type”,“data”})的 type 映射为展示类型:
// text → text;reasoning → thinking;tool_result → tool_result;
// shell_command → shell;tool_call → tool_call;image_url → image;
// binary → attachment;未知类型返回空串(不渲染)。
func partKind(p crushapi.MessagePart) string {
	switch p.Type {
	case "text":
		return "text"
	case "reasoning":
		return "thinking"
	case "tool_result":
		return "tool_result"
	case "shell_command":
		return "shell"
	case "tool_call":
		return "tool_call"
	case "image_url":
		return "image"
	case "binary":
		return "attachment"
	default:
		return ""
	}
}
