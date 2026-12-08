package web

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"net/http"
	"path/filepath"
	"sort"
	"strings"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
	"github.com/redbrotherchen/crush-web/internal/notify"
)

// sessionPageData 是会话页的渲染数据:内嵌 pageData(标题/workspace
// 上下文),外加会话上下文、轮次视图模型、初始 busy 与错误态。
// PendingCards 是打开页面时从 notify 中枢落地的待审批卡片(服务端
// 渲染,不等 SSE 重发;见 docs/tickets/17-session-page-polish.md)。
type sessionPageData struct {
	pageData
	SessionID    string
	SessionTitle string
	// WorkspacePath 是该项目在磁盘上的绝对路径;页面 JS 用它判断审批
	// 请求是否落在工作目录内(目录内的文件读写直接放行,不弹卡)。
	WorkspacePath string
	Turns         []turnVM
	Busy          bool
	Error         string // 消息拉取失败时的错误文案(crush 不可达等)
	PendingCards  []approvalCardData
}

// turnVM 是一轮会话的展示模型:一条用户消息 + 它触发的全部助手块。
// Folded 是正文之前的 thinking/tool/shell 块,收进「已工作」折叠条
// (kimi TurnFold);Visible 从最后一个 text 块起平铺(正文及正文之后的
// 活动块)。Streaming 标记运行中的轮次:折叠条默认展开,标题显示
// 「工作中…」(crush-web 整段刷新,无 token 级流式,此为简化态)。
type turnVM struct {
	UserID    string
	UserHTML  template.HTML
	Folded    []blockVM
	FoldedSum string
	Visible   []blockVM
	Streaming bool
}

// blockVM 是消息里一个 part 的展示块:Kind 为 partKind 的返回值
// (text/thinking/shell/tool_call),HTML 是渲染结果,Raw 是原文。
type blockVM struct {
	Kind string
	HTML template.HTML
	Raw  string
}

// toolResultData 是 tool_result part 的解码结果;ToolCallID 用于与
// tool_call part 配对(配对后的输出与状态挂到 tool 块上)。
type toolResultData struct {
	ToolCallID string
	Name       string
	Content    string
	IsError    bool
}

// init 注册会话页路由:整页与消息区片段(路由契约见 00-index §C)。
func init() {
	mux.HandleFunc("GET /workspaces/{id}/sessions/{sid}", handleSessionPage)
	mux.HandleFunc("GET /workspaces/{id}/sessions/{sid}/messages", handleSessionMessages)
}

// handleSessionPage 渲染会话整页:消息区 + 页面骨架(SSE JS 与
// #composer/#approval-slot/#run-controls 挂载点)。整页才需要侧边栏
// (活跃 workspace 展开、当前会话高亮);消息片段不含侧边栏,避免每次
// SSE 刷新多打两轮列表请求。模板列表含 session/approval.html:
// 落地待审批卡片复用其 "approvalcard" define(T10 的文件,只读)。
func handleSessionPage(w http.ResponseWriter, r *http.Request) {
	wsID, sid := r.PathValue("id"), r.PathValue("sid")
	data := loadSessionPage(r.Context(), wsID, sid)
	data.ActiveSessionID = sid
	data.Sidebar, data.SidebarError = loadSidebar(r.Context(), wsID)
	renderPage(w, []string{"session/messages.html", "session/approval.html"}, data)
}

// handleSessionMessages 渲染消息区片段(msglist define,无 base 壳),
// 供页面 SSE 事件触发 htmx.ajax 整段刷新。
func handleSessionMessages(w http.ResponseWriter, r *http.Request) {
	renderFragment(w, []string{"session/messages.html"}, "msglist", loadSessionPage(r.Context(), r.PathValue("id"), r.PathValue("sid")))
}

// loadSessionPage 拉取消息、会话(初始 busy/标题)与 workspace 名;
// 任一请求失败都不让页面 500:消息失败置 Error,列表失败则 busy/标题
// 回落默认值。运行中会话的最后一轮标记 Streaming。待审批卡片来自
// notify 中枢(见 [pendingApprovalCards]),与消息拉取相互独立。
func loadSessionPage(ctx context.Context, wsID, sid string) sessionPageData {
	data := sessionPageData{
		pageData:     pageData{Title: "Session", WorkspaceID: wsID, ActiveSessionID: sid},
		SessionID:    sid,
		SessionTitle: sid,
	}
	data.PendingCards = pendingApprovalCards(wsID, sid)
	messages, err := api.GetSessionMessages(ctx, wsID, sid)
	if err != nil {
		data.Error = err.Error()
		return data
	}
	// 按 CreatedAt 升序(消息流从上到下的自然顺序)。
	sort.SliceStable(messages, func(i, j int) bool {
		return messages[i].CreatedAt < messages[j].CreatedAt
	})
	data.Turns = toTurns(messages)

	if session, ok := findSession(ctx, wsID, sid); ok {
		data.Busy = session.IsBusy
		if session.Title != "" {
			data.SessionTitle = session.Title
		}
	}
	if data.Busy && len(data.Turns) > 0 {
		data.Turns[len(data.Turns)-1].Streaming = true
	}
	data.WorkspaceName = resolveWorkspaceName(ctx, wsID)
	if p, ok := resolveWorkspacePath(ctx, wsID); ok {
		data.WorkspacePath = p
	}
	return data
}

// pendingApprovalCards 把 notify 中枢里该会话的待处理卡片解码为审批
// 卡片渲染数据(复用 approval.go 的 approvalCardData 与掩码逻辑)。
// 解码失败的卡片静默跳过;中枢为空时返回 nil(页面 slot 隐藏)。
func pendingApprovalCards(wsID, sid string) []approvalCardData {
	cards := notify.PendingCards(wsID, sid)
	out := make([]approvalCardData, 0, len(cards))
	for _, card := range cards {
		if data, ok := approvalCardFromPayload(wsID, card.Kind, card.Payload); ok {
			out = append(out, data)
		}
	}
	return out
}

// approvalCardFromPayload 把中枢卡片(Kind + 事件内层 payload JSON)解码
// 为 approvalCardData,与 approval.go 的 handleApprovalCard 同构:
// permission 走 PermissionRequest + ParamsMasked/ParamsJSON,question 走
// QuestionRequest;Kind 未知或解码失败返回 ok=false。
func approvalCardFromPayload(wsID, kind string, payload json.RawMessage) (approvalCardData, bool) {
	data := approvalCardData{WorkspaceID: wsID}
	switch kind {
	case "permission":
		var p crushapi.PermissionRequest
		if err := json.Unmarshal(payload, &p); err != nil {
			return approvalCardData{}, false
		}
		data.Permission = &p
		if p.Params != nil {
			data.ParamsMasked = maskParams(p.Params)
		}
		data.ParamsJSON = rawParamsJSON(payload)
	case "question":
		var q crushapi.QuestionRequest
		if err := json.Unmarshal(payload, &q); err != nil {
			return approvalCardData{}, false
		}
		data.Question = &q
	default:
		return approvalCardData{}, false
	}
	return data, true
}

// rawParamsJSON 提取 payload 里 params 键的原始字节(表单回传时保持
// 原样,与 handleApprovalCard 的 probe 提取一致);无 params 键返回空串。
func rawParamsJSON(payload json.RawMessage) string {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(payload, &probe); err != nil {
		return ""
	}
	return string(probe["params"])
}

// findSession 在会话列表里按 id 找会话;列表请求失败或找不到时返回
// ok=false(busy=false、标题回落,页面不 500)。
func findSession(ctx context.Context, wsID, sid string) (crushapi.Session, bool) {
	sessions, err := api.ListSessions(ctx, wsID)
	if err != nil {
		return crushapi.Session{}, false
	}
	for _, s := range sessions {
		if s.ID == sid {
			return s, true
		}
	}
	return crushapi.Session{}, false
}

// toTurns 把消息流按轮次分组:role=user 的消息开启新轮,后续
// assistant/tool 消息的可见 part 汇入当前轮。轮内块按 kimi 的折叠
// 规则分类(见 [foldBlocks])。被忽略的 part(finish/未知)不生成块;
// 首个消息不是 user 时其之前的消息被跳过(历史会话总是从 user 开始)。
func toTurns(messages []crushapi.Message) []turnVM {
	// 第一遍:收集全部 tool_result,供 tool_call 配对(配对可能跨消息:
	// tool_call 在 assistant 消息、tool_result 在独立的 tool 消息)。
	results := make(map[string]toolResultData)
	for _, m := range messages {
		for _, p := range m.Parts {
			if p.Type == "tool_result" {
				if tr, ok := parseToolResult(p); ok && tr.ToolCallID != "" {
					results[tr.ToolCallID] = tr
				}
			}
		}
	}

	var turns []turnVM
	cur := -1 // 当前轮索引;-1 表示尚未遇到 user 消息
	var blocks []blockVM
	var firstTS, lastTS int64

	flush := func() {
		if cur < 0 {
			return
		}
		t := &turns[cur]
		t.Folded, t.Visible = foldBlocks(blocks)
		if len(t.Folded) > 0 && firstTS > 0 && lastTS >= firstTS {
			// 消息时间戳是 Unix 毫秒,换算成秒展示。
			t.FoldedSum = "已工作 " + formatDurSec((lastTS-firstTS)/1000)
		}
	}

	for _, m := range messages {
		if m.Role == "user" {
			flush()
			turns = append(turns, turnVM{UserID: m.ID, UserHTML: userMessageHTML(m)})
			cur = len(turns) - 1
			blocks = nil
			firstTS, lastTS = 0, 0
			continue
		}
		if cur < 0 {
			continue
		}
		if firstTS == 0 {
			firstTS = m.CreatedAt
		}
		lastTS = m.CreatedAt
		for _, p := range m.Parts {
			if b, ok := toBlock(p, results); ok {
				blocks = append(blocks, b)
			}
		}
	}
	flush()
	return turns
}

// userMessageHTML 渲染用户消息:取第一个 text part 走 markdown,没有
// text part 时返回空(轮次仍保留,空用户消息不显示内容)。
func userMessageHTML(m crushapi.Message) template.HTML {
	var texts []string
	var extra strings.Builder
	for _, p := range m.Parts {
		switch p.Type {
		case "text":
			var d struct {
				Text string `json:"text"`
			}
			if json.Unmarshal(p.Data, &d) == nil {
				texts = append(texts, d.Text)
			}
		case "binary", "image_url":
			// 附件/图片块:复用 toBlock 的渲染(image/attachment case
			// 不需要 tool_result 配对表)。
			if b, ok := toBlock(p, nil); ok {
				extra.WriteString(string(b.HTML))
			}
		}
	}
	var sb strings.Builder
	if len(texts) > 0 {
		sb.WriteString(string(renderMarkdown(strings.Join(texts, "\n\n"))))
	}
	sb.WriteString(extra.String())
	if sb.Len() == 0 {
		return ""
	}
	return template.HTML(sb.String())
}

// foldBlocks 应用 kimi 的折叠规则:找最后一个非空 text 块,它之前的
// 全部块(thinking/tool/shell)收进折叠区,它及之后的块平铺;整轮没有
// text 时全部块收进折叠区。
func foldBlocks(blocks []blockVM) (folded, visible []blockVM) {
	lastText := -1
	for i, b := range blocks {
		if b.Kind == "text" && strings.TrimSpace(b.Raw) != "" {
			lastText = i
		}
	}
	if lastText < 0 {
		return blocks, nil
	}
	return blocks[:lastText], blocks[lastText:]
}

// parseToolResult 解码 tool_result part;data 解码失败时 ok=false。
func parseToolResult(p crushapi.MessagePart) (toolResultData, bool) {
	var d struct {
		ToolCallID string `json:"tool_call_id"`
		Name       string `json:"name"`
		Content    string `json:"content"`
		IsError    bool   `json:"is_error"`
	}
	if err := json.Unmarshal(p.Data, &d); err != nil {
		return toolResultData{}, false
	}
	return toolResultData{ToolCallID: d.ToolCallID, Name: d.Name, Content: d.Content, IsError: d.IsError}, true
}

// toBlock 把单个 part 信封渲染成展示块;partKind 返回空串或 data 解码
// 失败时 ok=false(不渲染)。折叠类(thinking/tool_call/shell)输出
// details 折叠行(kimi 形态),内容一律 html.EscapeString 转义,与
// renderMarkdown 的转义输出同等安全。results 是跨消息收集的
// tool_result 配对表(tool_call 按 id 查状态与输出)。
func toBlock(p crushapi.MessagePart, results map[string]toolResultData) (blockVM, bool) {
	switch partKind(p) {
	case "text":
		var d struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(p.Data, &d); err != nil {
			return blockVM{}, false
		}
		return blockVM{Kind: "text", HTML: renderMarkdown(d.Text), Raw: d.Text}, true
	case "thinking":
		var d struct {
			Thinking   string `json:"thinking"`
			StartedAt  int64  `json:"started_at"`
			FinishedAt int64  `json:"finished_at"`
		}
		if err := json.Unmarshal(p.Data, &d); err != nil {
			return blockVM{}, false
		}
		title := `<span class="think-title">思考过程</span>`
		if d.StartedAt > 0 && d.FinishedAt > d.StartedAt {
			// reasoning 的 started_at/finished_at 是 Unix 秒。
			title += `<span class="think-time"> · ` + html.EscapeString(formatDurSec(d.FinishedAt-d.StartedAt)) + `</span>`
		}
		body := html.EscapeString(d.Thinking)
		html := `<details class="think"><summary>` + title + `<span class="think-car">▸</span></summary><div class="think-body"><pre class="think-text">` + body + `</pre></div></details>`
		return blockVM{Kind: "thinking", HTML: template.HTML(html), Raw: d.Thinking}, true
	case "shell":
		var d struct {
			Command  string `json:"command"`
			Output   string `json:"output"`
			ExitCode int    `json:"exit_code"`
		}
		if err := json.Unmarshal(p.Data, &d); err != nil {
			return blockVM{}, false
		}
		status := ""
		if d.ExitCode != 0 {
			status = `<span class="tl-status err">✕</span>`
		} else if strings.TrimSpace(d.Output) != "" {
			status = `<span class="tl-status ok">✓</span>`
		}
		body := `<div class="cmd-echo">` + html.EscapeString(d.Command) + `</div>`
		if strings.TrimSpace(d.Output) != "" {
			body += `<pre class="op">` + html.EscapeString(d.Output) + `</pre>`
		}
		head := `<span class="tl-name">bash</span><span class="tl-mono">` + html.EscapeString(truncate(d.Command, 80)) + `</span>`
		html := `<details class="tool-line"><summary>` + head + status + `<span class="tl-car">▸</span></summary><div class="tl-body">` + body + `</div></details>`
		return blockVM{Kind: "shell", HTML: template.HTML(html), Raw: d.Command}, true
	case "tool_call":
		var d struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Input string `json:"input"`
		}
		if err := json.Unmarshal(p.Data, &d); err != nil {
			return blockVM{}, false
		}
		name := d.Name
		if name == "" {
			name = "tool"
		}
		status := ""
		body := `<pre class="op">` + html.EscapeString(d.Input) + `</pre>`
		if tr, ok := results[d.ID]; ok {
			if tr.IsError {
				status = `<span class="tl-status err">✕</span>`
			} else {
				status = `<span class="tl-status ok">✓</span>`
			}
			if strings.TrimSpace(tr.Content) != "" {
				body = `<pre class="op">` + html.EscapeString(tr.Content) + `</pre>`
			} else {
				body = `<div class="op-empty">（无输出）</div>`
			}
		}
		head := `<span class="tl-name">` + html.EscapeString(name) + `</span><span class="tl-mono">` + html.EscapeString(truncate(toolArgSummary(d.Name, d.Input), 80)) + `</span>`
		html := `<details class="tool-line"><summary>` + head + status + `<span class="tl-car">▸</span></summary><div class="tl-body">` + body + `</div></details>`
		return blockVM{Kind: "tool_call", HTML: template.HTML(html), Raw: d.Input}, true
	case "image":
		var d struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal(p.Data, &d); err != nil || d.URL == "" {
			return blockVM{}, false
		}
		html := `<img class="msg-img" src="` + html.EscapeString(d.URL) + `" alt="image" loading="lazy">`
		return blockVM{Kind: "image", HTML: template.HTML(html), Raw: d.URL}, true
	case "attachment":
		// binary part 的 data 是 message.BinaryContent 的默认 JSON
		// 序列化(无 tag,字段名 Path/MIMEType/Data;Data 为 base64)。
		var d struct {
			Path     string
			MIMEType string
			Data     string
		}
		if err := json.Unmarshal(p.Data, &d); err != nil {
			return blockVM{}, false
		}
		name := filepath.Base(d.Path)
		if name == "" || name == "." || name == "/" {
			name = "附件"
		}
		var body string
		if strings.HasPrefix(strings.ToLower(d.MIMEType), "image/") && d.Data != "" {
			body = `<img class="msg-img" src="data:` + html.EscapeString(d.MIMEType) + `;base64,` + d.Data + `" alt="` + html.EscapeString(name) + `" loading="lazy">`
		} else {
			// 非图片附件:文件名 chip。base64 内容已随消息返回,不在此
			// 内联展示,避免页面 DOM 膨胀。
			body = `<span class="attach-chip-static">📎 <span class="attach-name">` + html.EscapeString(name) + `</span></span>`
		}
		return blockVM{Kind: "attachment", HTML: template.HTML(body), Raw: name}, true
	default:
		return blockVM{}, false
	}
}

// toolArgSummary 从工具参数 JSON 里提取语义字段做单行摘要:Bash 取
// command、文件类工具取路径、搜索取 pattern、网络取 url;解析失败或
// 无匹配字段时回退到原始参数文本。
func toolArgSummary(name, input string) string {
	var m map[string]any
	if json.Unmarshal([]byte(input), &m) != nil {
		return input
	}
	switch strings.ToLower(name) {
	case "bash", "shell", "sh":
		if s, ok := m["command"].(string); ok && s != "" {
			return s
		}
	case "edit", "write", "read", "view", "ls", "glob":
		for _, k := range []string{"file_path", "path", "pattern"} {
			if s, ok := m[k].(string); ok && s != "" {
				return s
			}
		}
	case "grep", "search":
		if s, ok := m["pattern"].(string); ok && s != "" {
			return s
		}
	case "web_fetch", "fetch", "web_search", "tavily_search":
		for _, k := range []string{"url", "query"} {
			if s, ok := m[k].(string); ok && s != "" {
				return s
			}
		}
	}
	if s, ok := m["command"].(string); ok && s != "" {
		return s
	}
	if s, ok := m["path"].(string); ok && s != "" {
		return s
	}
	return input
}

// truncate 截断长文本到 max 字符(Bash 参数、命令等单行摘要用;CSS 的
// ellipsis 兜底多行显示)。
func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

// formatDurSec 把秒时长格式化为 kimi 风格:42s / 2m30s / 1h5m。
func formatDurSec(secs int64) string {
	if secs < 1 {
		return "1s"
	}
	if secs < 60 {
		return fmt.Sprintf("%ds", secs)
	}
	if secs < 3600 {
		return fmt.Sprintf("%dm%ds", secs/60, secs%60)
	}
	return fmt.Sprintf("%dh%dm", secs/3600, (secs%3600)/60)
}
