package web

import (
	"log"
	"net/http"
	"net/url"
	"strings"
)

// sessMenuData 是会话管理菜单片段(define "sessmenu")的渲染数据:Title
// 预填重命名输入框,Error 显示操作失败文案,RenameMode/DeleteMode 在失败
// 重渲染时保持对应子菜单展开(保留输入/确认态)。
type sessMenuData struct {
	WorkspaceID string
	SessionID   string
	Title       string
	Error       string
	RenameMode  bool
	DeleteMode  bool
}

// sessMenuTemplate 是会话管理菜单片段的模板文件路径(相对 templates 根)。
const sessMenuTemplate = "partials/sess_menu.html"

// init 注册会话管理菜单路由:菜单片段、重命名、删除(路由契约见
// docs/tickets/00-index.md §D3)。
func init() {
	mux.HandleFunc("GET /workspaces/{id}/sessions/{sid}/manage-menu", handleSessionManageMenu)
	mux.HandleFunc("POST /workspaces/{id}/sessions/{sid}/rename", handleSessionRename)
	mux.HandleFunc("POST /workspaces/{id}/sessions/{sid}/delete", handleSessionDelete)
}

// handleSessionManageMenu 渲染会话管理菜单片段:重命名输入框预填当前
// 标题(GetSession 失败时回落 sid,菜单动作仍可用,页面不 500)。
func handleSessionManageMenu(w http.ResponseWriter, r *http.Request) {
	wsID, sid := r.PathValue("id"), r.PathValue("sid")
	title := sid
	if sess, err := api.GetSession(r.Context(), wsID, sid); err == nil && sess.Title != "" {
		title = sess.Title
	}
	renderFragment(w, []string{sessMenuTemplate}, "sessmenu", sessMenuData{
		WorkspaceID: wsID, SessionID: sid, Title: title,
	})
}

// handleSessionRename 处理重命名:title trim 后非空;先 GetSession 拿全量
// Session,只改 Title 后 UpdateSession 回传(PUT 契约 = 完整 proto.Session)。
// 成功返回 HX-Refresh header 让 htmx 全页刷新(侧边栏标题随之更新);失败
// 渲染菜单片段内错误,重命名输入展开并保留输入。
func handleSessionRename(w http.ResponseWriter, r *http.Request) {
	wsID, sid := r.PathValue("id"), r.PathValue("sid")
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		http.Error(w, "标题不能为空。", http.StatusBadRequest)
		return
	}
	data := sessMenuData{WorkspaceID: wsID, SessionID: sid, Title: title, RenameMode: true}
	sess, err := api.GetSession(r.Context(), wsID, sid)
	if err != nil {
		log.Printf("GetSession: %v", err)
		data.Error = "重命名失败:" + err.Error()
		renderFragment(w, []string{sessMenuTemplate}, "sessmenu", data)
		return
	}
	sess.Title = title
	if _, err := api.UpdateSession(r.Context(), wsID, sess); err != nil {
		log.Printf("UpdateSession: %v", err)
		data.Error = "重命名失败:" + err.Error()
		renderFragment(w, []string{sessMenuTemplate}, "sessmenu", data)
		return
	}
	w.Header().Set("HX-Refresh", "true")
}

// handleSessionDelete 处理删除:成功且当前正在浏览该会话时跳回会话列表
// (htmx 会透明跟随 302 但地址栏不变,故对 htmx 请求用 HX-Redirect 头让
// 前端整页跳转,非 htmx 请求回退 302);其余成功返回 HX-Refresh header
// 全页刷新;失败渲染菜单片段内错误,删除确认保持展开。
func handleSessionDelete(w http.ResponseWriter, r *http.Request) {
	wsID, sid := r.PathValue("id"), r.PathValue("sid")
	if err := api.DeleteSession(r.Context(), wsID, sid); err != nil {
		log.Printf("DeleteSession: %v", err)
		renderFragment(w, []string{sessMenuTemplate}, "sessmenu", sessMenuData{
			WorkspaceID: wsID, SessionID: sid,
			Error:      "删除失败:" + err.Error(),
			DeleteMode: true,
		})
		return
	}
	if hxCurrentOnSession(r.Header.Get("HX-Current-URL"), wsID, sid) {
		if r.Header.Get("HX-Request") != "" {
			w.Header().Set("HX-Redirect", "/workspaces/"+wsID+"/sessions")
			return
		}
		http.Redirect(w, r, "/workspaces/"+wsID+"/sessions", http.StatusFound)
		return
	}
	w.Header().Set("HX-Refresh", "true")
}

// hxCurrentOnSession 判断 htmx 请求的当前页面(HX-Current-URL)是否落在
// 该会话的页面路径(/workspaces/{id}/sessions/{sid} 及其子路径,如文件
// 页)。删除正在浏览的会话后这些页面都会失效,需 302 离开。
func hxCurrentOnSession(raw, wsID, sid string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	return len(segs) >= 4 && segs[0] == "workspaces" && segs[1] == wsID &&
		segs[2] == "sessions" && segs[3] == sid
}
