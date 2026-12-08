package web

import (
	"bytes"
	"html"
	"html/template"
	"strings"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

// md 是全局共享的 goldmark 实例:启用 GFM 表格扩展(agent 常用
// `| 列 | 列 |` 输出技能/清单,默认配置会把管道符当普通文本显示,
// 看起来像乱码),但不启用 raw HTML —— 消息里的 <script> 等原始标签
// 仍被中性化为 `<!-- raw HTML omitted -->`,绝不进入 DOM 执行。
// goldmark 实例可并发复用,放包级避免每条消息重建。
var md = goldmark.New(goldmark.WithExtensions(extension.Table))

// renderMarkdown 渲染 markdown,渲染后给链接统一追加
// target="_blank" rel="noopener"(简单字符串替换,见 T08 ticket)。
// 返回值为 template.HTML,由调用方(模板)直接输出。
func renderMarkdown(s string) template.HTML {
	var buf bytes.Buffer
	if err := md.Convert([]byte(s), &buf); err != nil {
		// 该配置下 Convert 不会失败;兜底按纯文本转义输出,仍安全。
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
