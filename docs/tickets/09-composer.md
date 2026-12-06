# T09 发送消息(composer)

## 目标

会话页底部的消息输入区:输入 prompt → `POST /v1/workspaces/{id}/agent`(202 受理)→ 清空输入、显示「已提交,等待回复」→ 回复经 SSE 到达(T08 的刷新机制自动显示)。

> ⚠️ 挂载契约见 00-index §C:本 ticket 额外提供 GET 片段路由,T08 的 `#composer` 占位经 `hx-get hx-trigger="load"` 加载。

## 范围

- `internal/web/composer.go`,init() 注册两个路由:
  1. `GET /workspaces/{id}/sessions/{sid}/composer` — 片段:渲染 composer 表单(renderFragment,define 名钉死 `"composer"`)
  2. `POST /workspaces/{id}/sessions/{sid}/message`:
     - 读表单字段 `prompt`:trim 后为空 → 片段内校验错误(不发请求);长度上限 100k 字符
     - `api.SendMessage(ctx, wsID, crushapi.AgentMessage{SessionID: sid, Prompt: prompt})`
     - 成功 → 返回**新的空 composer 片段** + 「✅ 已提交,等待回复…」状态行
     - 失败(4xx/5xx/不可达)→ 返回 composer 片段(**保留原输入**)+ 错误提示
- `internal/templates/session/composer.html`:
  - textarea(name=prompt,多行,移动端键盘友好)+ 发送按钮(`.btn-primary`,≥44px)
  - HTMX:`hx-post="/workspaces/{{.WorkspaceID}}/sessions/{{.SessionID}}/message"`,`hx-target="#composer"`,`hx-swap="outerHTML"`
  - 发送中防重复:按钮 `hx-disabled-elt="this"`(或提交即 disabled 的小脚本,implement 自选简单写法)
  - Enter 发送 / Shift+Enter 换行(几行 JS:keydown 判断, implement 从简)

## 不做

- 多轮连续发送队列、文件上传、@提及

## 前置依赖

T03(SendMessage/AgentMessage)、T05(renderFragment/样式)、T08(#composer 占位——同波次,仅契约依赖)

## 涉及文件(独占)

- `internal/web/composer.go`、`internal/web/composer_test.go`
- `internal/templates/session/composer.html`

## crush API 依赖

- `POST /v1/workspaces/{id}/agent`:body `{"session_id": sid, "prompt": prompt}`,**202** 受理;run 与请求解耦,响应不代表完成

## 实现要点

- data 结构需要 WorkspaceID + SessionID(拼 hx-post URL)
- 构建命令见 00-index §6

## 验收标准

1. 输入 prompt 提交 → 202 → 输入清空 + 提交状态文案
2. 空输入提交:不发请求(mock server 断言 0 调用),提示输入内容
3. crush 不可达/4xx/5xx:错误提示在 composer 内,输入保留
4. GET composer 片段含 textarea/按钮/正确 hx 属性

## 测试要求

- httptest:POST message(成功片段断言输入清空、空 prompt 不调用上游、500 片段保留输入、不可达错误)
- 模板断言:composer 含 textarea/button/hx-post/hx-target
