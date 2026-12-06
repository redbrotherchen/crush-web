package web

import (
	"log"
	"net/http"
	"path/filepath"
)

// workspaceItem 是列表页单条渲染数据:显示名取路径 basename(crush
// API 的 workspace 无 Name 字段,见 docs/tickets/00-index.md §B),全路径作
// 副标题小字。
type workspaceItem struct {
	ID   string
	Path string
	Name string
}

// workspacesData 是 GET / 首页的渲染数据。
type workspacesData struct {
	pageData
	Workspaces []workspaceItem
	Error      string
}

// init 注册首页路由:GET / 渲染 workspace 列表页(T06)。
func init() {
	mux.HandleFunc("GET /{$}", handleWorkspaces)
}

// handleWorkspaces 拉取 crush workspace 列表并渲染首页。crush 不可达时
// 渲染错误卡片(含 HTMX 重试按钮),页面本身仍返回 200,不白屏。
func handleWorkspaces(w http.ResponseWriter, r *http.Request) {
	workspaces, err := api.ListWorkspaces(r.Context())
	if err != nil {
		log.Printf("ListWorkspaces: %v", err)
		renderPage(w, []string{"workspaces.html"}, workspacesData{
			pageData: pageData{Title: "Workspaces", SidebarError: err.Error()},
			Error:    err.Error(),
		})
		return
	}

	items := make([]workspaceItem, 0, len(workspaces))
	for _, ws := range workspaces {
		name := filepath.Base(ws.Path)
		if ws.Path == "" { // 空路径无 basename 可用,直接显示 ID
			name = ws.ID
		}
		items = append(items, workspaceItem{ID: ws.ID, Path: ws.Path, Name: name})
	}

	// 首页无活跃 workspace,侧边栏只列 workspace 行(不展开会话)。
	sidebar, sidebarErr := loadSidebar(r.Context(), "")
	renderPage(w, []string{"workspaces.html"}, workspacesData{
		pageData:   pageData{Title: "Workspaces", Sidebar: sidebar, SidebarError: sidebarErr},
		Workspaces: items,
	})
}
