# T03 crush server API 客户端(SPEC §4)

## 目标

实现 `internal/crushapi`:封装 crush server 的 `/v1/*` HTTP 调用,供页面 handler 使用。这是所有页面 ticket 的数据层。

> ⚠️ 路由/body/响应一律以 `docs/tickets/00-index.md` §B 表为准(已二次核实)。注意:filetracker 文件列表返回 `[]string`;**不存在读文件内容 API**(T12 自己读磁盘,本包不管)。

## 范围

- 删除 `internal/crushapi/client_stub.go`,新建:
- `internal/crushapi/client.go`:
  - `type Client struct{ baseURL string; hc *http.Client }`,`func New(baseURL string) *Client`(继承 T01 契约签名;默认 15s 超时,事件流不在本包)
  - `func (c *Client) BaseURL() string` — 返回 baseURL(T04 的事件转发 handler 依赖此方法,必须实现)
  - 方法(全部第一个参数 ctx;错误 `fmt.Errorf` 包装;连接 refused 类错误包装为 `crush server 不可达,是否已运行 crush server?`):
    - `Health(ctx) error` — `GET /v1/health`
    - `ListWorkspaces(ctx) ([]Workspace, error)` — `GET /v1/workspaces`
    - `CreateSession(ctx, wsID, title string) (Session, error)` — POST body `{"title": title}`
    - `ListSessions(ctx, wsID string) ([]Session, error)` — 含 IsBusy/AttachedClients/UpdatedAt
    - `GetSessionMessages(ctx, wsID, sid string) ([]Message, error)`
    - `SendMessage(ctx, wsID string, msg AgentMessage) error` — 期望 **202**,其余状态码报错
    - `CancelSession(ctx, wsID, sid string) error`
    - `GrantPermission(ctx, wsID string, req PermissionGrant) (bool, error)` — 返回响应里的 `resolved`
    - `AnswerQuestions(ctx, wsID string, req QuestionAnswer) error`
    - `CancelQuestions(ctx, wsID, batchID string) error` — POST `/questions/cancel`,body `{"batch_request_id": batchID}`(若上游字段名不同,以 crush `internal/proto` 的 cancel 请求结构为准并在完成说明记录)
    - `ListFileTrackerFiles(ctx, wsID, sid string) ([]string, error)` — **返回路径字符串数组**
- `internal/crushapi/types.go`:从 crush 仓库 `internal/proto/`(upstream)拷贝所需结构体,**只拷用到的字段**,JSON tag 与上游一致(snake_case):
  - `Workspace{ID, Path string}`(**无 Name,勿加**)
  - `Session{ID, ParentSessionID, Title, SummaryMessageID string; MessageCount, PromptTokens, CompletionTokens, CreatedAt, UpdatedAt int64; Cost float64; IsBusy bool; AttachedClients int}`
  - `Message{ID, Role, SessionID string; Parts []MessagePart; Model, Provider string; CreatedAt, UpdatedAt int64}`
  - **`MessagePart` 是判别信封**(上游 `Message.MarshalJSON` → `MarshalParts`,见 00-index §B):`{Type string; Data json.RawMessage}`(json `type`/`data`);type ∈ `text|reasoning|tool_call|tool_result|shell_command|finish|image_url|binary`,data 按 type 分派解析(归类逻辑在 T08,不在本包)
  - `AgentMessage{SessionID, Prompt string}`(json: `session_id`, `prompt`)
  - `PermissionRequest{ID, SessionID, ToolCallID, ToolName, Description, Action string; Params any; Path string}`
  - `PermissionGrant{Permission PermissionRequest; Action string}`(action ∈ `allow|allow_session|deny`)
  - `QuestionItem/QuestionChoice/QuestionAnswer/QuestionResponse/QuestionRequest`(按 00-index §B 字段)
  - `Error{Message string}`(json `message`——上游 `proto.Error` 实为 `{"message": ...}`,用于解析非 2xx 响应体)

## 不做

- 事件流(T04)、读文件内容(无此 API,T12 读本地磁盘)、重试策略、认证(localhost 无认证)

## 前置依赖

T01(目录/契约);实现期间可本地起真实 crush server 冒烟(可选)

## 涉及文件(独占)

- `internal/crushapi/client.go`、`internal/crushapi/types.go`、`internal/crushapi/client_test.go`
- 删除 `internal/crushapi/client_stub.go`

## 实现要点

- HTTP 非 2xx:解析 `Error` body(`{"error": ...}`)并包含在错误信息中;解析失败则带状态码
- GET 用 query 无需 client_id(仅 events 端点需要,属 T04)
- 构建命令见 00-index §6(钉死的工具链)

## 验收标准

1. `go test ./internal/crushapi/` 全绿(httptest mock server 覆盖每个方法:成功 + 404/500 + 连接失败)
2. JSON 字段名断言与上游 proto 一致(防 snake_case 漂移),尤其 `session_id`、`is_busy`、`tool_call_id`、`batch_request_id`

## 测试要求

- 每个方法 ≥1 个成功用例 + 错误路径(404/500/断连)
- `MessagePart` 扁平结构:对 text/tool_call/tool_result 三种 part JSON 反序列化断言字段落位正确
