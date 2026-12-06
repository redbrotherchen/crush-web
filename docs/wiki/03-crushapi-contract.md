# 03 - crush server API 契约

**When to read**: 改 `internal/crushapi/`、新增对 crush server 的调用、或解析 server 返回结构（尤其 messages parts）时必读。本页全部为 2026-08-11 真实 server 冒烟核实，不是猜测。

---

## 端点表（`crushapi.Client` 方法 → server)

| 方法 | HTTP | 路径 |
|---|---|---|
| Health | GET | `/v1/health` |
| ListWorkspaces | GET | `/v1/workspaces` |
| CreateSession | POST | `/v1/workspaces/{ws}/sessions` |
| ListSessions | GET | `/v1/workspaces/{ws}/sessions` |
| GetSessionMessages | GET | `/v1/workspaces/{ws}/sessions/{sid}/messages` |
| SendMessage | POST | `/v1/workspaces/{ws}/agent`(期望 202) |
| CancelSession | POST | `/v1/workspaces/{ws}/agent/sessions/{sid}/cancel` |
| GrantPermission | POST | `/v1/workspaces/{ws}/permissions/grant`(200,返回 bool) |
| AnswerQuestions | POST | `/v1/workspaces/{ws}/questions/answer` |
| CancelQuestions | POST | `/v1/workspaces/{ws}/questions/cancel` |
| ListFileTrackerFiles | GET | `/v1/workspaces/{ws}/sessions/{sid}/filetracker/files` |
| (events.Subscribe) | GET | `/v1/workspaces/{ws}/events?client_id={uuid}`(SSE 长连） |
| GetPermissionsSkip / SetPermissionsSkip | GET/POST | `/v1/workspaces/{ws}/permissions/skip`(body `{"skip":bool}`,立即生效) |
| GetAgentInfo | GET | `/v1/workspaces/{ws}/agent`(含 `model.context_window` 与 `model_cfg`) |
| GetProviders | GET | `/v1/workspaces/{ws}/providers`(`[]catwalk.Provider`) |
| SetModel | POST | `/v1/workspaces/{ws}/config/model`(body `{"scope":1,"model_type":"large\|small","model":{"model","provider"}}`;⚠️ scope 是 **int**(0=global,1=workspace),不是字符串——上游 #2395 重构后 drift,2026-08-14 修复) |
| GetDefaultSmallModel | GET | `/v1/workspaces/{ws}/agent/default-small-model?provider_id={id}` |
| GetSession / UpdateSession / DeleteSession | GET/PUT/DELETE | `/v1/workspaces/{ws}/sessions/{sid}`(**PUT body = 完整 proto.Session**,重命名先 GET 全量改 title 回传) |

> ⚠️ **没有待审批查询接口**:pending permission/question 只能靠 SSE 事件累积(crush-web 的 `internal/notify` 中枢做这件事,见 05)。

## ⚠️ MessagePart 是判别信封（冒烟发现的坑,SPEC §10 #11)

`GET .../messages` 的每个 part **不是扁平结构**,而是：

```json
{"type": "text", "data": { ... }}
```

`type ∈ text / reasoning / tool_call / tool_result / shell_command / finish / image_url / binary`,`data` 形状随 type 而变。Go 侧：

```go
type MessagePart struct { Type string; Data json.RawMessage }  // types.go:47
```

解析入口：`web.toBlock`(session_page.go:127)按 `Type` 解 `Data`;`web.partKind`(markdown.go:32)做类型→渲染类别映射。**新增 part 类型必须同时改这两处 + 对应测试。**

## proto.Error 形状（#12)

server 错误体是 `{"message": "..."}`(**不是** `{"error": ...}`)。对应 `crushapi.Error`(types.go:123),`statusError`(client.go:186) 统一包装。

## Workspace 是 claim 制(#13，部署/冒烟必知)

- workspace 创建后需 SSE attach(`/events?client_id=`）保持；无 attach 超过 grace 期即被回收，之后 API 返回 404 workspace not found。
- crush server 无任何客户端时会 idle 自动退出。
- 含义：E2E 冒烟脚本必须保持事件流不断；手机端长时间不看页面后 workspace 可能消失，属预期。

### Workspace 生命周期(2026-08-11 源码核实 + 实战验证)

**最重要的推论:`GET /v1/workspaces` 只返回"运行中"的 workspace(内存 map)——本机历史项目不会被自动列出,这是 crush-web 首页空白的根因。** 历史项目要先激活才可见。

完整生命周期(crush 主仓库 `internal/backend/backend.go` 核实):

1. **创建**:`POST /v1/workspaces` body `{"path": "<项目路径>", "client_id": "<UUID>"}`(data_dir 可省略,默认解析为 `<项目>/.crush`,与本地 TUI 同一数据目录,**历史会话直接可读,无需迁移**)。
2. **Grace 窗口**:创建后 30s 内(`DefaultCreateGrace`)必须开 SSE 流,否则 workspace 被 teardown。
3. **保持**:`GET /v1/workspaces/{id}/events?client_id=<同UUID>`(SSE 长连)把 creation hold 转成 stream claim;流不断 workspace 常驻。
4. **回收**:最后一条 SSE 流断开 → 立即 teardown(无 30s 宽限);同 path 重复 POST 复用既有 workspace(first-wins,幂等)。

**预热方案(已内建,2026-08-13)**:crush-web 启动时 `internal/prewarm` 包读全局 `%LOCALAPPDATA%\crush\projects.json`(本机跑过 crush 的项目清单),逐个 POST 激活并各保持一条 SSE 流;断线 5s 自动重连(固定 client_id 幂等,与旧 python 脚本同 ID)。原 `scripts/prewarm_workspaces.py` 已删除。server 重启后 crush-web 会自动恢复全部历史工作区,无需手动操作。

## 关键文件

| 文件 | 职责 |
|---|---|
| `internal/crushapi/client.go` | 全部端点封装；`do`/`statusError`/`wrapConnError` |
| `internal/crushapi/types.go` | 12 个契约类型 |
| `internal/web/session_page.go` | parts 信封消费端 `toBlock` |
| `internal/web/markdown.go` | `partKind` 映射 |

## Must NOT Change

- MessagePart 信封结构与 type 枚举的消费逻辑（与 crush server 对表，改一侧必须改另一侧）。
- `proto.Error{"message"}` 解析路径。
