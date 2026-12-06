# T15 composer 设置区(权限开关 + 大小模型选择器 + context 圆环)

## 目标

composer 增加一行设置区:左下角 = 权限模式切换(询问/自主),右下角 = 大模型选择器 + 小模型(task)选择器 + context 用量圆环(Kimi Code web 风格)。决策依据:SPEC §11 D7/D8/D9。

## 范围

### 1. crushapi 新方法(`internal/crushapi/client.go` + `types.go`,签名即契约 §D1)

- `GetPermissionsSkip(ctx, wsID) (bool, error)` — GET `/v1/workspaces/{id}/permissions/skip`
- `SetPermissionsSkip(ctx, wsID, skip bool) error` — POST 同上,body `{"skip": bool}`,期望 200
- `GetAgentInfo(ctx, wsID) (AgentInfo, error)` — GET `/v1/workspaces/{id}/agent`
- `GetProviders(ctx, wsID) ([]ProviderInfo, error)` — GET `/v1/workspaces/{id}/providers`
- `SetModel(ctx, wsID, modelType, scope string, model SelectedModelInfo) error` — POST `/v1/workspaces/{id}/config/model`,body `{"scope": scope, "model_type": modelType, "model": model}`,期望 200
- `GetDefaultSmallModel(ctx, wsID, providerID string) (SelectedModelInfo, error)` — GET `/v1/workspaces/{id}/agent/default-small-model?provider_id=<url转义>`
- `GetSession(ctx, wsID, sid) (Session, error)` — GET `/v1/workspaces/{id}/sessions/{sid}`(T19 依赖)
- `UpdateSession(ctx, wsID, sess Session) (Session, error)` — PUT `/v1/workspaces/{id}/sessions/{sid}`(T19 依赖)
- `DeleteSession(ctx, wsID, sid string) error` — DELETE `/v1/workspaces/{id}/sessions/{sid}`(T19 依赖)

types.go 新增(JSON 字段如实映射,见 00-index §D1):`AgentInfo`、`AgentModel`、`ProviderInfo`、`SelectedModelInfo`。`Session` 类型已存在,直接复用。

### 2. composer 片段改造(`internal/templates/session/composer.html`)

- 现有 textarea + composer-bar 保留;上方(或 bar 内)新增一行 `.composer-settings`:
  - **左**:权限模式切换——两态按钮/下拉:`🛡 询问模式` / `⚡ 自主模式`;当前态从 `GetPermissionsSkip` 读;切换 POST `/workspaces/{id}/permission-mode`(表单 `skip=1/0`),成功后按钮态更新、tooltip 提示"已切换,即时生效";失败 → toast(全局已有 showToast)
  - **右**(自左向右):context 圆环 + 小模型选择器 + 大模型选择器
- 两个模型选择器均为 `<select>`;大模型选项 = `GetProviders` 全部 models(按 provider 分 `<optgroup>`,标签 `provider名/model名`,value 编码 `provider|model`);小模型同源。
- 当前大模型值:`GetAgentInfo().ModelCfg`(model+provider);当前小模型值:localStorage `crush-small-model`(每 workspace 分开记,key 带 wsID)兜底 `GetDefaultSmallModel(大模型 provider)`。
- 切换模型:POST `/workspaces/{id}/model`(表单 `model_type`、`provider`、`model`),成功后把小模型 localStorage 记下(仅 small),select 保持新值,toast "已切换,下轮生效"(server 语义:新模型对后续 run 生效,当前运行不打断)。
- **context 圆环**:模型选择器左侧,一个小 `<canvas>` 或 SVG 圆环(Kimi Code web 风格:灰底整环 + 彩色 arc 表示已用比例;buffer 段用虚线/更淡颜色标注,arc 进入 buffer 段变红)。
  - 口径:`(session.PromptTokens+CompletionTokens) / model.ContextWindow`;session token 数 = composer GET 时 `api.ListSessions` 里当前会话的字段(已有);`model.ContextWindow` = `GetAgentInfo().Model.ContextWindow`。
  - buffer 段:`cw > 200000` → 20000,否则 `0.2*cw`;圆环分母 = cw(整环 = 真上限),buffer 段画在末尾(不同样式),arc 越过 buffer 起点变红。
  - tooltip(`title` 属性或自定义):`已用 X / 上限 Y · compact 阈值 Z · 累计口径`。
  - 数据刷新:composer GET 时算一次;`run_complete` 后由会话页现有 scheduleRefresh 触发消息区刷新——圆环数据随 composer 片段重载刷新(如需即时,给 composer 加 `hx-trigger="load"` 已有,外加 `every 30s` 轮询即可,注意 outerHTML 替换后重挂载)。
  - 缺陷按决策接受:compact 后累计不清零,圆环会钉在满位(tooltip 注明「累计口径」即可,不做基线重置)。
- 样式:写在 composer.html 内 `<style>` 块,只用 themes.css 变量;不碰 style.css。

### 3. 新路由(`internal/web/composer_settings.go`,init() 自注册)

- `POST /workspaces/{id}/permission-mode`:解析 `skip`,调 `api.SetPermissionsSkip`,成功 200 + 返回按钮片段(或 204 + htmx 重载 composer 片段);失败 toast/错误。
- `POST /workspaces/{id}/model`:解析 `model_type`(large|small)、`provider`、`model`,调 `api.SetModel(ctx, wsID, modelType, "workspace", SelectedModelInfo{...})`,成功 200,失败错误提示。
- 复用 `internal/web/composer.go` 的 `composerData`(可扩展字段:Providers、Agent、Skip、SmallModel 等),`handleComposerGet` 加载这些数据(GET 全部改为"尽力而为":任一失败不 500,对应控件降级隐藏/禁用,例如 providers 失败 → 选择器只显示当前值)。

## 不做

- 不扩展 server;不改 permission 三态;不做 reasoning effort 等高级模型参数;不改 style.css。

## 前置依赖

无(契约依赖:签名按 §D1;T19 后续用 GetSession/UpdateSession/DeleteSession,你的实现需存在且可编译)。

## 涉及文件(独占)

- `internal/crushapi/client.go`、`internal/crushapi/types.go`、`internal/crushapi/client_test.go`
- `internal/web/composer.go`、`internal/web/composer_test.go`
- `internal/web/composer_settings.go`(新)、`internal/web/composer_settings_test.go`(新)
- `internal/templates/session/composer.html`

## 实现要点

- 表单用 htmx:hx-post 到 composer_settings 路由,hx-target 指定按钮/提示区;模型选择器 onchange 直接 fetch POST(纯 JS,不用整表单)后 toast。
- localStorage key 命名:`crush-small-model-<wsID>`。
- `handleComposerGet` 保持「任何子数据失败不 500」的既有风格。
- 测试:crushapi 新方法各写 httptest(路径/方法/body/响应解析,参照 client_test.go 既有模式);composer GET 片段断言(含 settings 行、两选择器、圆环标记);POST 权限/模型路由断言(表单解析、client 调用、错误态)。
- 构建命令:00-index §6(go1.26.5 + GOTOOLCHAIN=local)。不运行 git。

## 验收标准

1. composer 片段渲染设置区:左下权限两态切换(当前态正确显示),右下圆环 + 小模型 + 大模型选择器
2. 切换权限模式 → server 端 skip 翻转(GET 复核),按钮态更新
3. 切换模型 → POST config/model(scope=workspace)发出且 select 保持新值;小模型选择记入 localStorage
4. 圆环:用量 arc + buffer 段标注,数据 = 累计 token ÷ context_window;`go test ./...` 全绿

## 测试要求

- crushapi:9 个新方法各 ≥1 用例(httptest 断言路径/方法/body/解码)
- composer_settings:permission-mode/model 路由各覆盖成功/参数错/上游错
- composer GET:settings 行存在、providers 失败降级不 500
