# T11 取消运行

## 目标

会话页在运行中(busy)显示「停止」按钮,点击取消当前 agent run。防止手机端误发起长任务后无法中止。

> ⚠️ 挂载契约见 00-index §C:本 ticket 提供「运行控制片段」,T08 的 `#run-controls` 占位经 hx-get 加载;SSE 事件触发整段刷新(busy 显隐无需本 ticket 写 JS)。

## 范围

- `internal/web/cancel.go`,init() 注册两个路由:
  1. `GET /workspaces/{id}/sessions/{sid}/run-controls` — 片段:
     - 调 `api.ListSessions` 找 sid:busy → 渲染「🔴 运行中」徽标 + 「停止」按钮;非 busy → 只渲染空/静态内容(无按钮)
  2. `POST /workspaces/{id}/sessions/{sid}/cancel`:
     - `api.CancelSession`;成功 → 返回片段「⏳ 停止中…」(按钮禁用态;后续 run_complete 事件触发 T08 JS 刷新本片段自动恢复)
     - 失败(404/500/不可达)→ 片段内错误提示 + 重试按钮(hx-post 同路由)
- `internal/templates/session/cancel.html`:define 名钉死 `"runcontrols"`(renderFragment 渲染);停止按钮 `.btn-danger`,hx-post 到 cancel 路由,hx-target `#run-controls`,hx-swap outerHTML;按钮 ≥44px

## 不做

- 暂停/恢复、排队 prompt 管理、自写 JS

## 前置依赖

T03(ListSessions/CancelSession)、T05(renderFragment/样式)、T08(#run-controls 占位——同波次,仅契约依赖)

## 涉及文件(独占)

- `internal/web/cancel.go`、`internal/web/cancel_test.go`
- `internal/templates/session/cancel.html`

## crush API 依赖

- `POST /v1/workspaces/{id}/agent/sessions/{sid}/cancel`(空 body,200)
- busy 来源:`GET /v1/workspaces/{id}/sessions` 的 `is_busy` 字段

## 实现要点

- ListSessions 找不到 sid:视为非 busy,渲染空片段(不报错)
- 构建命令见 00-index §6

## 验收标准

1. busy 会话片段含「停止」按钮;非 busy 不含
2. POST cancel 成功 → 「停止中…」片段;404/500 → 错误提示片段 + 重试按钮
3. 端到端冒烟(可选,真实 crush):TUI 长跑任务 → 手机点停止 → TUI 显示取消

## 测试要求

- httptest:run-controls 片段(busy/非 busy/会话不存在三态);cancel 路由(200 片段、404、500、crush 不可达)
- 模板断言:按钮 hx 属性正确(target/swap/path)
