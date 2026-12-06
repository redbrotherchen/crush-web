# T08 会话页:消息流 + SSE 实时更新(简化版)

## 目标

`GET /workspaces/{id}/sessions/{sid}`:会话页,核心页面。服务端渲染历史消息(markdown)+ SSE 事件触发**整段刷新**(无增量追加、无去重)。本 ticket 同时是 T09/T10/T11/T12 的宿主页面骨架。

> ⚠️ 实时模型(钉死,比原方案简化):SSE 事件 → 页面 JS 去抖 300ms → `htmx.ajax` 重新拉取「消息区片段」整段替换 `#messages`。不写客户端逐条追加、不写去重逻辑。
> ⚠️ 挂载契约见 00-index §C(div ID、片段路由路径全部钉死,不得偏离)。

## 范围

- `internal/web/session_page.go`:
  - init() 注册两个路由:
    - `GET /workspaces/{id}/sessions/{sid}` — 整页:`api.GetSessionMessages` 全量渲染(按 CreatedAt 升序)+ 页面骨架
    - `GET /workspaces/{id}/sessions/{sid}/messages` — 片段:只渲染 `#messages` 内层(供 SSE 刷新)
  - busy 初始值:调 `api.ListSessions` 找 sid 取 `IsBusy`(找不到视为 false)
- `internal/web/markdown.go`:`func renderMarkdown(s string) template.HTML` — goldmark 渲染(默认安全配置,不启用 raw HTML);渲染后 post-process:正则把 `<a href="` 替换为 `<a target="_blank" rel="noopener" href="`(简单字符串处理即可)
- `internal/templates/session/messages.html`:
  - `{{define "content"}}`(整页用):
    - 头部:会话标题 + `#run-controls` 占位(`<div id="run-controls" hx-get="/workspaces/{{.WorkspaceID}}/sessions/{{.SessionID}}/run-controls" hx-trigger="load" hx-swap="outerHTML">…</div>`)+ 「文件」链接 `/workspaces/{{.WorkspaceID}}/sessions/{{.SessionID}}/files` + 「← 返回」
    - `<div id="messages" class="messages">{{template "msglist" .}}</div>`
    - `#approval-slot`:`<div id="approval-slot" hidden></div>`
    - `#composer` 占位:`<div id="composer" hx-get=".../composer" hx-trigger="load" hx-swap="outerHTML">输入区加载中…</div>`
    - 页面 JS(见下)
  - `{{define "msglist"}}`:遍历消息渲染(片段路由也执行这个 define)
- 消息渲染(在 Go 侧把 `[]crushapi.Message` 转成视图模型再喂模板,模板只做展示):
  - part 归类(`MessagePart` 是判别信封 `{Type, Data}`):按 `Type` 分派——`text` → text(解析 data.text,markdown 渲染);`reasoning` → thinking(折叠 `<details>`);`tool_result` → 折叠;`shell_command` → 代码块;`tool_call` → 折叠 name+input;`finish`/`image_url`/`binary`/未知 → 忽略;data 解码失败的 part 跳过
  - role 样式:user/assistant/tool 分别 `.msg-user`/`.msg-assistant`/`.msg-tool`
- 页面 JS(inline `<script>`,约 40 行,功能钉死):
  1. `new EventSource("/workspaces/<wsID>/events/stream")`
  2. onmessage:解析外层信封 `{type, payload}`;`type` 为 `message`/`run_complete`/`session` → 去抖 300ms 后 `htmx.ajax("GET", ".../messages", "#messages")` 并同时刷新 `#run-controls`(同法,`.../run-controls`)
  3. `type` 为 `permission_request`/`question_batch_request` → 取**内层** `payload.payload`,POST 到 `/workspaces/<wsID>/sessions/<sid>/approval-card`(body:`payload=<JSON 字符串>`,用 `htmx.ajax("POST", url, {values:{payload: ...}, target:"#approval-slot"})` 或 fetch+innerHTML),并 `approvalSlot.hidden = false`
  4. 自动滚动:`#messages` 每次 htmx 替换后(`htmx:afterSwap` 监听)若用户未上滚(距底 <80px)则 `scrollTop = scrollHeight`
  5. EventSource onerror:浏览器自动重连,无需处理(T13 负责横幅)
- 依赖:`go get github.com/yuin/goldmark`(唯一允许的新依赖)

## 不做

- 发送(T09)、审批卡片本体(T10,本页只留 #approval-slot + 事件转发 JS)、取消按钮本体(T11)、文件页(T12,只留链接)

## 前置依赖

T03(GetSessionMessages/ListSessions)、T05(renderPage/renderFragment/样式 class)、T04(events/stream 路由)

## 涉及文件(独占)

- `internal/web/session_page.go`、`internal/web/markdown.go`、`internal/web/session_page_test.go`
- `internal/templates/session/messages.html`
- go.mod/go.sum(goldmark 新增——例外允许,完成说明注明)

## 实现要点

- 视图模型:`type msgVM struct{ ID, Role string; Blocks []blockVM }`,`blockVM{Kind string; HTML template.HTML; Raw string}`,模板 range blocks
- markdown 安全:goldmark 默认转义原始 HTML(消息里的 `<script>` 原样显示),测试断言
- 构建命令见 00-index §6

## 验收标准

1. 整页渲染全部历史消息,角色样式区分,markdown 标题/代码块/列表正确;`<script>` 注入原样显示不执行
2. 片段路由只返回 msglist 内层(无 html/head 壳)
3. 页面含 `#composer`、`#approval-slot`(hidden)、`#run-controls`、文件链接(契约断言)
4. SSE 冒烟(可选,真实 crush):TUI 发消息,30s 内页面自动出现
5. 去抖逻辑单测(纯函数或代码审查)

## 测试要求

- 单测:markdown 渲染(代码块/链接 target/注入安全)、part 归类(全部优先级分支)
- httptest:整页含消息与挂载点契约;片段路由无 base 壳;busy 徽标数据来自 ListSessions
