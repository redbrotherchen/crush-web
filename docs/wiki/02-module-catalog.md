# 02 - 模块目录

**When to read**: 找功能归属、定位要改的文件时读。行数为 2026-08-13 二轮改造后基线。

---

## Go 包

| 包/文件 | 行数 | 职责 |
|---|---|---|
| `main.go` | ~115 | 入口：env/flag 装配(`--password-file`/`--no-auth`)、绑定校验(拒绝 0.0.0.0)、起服务 |
| `internal/auth/middleware.go` | 27 | Basic Auth 中间件(常数时间比较,401 + WWW-Authenticate) |
| `internal/auth/password.go` | 61 | 密码加载/生成:`CRUSH_WEB_PASSWORD` > 密码文件 > 生成 16 位 hex 写 0600 |
| `internal/crushapi/client.go` | 297 | `Client` 22 个方法封装 /v1/*（见 03) |
| `internal/crushapi/types.go` | 168 | Workspace/Session/Message/MessagePart 等 17 个类型(含 Attachment 附件) |
| `internal/events/events.go` | 233 | `Subscribe` 退避重连读 SSE + `Handler` 转发（见 05) |
| `internal/notify/notify.go` | 244 | **全局待审批中枢**(二轮新增):Ingest 消费 prewarm 转发来的 SSE 帧,维护待审批/待回答 map;PendingSummary/PendingCards 供红点与落地卡片 |
| `internal/gitinfo/gitinfo.go` | 57 | **本机 git 查询**(二轮新增):`git -C dir rev-parse` 拿分支/worktree 根,3s 超时静默;`runGit` 加 `gitSysProcAttr()`(Windows 隐藏控制台,防弹窗) |
| `internal/gitinfo/gitinfo_windows.go` | 19 | `gitSysProcAttr` Windows 实现:`CREATE_NO_WINDOW`(2026-08-13 弹窗修复) |
| `internal/gitinfo/gitinfo_other.go` | 11 | `gitSysProcAttr` 非 Windows 实现:返回 nil |
| `internal/prewarm/prewarm.go` | 208 | 启动时读 `projects.json` 自动激活历史 workspace + SSE 保活(claim 制);**每帧转发 `notify.Ingest`**(二轮) |
| `internal/web/mux.go` | 14 | 包级 mux/api;handler 各文件 init() 注册 |
| `internal/web/server.go` | 80 | `NewServer`、pageData(含 sidebar 状态)、renderPage/renderFragment/renderTemplate |
| `internal/web/sidebar.go` | 99 | `loadSidebar` + **手风琴懒加载片段**(sidebar-fragment 路由,二轮) |
| `internal/web/pending.go` | 35 | `GET /pending-requests` 待审批摘要 JSON(二轮新增) |
| `internal/web/git.go` | 75 | `GET /workspaces/{id}/git-status` chip 片段(二轮新增) |
| `internal/web/recent.go` | 50 | `GET /recent` 302 最近会话(二轮新增) |
| `internal/web/session_manage.go` | 112 | 会话重命名/删除菜单 + 路由(HX-Redirect,二轮新增) |
| `internal/web/health.go` | 11 | `/healthz` |
| `internal/web/workspaces.go` | 58 | workspace 首页 + 侧边栏数据（T06) |
| `internal/web/sessions.go` | 135 | 会话列表 + 默认标题新建 + 侧边栏（T07) |
| `internal/web/session_page.go` | 498 | 会话页 + messages fragment;`toTurns` 轮次分组、kimi 式折叠块、tool 配对;image/binary part 渲染(图片预览/附件 chip,`userMessageHTML` 输出 user 消息附件);落地待审批卡片（T08 + `bd2f532` + 二轮 + 三轮) |
| `internal/web/markdown.go` | 51 | goldmark 渲染 + `partKind` 类型映射(image_url→image、binary→attachment) |
| `internal/web/composer.go` | 270 | composer GET(含设置区数据装配)/发消息 POST;**附件 multipart 解析**(`parseAttachments`,base64 + 5MB 上限,三轮) |
| `internal/web/composer_settings.go` | 69 | 权限模式/模型切换 POST 路由(二轮新增) |
| `internal/web/approval.go` | 245 | 审批卡片 + grant/answer/cancel + 敏感参数打码（T10) |
| `internal/web/cancel.go` | 62 | 运行控制条 + 取消（T11) |
| `internal/web/files.go` | 237 | 文件列表/内容预览 + 整页 sidebar，越权拦截、二进制探测（T12) |
| `internal/web/conn_ux.go` | 35 | `/healthz/status` 聚合健康（T13) |
| `internal/web/events_handler.go` | 13 | events 路由挂到 mux(T04) |

测试与实现同文件同名 `_test.go`（共 21 个测试文件；8 个包有测试）。

## 模板与静态（embed)

| 文件 | 行数 | 用途 |
|---|---|---|
| `internal/templates/base.html` | 97 | Kimi 式应用壳：桌面侧栏、移动抽屉、健康/toast、可访问性接线;**主题系统接线**(themes.css、localStorage 记忆、color-scheme 同步) |
| `internal/templates/partials/sidebar.html` | 199 | workspace 手风琴导航(懒加载展开)、待审批红点、会话树 + 管理菜单挂载点、新建会话入口;**左上角 TUI logo + 底部主题选择器**(2026-08-12 + 二轮 + 三轮 logo 间距修复) |
| `internal/templates/partials/ws_sessions.html` | 17 | 侧边栏会话列表懒加载片段(二轮新增) |
| `internal/templates/partials/sess_menu.html` | 147 | 会话 ⋯ 菜单(重命名/删除,二轮新增) |
| `internal/templates/workspaces.html` | 30 | workspace 首页 + 每 workspace 快捷新建 |
| `internal/templates/sessions.html` | 33 | 会话列表页 + 新建会话 |
| `internal/templates/session/messages.html` | 251 | 会话头(git chip 挂载)、消息流、SSE 刷新、新消息浮标、落地审批卡片、composer/审批挂载、附件/图片渲染样式(三轮) |
| `internal/templates/session/composer.html` | 375 | Kimi 式底部 composer + **设置区**(权限两态切换、大小模型选择器、context 圆环、📎 附件 chip 交互,三轮) |
| `internal/templates/session/approval.html` | 62 | permission/question 审批卡片 |
| `internal/templates/session/cancel.html` | 19 | 取消按钮条 |
| `internal/templates/files.html` | 38 | 文件列表 + 预览 |
| `internal/templates/partials/conn_banner.html` / `toast.html` | 1 / 1 | 断线横幅 / toast(T13) |
| `internal/static/style.css` | 1377 | 响应式双端、消息/折叠块/composer、焦点与 reduced-motion、附件/图片样式;**颜色令牌已移至 themes.css,本文件只留布局/间距令牌**;**移动端专项覆盖规则集中在文件末尾独立媒体块**(同优先级靠顺序生效,勿插回中部媒体块) |
| `internal/static/themes.css` | - | **12 套 TUI 主题 CSS 变量**(`html[data-theme=...]` 块 + `:root`=white-light 默认)。由 crush 仓库 `c/tmp/themedump` 生成器产出,禁止手改;TUI 主题变更后重新生成 |
| `internal/static/htmx.min.js` | - | vendor 的 HTMX |

## Must NOT Change

- 模板/静态一律 embed(`templates.go`/`static.go`)，不引入运行时文件依赖。
