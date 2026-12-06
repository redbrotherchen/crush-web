# 01 - 架构总览

**When to read**: 需要理解 crush-web 整体结构、数据流向、新增页面该放哪层时读。

---

## 定位

crush-web 是 crush server(`crush serve`，另一个仓库）的 **Web 客户端代理**:

- 浏览器不直连 crush server;crush-web 持有 server 地址（`CRUSH_URL`)，转发 API 调用与 SSE 事件流。
- 服务端渲染：Go `html/template` + HTMX(局部刷新走 fragment 模板），无 npm/构建链。
- 部署目标：Windows 本机 + Tailscale 供手机访问（见 `scripts/deploy-tailscale.ps1`)。

## 数据流

```
浏览器 ──> auth.Middleware (Basic Auth,默认开启) ──> mux (internal/web/mux.go)
               │
               ├─ 页面 handler (internal/web/*.go, init() 注册)
               │     ├─ sidebar.go:workspaces + 活跃 workspace sessions
               │     └─ crushapi.Client ──HTTP──> crush server /v1/...
               ├─ GET .../events ──> events.Handler ──SSE 转发──> crush server /v1/workspaces/{id}/events
               └─ /static/ ──> embed FS (htmx.min.js, style.css)
```

- 安全:Basic Auth 默认开启(2026-08-14 恢复,见 SPEC §5 变更 #15;`--no-auth` 仅限回环绑定);安全边界 = 鉴权 + main.go 绑定检查(拒绝 0.0.0.0/`::`) + 部署只绑 localhost/Tailscale IP。
- 页面壳：`renderPage` 固定组合 `base.html` + `partials/sidebar.html` + 页面模板；桌面固定侧栏，手机为同一侧栏的抽屉形态。
- 实时性：session 页原生 `EventSource` 连 crush-web events 端点；message/run/session 事件通过 `htmx.ajax` 重拉消息与运行控制，审批事件重拉 approval-card。crush-web 端 `events.Subscribe` 带 client_id 长连 crush server，断线指数退避重连。
- 连接健康：`/healthz`(crush-web 自身）+ `/healthz/status`(聚合 crush server 可达性）,base.html 5s 轮询驱动断线横幅/toast。

## 分层职责

| 层 | 位置 | 职责 |
|---|---|---|
| 装配 | `main.go` | 读 env、绑定地址校验(拒绝 0.0.0.0)、NewServer、ListenAndServe |
| API 客户端 | `internal/crushapi/` | crush server /v1/* 的类型与 HTTP 封装（契约见 03) |
| 事件 | `internal/events/` | SSE 订阅（退避重连）与转发 Handler（见 05) |
| web | `internal/web/` | 路由 mux、sidebar 聚合、全部页面/fragment handler(见 04) |
| 模板/静态 | `internal/templates/` `internal/static/` | embed 的应用壳/页面/响应式 CSS/HTMX |

## 关键文件

| 文件 | 职责 |
|---|---|
| `main.go` | 入口装配（96 行） |
| `internal/web/server.go` | `NewServer(cfg Config)`、pageData 与模板渲染辅助 |
| `internal/web/sidebar.go` | workspace/会话导航聚合与相对时间 |
| `internal/web/mux.go` | 包级 `mux` + `api`（测试可覆盖 `api`) |
| `internal/templates/base.html` | 双端应用壳、抽屉与全局 UX 接线 |

## Must NOT Change

- 单进程、无数据库、无前端构建链的架构定位。
- 浏览器永远通过 crush-web 访问 crush server，不让浏览器直连。
