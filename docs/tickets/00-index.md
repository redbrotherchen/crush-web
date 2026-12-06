# Tickets 索引与并发计划

> 唯一事实源:`docs/SPEC.md`(决策 D1-D6、架构、技术默认项)
> 本文件定义波次/依赖图与并发规则,所有 implement agent 开工前必读。
> 2026-08-10 修订:二次核实 crush 源码,修正事实错误,钉死跨 ticket 集成契约(§B/§C)。

## 波次计划(最大并发)

```
波次 1: T01 骨架(唯一,串行)
波次 2: T02 认证 | T03 crushapi | T04 事件SSE | T05 web基础(4 并行)
波次 3: T06 workspace页 | T07 会话列表页(2 并行,依赖 T03+T05)
波次 4: T08 会话页 | T09 发送 | T10 审批 | T11 取消 | T12 文件只读(5 并行)
波次 5: T13 连接UX | T14 收尾(2 并行)
```

依赖边:
- T02-T05 依赖 T01(目录/契约/stub 签名存在)
- T06/T07 依赖 T03、T05
- T08-T12 互相之间**只依赖 §C 集成契约**(路由路径、div ID、片段路由),不依赖彼此代码合并,因此同波次可并行
- T13 依赖 T03(Health)、T04、T05
- T14 依赖全部(文档可与 T13 并行写,最终门控由编排方执行)

## 并发规则(铁律)

1. **文件所有权互斥**:每个 ticket 声明的「涉及文件」是该文件的唯一写者;不得编辑其他 ticket 的文件。例外必须在该 ticket 中显式声明(如 T13 追加 base.html)。
2. **路由注册用 init() 模式**:`internal/web` 包内,每个 handler 文件自带 `func init() { mux.HandleFunc(...) }`(mux 是包级变量,定义于 T01 的 `internal/web/mux.go`)。禁止修改他人文件注册路由。
3. **包级契约先定**:T01 定义的包目录/函数签名/包级变量即契约,后续 ticket 不得改签名,只能实现与追加。
4. **验收顺序**:同一波次内各 ticket 独立验收;波次 N+1 的 ticket 开工前提是波次 N 依赖票已合并(按依赖边)。
5. **测试**:每个 ticket 自带单测(`go test ./...` 全绿为硬门槛);UI 页面用 `httptest` + 模板断言,不引入浏览器 e2e 框架。
6. **行尾 LF、go1.26.x + GOTOOLCHAIN=local**(SPEC §8)。构建/测试命令统一为:
   ```bash
   GOTOOLCHAIN=local go build ./... && GOTOOLCHAIN=local go vet ./... && GOTOOLCHAIN=local go test ./...
   ```
7. 提交遵循 Conventional Commits + 中文描述;每 ticket 完成后单独 commit。**commit 由编排方(orchestrator)统一执行,implement agent 一律不运行任何 git 命令。**

## 执行规则(给 implement agent)

- 只读:你的 ticket + 本索引 + SPEC。不要通读其他 ticket。
- 只写你「涉及文件」清单内的文件。发现需要改别人的文件时,停下来在完成说明里记录,不要越权。
- 同波次可能有其他 agent 正在改同包(`internal/web`)的兄弟文件。`go build ./...` 若因**不属于你的文件**报错,等 20 秒重试;只保证你自己的文件编译通过、你的包测试绿。
- 不运行 git;不新增未声明的依赖(goldmark 仅 T08 允许);不引入 node/前端构建链。

## 文件所有权总表

| 文件/目录 | 拥有者 |
|-----------|--------|
| go.mod / go.sum / main.go / internal/web/mux.go / internal/static/htmx.min.js / 各 stub | T01 |
| internal/auth/(password.go、middleware.go 及测试,替换 auth_stub.go)、main.go 的 --bind 校验与 --print-password | T02 |
| internal/crushapi/(client.go、types.go、测试,替换 client_stub.go) | T03 |
| internal/events/、internal/web/events_handler.go | T04 |
| internal/web/server.go、internal/web/health.go、internal/templates/base.html、internal/static/style.css | T05 |
| internal/web/workspaces.go、internal/templates/workspaces.html | T06 |
| internal/web/sessions.go、internal/templates/sessions.html | T07 |
| internal/web/session_page.go、internal/web/markdown.go、internal/templates/session/messages.html | T08 |
| internal/web/composer.go、internal/templates/session/composer.html | T09 |
| internal/web/approval.go、internal/templates/session/approval.html | T10 |
| internal/web/cancel.go、internal/templates/session/cancel.html | T11 |
| internal/web/files.go、internal/templates/files.html | T12 |
| internal/web/conn_ux.go、internal/templates/partials/*.html、base.html 仅横幅容器+轮询脚本(例外追加) | T13 |
| README.md、scripts/、docs/ | T14 |

---

## §B 已核实 crush server 事实(2026-08-10 二次核实,覆盖旧表述)

### 事件流

- `GET /v1/workspaces/{id}/events?client_id=<UUID>`:**client_id 必须是合法 UUID**,否则 400。
- 帧格式:标准 SSE,每帧 `data: <json>\n\n`,**无 event 行、无心跳帧**。首部立即 200 + flush。
- **信封是双层**:
  ```json
  {"type":"message","payload":{"type":"created","payload":{ ...proto.Message... }}}
  ```
  外层 `type` = PayloadType(判别值见下);内层 `type` = `created|updated|deleted`;内层 `payload` = proto 对象。
- PayloadType 判别值全集(`internal/pubsub/events.go`):`lsp_event`、`mcp_event`、`permission_request`、`permission_notification`、`message`、`session`、`file`、`agent_event`、`config_changed`、`skills_event`、`run_complete`、`update_available`、**`question_batch_request`**、**`question_batch_notification`**(注意:不是 `question_request`)。
- `permission_request` 内层 payload = proto.PermissionRequest:`{id, session_id, tool_call_id, tool_name, description, action, params, path}`。
- `permission_notification` 内层 payload:`{tool_call_id, granted, denied}`。
- `question_batch_request` 内层 payload:`{id, session_id, tool_call_id, questions: [{id, type, label, question, description, choices: [{id, label, description}]}], confirm_title, confirm_description}`;question.type ∈ `yes_no|single_choice|multi_choice|free_text`。
- `question_batch_notification` 内层 payload:`{batch_id}`。
- `run_complete` 内层 payload:`{session_id, run_id, message_id, text, error, cancelled}`。
- `message` 内层 payload = proto.Message(见下)。

### REST

| 操作 | 路由 | body/响应 |
|------|------|-----------|
| 健康 | `GET /v1/health` | 200 |
| workspace 列表 | `GET /v1/workspaces` | `[]proto.Workspace`——**无 Name 字段**,只有 `{id, path, ...}` |
| 新建会话 | `POST /v1/workspaces/{id}/sessions` | body `{title}` → proto.Session |
| 会话列表 | `GET /v1/workspaces/{id}/sessions` | `[]proto.Session`(含 `is_busy`、`attached_clients`、`updated_at`) |
| 消息 | `GET /v1/workspaces/{id}/sessions/{sid}/messages` | `[]proto.Message` |
| 发消息 | `POST /v1/workspaces/{id}/agent` | body proto.AgentMessage `{session_id, prompt}` → **202** |
| 取消 | `POST /v1/workspaces/{id}/agent/sessions/{sid}/cancel` | 空 body → 200 |
| 审批 | `POST /v1/workspaces/{id}/permissions/grant` | body `{permission: <完整 proto.PermissionRequest 对象>, action: "allow"\|"allow_session"\|"deny"}` → `{resolved: bool}`(false 非错误,表示已被其他客户端处理) |
| 问题应答 | `POST /v1/workspaces/{id}/questions/answer` | body `{batch_request_id, responses: [{request_id, selected_ids?, fill_in_text?, yes?}]}` → `{resolved}` |
| 问题取消 | `POST /v1/workspaces/{id}/questions/cancel` | body 含 batch id |
| **tracked 文件列表** | `GET /v1/workspaces/{id}/sessions/{sid}/filetracker/files` | **`[]string`(路径字符串数组,不是对象数组!)** |
| ~~读文件内容~~ | **不存在此 API**。`POST /filetracker/read` 只是记录读取事件。文件内容必须由 web 壳自己读本地磁盘(见 T12) | — |

### proto.Message 与 parts

```json
{"id","role":"user|assistant|system|tool","session_id","parts":[...],"model","provider","created_at","updated_at"}
```

**parts 元素是判别信封**(上游 `proto.Message.MarshalJSON` → `MarshalParts`,冒烟实测确认):

```json
{"type": "text", "data": {"text": "ok"}}
```

`type` ∈ `text|reasoning|tool_call|tool_result|shell_command|finish|image_url|binary`;`data` 形状按 type 分派:

| type | data 关键字段 | 渲染 |
|------|--------------|------|
| `text` | `text` | markdown 渲染 |
| `reasoning` | `thinking` | 折叠展示 |
| `tool_result` | `tool_call_id`、`name`、`content` | 折叠展示 |
| `tool_call` | `id`、`name`、`input` | 折叠展示 name+input |
| `shell_command` | `command`、`output`、`exit_code` | 代码块 |
| `finish` | `reason`、`time` | 忽略不渲染 |
| `image_url`/`binary` | — | 忽略 |

时间戳均为 unix 秒(int64)。

---

## §C 跨 ticket 集成契约(波次 4 并行的前提,禁止偏离)

### 包级变量(T01 的 `internal/web/mux.go` 定义)

```go
var mux = http.NewServeMux()      // 所有 handler 文件 init() 自注册到这里
var api *crushapi.Client          // NewServer(T05)启动时赋值;handler 直接使用;测试自行覆盖
```

### 模板渲染 helper(T05 的 server.go 提供,所有页面/片段 handler 使用)

```go
// renderPage 解析 base.html + files,执行 "base" 模板,写 200。
func renderPage(w http.ResponseWriter, files []string, data any)
// renderFragment 只解析 files,执行名为 name 的 define(HTMX 片段,不含 base)。
func renderFragment(w http.ResponseWriter, files []string, name string, data any)
```

模板文件一律从 embed FS 读;每次请求现解析(MVP 不做缓存)。

### 页面数据约定

每个页面 data 结构内嵌:`Title string`、`WorkspaceID string`、`WorkspaceName string`(T05 定义 `type pageData struct{...}`,各页面可组合自己的字段)。

### 路由与挂载点契约

| 用途 | 路由 | 拥有者 |
|------|------|--------|
| workspace 列表页 | `GET /` | T06 |
| 会话列表页 | `GET /workspaces/{id}/sessions` | T07 |
| 新建会话 | `POST /workspaces/{id}/sessions` | T07 |
| 会话页 | `GET /workspaces/{id}/sessions/{sid}` | T08 |
| 消息区片段 | `GET /workspaces/{id}/sessions/{sid}/messages` | T08 |
| 输入区片段 | `GET /workspaces/{id}/sessions/{sid}/composer` | T09 |
| 发消息 | `POST /workspaces/{id}/sessions/{sid}/message` | T09 |
| 审批卡片渲染 | `POST /workspaces/{id}/sessions/{sid}/approval-card`(表单字段 `payload` = 事件内层 payload JSON) | T10 |
| 审批授权 | `POST /workspaces/{id}/permissions/grant` | T10 |
| 问题应答 | `POST /workspaces/{id}/questions/answer` | T10 |
| 问题取消 | `POST /workspaces/{id}/questions/cancel` | T10 |
| 运行控制片段 | `GET /workspaces/{id}/sessions/{sid}/run-controls` | T11 |
| 取消运行 | `POST /workspaces/{id}/sessions/{sid}/cancel` | T11 |
| 文件列表页 | `GET /workspaces/{id}/sessions/{sid}/files` | T12 |
| 文件内容片段 | `GET /workspaces/{id}/sessions/{sid}/file?path=<url编码>` | T12 |
| 事件流 | `GET /workspaces/{id}/events/stream` | T04 |
| 健康 | `GET /healthz`(T05)、`GET /healthz/status`(T13) | — |

### 会话页区块(T08 渲染骨架,其他 ticket 经契约挂载)

- `#messages`:消息流容器。实时更新方式 = SSE 事件触发 JS 调 `htmx.ajax` 重新拉取「消息区片段」整段替换(**全量刷新,无增量追加、无去重逻辑**)。
- `#composer`:`<div id="composer" hx-get=".../composer" hx-trigger="load" hx-swap="outerHTML">输入区加载中…</div>`(T08 写占位,T09 的 GET 片段替换)。
- `#run-controls`:同上模式指向 T11 片段(busy 徽标 + 停止按钮)。
- `#approval-slot`:空 div。T08 的页面 JS 收到 `permission_request`/`question_batch_request` 事件时,POST 事件内层 payload 到 T10 的 approval-card 路由,返回的卡片 HTML 填入该 div 并显示。
- 头部「文件」链接:`/workspaces/{id}/sessions/{sid}/files`(独立页面,非 tab)。
- SSE 事件去抖:300ms 内多次事件只刷新一次。


---

## 二轮 UX 改造(2026-08-13):波次与所有权

> 决策 D7-D15 见 `docs/SPEC.md` §11。本区为二轮票据的事实源与并发契约。

### 波次计划

```
波次 U1: T15 composer 设置区 | T16 侧边栏 | T17 会话页打磨 | T18 最近会话跳转(4 并行,文件互斥)
波次 U2: T19 会话重命名/删除(依赖 T15 的 crushapi 方法,串行)
```

依赖边(全部为契约依赖,U1 内可并行):

- T16 依赖 T18 的 `GET /recent` 路由(brand href)
- T17 依赖 T16 的 `internal/notify` hub API(§D2)
- T16 依赖 T19 的 `GET /workspaces/{id}/sessions/{sid}/manage-menu` 路由(菜单挂载点)
- T19 依赖 T15 的 crushapi 方法 `GetSession`/`UpdateSession`/`DeleteSession`(§D1 签名,故 T19 排 U2)

### CSS 规则(避免共享文件写冲突)

**所有新样式一律写在各自模板文件内的 `<style>` 块**,只引用 `themes.css` 的 CSS 变量(`var(--...)`),**禁止修改 `internal/static/style.css`**。themes.css 亦禁改。

### 文件所有权增量表

| 文件/目录 | 拥有者 |
|-----------|--------|
| `internal/crushapi/`(client.go、types.go 及测试)——新增 §D1 全部方法/类型 | T15 |
| `internal/web/composer.go`、`composer_test.go`、`internal/templates/session/composer.html` | T15 |
| `internal/web/composer_settings.go`(新,含测试)——权限/模型 POST 路由 | T15 |
| `internal/web/sidebar.go`、`sidebar_test.go`、`internal/templates/partials/sidebar.html`、`internal/templates/partials/ws_sessions.html`(新) | T16 |
| `internal/web/pending.go`(新,含测试)——`GET /pending-requests` | T16 |
| `internal/notify/`(新,含测试)——全局待审批中枢 | T16 |
| `internal/prewarm/prewarm.go`、`prewarm_test.go`——**例外追加**:SSE 帧转发给 notify(只改读帧循环,不动其他逻辑) | T16 |
| `internal/web/session_page.go`、`session_page_test.go`、`internal/templates/session/messages.html` | T17 |
| `internal/gitinfo/`(新,含测试)——本机 git 查询 | T17 |
| `internal/web/git.go`(新,含测试)——git chip 片段路由 | T17 |
| `internal/web/recent.go`(新,含测试) | T18 |
| `internal/web/session_manage.go`(新,含测试)、`internal/templates/partials/sess_menu.html`(新) | T19 |

### §D1 crushapi 新方法签名(T15 提供,T19 依赖)

```go
GetPermissionsSkip(ctx, wsID string) (bool, error)
SetPermissionsSkip(ctx, wsID string, skip bool) error
GetAgentInfo(ctx, wsID string) (AgentInfo, error)
GetProviders(ctx, wsID string) ([]ProviderInfo, error)
SetModel(ctx, wsID, modelType, scope string, model SelectedModelInfo) error
GetDefaultSmallModel(ctx, wsID, providerID string) (SelectedModelInfo, error)
GetSession(ctx, wsID, sid string) (Session, error)
UpdateSession(ctx, wsID string, sess Session) (Session, error)
DeleteSession(ctx, wsID, sid string) error
```

types.go 新增类型(JSON 字段如实映射):

- `AgentInfo{IsBusy bool "is_busy"; IsReady bool "is_ready"; Model AgentModel "model"; ModelCfg SelectedModelInfo "model_cfg"}`
- `AgentModel{ID string "id"; Name string "name"; ContextWindow int64 "context_window"}`(catwalk.Model 子集)
- `ProviderInfo{ID string "id"; Name string "name"; Models []AgentModel "models"}`(catwalk.Provider 子集,lenient 解码)
- `SelectedModelInfo{Model string "model"; Provider string "provider"}`(config.SelectedModel 子集)

### §D2 notify 中枢(T16 提供,T17 依赖)

```go
package notify

// Ingest 消费一个 workspace 的 SSE 帧原始 JSON(prewarm 收到帧时调用)。
func Ingest(wsID string, raw []byte)

// PendingInfo 是一个 workspace 的待处理摘要。
type PendingInfo struct {
    Count     int    `json:"count"`
    SessionID string `json:"session_id"` // 首个待处理会话(点击红点跳转目标)
}

// PendingSummary 返回各 workspace 的待处理计数与首要会话。
func PendingSummary() map[string]PendingInfo

// PendingCard 是会话页落地渲染用的待处理卡片。
type PendingCard struct {
    Kind    string          `json:"kind"` // "permission" | "question"
    Payload json.RawMessage `json:"payload"` // 事件内层 payload(proto.PermissionRequest / question 对象)
}

// PendingCards 返回某会话当前待处理的卡片,按到达顺序。
func PendingCards(wsID, sid string) []PendingCard
```

- 事件外层 `type` ∈ `permission_request`、`question_batch_request` → 累积;清理:`permission_notification`(按 tool_call_id)、`question_batch_notification`(按 batch_id)、该 session 的 `run_complete` → 清空该会话全部卡片。
- 内层信封:外层 `payload` 内还有 `{"type": "created|updated|deleted", "payload": {...}}`(见本文件 §B 双层信封),Ingest 收到的 raw 是**整帧 data JSON**,中枢自行剥两层信封。
- `GET /pending-requests`(T16 路由)返回 `{"workspaces": {"<wsID>": {"count": n, "session_id": "<sid>"}}, "total": m}`;JS 每 5s 轮询渲染红点;红点点击跳 `/workspaces/<wsID>/sessions/<sid>`。

### §D3 跨 ticket 路由契约(二轮)

| 用途 | 路由 | 拥有者 |
|------|------|--------|
| 最近会话跳转 | `GET /recent`(302 到最近会话,无会话 302 `/`) | T18 |
| 待审批摘要 | `GET /pending-requests` | T16 |
| 侧边栏会话列表片段 | `GET /workspaces/{id}/sessions/sidebar-fragment` | T16 |
| 权限模式切换 | `POST /workspaces/{id}/permission-mode`(表单字段 `skip=1/0`) | T15 |
| 模型设置 | `POST /workspaces/{id}/model`(表单字段 `model_type=large\|small`、`provider`、`model`) | T15 |
| git 状态 chip | `GET /workspaces/{id}/git-status` | T17 |
| 会话管理菜单片段 | `GET /workspaces/{id}/sessions/{sid}/manage-menu` | T19 |
| 会话重命名 | `POST /workspaces/{id}/sessions/{sid}/rename`(表单字段 `title`) | T19 |
| 会话删除 | `POST /workspaces/{id}/sessions/{sid}/delete` | T19 |

### 已核实 crush server API 事实(2026-08-13,二轮)

| 操作 | 路由 | body/响应 |
|------|------|-----------|
| 权限开关读 | `GET /v1/workspaces/{id}/permissions/skip` | `{"skip": bool}` |
| 权限开关写 | `POST /v1/workspaces/{id}/permissions/skip` | body `{"skip": bool}` → 200(立即生效,`ws.Permissions.SetSkipRequests`) |
| agent 信息 | `GET /v1/workspaces/{id}/agent` | `{is_busy, is_ready, model: catwalk.Model(含 context_window), model_cfg: {model, provider, ...}}` |
| providers 列表 | `GET /v1/workspaces/{id}/providers` | `[]catwalk.Provider`(`{id, name, models: [{id, name, context_window, ...}]}`) |
| 设置模型 | `POST /v1/workspaces/{id}/config/model` | body `{"scope": 1, "model_type": "large"\|"small", "model": {"model": "...", "provider": "..."}}` → 200(scope 是 **int**:0=global,1=workspace;2026-08-14 按 fork 源码核实,此前记录的字符串格式已随上游 #2395 重构失效) |
| 默认小模型 | `GET /v1/workspaces/{id}/agent/default-small-model?provider_id=<id>` | `{model, provider, ...}` |
| 会话详情 | `GET /v1/workspaces/{id}/sessions/{sid}` | proto.Session |
| 会话更新 | `PUT /v1/workspaces/{id}/sessions/{sid}` | body = **完整 proto.Session**(重命名前先 GET 拿全量再改 title 回传)→ proto.Session |
| 会话删除 | `DELETE /v1/workspaces/{id}/sessions/{sid}` | 空 body → 200 |
| 待审批查询 | **不存在** | 待审批状态只能靠 SSE 事件累积(crush 源码无 pending 查询路由) |
| compact 阈值 | crush `internal/agent/agent.go` | 剩余 ≤ max(20k(窗口>200k), 20% 窗口) 时自动 compact |

### 二轮执行规则(同 §执行规则,补充)

- U1 四票文件互斥;`go build ./...` 若因**不属于你的文件**报错,等 20 秒重试。
- 不改 `internal/static/style.css` / `themes.css`;样式写在自己模板的 `<style>` 块。
- 不运行 git;commit 由编排方统一执行。
