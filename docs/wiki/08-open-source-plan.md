# 08 - 开源形态与缺口研究

**When to read**: 决定 crush-web 开源发布、评审开源就绪度、或讨论鉴权/Tailscale/双语方案时。调研日期:2026-08-13(与 07 同日,互为补充;07 管「上游生态与是否撞车」,本页管「如何发出去」)。

---

## 一句话结论

**独立 repo + MIT + GitHub Release 是当前最优形态**;发布前有 **P0 缺口 8 项**(鉴权、module path、toolchain 指令、CI、SECURITY/许可声明、README 双语+截图、历史清理决策、远程仓库);全部已识别、无未知风险,只差逐项执行。

---

## 一、用户识别的 3 个缺口(深化)

### 1. 鉴权(开源必须有)

现状:无鉴权,安全边界 = main.go 绑定检查(拒绝 0.0.0.0)+ 只绑 localhost/Tailscale。单人自用成立,开源不成立——绑定地址可达即完全控制 agent(可执行命令)。

| 方案 | 优点 | 缺点 |
|---|---|---|
| **A. 随机 token**(启动生成/`--auth-token` 固定,HTTP Bearer/Cookie) | 无状态、实现最简、Jupyter 惯例 | 手机浏览器首次输入 token 不便 |
| **B. Basic Auth 回归**(2026-08-12 因单人使用删除,可回) | 浏览器原生弹窗、手机友好、密码持久化本地 | 密码明文落盘;历史代码可复用但测试全要补 auth |
| **C. URL token**(`?token=`) | 手机复制 URL 即用 | URL 进历史/日志,安全弱点;不单独推荐 |
| **D. Tailscale Serve 承载身份**(web 保持无鉴权绑 127.0.0.1,serve 代理到 tailnet) | 应用层零改动、身份交给 tailnet + ACL、与手机场景天然契合 | 要求用户用 Tailscale;serve 的 Windows 支持与配置需在实现时核实 |

**推荐:B 或 A**(默认开启;`--no-auth` 仅允许配合 127.0.0.1 且打印醒目警告),D 作为「懒人安全」变体写进文档。已知改造量:全部 handler 测试需带凭据;README 安全章节重写。

### 2. Tailscale 引用

现状:README 有 Tailscale 章节(已通用化)+ `scripts/deploy-tailscale.ps1`。缺口:
- 只覆盖「直接绑 Tailscale IP」一种模式;**补充 `tailscale serve` 模式文档**(与鉴权方案 D 联动:tailnet 内 HTTPS、ACL 身份隔离)
- 跨平台:macOS/Linux 的 tailnet 部署说明缺失(Windows 防火墙问题仅 Windows 有)
- 明确「为什么用 Tailscale」:身份层与 ACL 是安全模型的一部分,不是可选项

### 3. 中英文

现状:README/SPEC/tickets/wiki 全中文;代码注释中文为主;UI 文案中文(测试断言依赖「还没有消息。在下方输入开始对话」等精确子串)。
参考:crush 官方 README 是中英**段落级双语**。

**推荐(渐进)**:
- 对外门面:**README 英主中副或段落双语**(学官方)、SECURITY.md 英文
- 代码注释:随改动渐进英文化,不阻塞发布
- 内部文档(SPEC/tickets/wiki):保持中文,不承诺翻译(本质是 agent 协作文档)
- UI 文案:先声明「UI 目前仅中文」;i18n 列为 P2(动 UI 文案 = 测试断言全改,成本高)

---

## 二、研究补充的缺口

### 工程/代码

| # | 缺口 | 说明 | 优先级 |
|---|---|---|---|
| E1 | **module path 改造** | `module crush-web` → `github.com/<owner>/crush-web`,34 处 `crush-web/internal/...` import 同步改;否则 `go install` 不可用 | P0 |
| E2 | **go.mod 加 `toolchain go1.26.5`** | 外部用户 `go build` 自动拉正确工具链,顺带解决「系统 go 旧会 panic」的对外表述;本机 `GOTOOLCHAIN=local` 不受影响 | P0 |
| E3 | **CI(GitHub Actions)** | build/vet/test × windows/ubuntu/macos,go1.26.x;gitinfo 有 windows/other 平台分支,跨平台测试价值高 | P0 |
| E4 | 跨平台验证 | 目前仅 Windows 实测;README 快速开始已有 bash 版;浏览器支持范围未声明(Safari/Chrome,建议写「现代移动浏览器」) | P1 |
| E5 | 依赖与静态资产许可 | 仅 goldmark v1.8.5(MIT,无风险);htmx.min.js **BSD-0**(2024-01 起,无保留义务,可仅注明来源);字体 **OFL-1.1 缺许可文本**(IBM Plex Mono + Fraunces,再分发必须附 OFL,发布时从 Google Fonts 官方仓库取 OFL 文件入 `internal/static/fonts/`) | P0(E5 字体部分) |
| E6 | visual-shots.js 依赖全局 playwright | 开源用户跑不了;标注「开发用,非 CI 承诺」或后置 package.json 化 | P1 |

### 文档/仓库卫生

| # | 缺口 | 优先级 |
|---|---|---|
| D1 | **README 首屏截图**(桌面 + 手机,scripts/visual-shots.js 已能产图) | P0(门面) |
| D2 | SECURITY.md(漏洞报告渠道:GitHub security advisory / 邮箱) | P0 |
| D3 | CONTRIBUTING.md(构建/测试/PR 流程) | P1 |
| D4 | 隐私小节(无 DB、无遥测、localStorage 仅主题偏好) | P1 |
| D5 | 「not affiliated with Charm」声明(像素字 logo 自绘、命名描述性引用,README 注明非官方) | P0 |
| D6 | git 历史清理决策:历史 commit 含 STATUS/99 归档(防火墙命令/Tailscale IP/密码位置提示);工作树已净,历史仍可见;在意则发布前 filter-repo | P0(决策) |
| D7 | repo 设置:名 crush-web(发布时检查同名可用性)、topic(crush/web-ui/htmx/go)、默认分支 main、Release | P0/P1 |
| D8 | LICENSE 版权名待确认(现写 joeatgp) | P0(决策) |

### 安全/合规

| # | 缺口 | 优先级 |
|---|---|---|
| S1 | 加鉴权后的测试全量适配(见缺口 1 改造量) | P0 |
| S2 | crush server 零认证:文档持续强调「server 只绑 127.0.0.1」;README 注明对接 server 版本与契约(见 wiki 03),server-client 未正式化,契约漂移需跟进 | P0(声明) |

---

## 三、开源形态研究

| 形态 | 判断 |
|---|---|
| **独立 repo + MIT + GitHub Release + go install**(当前路径) | ✅ 首选:保留版权、无 CLA、纯 MIT(避开 crush 的 FSL-1.1-MIT 与 CLA 义务) |
| 独立 repo + **D#1706 引荐** | ✅ 发布后做:官方已挂起该请求「until we're ready to integrate」,引荐帖把可运行实现摆上桌面,主动权在己 |
| **PR 合入主仓** | ⏸ 暂缓:官方 roadmap 自留(see 07)、server-client 未正式化、无鉴权/跨平台/依赖 TCP 三硬伤、需签 CLA;等 D#3531 正式化后再议 |
| 并入本机 crush fork | ❌ 无意义(fork 不对外) |

- **版本策略**:semver 0.1.0 起;每次跟进 crush server 契约变更记录到 wiki 03
- **发布渠道**:GitHub Release(首版 Windows 二进制本机可产,linux/mac 靠 CI)+ `go install` 兜底;Homebrew/Docker 后置(P2)
- **`crush web` 命令**:本机自改 fork 产物,非官方功能;开源不影响官方形态判断

---

## 四、发布 checklist

### P0(发布前必做)
1. ✅ 鉴权实现(Basic Auth,默认开启,`--no-auth` 仅限回环)+ README 安全章节重写(2026-08-14,`internal/auth` 恢复;handler 测试直连包级 mux 零迁移)
2. ✅ module path → `github.com/eeljoe/crush-web`(34 处 import,2026-08-14)
3. ✅ go.mod 加 `toolchain go1.26.5`(2026-08-14)
4. ✅ GitHub Actions CI(三平台 build/vet/test,`.github/workflows/ci.yml`,2026-08-14;首次运行待 push 后验证)
5. ✅ SECURITY.md + fonts/ OFL 许可文本 + THIRD_PARTY_NOTICES(2026-08-14)
6. ✅ README 双语(英主中副单文件)+ 首屏截图(桌面裁侧栏防个人项目名外泄)+ not-affiliated + 浏览器与 server 版本声明(2026-08-14)
7. ⏳ 历史清理(用户已定:做 filter-repo,发布前执行)
8. ⏳ 创建远程仓库 + push + v0.1.0 tag

### P1(首版可后置)
- 三平台 Release 二进制自动化、CONTRIBUTING.md、topic/徽章、Tailscale Serve 文档、隐私小节、visual-shots.js 声明

### P2(远期)
- UI 文案 i18n(含测试断言迁移)、Homebrew tap、Docker 示例、crush 官方 README 生态列表(引荐成功后)

---

## 用户决策(2026-08-14 已定)

1. **LICENSE 版权名**:`joeatgp`(保持)
2. **GitHub owner**:`eeljoe`(gh 已登录账号;初答 joeatgp,发现 gh 登录的是 eeljoe 后改)→ module path `github.com/eeljoe/crush-web`(已改)
3. **鉴权**:Basic Auth(方案 B,已实现);`--no-auth` 仅限回环 + 警告
4. **历史清理**:做(git filter-repo,发布前一次性)
5. **UI 文案**:待定(用户未决);README 已加「UI 目前仅中文」事实声明,i18n 仍列 P2

---

## 关键文件

| 文件 | 职责 |
|---|---|
| `docs/wiki/07-upstream-ecosystem.md` | 上游生态、是否撞车、发布形态上游视角(本页的姊妹篇) |
| `docs/wiki/03-crushapi-contract.md` | crush server `/v1/*` 契约基线(版本兼容声明依据) |
| `README.md` | 对外门面(已通用化,待双语/截图) |
| `LICENSE` | MIT(已加,版权名待确认) |
| `main.go` | 绑定检查(安全边界,鉴权实现落点) |

## Must NOT Change

- 绑定检查(拒绝 0.0.0.0/`::`)在任何鉴权方案下**不得移除**——安全第一层
- `GOTOOLCHAIN=local` + 钉死工具链是本机开发约束,与对外发布方案(E2)并存,互不替代
- 上游事实(07 的 issue/discussion 编号、FSL/CLA 结论)修改前重新核验,禁止凭记忆
- 不写入任何密钥/账号信息;本页不含内部路径(STATUS/99 已转本地)
