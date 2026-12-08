# PR 文案：适配新版 crush（Provider 设置页 / 工作区增删 / 侧栏轮询优化）

> 说明：上游 `eeljoe/crush-web` 已于 2026 年从 GitHub 删除（API 返回 404，作者名下无同名迁移仓库），
> 本 PR 无法提交。文案按"上游仍在"的情形写好，供上游恢复或改投他处时直接使用。
> 本分支基于上游 v0.1.0；因上游仓库已删除，本分支 module path 为 `github.com/redbrotherchen/crush-web`，从 v0.2.0 起独立发布。

---

## PR 标题

适配新版 crush：新增 Provider/模型设置页、运行期工作区增删与侧栏轮询优化

## PR 正文

### 背景

crush-web 是 crush server 的轻量第三方 Web 客户端（单 Go 二进制，`html/template` + HTMX + SSE，
无前端构建链）。crush 本体升级后，`/v1` 暴露了更多配置端点，但原版 Web 客户端仍只覆盖页面
最初用到的那几个，用户想在浏览器里改 provider/模型还是得回到 TUI。本 PR 在保持"单二进制、
无前端构建"前提下补齐这块，并顺手修掉侧栏轮询的几个体验问题。

### 改动内容

**1. Provider / 模型设置页（新增 `/settings`）**

- 可视化配置每个 provider 的显示名、type、Base URL、API Key、模型 ID 列表（每行一个）。
- 写入走两个专用端点，而不是笼统的 `config/set`：
  - `config/set`（JSONPath）—— 通用字段；provider ID 用 `^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$` 约束，防 JSONPath 注入。
  - `config/provider-key` —— API Key 专用端点，因为 server 侧对 key 有规范化处理（`$ENV` 模板 / oauth 凭证）；留空表示不修改。
  - 写完调 `POST /v1/workspaces/{wsID}/agent/update`，让 coordinator 立即重建模型实例，不必等下一轮 run。
- scope 固定为全局（0），与 TUI 看到的配置一致。

**2. 运行期工作区增删**

- `prewarm.Manager` 支持运行中 `Add` / `Remove` 单个项目，替代原先只能启动时从 `projects.json` 加载一次。
- 增删同时同步写入 crush 自己的 `projects.json`（临时文件 + rename 原子写、保留未知字段），TUI 与 Web 看到同一份工作区列表。
- `Remove` 释放本进程的 claim（调 `DELETE /v1/workspaces`），不删磁盘会话数据；worker 不存在时按路径在 server 当前列表里补查一次再释放。
- 侧栏表单带出工作区路径：失效工作区被 server 回收后不在 `GET /v1/workspaces` 里，按 id 反查会落空误报 404；后端优先用表单里的 path，为空才回退反查。

**3. 侧栏轮询优化**

- 轮询间隔 10s → 30s，降低请求密度。
- 只对展开（open）的工作区拉 `ListSessions`，未展开的只渲染工作区行，避免请求随工作区数量线性放大。
- 展开态通过 `open` 参数回传服务端预渲染；用户正在输入、开着菜单或对话框时跳过本次替换；刷新间保持滚动位置、过滤词与主题选择。
- 所有交互改为 document 级事件委托 + window 守卫，侧栏被整体替换后不会重复绑定。

### 测试

- `go vet ./...` 通过。
- `go build` 通过（离线 `GOPROXY=off` + 本地 modcache）。
- 无新增第三方依赖（沿用上游的 html/template + HTMX + SSE 技术栈）。

### 兼容性

- 只调用 crush server 已有的 `/v1/*` 端点，不改 crush 本体、不含 crush 源码。
- module path、启动参数与认证方式均保持向上兼容；配置有误时只影响 provider 下拉，不会导致页面 500。
