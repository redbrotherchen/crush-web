package web

import (
	"net/http"
)

// runControlsData 是运行控制片段(run-controls)的渲染数据:Busy 显示
// 「运行中」徽标 + 「停止」按钮;Cancelling 显示禁用态的「停止中…」
// 按钮;Error 非空时显示错误提示 + 重试按钮(hx-post 同路由)。
type runControlsData struct {
	pageData
	SessionID  string
	Busy       bool
	Cancelling bool
	Error      string
}

// init 注册运行控制片段与取消运行路由(路由契约见 docs/tickets/00-index.md
// §C)。
func init() {
	mux.HandleFunc("GET /workspaces/{id}/sessions/{sid}/run-controls", handleRunControls)
	mux.HandleFunc("POST /workspaces/{id}/sessions/{sid}/cancel", handleCancelRun)
}

// handleRunControls 渲染运行控制片段:ListSessions 找到 sid 且 busy 时显示
// 「运行中」徽标 + 「停止」按钮;非 busy 或会话不存在(视为非 busy)渲染
// 空片段,不报错。列表请求失败同样按非 busy 处理,不让片段报错。
func handleRunControls(w http.ResponseWriter, r *http.Request) {
	data := runControlsData{
		pageData:  pageData{WorkspaceID: r.PathValue("id")},
		SessionID: r.PathValue("sid"),
	}

	sessions, err := api.ListSessions(r.Context(), data.WorkspaceID)
	if err == nil {
		for _, s := range sessions {
			if s.ID == data.SessionID && s.IsBusy {
				data.Busy = true
				break
			}
		}
	}
	renderFragment(w, []string{"session/cancel.html"}, "runcontrols", data)
}

// handleCancelRun 调 CancelSession 取消当前 run:成功渲染「停止中…」禁用
// 按钮片段(run_complete 事件触发 T08 的 JS 刷新本片段自动恢复);失败
// (404/500/不可达)渲染错误提示 + 重试按钮(hx-post 同路由)。片段一律返回
// 200,保证 HTMX 能完成 outerHTML swap。
func handleCancelRun(w http.ResponseWriter, r *http.Request) {
	data := runControlsData{
		pageData:  pageData{WorkspaceID: r.PathValue("id")},
		SessionID: r.PathValue("sid"),
	}

	if err := api.CancelSession(r.Context(), data.WorkspaceID, data.SessionID); err != nil {
		data.Error = err.Error()
	} else {
		data.Cancelling = true
	}
	renderFragment(w, []string{"session/cancel.html"}, "runcontrols", data)
}
