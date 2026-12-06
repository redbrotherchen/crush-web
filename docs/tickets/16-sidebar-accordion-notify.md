# T16 侧边栏(手风琴展开 + 全局待审批角标 + notify 中枢)

## 目标

1. 点击 workspace 行 = 就地手风琴展开(懒加载其会话列表),不再整页跳转;允许多展开;当前 workspace 自动展开;点会话才跳转(SPEC §11 D11)。
2. 全局待审批角标:crush-web 自启动起消费全部 workspace 的 SSE 事件,维护待审批/待回答 map;侧边栏 workspace 行显示红点计数,点击跳对应会话(SPEC §11 D12)。

## 范围

### 1. notify 中枢(`internal/notify/notify.go` + `notify_test.go`,新包)

API 按 00-index §D2(签名/语义钉死,T17 依赖):

```go
func Ingest(wsID string, raw []byte)
type PendingInfo struct { Count int `json:"count"`; SessionID string `json:"session_id"` }
func PendingSummary() map[string]PendingInfo
type PendingCard struct { Kind string `json:"kind"`; Payload json.RawMessage `json:"payload"` }
func PendingCards(wsID, sid string) []PendingCard
```

- raw 是 SSE 整帧 `data:` 行内容 JSON;外层信封 `{"type": PayloadType, "payload": {"type": "created|updated|deleted", "payload": {...}}}`(00-index §B 双层信封)。
- 累积:`permission_request`(会话 id 在内层 payload 的 `session_id`)、`question_batch_request`(内层 `session_id`)。
- 清理:`permission_notification`(内层 `tool_call_id` 匹配)、`question_batch_notification`(内层 `batch_id` 匹配)、任一 session 的 `run_complete`(内层 `session_id`)→ 清该会话全部卡片。
- 并发安全(mutex);测试覆盖累积/清理/跨 workspace 隔离。

### 2. prewarm 转发(例外追加:`internal/prewarm/prewarm.go` + `prewarm_test.go`)

- `attachUntilClosed` 的 `io.Copy(io.Discard, ...)`(line 131)改为 `bufio.Scanner` 逐行读,收集 `data: ` 前缀行的内容(按 crush-web `internal/events` 的既有解析约定,参照其代码),每帧调 `notify.Ingest(wsID, raw)`。
- 其余逻辑(激活/重连/幂等)不动;prewarm_test.go 补一条「收到帧 → Ingest 被调用」的断言(可注入 ingest 函数或直接断 notify 状态)。
- 注意:prewarm 只保活不消费的历史语义被此改动打破,包注释同步更新。

### 3. 侧边栏改造(`internal/web/sidebar.go` + `internal/templates/partials/sidebar.html` + 新 `internal/templates/partials/ws_sessions.html`)

- workspace 行由 `<a href="/workspaces/{id}/sessions">` 改为 `<button type="button" class="ws-link">`(不再导航);行内放一个「待批红点」`<span class="ws-badge" data-ws="{{$ws.ID}}">`(计数 >0 时显示)。
- 展开区 `<div class="ws-sessions" data-ws-sessions="{{$ws.ID}}">`:active workspace 服务端预填(现有逻辑),非 active 为空;点击行 toggle `.open`,首次展开时 `hx-get /workspaces/{id}/sessions/sidebar-fragment` 拉片段填入。
- 新片段路由 `GET /workspaces/{id}/sessions/sidebar-fragment`(sidebar.go 内 init 注册):渲染 `ws_sessions.html` 的 define `"wssessions"`(会话链接列表,复用现有 sess-link 样式),data 含 WorkspaceID + Sessions。
- 每个会话行末尾加菜单挂载点(契约给 T19):
  ```html
  <span class="sess-menu-slot" hx-get="/workspaces/{{$ws.ID}}/sessions/{{.ID}}/manage-menu" hx-trigger="click" hx-swap="innerHTML"></span>
  ```
  (T19 实现菜单片段;你只需放这个空 span,桌面 hover 显形、手机常显,样式写本模板 `<style>` 块。)
- **brand 链接** `href="/"` 改为 `href="/recent"`(T18 提供)。
- 手风琴 JS(本模板 `<script>` 块):toggle、懒加载 htmx 处理、红点轮询。
- **红点轮询 JS**:每 5s `htmx.ajax("GET", "/pending-requests", {target: "#pending-holder"})`?——更简单:fetch `/pending-requests` 纯 JS,按 `data-ws` 更新各 `.ws-badge` 的显隐与计数;红点包一层 `<a href="/workspaces/{ws}/sessions/{sid}">`(用 PendingInfo.SessionID 拼),无会话时纯 span。注意别让点击红点触发 workspace 行 toggle(事件隔离)。

### 4. 待审批摘要路由(`internal/web/pending.go` + `pending_test.go`,新)

- `GET /pending-requests` → `{"workspaces": {"<wsID>": {"count": n, "session_id": "<sid>"}}, "total": m}`(来自 `notify.PendingSummary()`),JSON 200。

## 不做

- 不改 style.css/themes.css(样式写 sidebar.html 与 ws_sessions.html 的 `<style>` 块)。
- 不做桌面/手机互斥展开;不做 badge 的推送(5s 轮询够用)。

## 前置依赖

- 契约:T18 `GET /recent`;T19 manage-menu 路由(只依赖字符串,不依赖代码)。
- `internal/events` 的 SSE 解析约定(读它,不要重复发明)。

## 涉及文件(独占)

- `internal/notify/notify.go`(新)、`internal/notify/notify_test.go`(新)
- `internal/prewarm/prewarm.go`、`internal/prewarm/prewarm_test.go`(例外追加)
- `internal/web/sidebar.go`、`internal/web/sidebar_test.go`
- `internal/web/pending.go`(新)、`internal/web/pending_test.go`(新)
- `internal/templates/partials/sidebar.html`、`internal/templates/partials/ws_sessions.html`(新)

## 实现要点

- `loadSidebar` 保持只拉 active 的会话列表;非 active 的会话靠懒加载片段。
- 手风琴状态纯客户端 class,页面刷新即回默认(active 展开)——符合预期,不持久化。
- 手机抽屉现有 JS 在点击 `<a>` 时关闭抽屉(base.html):workspace 行已改 `<button>`,不会误关;红点链接是 `<a>`,点击会跳转并关抽屉(正确)。
- 构建命令:00-index §6。不运行 git。

## 验收标准

1. 点击非 active workspace 行 → 就地展开并异步加载会话列表;再点收起;active 始终展开;点会话链接跳转;`＋` 照旧
2. TUI 触发一个待审批(例如提问模式下跑一个 bash 工具)→ 侧边栏该 workspace 红点 + 计数(5s 内);批准/拒绝后红点消失
3. `/pending-requests` 返回正确 JSON;brand 点击 → `/recent`(T18 落地后 302)
4. `go test ./...` 全绿(含 prewarm 新断言)

## 测试要求

- notify:Ingest 累积(双层信封剥壳)、三类清理、跨 workspace 隔离、并发 Ingest+Summary 无 race(可 `-race` 不必,普通测试即可)
- sidebar:片段路由(有会话/无会话/上游失败)、模板断言(ws-link 为 button、badge span、menu-slot 存在)
- pending:handler JSON 形状
- prewarm:帧转发断言
