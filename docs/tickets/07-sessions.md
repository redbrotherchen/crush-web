# T07 会话列表页 + 新建会话

## 目标

`GET /workspaces/{id}/sessions`:某 workspace 下的会话列表(title + 消息数 + 更新时间 + busy 标记),点进会话页;支持新建会话(名称输入)。

## 范围

- `internal/web/sessions.go`:
  - init() 注册 `GET /workspaces/{id}/sessions`、`POST /workspaces/{id}/sessions`
  - 列表:`crushapi.ListSessions`;每项显示 Title、MessageCount、IsBusy 徽标、更新时间(本地时区格式化);按更新时间倒序
  - 新建:表单(title 输入 + 提交),POST 成功后 303 重定向到新会话页 `/workspaces/{id}/sessions/{sid}`(T08 路由);失败显示表单错误(HTMX 局部刷新)
  - 会话项链接:`/workspaces/{id}/sessions/{sid}`(T08)
- `internal/templates/sessions.html`:列表 + 新建表单(表单用 HTMX `hx-post` 或普通表单 POST + 重定向,implement 自选,移动端键盘友好)

## 不做

- 会话重命名/删除(SPEC D6)、会话搜索

## 前置依赖

T03(ListSessions/CreateSession)、T05(布局/样式)、T06(workspace 上下文传参约定)

## 涉及文件(独占)

- `internal/web/sessions.go`
- `internal/templates/sessions.html`

## crush API 依赖

- `GET /v1/workspaces/{id}/sessions` → `[]proto.Session`(字段含 ID、Title、MessageCount、IsBusy、AttachedClients、更新时间字段以 proto 为准)
- `POST /v1/workspaces/{id}/sessions` body `{title}` → proto.Session

## 实现要点

- busy 徽标复用 `.badge` / `.badge-busy`(样式 T05)
- 新建表单:空 title 提交显示校验错误;成功后必须 303 跳转会话页(PRG 模式防重复提交)
- 会话页路由契约(T08 依赖):`GET /workspaces/{id}/sessions/{sid}`
- client 注入:包级变量 `api`(T06 已定的全站模式);排序按 `UpdatedAt` 倒序;时间用 `time.Unix(ts,0).Local().Format("01-02 15:04")`

## 验收标准

1. 列表渲染正确:title/消息数/busy 徽标/时间,倒序
2. 新建会话:输入 title → 跳转会话页(此时 T08 未合并,跳转 404 可接受,验证 Location 头)
3. 空 title 提交:表单错误提示,不跳转
4. crush 不可达:错误卡片 + 重试(T06 相同模式)

## 测试要求

- httptest:列表渲染(含 busy 徽标、排序)、创建成功重定向 Location、空 title 校验错误、crush 不可达错误态
