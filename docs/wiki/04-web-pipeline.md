# 04 - Web 请求管线与 HTMX 模式

**When to read**: 新增页面/端点、改模板渲染或 HTMX 交互时读。

---

## 路由注册（并发铁律）

包级 `var mux = http.NewServeMux()`(mux.go);**每个 handler 文件在自己的 `init()` 里注册**:

```go
func init() { mux.HandleFunc("GET /workspaces", handleWorkspaces) }
```

新增页面 = 新建 `internal/web/xxx.go` + `init()` 注册 + 同名 `_test.go`。禁止集中注册。

## 渲染辅助（server.go)

- `renderPage(w, files, data)`：整页固定解析 `base.html` + `partials/sidebar.html` + 页面模板，再执行 `base`。
- `renderFragment(w, files, name, data)`:HTMX 局部刷新的片段，不带应用壳与 sidebar。
- `pageData` 除标题/workspace 外还携带 `ActiveSessionID`、`Sidebar []sidebarItem`、`SidebarError`;全部页面 data 继续通过嵌入 `pageData` 复用契约。
- 模板从 embed FS 按文件列表 `ParseFS`;fragment 用 `ExecuteTemplate(w, name, data)`。

## 侧边栏数据（sidebar.go)

- `loadSidebar(ctx, activeWsID) ([]sidebarItem, string)`:拉全部 workspace;仅活跃 workspace 再拉会话并展开，失败降级为错误提示而非整页 500。
- `relTime(ts)`:会话更新时间格式化为 `刚刚` / `Nm` / `Nh` / `Nd` / `MM-DD`。
- 首页无活跃 workspace，只列 workspace;会话/文件整页设置 `ActiveSessionID` 高亮当前会话。messages fragment 不加载 sidebar，避免 SSE 刷新重复打列表请求。

## 页面布局与响应式

- `base.html` + `partials/sidebar.html`:桌面固定左栏，主区居中 780px;移动端 860px 以下变抽屉，按钮/遮罩/Escape 收起，使用 `aria-expanded` + `inert` 管理键盘焦点并锁定背景滚动。
- sidebar 顶部有新建会话与搜索;活跃 workspace 展开会话树，workspace 行保留单独 `+` 快捷新建。
- `style.css`:系统明暗色、轮次分组消息流、kimi 式折叠块、底部 composer、焦点环、skip-link、`prefers-reduced-motion`。

## 消息流(Kimi 式,`bd2f532`)

- **轮次分组**(`session_page.go:toTurns`):`role=user` 的消息开启新轮,后续 assistant/tool 消息的可见 part 汇入当前轮;`.turn` 轮间间距 16px、轮内块间距 10px(`--chat-turn-gap` / `--chat-block-gap`)。
- **折叠规则**(`foldBlocks`,对齐 kimi `wCe`):找最后一个非空 text 块,它之前的 thinking/tool/shell 全部收进 `.turn-fold`(「已工作 Ns」折叠条,时长 = 轮内消息时间跨度);text 及之后的块平铺。整轮无 text 时全部折叠。
- **思考块** `.think`:一行「思考过程 · Ns ▸」(折叠态),点击手风琴展开全文(`grid-template-rows: 0fr→1fr`);时长来自 reasoning part 的 `started_at/finished_at`(**Unix 秒**;消息 `created_at` 是毫秒,勿混用)。
- **工具块** `.tool-line`:一行 `工具名 + 参数摘要(截断 80 字符) + 状态(✓/✕) + ▸`,点击展开输出面板 `.op`(mono 12px、well 底、12 行限高滚动);`tool_result` 按 `tool_call_id` 跨消息配对,`is_error` → ✕;未配对 tool_call 只显示头部、body 为参数原文。参数摘要(`toolArgSummary`)从 input JSON 提取 command/path/pattern/url。
- **shell**:`.tool-line` 的 Bash 形态(命令回显 `.cmd-echo` + 输出面板,`exit_code != 0` → ✕)。
- **流式简化态**:crush-web 整段刷新,无 token 级流式;busy 会话最后一轮 `Streaming=true`,折叠条默认展开、标题「工作中…」,消息流末尾渲染 `.activity-notice` spinner 提示。
- **grid 手风琴铁律**:所有折叠容器(`.think-body`/`.tl-body`/`.tf-body`)必须 `grid-template-columns: minmax(0, 1fr)` + `grid-template-rows: 0fr/1fr`,否则列宽被内容撑爆造成横向溢出;`.block-text` 必须带 `overflow-wrap: anywhere`(行内 code 溢出防护)。

## 页面 → crushapi 调用模式

handler 从 URL 取 `{ws}`/`{sid}` 路径值，调包级 `api *crushapi.Client` 方法，组装 pageData 渲染。测试直接覆盖 `api` 为指向 httptest.Server 的 client。

## HTMX / SSE 交互模式

- **局部刷新**:fragment 端点返回片段；页面用 `hx-get` / `hx-post` + target/swap 更新局部区域。
- **SSE 实时刷新**:session 页原生 `EventSource` 接 workspace events;message/run_complete/session 事件 300ms 去抖后用 `htmx.ajax` 重拉 messages + run-controls;permission/question 事件请求 approval-card。
- **表单 POST**:composer/审批/取消均 `hx-post` 到对应端点，成功返回小片段，不整页跳转。
- **新建会话**:空 title 回落 `新会话`;POST 成功后 `303 SeeOther` 重定向到会话页（sessions.go:51-68)。
- **错误呈现**：base.html 每 5s 轮询 `/healthz/status` 驱动断线横幅;HTMX 请求错误统一写入 toast。
- **模型选择器 = 自定义下拉**(2026-08-13 替换原生 `<select>`):原生 select 视觉隐藏(`select.cs-select` 1px 透明,保留 value/change 语义供 JS 与测试),交互走 `cs-btn`(闭合态只显示模型名,**不带 provider 前缀**——手机端原生下拉被 `provider/model` 标签前缀挤没,用户实测后重做)+ `cs-pop` 面板(provider 分组标题 + 选项行);JS 在 composer.html 内联脚本(`csSyncLabel`/`initSelectboxes`/`__csPopGuard` 跨替换守卫),选中后 dispatch `change` 复用既有 fetch 切换逻辑,失败回滚后 `csSyncLabel` 同步显示;移动端按钮定宽 110px + `min-width:0` 收缩链防胶囊溢出。**同日晚:两组选择器顺序为大(L)左、小(S)右,标签由「大/小」改 mono「L/S」**(用户反馈排序与命名)。
- **终端窗栏只给代码块/终端输出**(2026-08-13 晚修正):`pre` 全局窗栏(三圆点 + hairline)曾误伤 `.think-text`(其自身 padding 覆盖 38px 顶距,圆点与思考正文重叠),窗栏规则改为 `pre:not(.think-text)::before`;`.op`(shell 输出,padding 34px 预留)保留窗栏。
- **会话头控制条统一**(2026-08-13 晚):文件/状态徽标/停止在 `.session-head-actions` 内统一 32px 圆角 999px 胶囊;停止按钮由实心大红块降级为 `--danger-tint`/`--danger-edge` tinted 样式,三者视觉重量一致。
- **主题选择器 popup 可读性**(2026-08-13 晚):原生 select popup 继承 select 的 `color: var(--fg)`,暗色主题下浅色文字落默认白底不可读;`.theme-select option` 钉死深色字 + 浅底,12 套主题下弹层始终可读。

## 审批安全（approval.go)

- permission 卡片展示前 `maskParams`/`maskValue`/`isSensitiveKey` 对敏感参数打码（approval.go:197-239)。
- 提交：`GrantPermission`/`AnswerQuestions`/`CancelQuestions`,fragment 回写结果文案（writeApprovalResult/writeApprovalError)。

## 文件访问控制（files.go)

- 文件列表来自 server 的 filetracker；内容预览 `isAllowedPath` 仅允许列表内路径 + `cleanPath` 防穿越；越权 403(`denyFileAccess`)。
- `readFilePreview` 限大小，`isBinary` 探测二进制不渲染。

## 关键文件

| 文件 | 职责 |
|---|---|
| `internal/web/server.go` | NewServer + pageData + 3 个渲染辅助 |
| `internal/web/sidebar.go` | sidebar workspace/会话聚合 + 相对时间 |
| `internal/web/mux.go` | mux/api 包级变量 |
| `internal/templates/base.html` | 应用壳、移动抽屉、健康/toast、可访问性接线 |
| `internal/templates/partials/sidebar.html` | workspace/会话树 + 新建会话入口 |
| `internal/static/style.css` | 桌面/手机、明暗色、消息/composer 与无障碍样式 |

## Must NOT Change

- init() 注册模式；`api` 包级变量可被测试覆盖的约定。
- 审批参数打码与文件路径白名单两处安全逻辑不得绕过。

## 主题系统(2026-08-12)

- **来源**:12 套主题颜色全部取自 Crush TUI(`crush` 仓库 `internal/ui/styles/themes.go`),由生成器 `c/tmp/themedump`(crush 仓库)导出为 `internal/static/themes.css`——`html[data-theme="key"]` 块 + `:root`(默认 white-light)。TUI 加主题后重新生成该文件,勿手改。
- **令牌**:布局/组件样式统一走 CSS 变量(`--bg/--side/--fg/--accent/--border` 等);Kimi 消息流令牌(`--color-*`)也按主题派生。
- **logo**:TUI 字母艺术字标(Charm™ + CRUSH,无斜线装饰——用户反馈后去掉),横向渐变复刻 TUI(secondary→primary)。**2026-08-13 起字标为内联 SVG 像素画**(viewBox 290×50,单 path,`shape-rendering="crispEdges"`)——原块字符文本(`white-space: pre`)在手机端因块字符走 fallback 字体、宽度不齐而严重变形。共三处:`sidebar.html` 侧栏、`workspaces.html` 首页 hero(原衬线大字标 `hero-title` 已移除,与像素字标统一)、`messages.html` 会话空态。渐变由 `base.html` 顶部隐藏 SVG 定义 `linearGradient#crush-logo-grad`(stop 颜色走 CSS 变量 `var(--logo-from)/var(--logo-to)`),三处以 `fill="url(#crush-logo-grad)"` 引用;渐变令牌仍是主题派生,重生成 themes.css 无影响。
- **选择与持久化**:底部 `.theme-select` 下拉(12 项);`base.html` head 内联脚本首帧前从 localStorage 读 `crush-theme` 应用(防闪烁),并同步 `<meta name="color-scheme">`(浅色主题 light,其余 dark);切换即持久化。
- **坑**:head 脚本执行时 select 尚未解析——预设主题必须由正文末尾脚本补同步 `select.value`(曾出 bug,勿删该行)。
