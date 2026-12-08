package web

import (
	"log"
	"net/http"
	"net/url"
	"strings"
)

// init 注册侧栏片段与工作区增删路由。
//
// 侧栏是"保活式"的:crush server 里只有被 claim 的项目才存在,crush-web
// 通过 prewarm 对 projects.json 里的项目保持 SSE attach。所以"添加/
// 移除工作区"在 web 侧等于"往 projects.json 增删一条 + 启停保活",
// 而不是调用一个不存在的删除接口(server 的 DELETE /v1/workspaces
// 只是 releaseHold,不删数据)。
func init() {
	mux.HandleFunc("GET /sidebar", handleSidebarRefresh)
	mux.HandleFunc("POST /workspaces/create", handleWorkspaceCreate)
	mux.HandleFunc("POST /workspaces/{id}/remove", handleWorkspaceRemove)
}

// handleSidebarRefresh 渲染整个侧栏内容供 htmx 轮询替换。
//
// 展开状态由客户端在 htmx:configRequest 里以 open 参数回传(逗号分隔的
// workspace id),服务端按它为每个展开项挂会话列表 —— 这样刷新后手风琴
// 的展开状态不会丢,也不需要客户端再补一次懒加载请求。
func handleSidebarRefresh(w http.ResponseWriter, r *http.Request) {
	wsID, sid := currentLocation(r)
	openIDs := splitCSV(r.URL.Query().Get("open"))

	items, errStr := loadSidebarOpen(r.Context(), wsID, openIDs)
	data := pageData{
		WorkspaceID:     wsID,
		ActiveSessionID: sid,
		Sidebar:         items,
		SidebarError:    errStr,
	}
	renderFragment(w, []string{"partials/sidebar.html"}, "sidebar", data)
}

// handleWorkspaceCreate 添加一个项目目录:校验并写入 projects.json,启动
// 保活后整页刷新(侧栏与首页都随之更新)。
func handleWorkspaceCreate(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSpace(r.FormValue("path"))
	if prewarmMgr == nil {
		http.Error(w, "保活管理器未初始化", http.StatusInternalServerError)
		return
	}
	if err := prewarmMgr.Add(path); err != nil {
		log.Printf("workspace add %q: %v", path, err)
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("HX-Refresh", "true")
}

// handleWorkspaceRemove 把项目移出保活列表:删除 projects.json 条目、停
// worker、释放 claim。若当前正停在被移除的 workspace 上则跳回首页。
func handleWorkspaceRemove(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("id")
	if prewarmMgr == nil {
		http.Error(w, "保活管理器未初始化", http.StatusInternalServerError)
		return
	}

	// 优先用表单里带出的 path:侧栏渲染时工作区还在,但点到"确认移除"
	// 的瞬间 server 可能已回收它(失效工作区),此时再按 wsID 去
	// GET /v1/workspaces 反查会落空、误报 404 —— 而 Manager.Remove
	// 本就支持 worker 不存在的场景,不该被这层挡住。
	path := strings.TrimSpace(r.FormValue("path"))
	if path == "" {
		path = workspacePath(r.Context(), wsID)
	}
	if path == "" {
		http.Error(w, "找不到该工作区对应的目录", http.StatusNotFound)
		return
	}
	if err := prewarmMgr.Remove(path); err != nil {
		log.Printf("workspace remove %q: %v", path, err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if curWS, _ := currentLocation(r); curWS == wsID {
		if r.Header.Get("HX-Request") != "" {
			w.Header().Set("HX-Redirect", "/")
			return
		}
		http.Redirect(w, r, "/", http.StatusFound)
		return
	}
	w.Header().Set("HX-Refresh", "true")
}

// currentLocation 从 htmx 请求头里还原当前页面所在的 workspace/session。
// HX-Current-URL 由 htmx 自动带上;非 htmx 请求回落 Referer。
func currentLocation(r *http.Request) (wsID, sid string) {
	raw := r.Header.Get("HX-Current-URL")
	if raw == "" {
		raw = r.Header.Get("Referer")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", ""
	}
	segs := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(segs) >= 2 && segs[0] == "workspaces" {
		wsID = segs[1]
	}
	if len(segs) >= 4 && segs[2] == "sessions" {
		sid = segs[3]
	}
	// 设置页这类非 /workspaces/ 路径用 ?ws= 携带工作区,侧栏据此展开
	// 当前项(否则进入设置页后侧栏会全部收起)。
	if wsID == "" {
		wsID = u.Query().Get("ws")
	}
	return wsID, sid
}

// splitCSV 拆分逗号分隔 id 列表,丢弃空项。
func splitCSV(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
