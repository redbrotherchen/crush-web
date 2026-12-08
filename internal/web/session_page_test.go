package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
	"github.com/redbrotherchen/crush-web/internal/notify"
)

// msgPart 构造测试用 part 信封({“type”,“data”}):data 任意可序列化值,
// 用 json.Marshal 保证嵌套 markdown/引号转义正确。
func msgPart(typ string, data any) crushapi.MessagePart {
	raw, err := json.Marshal(data)
	if err != nil {
		panic(err)
	}
	return crushapi.MessagePart{Type: typ, Data: raw}
}

// sessionPageMockHandler 构造响应消息/会话/workspace 列表的 mock 分发。
func sessionPageMockHandler(messages []crushapi.Message, sessions []crushapi.Session, workspaces []crushapi.Workspace) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/workspaces/ws1/sessions/s1/messages":
			json.NewEncoder(w).Encode(messages)
		case "/v1/workspaces/ws1/sessions":
			json.NewEncoder(w).Encode(sessions)
		case "/v1/workspaces":
			json.NewEncoder(w).Encode(workspaces)
		default:
			http.NotFound(w, r)
		}
	}
}

// sessionPageMessages 覆盖全部 part 类别的测试消息:user 消息含
// markdown(标题/代码/列表/链接/script 注入),assistant 消息含
// reasoning/text/shell_command/tool_call/finish,tool 消息含配对的
// tool_result(tool_call_id=tc-1)。reasoning 带 started_at/finished_at
// 供时长渲染,shell 带 output/exit_code 供状态渲染。
func sessionPageMessages() []crushapi.Message {
	return []crushapi.Message{
		{
			ID: "m-tool", Role: "tool", CreatedAt: 3000,
			Parts: []crushapi.MessagePart{msgPart("tool_result", map[string]string{
				"tool_call_id": "tc-1", "name": "bash", "content": "hello.txt",
			})},
		},
		{
			ID: "m-user", Role: "user", CreatedAt: 1000,
			Parts: []crushapi.MessagePart{msgPart("text", map[string]string{
				"text": "## 需求\n\n写个 `hello` 脚本\n\n- 步骤一\n- 步骤二\n\n```shell\nls -la\n```\n\n链接 [charm](https://charm.land)\n\n<script>alert(1)</script>",
			})},
		},
		{
			ID: "m-assistant", Role: "assistant", CreatedAt: 2000,
			Parts: []crushapi.MessagePart{
				msgPart("reasoning", map[string]any{
					"thinking": "思考中…", "started_at": int64(2), "finished_at": int64(3),
				}),
				msgPart("text", map[string]string{"text": "完成了。"}),
				msgPart("shell_command", map[string]any{"command": "ls -la", "output": "file list", "exit_code": 0}),
				msgPart("tool_call", map[string]string{"id": "tc-1", "name": "bash", "input": `{"command":"ls -la"}`}),
				msgPart("finish", map[string]string{"reason": "completed"}),
			},
		},
	}
}

// TestSessionPageRender:整页渲染全部历史消息(mock 故意乱序返回,页面
// 按 CreatedAt 升序),按轮次分组(用户消息为界),正文前的 thinking 收
// 进「工作中…」折叠条(busy 会话默认展开),正文后的 shell/tool_call
// 平铺为工具行,markdown 标题/代码块/列表/链接正确,script 注入被省略
// 不执行,配对 tool_result 挂到 tool 块输出,挂载点契约(#composer/
// #approval-slot/#run-controls/文件链接)齐全,busy 徽标与标题来自
// ListSessions。
func TestSessionPageRender(t *testing.T) {
	sessions := []crushapi.Session{{ID: "s1", Title: "我的会话", IsBusy: true}}
	setCrush(t, sessionPageMockHandler(sessionPageMessages(), sessions, []crushapi.Workspace{{ID: "ws1", Path: "/home/user/proj"}}))

	rec := get(t, "/workspaces/ws1/sessions/s1")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()

	// 消息顺序按 CreatedAt 升序:user(1000) < assistant(2000) < tool(3000)。
	for _, want := range []string{
		"<title>Session · Crush</title>",
		`<h1 class="session-title">我的会话</h1>`,
		`<div class="turn" id="turn-m-user">`,
		`<div class="msg msg-user" id="msg-m-user">`,
		"<h2>需求</h2>",
		"<code>hello</code>",
		"<li>步骤一</li>",
		"<li>步骤二</li>",
		`<pre><code class="language-shell">ls -la`,
		`<a target="_blank" rel="noopener" href="https://charm.land">`,
		"<!-- raw HTML omitted -->",
		// busy 会话:折叠条默认展开,标题为「工作中…」
		`<details class="turn-fold" open>`,
		`<span class="tf-sum">工作中…</span>`,
		// thinking 折叠行:标题 + 时长(finished-started = 1s)
		`<details class="think">`,
		`<span class="think-title">思考过程</span>`,
		`<span class="think-time"> · 1s</span>`,
		`<pre class="think-text">思考中…</pre>`,
		// 正文后的工具行:shell 带命令回显与输出面板
		`<details class="tool-line">`,
		`<span class="tl-name">bash</span>`,
		`<div class="cmd-echo">ls -la</div>`,
		`<pre class="op">file list</pre>`,
		// 配对的 tool_result:输出挂到 tool 块,状态 ok
		`class="tl-status ok"`,
		`<pre class="op">hello.txt</pre>`,
		// 运行中提示与 busy 徽标
		`<div class="activity-notice" role="status">工作中…</div>`,
		`<span class="badge badge-busy">运行中</span>`,
		"proj", // topbar workspace 名
		// 挂载点契约 + T17 新增:git chip 容器与「↓ 新消息」浮标
		`id="approval-slot"`,
		`id="composer"`,
		`hx-get="/workspaces/ws1/sessions/s1/composer"`,
		"输入区加载中…",
		`hx-get="/workspaces/ws1/sessions/s1/run-controls"`,
		`href="/workspaces/ws1/sessions/s1/files"`,
		// 侧边栏(T16 手风琴形态):新建会话表单 + 当前会话链接高亮
		`action="/workspaces/ws1/sessions"`,
		`href="/workspaces/ws1/sessions/s1"`,
		`class="sess-link sess-active"`,
		`new EventSource("/workspaces/" + WS_ID + "/events/stream")`,
		`"/workspaces/" + WS_ID + "/sessions/" + SID + "/messages"`,
		`"/workspaces/" + WS_ID + "/sessions/" + SID + "/run-controls"`,
		`"/workspaces/" + WS_ID + "/sessions/" + SID + "/approval-card"`,
		"JSON.stringify(inner)",
		"htmx:afterSwap",
		// T17:git chip(hx 属性:load + 15s 轮询 + visibilitychange 触发的 refresh)
		`id="git-status"`,
		`hx-get="/workspaces/ws1/git-status"`,
		`hx-trigger="load, every 15s, refresh"`,
		`hx-swap="innerHTML"`,
		// T17:新消息浮标与可见性恢复刷新脚本
		`id="jump-latest"`,
		"↓ 新消息",
		`jump.hidden = true;`,
		`jump.hidden = false;`,
		"visibilitychange",
		`htmx.trigger(chip, "refresh")`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q", want)
		}
	}

	// 注入的 script 不能原样出现(会执行);块级 raw HTML 被整体省略,
	// 内层文本也不显示;finish part 的 reason 不渲染;未配对独立的
	// tool_result 不再渲染(已合并进 tool 块)。
	for _, forbid := range []string{"<script>alert(1)", "alert(1)", "completed", `id="msg-m-assistant"`, `id="msg-m-tool"`} {
		if strings.Contains(body, forbid) {
			t.Fatalf("body should not contain %q", forbid)
		}
	}

	// 布局顺序:用户消息 → 折叠条(thinking)→ 正文 → 工具行;tool 输出
	// 来自配对的 tool_result(hello.txt 在 op 面板内,非独立消息)。
	seq := []string{`id="msg-m-user"`, `<span class="think-title">`, "完成了。", `class="tl-status ok"`}
	prev := -1
	for _, s := range seq {
		i := strings.Index(body, s)
		if i == -1 {
			t.Fatalf("sequence item %q missing", s)
		}
		if i < prev {
			t.Fatalf("sequence out of order: %q at %d after %d", s, i, prev)
		}
		prev = i
	}
}

// TestSessionPageFragment:消息区片段只返回 msglist 内层,无 base 壳,
// 不含页面 JS 与挂载点。
func TestSessionPageFragment(t *testing.T) {
	setCrush(t, sessionPageMockHandler(sessionPageMessages(), []crushapi.Session{{ID: "s1"}}, nil))

	rec := get(t, "/workspaces/ws1/sessions/s1/messages")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET fragment status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{`<div class="msg msg-user"`, "<!-- raw HTML omitted -->"} {
		if !strings.Contains(body, want) {
			t.Fatalf("fragment missing %q", want)
		}
	}
	for _, forbid := range []string{
		"<!DOCTYPE html>", `class="sidebar"`, "htmx.min.js",
		"new EventSource", "approval-slot", "composer", "run-controls",
		"git-status", "jump-latest", "visibilitychange",
	} {
		if strings.Contains(body, forbid) {
			t.Fatalf("fragment should not contain %q", forbid)
		}
	}
}

// TestSessionPageBusyFallback:ListSessions 里找不到 sid 或列表请求失败
// 时,busy 回落 false(无 busy 徽标),页面仍 200 不 500。
func TestSessionPageBusyFallback(t *testing.T) {
	cases := []struct {
		name     string
		sessions []crushapi.Session
		err      bool
	}{
		{"not found", []crushapi.Session{{ID: "other"}}, false},
		{"list error", nil, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			messages := sessionPageMessages()
			handle := func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v1/workspaces/ws1/sessions/s1/messages":
					json.NewEncoder(w).Encode(messages)
				case "/v1/workspaces/ws1/sessions":
					if c.err {
						http.Error(w, "boom", http.StatusInternalServerError)
						return
					}
					json.NewEncoder(w).Encode(c.sessions)
				default:
					http.NotFound(w, r)
				}
			}
			setCrush(t, http.HandlerFunc(handle))

			rec := get(t, "/workspaces/ws1/sessions/s1")
			if rec.Code != http.StatusOK {
				t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
			}
			body := rec.Body.String()
			if strings.Contains(body, "badge-busy") {
				t.Fatalf("body should not have busy badge")
			}
			if !strings.Contains(body, `<span class="badge">空闲</span>`) {
				t.Fatalf("body missing idle badge")
			}
			if !strings.Contains(body, `id="msg-m-user"`) {
				t.Fatalf("body missing messages")
			}
		})
	}
}

// TestSessionPageCrushUnreachable:crush 不可达时整页仍 200,渲染错误
// 卡片与重试按钮(重试 hx-get 消息片段,target #messages),不 500。
func TestSessionPageCrushUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // 关掉后 api 指向的地址必然连不上
	old := api
	api = crushapi.New(url)
	t.Cleanup(func() { api = old })

	rec := get(t, "/workspaces/ws1/sessions/s1")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"error-card",
		"crush server 不可达",
		`hx-get="/workspaces/ws1/sessions/s1/messages"`,
		`hx-target="#messages"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("unreachable body missing %q", want)
		}
	}
}

// TestSessionPageEmpty:空消息列表渲染空态文案。
func TestSessionPageEmpty(t *testing.T) {
	setCrush(t, sessionPageMockHandler(nil, []crushapi.Session{{ID: "s1"}}, nil))

	rec := get(t, "/workspaces/ws1/sessions/s1")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "还没有消息。在下方输入开始对话") {
		t.Fatalf("body missing empty state")
	}
}

// TestSessionPageTurns:toTurns 按 user 消息分组,首个非 user 消息被
// 跳过,finish part 忽略,正文前的 thinking 收进 Folded(附「已工作」
// 摘要),text/image/attachment 及之后的块进 Visible,纯忽略 part 的
// 消息不产生块。
func TestSessionPageTurns(t *testing.T) {
	turns := toTurns([]crushapi.Message{
		{
			ID: "m-orphan", Role: "assistant", CreatedAt: 500,
			Parts: []crushapi.MessagePart{msgPart("text", map[string]string{"text": "前面没有 user,应跳过"})},
		},
		{
			ID: "m-user", Role: "user", CreatedAt: 1000,
			Parts: []crushapi.MessagePart{msgPart("text", map[string]string{"text": "hi"})},
		},
		{
			ID: "m-assistant", Role: "assistant", CreatedAt: 2000,
			Parts: []crushapi.MessagePart{
				msgPart("reasoning", map[string]any{
					"thinking": "deep", "started_at": int64(2), "finished_at": int64(4),
				}),
				msgPart("text", map[string]string{"text": "done"}),
				msgPart("finish", map[string]string{"reason": "done"}),
				msgPart("image_url", map[string]string{"url": "https://x/y.png"}),
			},
		},
		{ID: "m-tool", Role: "tool", CreatedAt: 3000, Parts: []crushapi.MessagePart{msgPart("finish", map[string]string{"reason": "only"})}},
	})

	if len(turns) != 1 {
		t.Fatalf("toTurns returned %d turns, want 1 (orphan skipped)", len(turns))
	}
	tr := turns[0]
	if tr.UserID != "m-user" || tr.UserHTML != renderMarkdown("hi") {
		t.Fatalf("turn = %+v, want m-user/hi", tr)
	}
	if len(tr.Folded) != 1 || tr.Folded[0].Kind != "thinking" {
		t.Fatalf("folded = %+v, want [thinking]", tr.Folded)
	}
	if !strings.Contains(string(tr.Folded[0].HTML), "<span class=\"think-title\">思考过程</span>") {
		t.Fatalf("thinking head missing title: %s", tr.Folded[0].HTML)
	}
	if !strings.Contains(string(tr.Folded[0].HTML), "<span class=\"think-time\"> · 2s</span>") {
		t.Fatalf("thinking head missing duration: %s", tr.Folded[0].HTML)
	}
	if tr.FoldedSum == "" {
		t.Fatalf("folded summary empty, want 已工作 Ns")
	}
	if len(tr.Visible) != 2 || tr.Visible[0].Kind != "text" || tr.Visible[0].HTML != renderMarkdown("done") {
		t.Fatalf("visible = %+v, want [text done]", tr.Visible)
	}
	if len(tr.Visible) != 2 || tr.Visible[1].Kind != "image" ||
		!strings.Contains(string(tr.Visible[1].HTML), `src="https://x/y.png"`) {
		t.Fatalf("visible[1] = %+v, want image block", tr.Visible)
	}
}

// TestToBlockToolPairing:tool_call 与跨消息的 tool_result 配对:成功给
// ok 状态与输出面板,is_error 给 err 状态;未配对 tool_call 只渲染头部
// (参数原文为 body),参数摘要从 input JSON 提取 command。
func TestToBlockToolPairing(t *testing.T) {
	results := map[string]toolResultData{
		"ok":  {ToolCallID: "ok", Content: "done output", IsError: false},
		"bad": {ToolCallID: "bad", IsError: true},
	}
	okBlk, built := toBlock(msgPart("tool_call", map[string]string{"id": "ok", "name": "bash", "input": `{"command":"ls"}`}), results)
	if !built {
		t.Fatalf("tool_call block not produced")
	}
	for _, want := range []string{`class="tl-status ok"`, "<pre class=\"op\">done output</pre>", "<span class=\"tl-mono\">ls</span>"} {
		if !strings.Contains(string(okBlk.HTML), want) {
			t.Fatalf("paired tool block missing %q: %s", want, okBlk.HTML)
		}
	}
	bad, _ := toBlock(msgPart("tool_call", map[string]string{"id": "bad", "name": "edit", "input": `{"file_path":"a.go"}`}), results)
	for _, want := range []string{`class="tl-status err"`, `<div class="op-empty">（无输出）</div>`} {
		if !strings.Contains(string(bad.HTML), want) {
			t.Fatalf("error tool block missing %q: %s", want, bad.HTML)
		}
	}
	unpaired, _ := toBlock(msgPart("tool_call", map[string]string{"id": "none", "name": "bash", "input": `{"command":"pwd"}`}), results)
	if strings.Contains(string(unpaired.HTML), "tl-status") {
		t.Fatalf("unpaired tool block should have no status: %s", unpaired.HTML)
	}
	if !strings.Contains(string(unpaired.HTML), "<pre class=\"op\">") {
		t.Fatalf("unpaired tool block missing input body: %s", unpaired.HTML)
	}
}

// TestUserMessageHTMLAttachments:user 消息渲染 text + binary(附件 chip)
// + image_url(图片)三种 part,纯附件(无 text)消息不返回空。
func TestUserMessageHTMLAttachments(t *testing.T) {
	msg := crushapi.Message{
		Parts: []crushapi.MessagePart{
			msgPart("text", map[string]string{"text": "看图"}),
			msgPart("binary", map[string]any{
				"Path": `C:\docs\spec.txt`, "MIMEType": "text/plain", "Data": "aGVsbG8=",
			}),
			msgPart("image_url", map[string]string{"url": "https://x/pic.png"}),
		},
	}
	html := string(userMessageHTML(msg))
	for _, want := range []string{"看图", "spec.txt", `src="https://x/pic.png"`} {
		if !strings.Contains(html, want) {
			t.Fatalf("userMessageHTML missing %q: %s", want, html)
		}
	}

	// 纯附件无文字:不返回空。
	only := crushapi.Message{Parts: []crushapi.MessagePart{
		msgPart("binary", map[string]any{"Path": "a.txt", "MIMEType": "text/plain", "Data": "eA=="}),
	}}
	if got := string(userMessageHTML(only)); !strings.Contains(got, "a.txt") {
		t.Fatalf("attachment-only message missing chip: %q", got)
	}
}

// TestMarkdownRender:标题/围栏代码块/列表 smoke。
func TestMarkdownRender(t *testing.T) {
	md := "# 标题\n\n```go\nfmt.Println(1)\n```\n\n- a\n- b"
	got := string(renderMarkdown(md))
	for _, want := range []string{
		"<h1>标题</h1>",
		`<pre><code class="language-go">`,
		"fmt.Println(1)",
		"<li>a</li>",
		"<li>b</li>",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("renderMarkdown missing %q in %q", want, got)
		}
	}
}

// TestMarkdownLinkTarget:所有链接统一追加 target=_blank rel=noopener,
// 无链接时不动。
func TestMarkdownLinkTarget(t *testing.T) {
	got := string(renderMarkdown("[a](https://example.com) [b](https://example.org) [c](https://example.net)"))
	if n := strings.Count(got, `target="_blank" rel="noopener" href=`); n != 3 {
		t.Fatalf("link targets = %d, want 3 in %q", n, got)
	}
	if strings.Contains(got, `<a href="`) {
		t.Fatalf("bare link left unprocessed: %q", got)
	}

	plain := string(renderMarkdown("no links here"))
	if strings.Contains(plain, "noopener") {
		t.Fatalf("plain text should not gain link attributes: %q", plain)
	}
}

// TestMarkdownRawHTML:消息里的原始 HTML(goldmark 默认不启用 raw
// HTML)被中性化为省略注释:块级标签整体省略、行内标签只留文本,标签
// 本身绝不出现在输出里,注入的 script 不进入 DOM 执行。
func TestMarkdownRawHTML(t *testing.T) {
	// 块级:整段省略,内容也不显示。
	block := string(renderMarkdown("<script>alert(1)</script>"))
	if !strings.Contains(block, "<!-- raw HTML omitted -->") {
		t.Fatalf("block raw HTML not omitted: %q", block)
	}
	if strings.Contains(block, "<script>") || strings.Contains(block, "alert(1)") {
		t.Fatalf("block script leaked into output: %q", block)
	}

	// 行内:标签省略,内层文本以纯文本保留(转义输出,不执行)。
	inline := string(renderMarkdown("before <script>alert(1)</script> after"))
	if !strings.Contains(inline, "<!-- raw HTML omitted -->") {
		t.Fatalf("inline raw HTML not omitted: %q", inline)
	}
	if strings.Contains(inline, "<script>") {
		t.Fatalf("inline script tag leaked into output: %q", inline)
	}
	if !strings.Contains(inline, "alert(1)") {
		t.Fatalf("inline script inner text lost: %q", inline)
	}
}

// TestPartKindMapping:partKind 把线上 part 信封的 type 映射为展示
// 类型;finish/未知/空 type 不渲染。
func TestPartKindMapping(t *testing.T) {
	cases := []struct {
		name string
		part crushapi.MessagePart
		want string
	}{
		{"text", msgPart("text", nil), "text"},
		{"reasoning shows as thinking", msgPart("reasoning", nil), "thinking"},
		{"tool_result", msgPart("tool_result", nil), "tool_result"},
		{"shell_command shows as shell", msgPart("shell_command", nil), "shell"},
		{"tool_call", msgPart("tool_call", nil), "tool_call"},
		{"image_url shows as image", msgPart("image_url", nil), "image"},
		{"binary shows as attachment", msgPart("binary", nil), "attachment"},
		{"finish ignored", msgPart("finish", nil), ""},
		{"unknown type ignored", msgPart("some_future_part", nil), ""},
		{"empty type ignored", crushapi.MessagePart{}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := partKind(c.part); got != c.want {
				t.Fatalf("partKind(%+v) = %q, want %q", c.part, got, c.want)
			}
		})
	}
}

// sessionPageMockHandler17 响应 ws17 的 mock 分发(消息/会话/workspace),
// 供 notify 落地卡片测试使用。ws17/s17 是 T17 专属测试 id,避免与
// 其他 ticket 的测试数据污染共享 notify 中枢状态。
func sessionPageMockHandler17() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/workspaces/ws17/sessions/s17/messages":
			json.NewEncoder(w).Encode([]crushapi.Message{})
		case "/v1/workspaces/ws17/sessions":
			json.NewEncoder(w).Encode([]crushapi.Session{{ID: "s17"}})
		case "/v1/workspaces":
			json.NewEncoder(w).Encode([]crushapi.Workspace{{ID: "ws17", Path: "/repo"}})
		default:
			http.NotFound(w, r)
		}
	}
}

// ingestFrame 把双层信封 SSE 帧(§B:外层 type + 内层 created/payload)
// 喂给 notify 中枢,模拟 prewarm 收到帧的路径。
func ingestFrame(t *testing.T, wsID, kind string, inner any) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"type": kind,
		"payload": map[string]any{
			"type":    "created",
			"payload": inner,
		},
	})
	if err != nil {
		t.Fatalf("marshal frame: %v", err)
	}
	notify.Ingest(wsID, raw)
}

// TestSessionPageApprovalSlotHidden:notify 中枢无该会话卡片时,
// #approval-slot 保持 hidden(页面与 T17 之前无异)。
func TestSessionPageApprovalSlotHidden(t *testing.T) {
	setCrush(t, sessionPageMockHandler17())

	rec := get(t, "/workspaces/ws17/sessions/s17")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), `id="approval-slot" hidden`) {
		t.Fatalf("empty hub: approval slot should stay hidden")
	}
}

// TestSessionPagePendingCards:notify 中枢有 permission + question 卡片时,
// 整页服务端落地渲染(不等 SSE 重发):slot 去掉 hidden,卡片复用
// approval.html 的 "approvalcard" define(批准/拒绝/提交按钮、打码参数、
// 题组字段),与 SSE 渲染的卡片同构,且按到达顺序排列。
func TestSessionPagePendingCards(t *testing.T) {
	ingestFrame(t, "ws17", "permission_request", crushapi.PermissionRequest{
		ID:          "p1",
		SessionID:   "s17",
		ToolCallID:  "tc-1",
		ToolName:    "bash",
		Description: "运行 shell 命令",
		Action:      "run",
		Path:        "/repo/x.sh",
		Params:      map[string]any{"command": "rm -rf /", "token": "secret-token"},
	})
	ingestFrame(t, "ws17", "question_batch_request", crushapi.QuestionRequest{
		ID:           "q1",
		SessionID:    "s17",
		ConfirmTitle: "确认操作",
		Questions: []crushapi.QuestionItem{
			{ID: "q1a", Type: "yes_no", Label: "继续吗?", Question: "是否继续"},
		},
	})

	setCrush(t, sessionPageMockHandler17())
	rec := get(t, "/workspaces/ws17/sessions/s17")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		// 落地卡片包装与 permission 卡内容
		`<div class="pending-wrap">`,
		"运行 shell 命令",
		`name="id" value="p1"`,
		`name="grant" value="allow"`,
		`name="grant" value="deny"`,
		`name="params_json"`,
		"***", // params 里 token 被 maskParams 打码
		// question 卡内容
		"确认操作",
		`name="batch_request_id" value="q1"`,
		`name="qid.0" value="q1a"`,
		`name="qtype.0" value="yes_no"`,
		"继续吗?",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("pending cards body missing %q", want)
		}
	}
	if strings.Contains(body, `id="approval-slot" hidden`) {
		t.Fatalf("seeded hub: approval slot should not be hidden")
	}
	// 中枢按到达顺序返回:permission(p1)先于 question(q1)。
	if pi, qi := strings.Index(body, `value="p1"`), strings.Index(body, `value="q1"`); pi == -1 || qi == -1 || pi > qi {
		t.Fatalf("cards out of order: p1 at %d, q1 at %d", pi, qi)
	}
}
