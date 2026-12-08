# crush-web

**English** | [中文](#中文)

A lightweight web client for [Crush](https://github.com/charmbracelet/crush): a single Go
binary (html/template + HTMX + SSE, no frontend build chain) that puts your local Crush
terminal AI agent in a phone browser — pick a workspace, open sessions, watch the message
stream live (SSE), send messages (with attachments), approve tool permissions, cancel runs,
and browse files changed in a session.

![Desktop session view](docs/screenshots/desktop-session.jpg)
![Mobile session view](docs/screenshots/mobile-session.jpg)

> **Not affiliated with Charm.** crush-web is an independent third-party client for the
> crush server HTTP API. The pixel logo is hand-drawn; "Crush" is referenced descriptively.
> crush itself is licensed FSL-1.1-MIT by Charm; this project is MIT and contains no crush code.

```
phone browser ──HTMX/SSE──> crush-web (single Go binary, Basic Auth)
                                 │
                                 │ HTTP proxy (localhost, no auth)
                                 ▼
                  crush server (crush server -H tcp://127.0.0.1:18730)
                                 │
                                 ▼
                  internal/backend (agent engine, workspace, session)
```

crush-web hides crush's 60+ `/v1/*` endpoints behind the few pages a phone actually needs.
All pages are server-rendered; live updates refresh whole fragments over SSE; the only
frontend JS is a vendored htmx.min.js.

**UI language: Chinese only for now** (i18n is on the roadmap — contributions welcome).

---

## Quick start

Prerequisite: the `crush` binary installed and on PATH.

### 1. Start crush server

crush listens on a named pipe / unix socket by default — you **must** pass `-H` for TCP:

```bash
crush server -H tcp://127.0.0.1:18730
```

Verify (expect 200):

```bash
curl http://127.0.0.1:18730/v1/health
```

### 2. Install crush-web

With Go 1.26+ (the `toolchain` directive fetches the pinned toolchain automatically):

```bash
go install github.com/eeljoe/crush-web@latest
```

Or build from source:

```bash
git clone https://github.com/eeljoe/crush-web
cd crush-web
go build -o crush-web .
```

### 3. Run

```bash
crush-web
# same as: crush-web --crush-url http://127.0.0.1:18730 --bind 127.0.0.1:8080
```

The startup log prints `Listening on http://127.0.0.1:8080 (Basic Auth enabled)` and the
password-file path. On first run a random password is generated into
`~/.config/crush-web/password` (override with `--password-file` or the
`CRUSH_WEB_PASSWORD` environment variable).

### 4. Open the page

Browse to `http://127.0.0.1:8080`. The browser shows a Basic Auth prompt: any username,
password from the file above. Tell the browser to remember it and it's one-tap afterwards.

---

## Phone access (Tailscale)

With Tailscale installed and signed in on both computer and phone:

1. Get the computer's Tailscale IPv4 (100.x):

   ```bash
   tailscale ip -4
   ```

2. Restart crush-web bound to that IP (127.0.0.1 is the computer's loopback, not reachable
   from the phone):

   ```bash
   crush-web --bind 100.101.102.103:8080
   ```

   Or use the one-shot deploy script `scripts/deploy-tailscale.ps1` (checks Tailscale and
   crush server, resolves the IP, launches).

3. Open `http://100.101.102.103:8080` on the phone and enter the password at the Basic Auth
   prompt.

> If the phone can't connect right after binding a Tailscale IP, check the OS firewall
> inbound rule for that port.
>
> Advanced: `tailscale serve` can expose the loopback-bound crush-web as tailnet HTTPS
> (identity handled by tailnet + ACLs); then `--no-auth --bind 127.0.0.1:8080` is
> acceptable.

---

## Command-line flags

| flag | default | description |
|------|---------|-------------|
| `--crush-url` | `http://127.0.0.1:18730` | crush server base URL (must be reachable locally) |
| `--bind` | `127.0.0.1:8080` | listen address; use the Tailscale IP for phone access; `0.0.0.0` / `::` / empty host are rejected at startup |
| `--password-file` | `~/.config/crush-web/password` | Basic Auth password file; a 16-hex random password is generated on first run (mode 0600). `CRUSH_WEB_PASSWORD` takes precedence |
| `--no-auth` | off | disable Basic Auth; **only allowed with a loopback bind** (127.0.0.1 / ::1 / localhost) and prints a loud warning. Non-loopback + `--no-auth` refuses to start |

---

## Security

- **Basic Auth is on by default** for every route (static assets and SSE included); passwords
  are compared in constant time and 401s are logged (without the password).
- The password lives in a local plaintext file (0600) — don't commit it, don't reuse a
  password from elsewhere.
- Two invariants hold with or without auth:
  1. **Bind check**: `main.go` refuses `0.0.0.0` / `::` / empty host — localhost or a
     trusted interface (Tailscale) only.
  2. **Deployment rule**: bind `127.0.0.1` (local) or a Tailscale IP (phone). Never 0.0.0.0.
- crush server itself has zero auth: keep it on `127.0.0.1:18730`, reachable only by the
  local web shell. Never bind crush server to a non-local address.

See [SECURITY.md](SECURITY.md) for vulnerability reporting.

---

## Features

| feature | notes |
|---------|-------|
| workspace picker | list, enter (dir name as display name); historical workspaces prewarmed at startup |
| session management | list, create, rename, delete, `/recent` jumps to the latest session |
| message stream | markdown rendering, turn grouping, collapsible thinking blocks (real duration), tool-call rows (name/arg summary/status), collapsible work sections, shell echo + output panel, auto-scroll; SSE events debounced into whole-fragment refreshes |
| send messages | 202 accepted; attachments (≤5MB, multi-select, inline image preview); errors keep your input |
| approvals | permission cards (approve/deny, key/token args masked `***`) and question cards (yes/no, single/multi choice, free text); permission mode switch (ask / auto-skip) |
| cancel run | running badge + stop button cancels the current run |
| model picker | large/small model selectors grouped by provider, effective immediately |
| themes | 12 TUI themes, sidebar picker, persisted in localStorage |
| read-only files | session tracked-files list, text preview (>1MB truncated, binaries unsupported; only listed paths served, others 403) |
| connection UX | banner "reconnecting…" when crush is unreachable or SSE drops, auto-clears; operation failures surface as toasts |

### Explicitly not (P2+)

File **editing**, slash commands, LSP/MCP/Skills status pages, multi-user auth.

---

## Compatibility

- **crush server**: developed and smoke-tested against crush v0.88.x
  (`crush server -H tcp://...`). The `/v1/*` contract is tracked in
  `docs/wiki/03-crushapi-contract.md`; crush's server-client API is not yet stable, so
  expect drift — pin a crush version that works for you.
- **Browsers**: modern mobile/desktop browsers (Chrome, Edge, Safari). SSE + ES2020 required.
- **Platforms**: built and tested on Windows; linux/macOS run through CI
  (build/vet/test). No cgo, single static binary.

---

## FAQ

**Q: crush server down or crashed — what do pages look like?**

List pages (workspace/session/files) show error cards; the session page shows a
"reconnecting…" banner and the SSE area a reconnect hint; actions fail with error toasts.
Once crush server is back, the banner clears within ~30s (5s polling).

**Q: SSE disconnected?**

The browser `EventSource` reconnects with exponential backoff — no manual refresh. After
reconnect the message area refreshes wholesale (full pull, no duplicates).

**Q: Port in use?**

Pick another: `crush-web --bind 127.0.0.1:8081` (use the same port for phone access).

**Q: Phone browser won't open / spins forever?**

First confirm the Basic Auth password (path in the startup log), then run the
phone-connectivity checklist (Tailscale IP, same tailnet, firewall, ping the 100.x address).

**Q: crush-web exits with "Parse bind address"?**

`--bind` was `0.0.0.0` / `::` / empty host, or malformed. Use `127.0.0.1:<port>` or a
Tailscale IP.

---

## Development

```bash
go build ./...
go vet ./...
go test ./...
```

- Unit tests cover the crushapi client, event parsing, markdown rendering, and page handlers
  (httptest) — see `*_test.go` in each package.
- UI acceptance: phone smoke checklist in `scripts/smoke.md`; screenshot script
  `scripts/visual-shots.js` (requires a global Playwright install; development aid, not CI).
- Line endings: LF.

### Layout

```
crush-web/
  main.go                    # flags/env, bind validation (no 0.0.0.0), startup
  internal/
    auth/                    # Basic Auth middleware + password load/generate
    crushapi/                # crush server HTTP client (/v1/* contract)
    events/                  # event types and parsing (double envelope)
    gitinfo/                 # session git branch info (no console window on Windows)
    notify/                  # approval todo hub (SSE accumulation, drives badges)
    prewarm/                 # re-activate historical workspaces at startup (SSE keepalive)
    web/                     # http.ServeMux routes, page/fragment handlers, SSE, markdown
    templates/               # html/template (base layout + pages + session fragments)
    static/                  # htmx.min.js, style.css, themes.css, fonts (embed)
  scripts/                   # deploy / smoke / screenshot helpers
  docs/
    SPEC.md                  # spec (single source of truth: decisions, security, changelog)
    tickets/                 # per-ticket implementation plans (all done)
    wiki/                    # agent collaboration docs (module catalog, contract, gates)
    screenshots/             # README screenshots
```

### Pointers

- `docs/SPEC.md` — single source of truth: architecture, decisions, auth & security,
  feature list, quality gates, changelog.
- `docs/tickets/00-index.md` — wave plan, verified crush server facts, integration contracts.
- `docs/wiki/03-crushapi-contract.md` — crush server `/v1/*` API contract (smoke-verified).
- `scripts/smoke.md` — full smoke checklist.

Internal docs (SPEC/tickets/wiki) are kept in Chinese as agent-collaboration documents;
translations are not promised.

## License

MIT — see [LICENSE](LICENSE). Third-party components:
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

---
---

# 中文

Crush 的手机浏览器 Web 前端:一个 Go 单二进制 Web 壳(html/template + HTMX + SSE),
让手机浏览器能完整操作本机 [Crush](https://charm.land) 终端 AI 助手——选 workspace、
开会话、看消息流(SSE 实时)、发消息(含附件)、审批工具权限、取消运行、查看会话改动的文件。

> **与 Charm 无关联(not affiliated)**:crush-web 是 crush server HTTP API 的独立第三方
> 客户端;像素 logo 为自绘,「Crush」为描述性引用。

crush-web 是 crush server 的**第三方客户端**:它隐藏 crush 的 60+ 个 `/v1/*` API,
只暴露手机上需要的几个页面;所有页面服务端渲染,实时更新走 SSE 整段刷新;前端仅
htmx.min.js,无 node 构建链。crush server 本身零认证(只绑 127.0.0.1);crush-web
**默认开启 Basic Auth**,安全边界 = Basic Auth + 绑定检查(拒绝 0.0.0.0)(安全红线见下文)。

**UI 目前仅中文**(i18n 在路线图上,欢迎贡献)。

## 快速开始

前置:本机已安装 crush 二进制并加入 PATH(`crush` 命令可用)。

### 1. 启动 crush server

crush 默认监听 named pipe / unix socket,**必须显式 `-H` 指定 TCP**:

```bash
crush server -H tcp://127.0.0.1:18730
```

验证(应返回 200):

```bash
curl http://127.0.0.1:18730/v1/health
```

### 2. 安装 crush-web

需要 Go 1.26+(`toolchain` 指令会自动拉取钉死的工具链):

```bash
go install github.com/eeljoe/crush-web@latest
```

或源码构建:

```bash
git clone https://github.com/eeljoe/crush-web
cd crush-web
go build -o crush-web .
```

### 3. 运行

默认 flags 即可(默认 `--crush-url http://127.0.0.1:18730`、`--bind 127.0.0.1:8080`):

```bash
./crush-web
```

启动日志会打印 `Listening on http://127.0.0.1:8080 (Basic Auth enabled)` 与密码文件路径。
首次启动自动生成随机密码写入 `~/.config/crush-web/password`(可用 `--password-file`
或环境变量 `CRUSH_WEB_PASSWORD` 覆盖)。

### 4. 打开页面

浏览器访问 `http://127.0.0.1:8080`,弹出 Basic Auth 登录框:用户名任意,密码为密码文件
内容(让浏览器记住密码,之后即开即用)。

## 手机访问(Tailscale)

电脑与手机安装 Tailscale 并登录同一账号后:

1. 查电脑的 Tailscale IPv4(100.x):`tailscale ip -4`
2. 以该 IP 绑定重启 crush-web(不能用 127.0.0.1,那是电脑本机回环):

   ```bash
   ./crush-web --bind 100.101.102.103:8080
   ```

   或一键执行部署脚本(校验 Tailscale 与 crush server、取 IP、拉起,见
   `scripts/deploy-tailscale.ps1`)。

3. 手机浏览器打开 `http://100.101.102.103:8080`,在 Basic Auth 弹窗输入密码。

> 首次绑 Tailscale IP 后手机连不上,先查系统防火墙是否放行了该端口的入站连接。
>
> Tailscale 进阶:也可用 `tailscale serve` 把本机回环的 crush-web 以 tailnet 内 HTTPS
> 暴露出去(身份交给 tailnet + ACL),此时可用 `--no-auth` 配合 `--bind 127.0.0.1:8080`。

## 命令行 flags

| flag | 默认值 | 说明 |
|------|--------|------|
| `--crush-url` | `http://127.0.0.1:18730` | crush server 基地址(必须本机可达) |
| `--bind` | `127.0.0.1:8080` | 监听地址;手机访问时改为 Tailscale IP;`0.0.0.0` / `::` / 空 host 会被拒绝启动 |
| `--password-file` | `~/.config/crush-web/password` | Basic Auth 密码文件;不存在则生成 16 位随机 hex 写入(0600)。环境变量 `CRUSH_WEB_PASSWORD` 优先级更高 |
| `--no-auth` | 关 | 关闭 Basic Auth;**仅允许配合回环绑定**(127.0.0.1 / ::1 / localhost),启动时打印醒目警告。非回环绑定 + `--no-auth` 拒绝启动 |

## 安全说明(Basic Auth)

- crush-web **默认开启 Basic Auth**(作用于全部路由,含静态资源与 SSE):浏览器原生弹窗,
  手机友好;密码常数时间比较,401 记日志(不记密码)。
- 密码优先级:`CRUSH_WEB_PASSWORD` 环境变量 > `--password-file` 指定的密码文件 > 首次启动
  自动生成 16 位随机 hex 并写入密码文件。密码以明文存于本机文件(0600),**不要提交到 git、
  不要复用其他账号的密码**。
- `--no-auth` 仅限回环绑定(127.0.0.1 / ::1 / localhost):典型场景是外层已有身份层
  (如 `tailscale serve` 的 tailnet ACL);非回环绑定加 `--no-auth` 会被拒绝启动。
- 鉴权之外仍有两层不变的安全边界:
  1. **绑定检查**:`main.go` 拒绝 `0.0.0.0` / `::` / 空 host,只能绑 localhost 或
     Tailscale 等受信网卡的地址;
  2. **部署约定**:只绑 `127.0.0.1`(本机)或 Tailscale IP(手机),**严禁 0.0.0.0**。

漏洞报告见 [SECURITY.md](SECURITY.md)。

## 安全红线

1. **禁止 `--bind 0.0.0.0`**:程序启动时即校验并拒绝(同理 `::` 与空 host)。宁可少一个
   访问渠道,也不开放到全网卡。
2. **鉴权默认开启**:关闭仅限 `--no-auth` + 回环绑定(外层已有身份层时才考虑)。
3. **crush server 本身零认证**:只绑定 `127.0.0.1:18730`,只允许本机 web 壳访问;
   crush-web 是它唯一客户端。**不要**把 crush server 绑到非本机地址。

## 功能清单

### 已实现

| 功能 | 说明 |
|------|------|
| workspace 选择 | 列表、进入(显示名 = workspace 路径的目录名);启动时自动预热历史 workspace |
| 会话管理 | 列表、新建、重命名、删除、`/recent` 跳转最近会话 |
| 消息流 | markdown 渲染、轮次分组、思考块折叠(真实耗时)、工具调用行(名称/参数摘要/状态)、工作过程折叠条、shell 命令回显与输出面板、自动滚动;SSE 事件去抖后整段刷新 |
| 发送消息 | 输入框提交,202 受理;支持附件(≤5MB,多选;图片内联预览);空输入/失败有提示且保留输入 |
| 审批 | permission 卡片(批准/拒绝,key/token 类参数打码 `***`)与 question 卡片(是/否、单选、多选、自由文本);权限模式可切换(每次询问 / 自动跳过) |
| 取消运行 | 运行中显示「运行中」徽标 +「停止」按钮,点击取消当前 run |
| 模型选择 | 大模型 / 小模型分别选择,provider 分组展示,切换即生效 |
| 主题 | 12 套 TUI 主题,侧边栏选择器切换,localStorage 持久化 |
| 文件只读 | 会话 tracked files 列表、文本内容只读查看(>1MB 截断、二进制提示不支持预览;只服务列表内路径,列表外 403) |
| 连接状态 | crush 不可达/SSE 断开时顶部横幅「连接中断,正在重连…」,恢复自动消失;操作失败 toast 提示 |

### 不做(P2+)

文件**编辑**、斜杠命令、LSP/MCP/Skills 状态页、多用户鉴权。

## 兼容性

- **crush server**:开发与冒烟基于 crush v0.88.x(`crush server -H tcp://...`);
  `/v1/*` 契约跟踪在 `docs/wiki/03-crushapi-contract.md`。crush 的 server-client API
  尚未稳定,契约可能漂移——建议钉住一个可用的 crush 版本。
- **浏览器**:现代移动/桌面浏览器(Chrome、Edge、Safari);需要 SSE + ES2020。
- **平台**:Windows 实测;linux/macOS 走 CI(build/vet/test);无 cgo,单静态二进制。

## 常见问题

**Q: crush server 没启动 / 启动后挂了,页面什么样?**

列表页(workspace/会话/文件)显示错误卡片;会话页顶部出现「连接中断,正在重连…」
横幅,SSE 消息区显示重连提示;发消息/审批等操作显示错误 toast。把 crush server 拉起后,
30 秒内(轮询 5s)横幅自动消失。

**Q: SSE 断线了?**

浏览器 `EventSource` 自动指数退避重连,无需手动刷新;重连成功后页面自动整段刷新消息区
(全量拉取,无重复消息)。断线期间横幅常驻,恢复后消失。

**Q: 端口被占用?**

换端口:`./crush-web --bind 127.0.0.1:8081`(手机访问时用同样端口)。

**Q: 手机浏览器打不开 / 一直转圈?**

先确认 Basic Auth 弹窗输入了正确密码(密码文件路径见启动日志);再按「手机连不上」清单
排查(Tailscale IP、防火墙)。

**Q: crush-web 起不来,报 Parse bind address?**

`--bind` 写成了 `0.0.0.0` / `::` / 空 host,或格式不对。改成 `127.0.0.1:<port>` 或
Tailscale IP。

**Q: 手机连不上?**

确认:① 绑的是 Tailscale IP(`tailscale ip -4`)而非 127.0.0.1;② 手机与电脑在同一
Tailscale 账号;③ 系统防火墙放行该端口;④ 手机与电脑在同一网络可先 ping 通 100.x。

## 开发

### 构建 / 测试 / 静态检查

```bash
go build ./...
go vet ./...
go test ./...
```

- 单测覆盖:crushapi 客户端、事件解析、markdown 渲染、审批/取消/文件等页面 handler
  (httptest),见各包 `*_test.go`。
- UI 验收:手机浏览器冒烟,清单在 `scripts/smoke.md`;截图目检脚本 `scripts/visual-shots.js`
  (依赖全局 Playwright,开发辅助,不进 CI)。
- 行尾:本仓库 LF。

### 目录结构

```
crush-web/
  main.go                    # flag/env 解析、绑定地址校验(禁 0.0.0.0)、启动
  internal/
    auth/                    # Basic Auth 中间件 + 密码加载/生成
    crushapi/                # crush server HTTP 客户端封装(/v1/* 契约)
    events/                  # 事件类型定义与解析(双层信封)
    gitinfo/                 # 会话 git 分支信息(Windows 免弹窗)
    notify/                  # 审批待办中枢(SSE 事件累积,驱动红点)
    prewarm/                 # 启动时自动激活历史 workspace(SSE 保活)
    web/                     # http.ServeMux 路由、页面/片段 handler、SSE handler、markdown
    templates/               # html/template(base 布局 + 页面 + 会话页片段)
    static/                  # htmx.min.js、style.css、themes.css、fonts(embed)
  scripts/
    deploy-tailscale.ps1     # Tailscale 一键部署(Windows PowerShell)
    start.sh                 # 本机开发一键起(Git Bash 示意)
    smoke.md                 # 手机浏览器冒烟清单
    visual-shots.js          # Playwright 多视口截图目检
  docs/
    SPEC.md                  # 规格说明(唯一事实源:决策、安全、变更记录)
    tickets/                 # 分 ticket 实现计划(全部完成)
    wiki/                    # agent 协作文档(模块目录、契约、质量门控)
    screenshots/             # README 截图
```

### 文档指针

- `docs/SPEC.md` — 唯一事实源:架构、决策、认证与安全、页面功能清单、质量门控、变更记录。
- `docs/tickets/00-index.md` — 波次计划、crush server 已核实事实、跨 ticket 集成契约。
- `docs/wiki/03-crushapi-contract.md` — crush server `/v1/*` API 契约(真实冒烟核实)。
- `scripts/smoke.md` — 全量冒烟清单。

## 许可证

MIT,见 [LICENSE](LICENSE);第三方组件见
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
