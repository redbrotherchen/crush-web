# T18 最近会话跳转

## 目标

`GET /recent` → 302 到全 workspace 中 `updated_at` 最新的会话;没有任何会话时 302 到 `/`。brand/logo 点击直达最近会话(SPEC §11 D13)。

## 范围

- `internal/web/recent.go`(新,init 自注册):
  - `GET /recent`:调 `api.ListWorkspaces`,对每个 workspace 调 `api.ListSessions`,取全局 `UpdatedAt` 最大的一条会话 → `http.Redirect(w, r, "/workspaces/{wsID}/sessions/{sid}", http.StatusFound)`。
  - 全部为空 / ListWorkspaces 失败 / 所有 ListSessions 失败 → 302 到 `/`。
  - 任一 ListSessions 失败:跳过该 workspace(尽力而为),不因单个失败而整体放弃。
  - 性能:12 个 workspace × 1 次列表请求,同步串行即可(内网毫秒级);不加缓存。
- `internal/web/recent_test.go`(新):stub `web.api`(既有模式)。
  - 覆盖:多 workspace 取最新、单 workspace、无会话 302 `/`、ListWorkspaces 失败 302 `/`、部分 ListSessions 失败跳过。
  - 断言 Location header 与 302 状态码。

## 不做

- 不改 brand 链接本身(那是 T16 的 sidebar.html);不做"最近访问"记忆(只看 updated_at);不做缓存/并行化。

## 前置依赖

无(契约:提供 `GET /recent`,T16 依赖)。

## 涉及文件(独占)

- `internal/web/recent.go`(新)
- `internal/web/recent_test.go`(新)

## 实现要点

- 时间戳:`Session.UpdatedAt`(int64,Unix 秒,crushapi 类型已有)。
- 构建命令:00-index §6。不运行 git。

## 验收标准

1. 有多会话时 `GET /recent` → 302 到最新会话页;无会话 → 302 `/`;API 全挂 → 302 `/`
2. `go test ./...` 全绿
