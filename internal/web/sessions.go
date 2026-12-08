package web

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// sessionsPageData 是会话列表页的渲染数据:内嵌 pageData(标题/workspace
// 上下文/侧边栏),外加会话列表与错误态字段。
type sessionsPageData struct {
	pageData
	Sessions []sessionItem
	Error    string // crush 不可达或列表/创建失败时的错误文案
}

// sessionItem 是列表里单条会话的展示形态:时间已在 handler 里格式化,
// 模板不做计算。Rel 是侧边栏用的 Kimi 风格相对时间(刚刚/Nm/Nh/Nd)。
type sessionItem struct {
	ID           string
	Title        string
	MessageCount int64
	IsBusy       bool
	UpdatedAt    string
	Rel          string
}

// init 注册会话列表与新建会话路由(路由契约见 docs/tickets/00-index.md
// §C)。
func init() {
	mux.HandleFunc("GET /workspaces/{id}/sessions", handleSessionsList)
	mux.HandleFunc("POST /workspaces/{id}/sessions", handleSessionsCreate)
}

// handleSessionsList 渲染某 workspace 下的会话列表;HTMX 局部刷新
// (HX-Request)时只返回 content 片段,普通请求渲染完整页面。
func handleSessionsList(w http.ResponseWriter, r *http.Request) {
	data := loadSessionsPage(r.Context(), r.PathValue("id"))
	renderSessionsPage(w, r, data)
}

// handleSessionsCreate 处理新建会话:空 title 落默认标题(侧边栏快捷
// 新建不再要求先起名,crush 会在首轮对话后自动改题);成功 303 重定向到
// 新会话页(PRG 防重复提交)。
func handleSessionsCreate(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("id")
	title := strings.TrimSpace(r.FormValue("title"))
	if title == "" {
		title = "新会话"
	}
	session, err := api.CreateSession(r.Context(), wsID, title)
	if err != nil {
		// 创建失败(通常是 crush 不可达)复用错误卡片,重试按钮刷新列表。
		data := sessionsPageData{
			pageData: pageData{Title: "Sessions", WorkspaceID: wsID},
			Error:    err.Error(),
		}
		data.Sidebar, data.SidebarError = loadSidebar(r.Context(), wsID)
		renderSessionsPage(w, r, data)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/workspaces/%s/sessions/%s", wsID, session.ID), http.StatusSeeOther)
}

// loadSessionsPage 拉取会话列表并解析 workspace 名;列表失败时置 Error
// (页面显示错误卡片);workspace 名找不到或请求失败时留空,不让页面 500。
// 侧边栏数据一并加载(活跃 workspace 即本页,会话列表复现于侧边栏)。
func loadSessionsPage(ctx context.Context, wsID string) sessionsPageData {
	data := sessionsPageData{
		pageData: pageData{Title: "Sessions", WorkspaceID: wsID},
	}
	data.Sidebar, data.SidebarError = loadSidebar(ctx, wsID)
	sessions, err := api.ListSessions(ctx, wsID)
	if err != nil {
		data.Error = err.Error()
		return data
	}
	data.Sessions = toSessionItems(sessions)
	data.WorkspaceName = resolveWorkspaceName(ctx, wsID)
	return data
}

// toSessionItems 把 proto 会话按 UpdatedAt 倒序排,格式化为展示形态。
func toSessionItems(sessions []crushapi.Session) []sessionItem {
	sort.Slice(sessions, func(i, j int) bool {
		return sessions[i].UpdatedAt > sessions[j].UpdatedAt
	})
	if len(sessions) == 0 {
		return nil
	}
	items := make([]sessionItem, 0, len(sessions))
	for _, s := range sessions {
		items = append(items, sessionItem{
			ID:           s.ID,
			Title:        s.Title,
			MessageCount: s.MessageCount,
			IsBusy:       s.IsBusy,
			UpdatedAt:    time.Unix(s.UpdatedAt, 0).Local().Format("01-02 15:04"),
			Rel:          relTime(s.UpdatedAt),
		})
	}
	return items
}

// resolveWorkspaceName 按 id 从 workspace 列表里找名字(filepath.Base 的
// 路径);找不到或请求失败返回空串。
func resolveWorkspaceName(ctx context.Context, wsID string) string {
	workspaces, err := api.ListWorkspaces(ctx)
	if err != nil {
		return ""
	}
	for _, ws := range workspaces {
		if ws.ID == wsID {
			return filepath.Base(ws.Path)
		}
	}
	return ""
}

// renderSessionsPage 按请求来源渲染:HTMX 请求返回 content 片段(重试按钮
// hx-get 局部刷新用,target 对齐 base.html 的 main.main),普通请求渲染
// 完整页面。
func renderSessionsPage(w http.ResponseWriter, r *http.Request, data sessionsPageData) {
	if r.Header.Get("HX-Request") != "" {
		renderFragment(w, []string{"sessions.html"}, "content", data)
		return
	}
	renderPage(w, []string{"sessions.html"}, data)
}
