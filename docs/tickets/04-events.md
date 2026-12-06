# T04 事件订阅与 SSE 转发(SPEC §4 事件流)

## 目标

实现 `internal/events`:订阅 crush 的 `/v1/workspaces/{id}/events`(SSE)并原样转发给浏览器 SSE。消息流实时性的核心。

> ⚠️ 帧格式与事件判别值以 `docs/tickets/00-index.md` §B 为准(双层信封、`question_batch_request` 命名、client_id 必须 UUID)。

## 范围

- `internal/events/events.go`:
  - `type Event struct { Type string; Payload json.RawMessage }` — 对应外层信封 `{type, payload}`;**内层(payload 里的 {type, payload})不解析,原样转发**
  - 事件类型常量(取值与 00-index §B 一致,测试断言):`EventMessage = "message"`、`EventRunComplete = "run_complete"`、`EventSession = "session"`、`EventPermissionRequest = "permission_request"`、`EventQuestionRequest = "question_batch_request"` 等
  - `Subscribe(ctx context.Context, crushURL, wsID string) (<-chan Event, error)`:
    - 每次调用生成一个 UUIDv4 作为 `client_id` query 参数(crypto/rand 手写 UUID 格式,不引第三方库)
    - HTTP GET,用独立 `http.Client{Timeout: 0}`(长连接,无超时)
    - 校验响应 200,否则返回错误
    - goroutine 逐行读:行首 `data: ` 取 JSON;空行 = 一帧结束;解析外层信封得 `Type`;malformed 帧跳过
    - **断线自动重连**:网络错误/EOF 后指数退避(1s 起,×2,上限 30s)重新 GET;ctx 取消立即退出并关闭 channel
  - `func Handler(crushURL string) http.HandlerFunc`:自包含的浏览器 SSE handler——内部调 `Subscribe(r.Context(), crushURL, wsID)`(wsID 用 `r.PathValue("id")` 取),每收到一帧向浏览器写 `data: <外层信封 JSON 原样>\n\n` + flush。响应头:`Content-Type: text/event-stream`、`Cache-Control: no-cache`;用 `http.NewResponseController(w).Flush()`。
- `internal/web/events_handler.go`:
  ```go
  package web

  import (
      "net/http"
      "crush-web/internal/events"
  )

  func init() {
      mux.HandleFunc("GET /workspaces/{id}/events/stream", func(w http.ResponseWriter, r *http.Request) {
          events.Handler(api.BaseURL())(w, r)
      })
  }
  ```
  (`api` 是 T01 契约的包级变量;`BaseURL()` 方法在 T03 ticket 中已声明,直接可用)

## 不做

- 页面事件消费(T08)、重连 UI(T13)、事件去重/排序、内层 payload 解析

## 前置依赖

T01(mux.go 包级 mux + api 变量);T03(`Client.BaseURL()` 签名)

## 涉及文件(独占)

- `internal/events/events.go`、`internal/events/events_test.go`
- `internal/web/events_handler.go`

## 实现要点

- SSE 解析:bufio.Reader ReadString('\n');帧 = `data:` 行 + 空行结束;crush 只发单行 data
- 重连只对网络错误/EOF;ctx.Done() 无条件退出
- 浏览器断线由浏览器 EventSource 自动重连(新请求 → 新 Subscribe),web 壳无状态
- 构建命令见 00-index §6(钉死的工具链)

## 验收标准

1. `go test ./internal/events/` 全绿(httptest SSE mock:多帧解析、malformed 帧跳过、断线重连退避断言、ctx 取消)
2. 对真实 crush server 冒烟(可选,记录在完成说明):curl 订阅 `/workspaces/{id}/events/stream`,TUI 发一条消息能收到 `data: {"type":"message",...}` 帧
3. `type` 判别值常量与 crush `internal/pubsub/events.go` 一一对应(测试断言)

## 测试要求

- mock SSE 服务器(httptest + Flush):多帧、断开后重连(断言重连发生)、错误帧忽略
- `Handler` 测试:mock 上游,断言输出帧格式 `data: ...\n\n`、Content-Type、原样转发
