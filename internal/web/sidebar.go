package web

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"time"
)

// sidebarItem 是侧边栏导航里单个 workspace 的展示形态:Name 取路径
// basename(与首页卡片同一规则),Active 标记当前所在 workspace,仅
// Active 项填充 Sessions(展开的会话列表,复用 sessionItem)。
type sidebarItem struct {
	ID       string
	Name     string
	Path     string
	Active   bool
	Sessions []sessionItem
}

// sidebarFragmentData 是侧边栏会话列表片段(手风琴懒加载)的渲染数据:
// 非 active workspace 首次展开时 hx-get 本片段填入展开区。
type sidebarFragmentData struct {
	WorkspaceID string
	Sessions    []sessionItem
	Error       string // 会话拉取失败时的提示文案
}

// init 注册侧边栏会话列表片段路由(路由契约见 docs/tickets/00-index.md
// §D3)。workspace 列表页与会话列表页的路由在 workspaces.go /
// sessions.go 注册。
func init() {
	mux.HandleFunc("GET /workspaces/{id}/sessions/sidebar-fragment", handleSidebarFragment)
}

// handleSidebarFragment 渲染某 workspace 的侧边栏会话列表片段。会话
// 拉取失败时 200 + 错误文案(侧边栏不因上游故障 500,与 loadSidebar
// 的降级策略一致)。
func handleSidebarFragment(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("id")
	data := sidebarFragmentData{WorkspaceID: wsID}
	if ss, err := api.ListSessions(r.Context(), wsID); err == nil {
		data.Sessions = toSessionItems(ss)
	} else {
		data.Error = err.Error()
	}
	renderFragment(w, []string{"partials/ws_sessions.html"}, "wssessions", data)
}

// loadSidebar 构建侧边栏导航数据:列出全部 workspace;activeWsID 非空
// 时给该项挂会话列表(按 UpdatedAt 倒序,复用 toSessionItems)。
// workspace 列表失败返回错误串(侧边栏显示提示,页面不 500);活跃
// workspace 的会话拉取失败静默降级为只显示 workspace 行。
func loadSidebar(ctx context.Context, activeWsID string) ([]sidebarItem, string) {
	workspaces, err := api.ListWorkspaces(ctx)
	if err != nil {
		return nil, err.Error()
	}

	var sessions []sessionItem
	if activeWsID != "" {
		if ss, err := api.ListSessions(ctx, activeWsID); err == nil {
			sessions = toSessionItems(ss)
		}
	}

	items := make([]sidebarItem, 0, len(workspaces))
	for _, ws := range workspaces {
		name := filepath.Base(ws.Path)
		if ws.Path == "" { // 空路径无 basename 可用,直接显示 ID
			name = ws.ID
		}
		it := sidebarItem{ID: ws.ID, Name: name, Path: ws.Path, Active: ws.ID == activeWsID}
		if it.Active {
			it.Sessions = sessions
		}
		items = append(items, it)
	}
	return items, ""
}

// relTime 把 Unix 秒格式化为 Kimi 风格的相对时间(刚刚/Nm/Nh/Nd),
// 超过 30 天回落为 MM-DD 日期,供侧边栏会话行右侧小字使用。
func relTime(ts int64) string {
	d := time.Since(time.Unix(ts, 0))
	switch {
	case d < time.Minute:
		return "刚刚"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	default:
		return time.Unix(ts, 0).Local().Format("01-02")
	}
}
