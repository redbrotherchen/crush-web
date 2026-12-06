# T19 会话重命名/删除(U2,依赖 T15)

## 目标

侧边栏会话行可重命名/删除:桌面 hover 出 ⋯ 菜单,手机点行尾菜单按钮;删除需确认(SPEC §11 D14)。

## 范围

- `internal/templates/partials/sess_menu.html`(新):define `"sessmenu"`,菜单片段:
  - 内联编辑重命名:输入框(预填当前标题)+ 保存/取消;或先显示两个动作(重命名/删除),点重命名切换成输入框——**选后者**(两步更稳,避免误触)。
  - 删除按钮 + 二次确认(按钮文案变「确认删除」再点才执行,不弹浏览器 confirm,保持移动端友好)。
  - 表单 hx-post 到下面两个路由,hx-target 用 `#sidebar`(整栏刷新最简单:POST 成功后由路由 303 到当前页/返回 HX-Refresh header——**采用 HX-Refresh**:`w.Header().Set("HX-Refresh", "true")` 让 htmx 全页刷新,侧边栏与会话列表随之更新;重命名后若停留在会话页,标题也会刷新)。
  - 样式写本模板 `<style>` 块,只用 themes.css 变量。
- `internal/web/session_manage.go`(新,init 自注册):
  - `GET /workspaces/{id}/sessions/{sid}/manage-menu` → 渲染 `sessmenu` 片段(data:WorkspaceID、SessionID、Title)。
  - `POST /workspaces/{id}/sessions/{sid}/rename`:表单 `title`(trim 后非空),`api.GetSession` 拿全量 Session → 改 `Title` → `api.UpdateSession` 回传 → 成功 HX-Refresh;失败渲染片段内错误(保留输入)。
  - `POST /workspaces/{id}/sessions/{sid}/delete`:`api.DeleteSession` → 成功 HX-Refresh;失败片段内错误。**当前正在浏览的会话被删**:HX-Refresh 后会话页 GET 404/空——handler 里删的是当前 sid 时,改跳 `/workspaces/{id}/sessions`(Redirect 302);否则 HX-Refresh。
- `internal/web/session_manage_test.go`(新):stub `web.api`。覆盖:menu 片段渲染;rename 成功(断言 GetSession→UpdateSession 调用序列与 title)、空 title 报错、上游失败;delete 成功(HX-Refresh/302)、失败。

## 不做

- 不做批量删除/归档;不改 T16 的挂载 span(它已按契约渲染);不改 crushapi(T15 已提供方法)。

## 前置依赖

- T15 的 `GetSession`/`UpdateSession`/`DeleteSession`(§D1,U1 完成后本票才开工)。
- T16 侧边栏的 `.sess-menu-slot` 挂载点(契约)。

## 涉及文件(独占)

- `internal/web/session_manage.go`(新)、`internal/web/session_manage_test.go`(新)
- `internal/templates/partials/sess_menu.html`(新)

## 实现要点

- 菜单挂载点触发:hx-trigger="click" 首次点击加载片段;片段内菜单展开态纯 CSS/JS,点击外部收起(简单实现:菜单弹出后点击任意处整栏刷新也行——不,用 `<details>` 包裹菜单最简,零 JS)。
- 用 `<details class="sess-menu">` 包裹,summary 为 ⋯;这样桌面 hover 不强制,点击展开,手机上自然可用(挂载 span 里的 hx-get 首次点击拉片段,随后 details 原生展开)。
- HX-Refresh header 值 `"true"`。
- 构建命令:00-index §6。不运行 git。

## 验收标准

1. 点 ⋯ → 菜单出现(重命名/删除);重命名保存后全页刷新,侧边栏标题更新
2. 删除 → 确认 → 会话消失;删除当前会话时跳回会话列表页
3. `go test ./...` 全绿

## 测试要求

- 三路由(menu GET、rename POST、delete POST)各 ≥2 用例
- 断言 HX-Refresh header、302 行为
