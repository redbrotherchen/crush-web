package web

import (
	"log"
	"net/http"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// init 注册最近会话跳转路由:GET /recent → 302 到全 workspace 中
// updated_at 最新的一条会话(T18,brand 链接目标)。
func init() {
	mux.HandleFunc("GET /recent", handleRecent)
}

// handleRecent 遍历全部 workspace 的会话列表,取全局 UpdatedAt 最大的一
// 条会话并 302 到其会话页。没有会话、ListWorkspaces 失败或所有
// ListSessions 都失败时 302 到首页;单个 workspace 的会话列表失败只跳
// 过该 workspace(尽力而为),不整体放弃。
func handleRecent(w http.ResponseWriter, r *http.Request) {
	workspaces, err := api.ListWorkspaces(r.Context())
	if err != nil {
		log.Printf("ListWorkspaces: %v", err)
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}

	var best *crushapi.Session
	var bestWsID string
	for _, ws := range workspaces {
		sessions, err := api.ListSessions(r.Context(), ws.ID)
		if err != nil {
			log.Printf("ListSessions(%s): %v", ws.ID, err)
			continue
		}
		for i := range sessions {
			s := &sessions[i]
			if best == nil || s.UpdatedAt > best.UpdatedAt {
				best = s
				bestWsID = ws.ID
			}
		}
	}

	if best == nil {
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	http.Redirect(w, r, "/workspaces/"+bestWsID+"/sessions/"+best.ID, http.StatusFound)
}
