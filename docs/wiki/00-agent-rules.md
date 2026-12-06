# 00 - Agent 接手规则

**When to read**: 每次新会话接手 crush-web 时第一个读；改代码前必须知道验证命令与并发铁律。

---

## 项目一句话

crush-web：crush server(`crush serve`)的轻量 Web 客户端，Go `net/http` + HTMX 服务端渲染，无前端构建链。规格在 `docs/SPEC.md`，实施票据在 `docs/tickets/`(T01-T14 已全部完成)。

## 验证命令（门控，必须全绿才算完成）

系统 go1.24 会 panic,**必须**用缓存的 go1.26.5 工具链并钉死 `GOTOOLCHAIN=local`:

```bash
cd <仓库根>           # 本机实际路径见 docs/STATUS.md「已知问题与注意事项」
GO=<go1.26.5 缓存工具链 go.exe>   # 同上;系统 go 会 panic,不可用
GOTOOLCHAIN=local "$GO" build ./... && GOTOOLCHAIN=local "$GO" vet ./... && GOTOOLCHAIN=local "$GO" test ./... -count=1
```

测试基线(2026-08-12):6 个包全 ok(crushapi / events / web 有测试;根包 / static / templates 无测试)。

## 编码铁律

- **mux 并发铁律**：所有页面 handler 在各自文件的 `init()` 里 `mux.HandleFunc(...)` 注册，禁止在 `NewServer` 集中注册（详见 `internal/web/mux.go` 注释与 `docs/tickets/00-index.md`)。
- 测试与代码同 commit;handler 测试用 httptest,mock 掉 `web.api` 包级变量。
- 最简实现，无投机抽象；内部代码不留向后兼容。
- Commit:Conventional Commits,描述用中文，一个 ticket 一个 commit。

## Wiki 文件索引

<!-- wiki-meta: {"synced_commit": "30ff94e", "synced_at": "2026-08-13T16:30:00+08:00", "synced_files": 9} -->

> **Wiki 同步状态**：最后同步于 `30ff94e`（2026-08-13 16:30），共 9 个文件

| 编号 | 文件 | 主题 |
|---|---|---|
| 00 | agent-rules | 接手约束、验证命令、索引（本页） |
| 01 | architecture-overview | 架构总览与数据流 |
| 02 | module-catalog | 全部模块职责与行数 |
| 03 | crushapi-contract | crush server HTTP API 契约（冒烟核实） |
| 04 | web-pipeline | web 层请求管线与 HTMX 模式 |
| 05 | sse-events | 事件订阅与 SSE 转发 |
| 06 | quality-gates | 质量门控、E2E 冒烟、部署 |
| 07 | upstream-ecosystem | 上游生态调研（官方/第三方 web UI 现状） |
| 08 | open-source-plan | 开源形态与缺口研究（鉴权/Tailscale/双语/发布 checklist） |
| 99 | appendix-legacy-status | 旧 STATUS 会话归档（按需创建） |

---

## 关键文件

| 文件 | 职责 |
|---|---|
| `docs/SPEC.md` | 项目规格（§10 变更记录含冒烟发现 #11-13) |
| `docs/tickets/00-index.md` | 票据索引 + 已核实事实 + 集成契约 |
| `internal/web/mux.go` | 路由注册中心（init 模式说明） |

---

## Must NOT Change

- 构建必须钉死 `GOTOOLCHAIN=local` + go1.26.5 缓存工具链路径（系统 go1.24 会 panic)。
- handler 注册必须走各自文件 `init()`，不得改为集中注册。
- 对外接口：`--crush-url` / `--bind` / `--password-file` / `--no-auth` flags（见 README);**Basic Auth 默认开启**(2026-08-14 恢复,`internal/auth`),`--no-auth` 仅限回环绑定;绑定检查拒绝 0.0.0.0 的红线不动。
