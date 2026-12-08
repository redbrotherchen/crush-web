package web

import (
	"encoding/json"
	"net/http"

	"github.com/redbrotherchen/crush-web/internal/notify"
)

// init 注册待审批摘要路由(路由契约见 docs/tickets/00-index.md §D3):
// 侧边栏红点轮询每 5s 拉一次,数据源是 notify 全局中枢。
func init() {
	mux.HandleFunc("GET /pending-requests", handlePendingRequests)
}

// pendingResponse 是 /pending-requests 的响应形状:
// {"workspaces": {"<wsID>": {"count": n, "session_id": "<sid>"}}, "total": m}。
type pendingResponse struct {
	Workspaces map[string]notify.PendingInfo `json:"workspaces"`
	Total      int                           `json:"total"`
}

// handlePendingRequests 返回全部 workspace 的待审批摘要(JSON 200)。
// 不依赖 crush server,纯内存查询。
func handlePendingRequests(w http.ResponseWriter, r *http.Request) {
	summary := notify.PendingSummary()
	resp := pendingResponse{Workspaces: summary}
	for _, info := range summary {
		resp.Total += info.Count
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
