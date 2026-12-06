# T13 连接状态与错误 UX

## 目标

全局连接状态:crush server 不可达/SSE 断开时,页面顶部横幅提示,恢复后自动消失;操作失败统一 toast 反馈。所有页面的体验兜底。

## 范围

- `internal/web/conn_ux.go`:
  - init() 注册 `GET /healthz/status`(HTMX 轮询用,返回横幅片段:ok → 空,error → 横幅;内部调 `api.Health(ctx)`——**T03 已实现,直接用**)
  - 横幅片段模板(`.conn-banner`,T05 已留样式)
- `internal/templates/partials/conn_banner.html`、`internal/templates/partials/toast.html`:
  - 横幅:「⚠️ 连接中断,正在重连…」;恢复自动消失(HTMX 轮询每 5s 替换横幅区)
  - toast:表单/操作失败统一提示容器(HTMX `hx-on` 或事件监听,implement 定,全局小脚本)
- base.html 接入(T05 文件,由本 ticket 追加横幅容器 + 轮询 JS——**唯一例外**:00-index 文件所有权表中 base.html 属 T05,本 ticket 仅追加横幅占位与轮询脚本,需在完成说明注明,禁止改动其他部分)

## 不做

- 离线缓存(PWA)、网络质量检测

## 前置依赖

T04(SSE 断线语义)、T05(base 布局)

## 涉及文件(独占)

- `internal/web/conn_ux.go`
- `internal/templates/partials/conn_banner.html`、`internal/templates/partials/toast.html`
- `internal/templates/base.html`(仅横幅容器 + 轮询脚本,见范围说明)

## 实现要点

- 轮询与 SSE 双保险:EventSource onerror 时立即显示横幅(JS),轮询兜底恢复检测
- toast:2 个以上失败信息堆叠,5s 自动消失

## 验收标准

1. 停止 crush server:30s 内页面顶部出现断线横幅;SSE 页面消息区显示重连提示
2. 重启 crush server:横幅自动消失,SSE 恢复(重连 + 全量刷新,T08 行为)
3. 任意表单操作失败(如审批 404):toast 显示错误信息
4. 横幅/toast 不影响页面滚动与操作

## 测试要求

- httptest:/healthz/status ok/error 两种片段;横幅模板渲染
- 纯函数:轮询状态 → 横幅文案映射
