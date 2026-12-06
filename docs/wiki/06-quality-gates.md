# 06 - 质量门控与部署

**When to read**: 提交前跑门控、做 E2E 冒烟、部署到手机可访问环境时读。

---

## 本地门控（每次改完必跑）

```bash
cd <仓库根>           # 本机实际路径见 docs/STATUS.md「已知问题与注意事项」
GO=<go1.26.5 缓存工具链 go.exe>   # 同上;系统 go 会 panic,不可用
GOTOOLCHAIN=local "$GO" build ./... && GOTOOLCHAIN=local "$GO" vet ./... && GOTOOLCHAIN=local "$GO" test ./... -count=1
```

⚠️ 系统 PATH 的 go 若版本过旧,直接 `go build` 会 panic;**必须**用上面钉死的路径 + `GOTOOLCHAIN=local`。

## 测试格局

- 单测 21 个 `_test.go`(httptest + mock `web.api` / fake crush server fixture),**8 个包有测试**(crushapi/events/gitinfo/notify/prewarm/web),`test ./... -count=1` 全绿为基线。
- `sidebar_test.go` 覆盖全部 workspace、仅活跃项展开、错误降级、相对时间;`notify_test.go` 覆盖双层信封累积/三类清理/跨 workspace 隔离;`gitinfo_test.go` 注入 runGit 三态;`session_manage_test.go` 覆盖 HX-Redirect/302 双分支;现有页面测试同步锁定 sidebar 壳、中文状态与 fragment 不含 base 契约。
- crushapi 测试用 fake server 固件，含 parts 信封与 `{"message"}` 错误体两个冒烟订正后的回归用例（client_test.go 的 TestGetSessionMessages / TestMessagePartUnmarshal;session_page_test.go 的 TestPartKindMapping)。

## E2E 冒烟（真实 crush server)

2026-08-11 基础链路已全绿：composer POST 200 → SSE 转发收到 message/session/agent_event/run_complete → 消息片段含用户+助手消息 → 整页渲染正常 → 文件越权 403 → healthz/status 正常 → workspace deleted 200。

2026-08-11 Kimi 风格 UI 回归已全绿：真实 crush server + 独立 18081 实例，用 Playwright/Edge 验证桌面/手机、浅色/暗色、sidebar/workspace/session/composer、无横向溢出;移动抽屉验证 `inert`、`aria-expanded`、背景滚动锁与 Escape 收起。成图人工复核通过。

**冒烟三大坑**(SPEC §10 #13):

1. workspace claim 制：冒烟脚本必须保持 SSE attach；脚本退出 → hold 流断 → workspace 被回收 → 后续 API 404。
2. crush server 无客户端会 idle 自退；看到连接拒绝先看 server 是否还活着。
3. 残留清理：冒烟会产生 `crush-web-smoke.exe`、`.crush/`(workspace DB)，已入 `.gitignore`。

手机端人工冒烟清单：`scripts/smoke.md`。

## 部署

- `scripts/start.sh`:本机启动（env:CRUSH_URL、CRUSH_WEB_*)。第一个参数为绑定 IP:`bash scripts/start.sh`(127.0.0.1,仅本机)/ `bash scripts/start.sh 100.101.102.103`(Tailscale,手机可访问)。
- `scripts/deploy-tailscale.ps1`:Tailscale 部署，手机浏览器访问。
- **历史项目预热(已内建,2026-08-13)**:crush-web 启动时 `internal/prewarm` 包自动激活 `%LOCALAPPDATA%\crush\projects.json` 里的全部历史项目并保持 SSE 常驻(断线 5s 自动重建,固定 client_id 幂等);**crush server 重启后自动恢复,无需手动操作**。原 `scripts/prewarm_workspaces.py` 已删除。详见 wiki 03「Workspace 生命周期」。
- 运行依赖：一个可达的 `crush serve` 实例（无鉴权,见 README)。
- **Windows 防火墙(手机访问前置条件)**:新 exe 首次监听外部 IP 时若无入站规则,手机访问会被拒("拒绝连接")。管理员 PowerShell 放行(程序级规则,不开端口):`New-NetFirewallRule -DisplayName "crush-web" -Direction Inbound -Action Allow -Program "<crush-web.exe 绝对路径>" -Profile Any`。

## 关键文件

| 文件 | 职责 |
|---|---|
| `scripts/smoke.md` | 手机端冒烟清单 |
| `scripts/deploy-tailscale.ps1` | Tailscale 部署脚本 |
| `scripts/start.sh` | 启动脚本 |
| `README.md` | env 变量与运行说明 |

## Must NOT Change

- 门控三件套（build+vet+test）全绿才允许 commit。
- `.gitignore` 中的冒烟残留条目（`crush-web-smoke.exe*`、`.crush/`)。
