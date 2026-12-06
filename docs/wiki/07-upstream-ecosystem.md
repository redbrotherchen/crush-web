# 07 - 上游生态调研(官方与第三方 web UI 现状)

**When to read**: 决定 crush-web 对外形态(独立 repo vs 合入 crush 主仓)、给上游提 PR/issue、或想确认"是否有人做过同类 web UI"时。调研日期:2026-08-13(上游状态会演进,引用前先核对关键状态)。

---

## 核心内容

### 一句话结论

**没有任何人(官方或第三方)实现过 crush 的 web UI**;crush-web 是第一个完整对接官方 `/v1` REST API 的第三方客户端。撞车风险:无。

### 官方(charmbracelet/crush)现状

- **无 web UI 相关 open PR**。所有含 "web" 的 open PR 均为 `web_search` 工具(#3442 Exa / #3262 DuckDuckGo / #2723 kagi / #2225 gh CLI)或 TUI 内动态 UI(#3522 A2UI,非 web)。
- 官方已内置**完整本地 HTTP server**(`internal/server` + `internal/swagger`,60+ 个 `/v1/*` 端点),默认 unix socket / Windows named pipe,需显式 `crush server -H tcp://<addr>` 开 TCP。官方定位:**server-client "usable but not officially released,docs coming"**(meowgorithm,2026-08-10,D#3531)。
- 官方 web 方向存在 **Claude Channels 集成**(PR #3345-#3347 已合入),但那是消息推送平台集成,不是操作界面。

### 官方相关 issue / discussion(均为"请求",无实现)

| # | 类型 | 内容 | 官方回应 |
|---|---|---|---|
| D#1706(原 issue #1705) | discussion | how about add a web ui for crush(通用请求) | 2025-12-23 移入 discussion 挂起,「until we're ready to integrate」,无承诺 |
| issue #2625 | open | Web UI mode for configuration management(配置管理方向,提案详细) | 无 |
| issue #976 | closed | Crush HTTP interface | 「Definitely on the roadmap. No ETA yet」(meowgorithm);jpillora:「I have plans for an extra interface… headless crush would be handy too」 |
| D#2924 | discussion | Remote control(2026-05-15) | 无评论 |
| D#3531 | discussion | expose agent lifecycle events / observability surface for external tools | server-client 即将正式化,文档在路上 |

### 第三方现状

无任何第三方 web UI(已覆盖:GitHub 仓库名/描述搜索、README/代码引用 `charmbracelet/crush` 的仓库、npm 生态)。最接近的外部项目:

| 项目 | 星 | 说明 |
|---|---|---|
| soyomarvaldezg/crush-tmux | 0 | tmux 多实例管理(状态/切换);**ps 探测 + 读 crush.db 水位线,绕开官方 API**(官方 server 未正式化所致) |
| naoufac/crush-Telegram | 0 | Telegram ↔ crush 双向桥,附带 web dashboard(主业非操作界面) |
| jiangmuran/oh-my-crush | 6 | 插件化框架(对应 D#3459) |
| vinayprograms/crush-commands | 1 | 自定义命令集 |
| dunghm98/web-for-crush | 143 | **无关项目**:2020 年创建、2021 年停更,早于 crush 存在,非同一 crush |

### 对 crush-web 的含义与建议

- **撞车:无**。crush-web 吃下官方 `/v1` API,恰好验证官方 server 可用性,对官方是正面信号。
- 发布形态建议(优先级从高到低):
  1. **独立 repo 发布 + D#1706 发帖引荐**(最现实);官方认可后可争取进上游 README 生态列表。
  2. **合入主仓**(`crush web` 子命令):需先解决无鉴权、跨平台、server 默认 socket 非 TCP 等;官方对 extra interface 有自己的规划,合入大概率要求大改。
  3. **跟进 server-client 正式化**:crush-web 依赖的 `/v1/*` 端点契约若调整,需按 `03-crushapi-contract.md` 跟进适配。
- 第三方均绕开官方 API(crush-tmux 用 ps+db),侧面说明官方 server 文档缺失是生态空白的主因;crush-web 的调研/契约记录对官方与社区都有参考价值。

---

## 关键文件

| 文件 | 职责 |
|---|---|
| `docs/wiki/03-crushapi-contract.md` | 本机对接的 crush server API 契约(调研验证的端点基础) |
| `internal/crushapi/client.go` | 实际调用的 `/v1` 端点清单(调研比对对象) |
| `docs/SPEC.md` | crush-web 定位与安全边界 |
| 外部 `charmbracelet/crush` | 上游仓库:D#1706 / #2625 / #976 / D#2924 / D#3531、`internal/server`、swagger |
| 外部 `soyomarvaldezg/crush-tmux` 等 | 第三方近似项目(见上表) |

---

## Must NOT Change

- 上游引用(issue/discussion/PR 编号、URL)必须保持准确;状态变更需**重新调研核验**,禁止凭记忆修改。
- 本页结论带调研日期(2026-08-13),上游生态会演进;引用前先确认关键状态:「官方 server-client 是否已正式发布」。
- 不写入任何密钥/账号信息;不收录需要登录才可见的内容。
