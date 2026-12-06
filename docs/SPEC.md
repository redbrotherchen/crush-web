# Crush Web 规格说明(SPEC)

> 状态:已确认(2026-08-10 grilling 会话产出)
> 上游事实来源:2026-08-10 调研 handoff(移动端需求,内部资料)
> 本文件是所有 tickets 的唯一事实源,tickets 不得与本文档冲突。

---

## 1. 项目目标

为 Crush 提供**手机浏览器可完整操作的 Web 前端**(Crush Mobile)。

- Crush 本体已有 headless HTTP server(`crush server`,`/v1/*` 60+ 路由 + HTTP 流式事件),**缺的是前端**。
- 本仓库(`crush-web`)是**独立 Go 项目**:一个 web 壳,既做前端(服务端渲染页面)又做 relay(浏览器 → web 壳 → crush server)。
- **不修改 Crush 源码**(handoff 红线)。

## 2. 已确认决策(grill 结论)

| # | 决策 | 结论 |
|---|------|------|
| D1 | 形态 | 完整可操作 Web 客户端(方向 B),非只读监控 |
| D2 | 技术栈 | **纯 Go 服务端渲染**:html/template + HTMX + SSE,单二进制 |
| D3 | 仓库 | 独立新仓库(本目录),独立 go.mod + git init,**LF 行尾** |
| D4 | MVP 范围 | 最小闭环 + 文件只读:workspace 选择、会话列表、消息流(SSE 实时)、发消息、审批、取消运行、会话内 Modified Files 查看与文件内容浏览 |
| D5 | 认证 | 启动时生成密码 + Basic Auth(~~2026-08-12 曾取消~~,**2026-08-14 开源预备恢复**,默认开启;`--no-auth` 仅限回环绑定)。安全边界 = Basic Auth + main.go 绑定检查(拒绝 0.0.0.0/`::`) + 只绑 localhost / Tailscale 受信网卡 |
| D6 | 明确不做 | 文件**编辑**、斜杠命令、LSP/MCP 状态页(P2 以后)。~~会话重命名/删除~~(2026-08-13 二轮改造纳入,D14) |

## 3. 架构

```
手机浏览器 ──HTMX/SSE──> crush-web(Go 二进制,Basic Auth)
                             │
                             │ HTTP 代理(本机,无认证)
                             ▼
                    crush server(crush server -H tcp://127.0.0.1:<port>)
                             │
                             ▼
                    internal/backend(agent 引擎、workspace、session)
```

- web 壳内部即服务端:所有页面 html/template 渲染,交互走 HTMX,实时更新走 SSE。
- web 壳是 **crush server 的唯一客户端**(隐藏 60+ API 细节,只暴露页面需要的视图)。
- 不引入 node 构建链;前端 JS 仅 htmx.min.js(静态资源,vendored)。

### 目录结构(拟定)

```
crush-web/
  go.mod
  main.go                    # flag 解析、绑定地址校验(拒绝 0.0.0.0)、启动
  internal/
    crushapi/                # crush server HTTP 客户端封装
    web/                     # http.ServeMux 路由、页面 handler、SSE handler
    templates/               # html/template 文件(base 布局 + 页面)
    static/                  # htmx.min.js、CSS
  docs/
    SPEC.md                  # 本文件
    tickets/NN-*.md          # tickets(见 §7)
```

## 4. Crush server 事实(源码核实,2026-08-09)

- 启动:`crush server -H tcp://127.0.0.1:<port>`(默认 named pipe / unix socket,TCP 需显式 `-H`);日志 `~/.cache/crush/server-<host>/crush.log`。
- 路由全部 `/v1/*`:health/version/config、workspaces 增删查、sessions/messages/history、agent(init/update/shell/cancel/summarize)、LSP、MCP、permissions、skills、filetracker。
- 事件流:`GET /v1/workspaces/{id}/events`(HTTP 流式,**非 WebSocket**),见 `internal/server/events.go`。
- 文档:swagger UI 在 `/v1/docs/`(前端开发期核对接口用)。
- **无任何认证**:只允许经 web 壳访问,web 壳是唯一入口。
- 本机 crush 二进制安装于 `%LOCALAPPDATA%\Programs\crush\crush.exe`。

### 事件流消费方式(handoff + 代码事实)

- `GET /v1/workspaces/{id}/events` 返回 HTTP 流式事件(SSE 兼容格式,需核对 events.go 的实际格式)。
- 浏览器端策略:web 壳订阅 → 转发为浏览器 SSE → 断线自动重连(指数退避)+ 页面全量数据拉取兜底。

## 5. 认证与安全(D5 展开,2026-08-14 更新:Basic Auth 恢复,默认开启)

- 首次启动生成随机密码(16 位 hex)+ Basic Auth 覆盖所有路由(含静态资源与 SSE);`internal/auth` 包。
- 密码优先级:`CRUSH_WEB_PASSWORD` 环境变量 > `--password-file`(默认 `~/.config/crush-web/password`)> 自动生成并持久化(0600)。
- 认证失败 401 + `WWW-Authenticate: Basic realm="crush-web"`;密码常数时间比较;401 记日志(不记密码)。
- **`--no-auth` 仅限回环绑定**(127.0.0.1 / ::1 / localhost),启动打印醒目警告;非回环 + `--no-auth` 拒绝启动。典型场景:外层已有身份层(tailscale serve)。
- 鉴权之外安全边界两层不变:
  1. **绑定检查**(main.go):拒绝 `0.0.0.0` / `::` / 空 host,只能绑 localhost 或 Tailscale 等受信网卡的地址;
  2. **部署约定**:只绑 `127.0.0.1`(本机)或 Tailscale IP(手机)。
- 启动日志打印:`Listening on http://<bind>:<port> (Basic Auth enabled)` + 密码文件路径。

## 6. 页面与功能清单(MVP = D4)

| 页面 | 功能 | P0/P1 |
|------|------|-------|
| workspace 选择 | 列表、进入 | P0 |
| 会话列表 | 某 workspace 下会话列表、新建会话 | P0 |
| 消息流 | 消息渲染(SSE 增量 + 全量兜底)、自动滚动、markdown 渲染 | P0 |
| 发送消息 | 输入框、提交 | P0 |
| 审批 | permission 请求卡片、approve / deny | P0 |
| 取消运行 | 运行中状态、cancel | P0 |
| 文件只读 | Modified Files 列表、文件内容查看(只读) | P1 |
| 连接状态 | 断开/重连提示(toast/横幅) | P1 |

**不做(P2+)**:文件编辑、会话重命名/删除、斜杠命令、LSP/MCP/Skills 状态页、主题切换。

## 7. Tickets

- 位置:`docs/tickets/NN-*.md`,编号递增。
- 每个 ticket 必须包含:目标、范围(含明确不做)、前置依赖、涉及文件(独占所有权,并发防冲突)、crush API 依赖、实现要点、验收标准(可验证)、测试要求。
- 并发策略:依赖图在 `docs/tickets/00-index.md` 中显式声明;同波次 tickets 文件所有权互斥。

## 8. 技术默认项(可推翻,但需在对应 ticket 中说明)

| 项 | 默认 |
|----|------|
| markdown 渲染 | goldmark(服务端渲染,Go 生态) |
| 事件流重连 | SSE 指数退避重连 + 全量拉取兜底 |
| 测试 | 核心逻辑单测(httptest,crushapi 客户端、事件转发、页面渲染);页面手工冒烟 |
| Go 版本 | 与 crush 一致 go1.26.x,`GOTOOLCHAIN=local`(沿用本机工具链铁律) |
| 行尾 | LF(本仓库,不继承 crush 的 CRLF) |
| 提交 | Conventional Commits + 中文描述(沿用全局规范) |

## 9. 质量门控(移植 crush 仓库 wiki 08 精神)

1. `go build .` 必须零错误
2. `go vet ./...` 零告警
3. 新增逻辑必须有对应单测(API client、事件解析、页面渲染)
4. 冒烟:手机浏览器(或手机模拟器)实际走通「选择 workspace → 打开会话 → 看消息流 → 发消息 → 审批 → 取消」
5. 安全检查:绑定检查拒绝 `0.0.0.0` / `::` / 空 host;默认绑定非 0.0.0.0;Basic Auth 默认开启,`--no-auth` 仅限回环

---

## 10. 变更记录(实施前评审,2026-08-10 二次核实 crush 源码)

| # | 原方案 | 修正 | 原因 |
|---|--------|------|------|
| 1 | T12 经 crush API 读文件内容(proto.FileContent) | **crush 无此 API**;`filetracker/files` 返回 `[]string`;文件内容由 web 壳读本地磁盘,且只服务 filetracker 列表内路径(成员校验即穿越防护) | 源码核实:read 路由只是记录读取事件 |
| 2 | 事件名 `question_request` | 实为 `question_batch_request` / `question_batch_notification` | crush `internal/pubsub/events.go` |
| 3 | 事件单层信封 {type, payload} | **双层**:外层 PayloadType,内层 {type: created/updated/deleted, payload: proto 对象} | crush `wrapEvent` |
| 4 | T10 审批卡片需 GET 查询路由/服务端状态 | **无状态**:浏览器把事件内层 payload POST 到渲染路由,卡片表单原样回传(grant body 本来就要完整 PermissionRequest) | crush 无待批查询接口;grant 结构倒逼此设计,最简 |
| 5 | T08 增量追加 + 消息去重 | SSE 事件 → 去抖 → `htmx.ajax` 整段刷新 #messages;无追加无去重 | 简化实现(弱模型可完成),消息量小性能足够 |
| 6 | T12 会话页内 tab | 独立页面(复用 base 布局),会话页头部链接进入 | 降低模板耦合,波次 4 真正并行 |
| 7 | workspace 有 Name 字段 | 只有 ID/Path;显示名 = `filepath.Base(Path)` | proto.Workspace 无 Name |
| 8 | 波次 4「T09-T12 依赖 T08」与 5 并行矛盾 | 依赖降级为**集成契约**(00-index §C:路由/div ID/片段路由钉死),同波次可并行 | 契约先定,代码后合 |
| 9 | Message parts 需判别字段 | 无判别字段,用扁平结构体 + 键名优先级归类(00-index §B 表) | proto.Message 无自定义序列化 |
| 10 | events 端点参数随意 | `client_id` 必须是合法 UUID | crush `requireClientID` |

### 实施后冒烟修正(2026-08-11,真实 crush server 冒烟发现)

| # | 问题 | 修正 |
|---|------|------|
| 11 | 「parts 无判别字段、扁平结构」事实错误(上表 #9 本身有误) | 上游 `proto.Message.MarshalJSON` → `MarshalParts`,线上 parts 是**判别信封** `{"type","data"}`(type ∈ text/reasoning/tool_call/tool_result/shell_command/finish/image_url/binary)。已修 T03(types.go 信封)+ T08(按 type 分派解析 data)+ 全部相关测试;E2E 复测通过 |
| 12 | 上游错误体不是 `{"error": ...}` | 实为 `{"message": ...}`(`proto.Error.Message`),crushapi 按此解析(T03 实施时发现并已按此实现) |
| 13 | **crush server 的 workspace 是 claim 制**:创建时按 client_id 挂「创建持有」,需首个 SSE attach 转为流持有;无持有时 grace 窗口过后 workspace 被回收(后续请求 404「workspace not found」),无客户端时 server 还会 idle 自动退出 | 运维事实,非 crush-web bug:生产用法 = 先经 TUI/浏览器页面 attach 再操作;web 壳的 events/stream 仅在浏览器页面打开期间持有 attach。README 常见问题应覆盖「workspace 消失/server 退出」场景 |

### 冒烟结论(2026-08-11)

- 端到端闭环实测通过:认证(401/200/env 密码)→ workspace 列表 → 会话列表/新建(303)→ 会话页(挂载点契约)→ 发消息(202+「已提交」)→ SSE 转发(message/session/agent_event/run_complete 全收到)→ run_complete → 消息片段渲染用户+助手消息(markdown/角色样式)→ 文件页(空态)→ 越权路径 403 → healthz/status。(注:认证部分已于 2026-08-12 移除,见变更 #14)
- `go build/vet/test ./...` 全绿。

### 实施后变更(2026-08-12)

| # | 变更 | 说明 |
|---|------|------|
| 14 | **取消认证(单人使用)** | 删除 `internal/auth` 包(Basic Auth 中间件/密码生成持久化)、`--password-file`/`--print-password` flags、`CRUSH_WEB_PASSWORD`;`web.NewServer` 不再包中间件。安全边界收敛为 main.go 绑定检查(拒绝 0.0.0.0/`::`) + 部署约定只绑 localhost/Tailscale IP。若未来要防窥探,备选「带 token 的 URL」轻鉴权(kimi web mobile 模式) |

### 实施后变更(2026-08-14)

| # | 变更 | 说明 |
|---|------|------|
| 15 | **恢复 Basic Auth(开源预备)** | 恢复 `internal/auth` 包(同 T02 实现:中间件 + 密码生成/持久化);`--password-file` flag 与 `CRUSH_WEB_PASSWORD` 环境变量回归;新增 `--no-auth`(仅限回环绑定 + 警告);鉴权默认开启(见 §5)。handler 测试直连包级 mux 不经中间件,零迁移;新增 NewServer 包装测试 |

---

## 11. 二轮 UX 改造决策(2026-08-13,用户复验后 grill 定案)

| # | 决策 | 结论 |
|---|------|------|
| D7 | 自主性选择 | 两态切换:🛡 询问模式 / ⚡ 自主模式;位置 = composer **左下角**(桌面)/ composer 栏内(手机);workspace 级持久化(server 端 `POST /v1/workspaces/{id}/permissions/skip`),切换即时生效,不打断当前轮 |
| D8 | 模型选择器 | 两个:**大模型(coder)+ 小模型(task)**,均在右下角;选项动态来自 `GET /v1/workspaces/{id}/providers`(按 provider 分组);当前大模型 = `GET .../agent` 的 `model_cfg`;当前小模型 = localStorage 记忆 + `GET .../agent/default-small-model?provider_id=` 兜底;变更 `POST .../config/model`(scope=workspace) |
| D9 | context 圆环 | 模型选择器**左侧**,Kimi Code web 风格圆环(灰底 + 主题色 arc = 已用比例);口径 = 会话累计(PromptTokens+CompletionTokens) ÷ 模型 `context_window`;**buffer 段标注**(窗口 >200k 用 20k,否则 20%),arc 进入 buffer 段变红;tooltip 数字;刷新 = 页面加载 + `run_complete`;**接受累计口径缺陷**(compact 后不清零,圆环钉在满位 = 「该开新会话了」提示) |
| D10 | git 状态 | 会话页头部**右上角** chip:`⎇ 分支` + `⌂ worktree根`(仅当根 ≠ 工作区路径);手机 mobilebar 右侧紧凑 chip(只显示 ⎇);crush-web **本机 exec git**,3s 超时静默;加载 + 15s 轮询 + 可见性恢复刷新;不显示 dirty |
| D11 | 侧边栏手风琴 | 点击 workspace 行 = **就地展开**(懒加载 HTMX 片段),允许多展开,当前 workspace 自动展开;点**会话**才跳转;`＋` 不变;旧 `/workspaces/{id}/sessions` 页保留 |
| D12 | 全局待审批 | 全局事件中枢(复用 prewarm SSE 连接消费事件)维护待审批/待回答 map;侧边栏 workspace 行**红点**(计数),点击跳对应会话;会话页加载时**落地**未处理卡片;SSE 新事件照旧渲染 |
| D13 | 最近会话跳转 | brand/logo 点击 → `GET /recent` → 302 到全 workspace `updated_at` 最新的会话;无任何会话 → 302 到 `/` |
| D14 | 会话重命名/删除 | 桌面 hover 会话行出 ⋯ 菜单;手机点行尾菜单按钮;`PUT`/`DELETE` 用现成 server API;删除需确认 |
| D15 | 新消息浮标 | 已有自动滚底(距底 <80px);补充:距底 >80px 时显示「↓ 新消息」浮标,点击滚底并消失 |

> 实施票据:T15-T19(见 `docs/tickets/00-index.md` 二轮波次)。波次 U1(T15-T18 并行)+ U2(T19,依赖 T15 的 crushapi 方法)。
