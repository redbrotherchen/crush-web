# T17 会话页打磨(git chip + 新消息浮标 + 待审批卡片落地)

## 目标

1. 会话页头部右上角显示 git 状态 chip:`⎇ 分支` + `⌂ worktree根`(根 ≠ 工作区路径时),手机移动条显示紧凑 chip(SPEC §11 D10)。
2. 消息区刷新后用户不在底部时显示「↓ 新消息」浮标,点击滚底(SPEC §11 D15)。
3. 打开会话页时,把 notify 中枢里该会话的待处理卡片**服务端渲染**出来(不用等 SSE 重发)(SPEC §11 D12)。

## 范围

### 1. git 查询包(`internal/gitinfo/gitinfo.go` + `gitinfo_test.go`,新包)

```go
// Info 是单个仓库的 git 状态。
type Info struct {
    Branch       string // 当前分支名(空 = 非 git 仓库/失败)
    WorktreeRoot string // 仓库根绝对路径
}

// Get 在 dir 下执行 git,3s 超时,失败返回零值 Info(不返回错误,静默)。
func Get(ctx context.Context, dir string) Info
```

- 实现:`exec.CommandContext("git", "-C", dir, "rev-parse", "--abbrev-ref", "HEAD", "--show-toplevel")`,解析两行输出(HEAD 可能是空行/错误,容忍);git 不在 PATH 或退出码非 0 → 零值。
- 测试:httptest 风格难测 exec——改用注入式:包内 `var runGit = func(...)`(测试替换为返回固定输出的假函数),覆盖:正常两行、非 git 仓库(失败)、超时/异常。
- 不做:不查 dirty、不查 remote。

### 2. git chip 片段(`internal/web/git.go` + `git_test.go`,新,init 自注册)

- `GET /workspaces/{id}/git-status`:从 `api.ListWorkspaces` 找该 workspace 的 `Path`(已有字段),调 `gitinfo.Get` → 渲染 `define "gitstatus"` 片段(定义写在 `internal/templates/session/messages.html` 末尾,你拥有该文件):
  - 有分支:`<span class="git-chip" title="完整仓库根">⎇ {{.Branch}}</span>`,根 ≠ Path 时追加 `⌂ {{短根路径}}`(用 `filepath.Base` 不行——显示完整根或首尾缩略,tooltip 完整;简单做法:根不等于工作区路径时显示 `⌂ {{根}}`,CSS ellipsis 限宽)
  - 非 git:返回空片段(整体不显示)
- 数据获取失败(workspace 找不到/API 失败):空片段,静默。

### 3. 会话页模板改造(`internal/templates/session/messages.html`)

- `.session-head` 右侧 actions 前插入:`<div id="git-status" hx-get="/workspaces/{{.WorkspaceID}}/git-status" hx-trigger="load, every 15s" hx-swap="innerHTML"></div>`;再加一个可见性恢复刷新的小脚本(`document.addEventListener("visibilitychange", ...)` 可见时 `htmx.trigger("#git-status", "refresh")`)。
- **手机 chip**:base.html 的 mobilebar 不属于你——因此手机上紧凑 chip 的实现 = git-status div 用 CSS 在窄屏下改样式(位置仍在该 div,由媒体查询把它显示为移动条旁的浮动 chip 或保持在头部条),样式写在 messages.html `<style>` 块。**不修改 base.html。**(桌面 `.session-head` 右端 = 桌面位置;移动端同一 div 绝对定位到 mobilebar 右侧。)
- **新消息浮标**:在 `#messages` 外、消息区容器内加 `<button id="jump-latest" class="new-msg-float" hidden>↓ 新消息</button>`;现有 htmx:afterSwap 脚本改造:
  - 刷新后若距底 >80px → 显示浮标;≤80px → 隐藏并滚底(保留现有滚底逻辑)
  - 点击浮标 → 滚到底 + 隐藏
  - 注意脚本在 messages.html 的 `<script>` 里(每次片段替换后 htmx 会执行被替换内容里的 script——浮标按钮在 #messages 外层不受替换影响,脚本重复执行要幂等:addEventListener 前检查是否已绑定,或把按钮放在 fragment 外的 content define 静态区)。
- **待审批卡片落地**:`handleSessionPage` 的 data 增加 `PendingCards []approvalCardData`;渲染时在 `#approval-slot` 里预填卡片并 `hidden` 去掉:
  - 数据来源:`notify.PendingCards(wsID, sid)`(契约 §D2)→ `Kind` + `Payload`;permission 的 payload 解码为 `crushapi.PermissionRequest`,question 解码为 `crushapi.QuestionRequest`。
  - 卡片渲染**复用** `session/approval.html` 的 define `"approvalcard"`:renderPage 的模板文件列表加 `"session/approval.html"`;卡片数据构造**复用 approval.go 的同包函数/结构**(读 `internal/web/approval.go` 源码,找到卡片 data 结构与 ParamsMasked/ParamsJSON 的构造逻辑,直接调用;不要复制粘贴实现)。
  - 防重:SSE 新事件渲染的卡片由 approval.go 现有流程处理;落地卡片来自中枢,中枢在 Ingest 到新事件时会新增——若同一请求既落地又由 SSE 渲染会重复。规避:落地渲染仅发生在**页面加载时**(handleSessionPage 一次),SSE 事件到达后 approval.go 仍会渲染 → 可能重复一张。解决:SSE handler(`handleApprovalEvent`)渲染前查 `notify` 里是否已有同 ID?**最简方案**:approval.go 的卡片表单提交后用 grant/answer 解决,重复卡片只是视觉重复,第二张提交返回 resolved=false 无害;但体验丑。**采用**:`handleApprovalEvent` 的 JS 在 POST approval-card 前,检查 slot 内是否已有同 `data-pid` 卡片(落地卡片输出时带 `data-pid="{{.Permission.ID}}"` / question 用 batch id),有则跳过。为此落地卡片需要 `data-pid` 属性——approval.html 的卡片根元素加 `data-pid` 是 **T10 的文件(approval.html)**——**禁止修改**。替代:落地卡片外层包一个你拥有的 wrapper:`<div class="pending-wrap" data-pid="...">{{template "approvalcard" ...}}</div>`,JS 检查 `#approval-slot .pending-wrap[data-pid]` 与 approval 现有卡片……approval.go 渲染的卡片没有 data-pid,无法精确比对;退一步:**允许视觉重复但保证可处理**(两张同 id 卡片,提交任一 resolved;另一张在事件流通知后不消失是已知瑕疵)。在完成说明里记录此取舍。若你发现 approval.go 的卡片结构能干净地加区分,再在说明里建议。
- `handleSessionPage`/`loadSessionPage` 同步改:`PendingCards` 字段 + notify 调用(notify 返回空时页面与现状无异)。

## 不做

- 不改 base.html、approval.html、style.css;不改 crushapi。
- 不做 git dirty/远程信息;不做浮标的未读计数。

## 前置依赖

- 契约:`internal/notify`(T16,同波次,按 §D2 签名写,先自行 `go build` 时若 notify 包缺失等 20s 重试——notify 是 T16 的新包,U1 内并行,可能你编译时还不存在。**缓解**:先在本地建一个最小 notify 包桩?禁止——包是 T16 的。你只需保证自己的文件引用 §D2 签名,最终合并后一起编译。)
- `internal/web/approval.go`(只读参考:卡片数据结构与掩码逻辑)。

## 涉及文件(独占)

- `internal/gitinfo/gitinfo.go`(新)、`internal/gitinfo/gitinfo_test.go`(新)
- `internal/web/git.go`(新)、`internal/web/git_test.go`(新)
- `internal/web/session_page.go`、`internal/web/session_page_test.go`
- `internal/templates/session/messages.html`

## 实现要点

- `gitinfo.Get` 的 3s 超时用 `context.WithTimeout` + `exec.CommandContext`。
- git chip 片段模板 define 名:`"gitstatus"`,renderFragment 渲染。
- 测试 stub `web.api`(包级变量,既有模式)返回固定 workspace 列表 + `gitinfo` 包注入 runGit。
- 构建命令:00-index §6。不运行 git。

## 验收标准

1. 会话页头部右侧出现 `⎇ main`;在子目录 workspace(如仓库 `c/tmp` 子目录)下显示 `⎇ 分支 ⌂ 仓库根`;非 git 目录无 chip
2. 消息刷新时在底部 → 自动滚底;不在底部 → 浮标出现,点击滚底消失
3. 打开有 pending 卡片的会话 → 卡片直接显示且可批准/拒绝(与既有卡片同构);无 pending 时 slot 隐藏
4. `go test ./...` 全绿

## 测试要求

- gitinfo:注入 runGit 覆盖正常/失败/超时三态
- git.go:片段渲染(有分支、带 worktree、非 git 空片段、workspace 404)
- session_page:data 含 PendingCards(notify 有/无两态)、模板渲染包含落地卡片
- messages.html 断言:git-status div 的 hx 属性、jump-latest 按钮存在
