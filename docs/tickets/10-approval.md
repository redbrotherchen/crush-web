# T10 审批(permission + question,无状态简化版)

## 目标

会话页审批卡片:agent 请求工具权限(`permission_request`)或批量提问(`question_batch_request`)时,手机端显示卡片并允许批准/拒绝/作答。**手机端核心价值场景**。

> ⚠️ 架构(钉死,比原方案简化):web 壳**不存任何审批状态**。审批数据完全来自浏览器已有的事件负载:T08 页面 JS 把事件内层 payload POST 到本 ticket 的渲染路由,服务端用 Go 模板渲染成卡片 HTML 返回;卡片表单**原样回传这些字段**给 grant/answer 路由。无缓存、无队列、无 GET 查询路由。

## 范围

- `internal/web/approval.go`,init() 注册四个路由:
  1. `POST /workspaces/{id}/sessions/{sid}/approval-card` — 渲染卡片片段:
     - 读表单字段 `payload`(JSON 字符串)
     - 含 `questions` 键 → 解析为 `crushapi.QuestionRequest` 渲染 question 卡片;否则解析为 `crushapi.PermissionRequest` 渲染 permission 卡片
     - 解析失败 → 400 错误片段(小卡片文案「审批数据异常,请在 TUI 处理」)
  2. `POST /workspaces/{id}/permissions/grant`:
     - 表单字段:`id`、`session_id`、`tool_call_id`、`tool_name`、`description`、`action`(permission 的 action,隐藏字段)、`path`、`params_json`(原始 JSON 字符串)、`grant`(`allow`/`deny`,由按钮 value 决定)
     - 组装 `crushapi.PermissionGrant{Permission: {...原样回传..., Params: json.RawMessage 转 any}, Action: grant}` 调 `api.GrantPermission`
     - 成功 → 返回片段「✅ 已批准」/「❌ 已拒绝」(替换整张卡片);失败 → 片段内错误提示
  3. `POST /workspaces/{id}/questions/answer`:
     - 表单字段:`batch_request_id` + 每题一组:`qid.<i>`(question id)、`qtype.<i>`(yes_no/single_choice/multi_choice/free_text)、`q.<i>`(值:choice id 可多个/文本/"yes"/"no")
     - 组装 `crushapi.QuestionAnswer`(`selected_ids`/`fill_in_text`/`yes` 按 qtype 映射)调 `api.AnswerQuestions`
     - 成功 → 片段「✅ 已提交答案」;失败 → 错误提示
  4. `POST /workspaces/{id}/questions/cancel`:
     - 表单字段 `batch_request_id` → `api.CancelQuestions` → 片段「已取消」
- `internal/templates/session/approval.html`(define 名钉死:`"approvalcard"`,渲染用 renderFragment):
  - **permission 卡片**(`.approval-card`):工具名(`tool_name`)+ description + path + params 摘要(**打码**,见下);按钮:「批准」(name=grant value=allow,.btn-primary)/「拒绝」(value=deny,.btn-danger);hx-post 到 grant 路由,hx-target 卡片自身,hx-swap outerHTML
  - **question 卡片**:`confirm_title`/`confirm_description` + 每题按 qtype 渲染控件:yes_no → 两个 radio(是/否);single_choice → radio 组(choices);multi_choice → checkbox 组;free_text → text input;底部「提交」+「取消」(hx-post cancel 路由)
  - 卡片醒目(`.approval-card` 边框高亮,样式 T05 已有),按钮 ≥44px
- 参数打码(纯函数 `maskParams(v any) string`,本文件内):
  - params JSON 序列化后,键名含 `key|token|secret|password`(不区分大小写)的值替换为 `***`
  - 输出截断到 500 字符

## 不做

- 多卡片队列(新事件覆盖旧卡片即可)、`permission_notification` 事件回写(卡片状态以 POST 响应为准)、permissions skip 全局设置

## 前置依赖

T03(GrantPermission/AnswerQuestions/CancelQuestions + 类型)、T05(renderFragment/样式)、T08(#approval-slot 与事件转发 JS——同波次,仅契约依赖,见 00-index §C)

## 涉及文件(独占)

- `internal/web/approval.go`、`internal/web/approval_test.go`
- `internal/templates/session/approval.html`

## crush API 依赖

- grant body `{permission: <完整 PermissionRequest>, action}` → `{resolved}`(false 非错误,视为成功,文案「已被其他客户端处理」)
- answer body `{batch_request_id, responses}` → `{resolved}`
- 事件内层 payload 字段名见 00-index §B(`tool_call_id`、`batch_request_id` 等,勿拼错)

## 实现要点

- 渲染路由的 payload 就是事件**内层** payload(T08 JS 已剥离外层信封),直接用 encoding/json 解析
- 表单隐藏字段逐个 name 对应,handler 显式读取,不要做通用反射
- 构建命令见 00-index §6

## 验收标准

1. 渲染路由:permission payload → 卡片含工具名/描述/路径,token/key 类参数显示 `***`;question payload → 四种题型控件正确
2. grant:approve → crushapi 收到 action=allow + permission 原样;deny → action=deny;响应片段文案正确(含 resolved=false 的「已被处理」)
3. answer:四种 qtype 的表单值正确映射到 QuestionAnswer 字段
4. 端到端冒烟(可选,真实 crush):TUI 触发 bash 权限 → 手机卡片 → 批准 → TUI 继续执行

## 测试要求

- 纯函数单测:maskParams(嵌套 map、大小写、截断)
- httptest:渲染路由两种卡片 + 解析失败;grant 路由 body 断言(mock crushapi 经 httptest server,覆盖 allow/deny/resolved=false/500);answer 路由四种 qtype 映射断言;cancel 路由
