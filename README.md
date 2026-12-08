# crush-web

[Crush](https://github.com/charmbracelet/crush) 的轻量 Web 客户端：单 Go 二进制（`html/template` + HTMX + SSE，没有前端构建链），把本机的 Crush 终端 agent 放进手机浏览器 —— 选工作区、开会话、实时看消息流（SSE）、发消息（带附件）、审批工具权限、中断运行、浏览会话里改动的文件。

本仓库是 [eeljoe/crush-web](https://github.com/eeljoe/crush-web) 的定制分支（上游已删除；本分支 module path 为 `github.com/redbrotherchen/crush-web`），在上游 v0.1.0 之上加了三块东西：**桌面三栏布局**、**一套可用的审批卡策略**、**移动端适配**，另新增 Provider 设置页、运行期工作区增删与侧栏轮询优化。上游原版 README（英文，含完整部署/端点说明）保留在 `docs/upstream-README.md`。

> 与 Charm 无关。crush-web 是独立第三方客户端，调用的是 crush server 的 HTTP API；crush 本体为 FSL-1.1-MIT，本项目 MIT，不含 crush 源码。

> **维护状态：不维护。** 这是个人自用的改动，顺手开源给需要的人。不承诺修 bug、不跟进上游（eeljoe/crush-web）的更新，issue / PR 可能长期不看或直接关。要用就 fork 走，按你自己的环境改；改坏了也自己修。

```
手机 / 桌面浏览器 ──HTMX/SSE──> crush-web（单 Go 二进制，Basic Auth）
                                    │
                                    │ HTTP 代理（回环，无额外认证）
                                    ▼
                     crush server（crush server -H tcp://127.0.0.1:18730）
                                    │
                                    ▼
                     backend（agent 引擎 / 工作区 / 会话）
```

## 与上游的差异

| 方面 | 上游 v0.1.0 | 本分支 |
| --- | --- | --- |
| 布局 | 两栏（侧栏 + 消息流） | **三栏**：左会话侧栏（可折叠）、中消息流、右 tracked files 面板；≤1100px 自动回落两栏 |
| Markdown | goldmark 默认配置 | 启用 **GFM 表格扩展**（`extension.Table`），管道表格不再原样显示；不启用 raw HTML |
| 审批卡位置 | 会被底部模型选择条遮挡 | 粘在 composer 正上方（`bottom: var(--composer-h)`），z-index 高于输入区，卡片出现自动滚入视口 |
| 审批结果 | 「已批准」卡片长期停留挡屏 | 卡片立即消失，结果只走 2 秒 toast；其它客户端处理过的同理 |
| 审批超时 | 无 | 600 秒无人处理自动 `deny`，交回 agent |
| 工作目录内写文件 | 每次弹卡 | `write`/`edit`/`multiedit` 且无 danger、路径在 cwd 内 → 后台 `allow_session`，不弹卡 |
| 跨客户端 | 各端各自堆卡 | `permission_notification` 按 `tool_call_id` 撤卡，全部端同步 |
| 自动滚屏 | 输出时不跟随 | 刷新前记录「是否贴底」，贴底则继续贴底；首屏直接停在最新一条 |
| 模型卡 | L + S 两个胶囊，窄屏互相挤爆 | 只保留 **L**；模型名分「全名/末段」双段显示，窄屏不截成两个一样的 `credit/tra…` |
| 移动端 | 表格逐字断行、首页留白过大、按钮偏小 | ≤640px 专项适配（见下） |

## 快速开始

前提：`crush` 已安装并在 PATH。

**直接安装最新版**（Go 1.26+，等价于拉取带 tag 的发布版本）：

```bash
go install github.com/redbrotherchen/crush-web@v0.2.0
# 产物在 $(go env GOPATH)/bin/crush-web
```

网络不通 GitHub 时，也可以从 Releases 页下载对应平台的预编译二进制。

或者源码构建：

```bash
# 1. crush server（必须开 TCP，默认是 unix socket）
crush server -H tcp://127.0.0.1:18730
curl -s http://127.0.0.1:18730/v1/health   # 期望 200

# 2. 构建（Go 1.26+，go.mod 有 toolchain 指令）
go build -o crush-web .
# 离线：GOPROXY=off GOMODCACHE=/path/to/gomodcache go build -o crush-web .

# 3. 运行
./crush-web --crush-url http://127.0.0.1:18730 --bind 127.0.0.1:8080
```

首次运行会打印 Basic Auth 密码，并写入 `~/.config/crush-web/password`（0600）。给手机用时改监听地址：

```bash
./crush-web --crush-url http://127.0.0.1:18730 --bind 172.16.130.54:8080
# 浏览器访问 http://172.16.130.54:8080/ ，用户名随意，密码见上面的文件
```

### 启动参数与环境变量

| 参数 | 默认 | 说明 |
| --- | --- | --- |
| `--crush-url` | `http://127.0.0.1:18730` | crush server 地址 |
| `--bind` | `127.0.0.1:8080` | 监听地址；给手机用改成 LAN IP |
| `--password-file` | `~/.config/crush-web/password` | Basic Auth 密码文件（不存在则生成） |
| `--no-auth` | `false` | 关闭认证，**只允许回环地址** |

| 环境变量 | 默认 | 说明 |
| --- | --- | --- |
| `CRUSH_WEB_PASSWORD` | 空 | 直接指定密码，优先于密码文件 |
| `CRUSH_WEB_PERM_TIMEOUT` | `600s` | 审批卡等待上限，超时自动拒绝（Go duration 语法） |
| `CRUSH_PROJECTS_JSON` | `~/.local/share/crush/projects.json` | 覆盖 crush 全局工作区清单路径（prewarm 用） |

## 审批策略

与同作者的 [ccrush](https://github.com/redbrotherchen/ccrush) 同一口径：

| 场景 | 行为 |
| --- | --- |
| `write` / `edit` / `multiedit`，无 danger 标记，路径在工作目录内 | `internal/prewarm/permission.go` 后台直接 `allow_session`，页面不弹卡 |
| 工作目录外的写、`bash` 等命令 | 弹卡；页面 JS 按相同条件预过滤，避免「闪一下又消失」 |
| 用户点「允许」 | `allow_session`（会话级持久授权），同类请求本会话不再问 |
| 600 秒无人处理 | 自动 `deny`，agent 收到 `User denied permission` 自行决定终止或换工具；同时撤卡 |
| 任意客户端已处理 | `permission_notification` → 页面按 `tool_call_id` 移除卡片，不再堆僵尸卡 |
| 运行结束 | 待审批项清空 |

实现位置：

- 后端：`internal/prewarm/permission.go`（旁路解析 prewarm 的 SSE 流：`watchPermission` / `armPermTimeout` / `postGrant` / `insideDir`），在 `prewarm.go` 的 `readFrames` 里接入；
- 前端：`internal/templates/session/messages.html`（事件分发、按 `data-tcid` 撤卡、`pinBottom` 滚动跟随）；`approval.html` + `approval.go`（提交后返回隐藏占位 + `HX-Trigger: approvalResult`，结果只走 toast）。

`bash` 故意不做目录自动放行：它的 `Path` 只是 cwd，放行等于放行任意命令。

## 移动端适配（≤640px）

| 位置 | 处理 |
| --- | --- |
| 消息正文 | 最小 16px（阅读舒适 + iOS 聚焦缩放防护） |
| Markdown 表格 | `.block-text table` 改 `display:block` + 横向滚动；单元格 `overflow-wrap: break-word` + `min-width: 4.5em`，不再把 `crush-config` 断成 `crush-/confi/g` |
| 设置条 | 模型胶囊 `flex: 1 1 0` + `min-width: 0`，全链路可收缩；手机隐藏 `L` 前缀，只显示模型名末段（`.l-short`），`title` 保留全名 |
| 首页 | hero 留白 72/40px → 28/20px，logo `min(400px,58vw)` → `min(280px,68vw)`，第一张工作区卡片进首屏 |
| 侧栏「+」按钮 | 26px → 40px |
| 输入框 | `.composer-textarea` min-height 44px、字号 ≥16px |
| 底部 | `env(safe-area-inset-bottom)` 避开手势条 |
| 图标按钮 | 顶栏 44×44、消息操作 40px、侧栏行内 36px；`touch-action: manipulation` 去掉 300ms 点击延迟 |

> 静态资源带 `?v=` 版本号（`base.html` 里的 `style.css?v=...`），改完 CSS 记得同步改版本号，否则浏览器走缓存看不到变化。

## systemd（用户级）

```ini
[Unit]
Description=crush-web
After=crush-server.service

[Service]
Type=simple
ExecStart=%h/.local/bin/crush-web --crush-url http://127.0.0.1:18730 --bind 172.16.130.54:8080
Restart=always
RestartSec=3

[Install]
WantedBy=default.target
```

## 测试

```bash
go test ./internal/...
```

覆盖审批提交/取消/已被其它端处理、composer 双段模型标签与 `shortModelName`、markdown 表格渲染、鉴权中间件等。

## 已知限制

- UI 文案目前只有中文（上游即如此）。
- `bash` 不做免审批自动放行，只做「批准一次，本会话内同类不再问」。
- 右侧文件面板只读，不做文件编辑。
- 只代理 crush `/v1/*` 中页面实际用到的一部分端点；完整端点说明见 `docs/upstream-README.md`。

## 致谢

上游 [eeljoe/crush-web](https://github.com/eeljoe/crush-web)：页面骨架、HTMX/SSE 刷新模型、Basic Auth、prewarm 机制与全部原始文档（`docs/`）。本分支只在其上做了布局、审批与移动端的增量修改。
