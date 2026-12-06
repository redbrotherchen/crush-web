# 05 - 事件订阅与 SSE 转发

**When to read**: 改实时刷新、事件解析、重连行为，或排查"页面不实时更新"时读。

---

## 两端结构

```
crush server /v1/workspaces/{ws}/events?client_id={uuid}
      │ (SSE 长连, 服务端按 client_id 做 workspace claim)
      ▼
events.Subscribe(ctx, crushURL, wsID) (<-chan Event)   ← 退避重连
      │
      ▼
events.Handler(crushURL) → mux 路由 → 浏览器 (HTMX sse-connect)
```

## 订阅侧（events.go)

- `Subscribe(ctx, crushURL, wsID)`(events.go:47)：返回 `(<-chan Event, error)`；内部 `dial` → `readLoop` → `stream`。
- **断线重连**:`readLoop` 断流后 `wait` + `nextBackoff` 指数退避再 `dial`;ctx 取消即整体退出。
- `parseFrame`(events.go:149)：解析 SSE frame 为 `Event`(含原始 frame 透传，`rawFrame`)。
- client_id:`newUUIDv4` 每次连接生成——**它是 server 端 workspace claim 的凭据**（见 03 的 claim 制）,crush-web 进程活着 = workspace 活着。

## 转发侧

- `events.Handler(crushURL)`(events.go:209)：每来一个浏览器连接，内部起一条到 server 的订阅，把 Event 原样写成 SSE 发回浏览器。
- 浏览器断开 → ctx 取消 → 到 server 的订阅随之关闭。

## 全局事件消费(notify 中枢,2026-08-13 二轮)

```
prewarm.attachUntilClosed(每条保活 SSE 连接,启动即存在)
      │  readFrames:每帧 data JSON → notify.Ingest(wsID, raw)
      ▼
notify(内部 hub,mutex):剥双层信封,累积 permission_request /
question_batch_request;permission_notification / question_batch_notification /
run_complete 清理对应卡片
      │
      ├── GET /pending-requests → 侧边栏 JS 5s 轮询红点(点击跳对应会话)
      └── session_page.loadSessionPage → PendingCards → 服务端落地渲染审批卡片
```

- 之所以走 prewarm 的连接:12 条 SSE 保活流启动时已存在,零新增连接;workspace 级事件从 crush-web 进程启动起就不会漏(会话页自己的 EventSource 是页面打开后才 attach 的)。
- 已知取舍:落地卡片与 SSE 事件渲染的卡片可能视觉重复(两张同 id 卡片,提交任一 resolved;另一张不自动消失)。彻底消除需在 approval.html 卡片根加 `data-pid` + 会话页 JS 查重。

## 事件类型（冒烟实测收到）

`message`（消息流更新，×4)、`session`（会话状态）、`agent_event`、`run_complete`（一轮运行结束）。session 页主要靠 message/session 触发 messages 片段重取。

## 已知取舍

- T13 未实现浏览器侧 SSE `onerror` 立即断线横幅；当前靠 `/status` 5s 轮询兜底（conn_ux.go)，断线感知有秒级延迟，属预期。
- 事件不做持久化/回放；浏览器刷新页面靠 `GetSessionMessages` 拉全量兜底。

## 关键文件

| 文件 | 职责 |
|---|---|
| `internal/events/events.go` | Subscribe/dial/readLoop/stream/parseFrame/backoff/Handler 全部 |
| `internal/web/events_handler.go` | init() 把 Handler 挂上 mux |

## Must NOT Change

- 每次连 server 必须带 `client_id` 查询参数（workspace claim 依赖）。
- 浏览器断连必须级联关闭到 server 的订阅（靠 ctx，不得改成无视断连）。
