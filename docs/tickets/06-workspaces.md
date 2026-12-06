# T06 workspace 选择页

## 目标

首页:`GET /` 展示 workspace 列表(名称 + 路径),点击进入会话列表页(`/workspaces/{id}/sessions`)。手机端第一屏。

## 范围

- `internal/web/workspaces.go`(init() 注册 `GET /`):
  - 调 `crushapi.ListWorkspaces`,渲染列表
  - crush 不可达:渲染错误卡片 + 重试按钮(HTMX 局部刷新 `hx-get="/" target="#main"`)
  - 空列表:空态文案(「暂无 workspace,请先在 crush TUI 中添加」)
  - 每项显示:workspace 名称、路径(`Path`,移动端截断显示)
- `internal/templates/workspaces.html`:列表页模板,复用 base 布局与 `.list`/`.card` 样式

## 不做

- workspace 创建/删除(SPEC D6 不做,API 有但本期不做)

## 前置依赖

T03(ListWorkspaces)、T05(路由/布局/样式)

## 涉及文件(独占)

- `internal/web/workspaces.go`
- `internal/templates/workspaces.html`

## crush API 依赖

- `GET /v1/workspaces` → `[]crushapi.Workspace`(**无 Name 字段**,只有 ID/Path;显示名用 `filepath.Base(Path)`,全路径做副标题小字)

## 实现要点

- 列表项是整块链接(移动端点击区域 ≥44px)
- 错误态与空态都要有,不白屏
- 进入链接:`/workspaces/{id}/sessions`(T07 的路由)
- client 注入:直接用包级变量 `api`(T01 契约,mux.go);测试里 `api = crushapi.New(httptestServer.URL)` 覆盖——**此注入方式全站沿用,后续页面照做**

## 验收标准

1. `GET /` 渲染 workspace 列表;每项名称/路径正确
2. 点击项跳转 `/workspaces/{id}/sessions`(T07 未合并前 404 可接受,仅验证链接)
3. crush 不可达时显示错误卡片,重试按钮局部刷新成功恢复
4. 空列表显示空态文案
5. 375px 视口无横向滚动,点击区域 ≥44px

## 测试要求

- httptest + 模板断言:mock crushapi(用接口注入或 httptest mock server,T03 提供构造函数,页面 handler 允许注入 client——由本 ticket 定义注入方式,后续页面沿用)
- 用例:正常列表、空列表、crush 不可达(错误卡片渲染)
