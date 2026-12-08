package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// TestLoadSidebar:侧边栏列出全部 workspace,仅活跃项展开会话列表
// (按 UpdatedAt 倒序),空路径 workspace 名回落为 ID。
func TestLoadSidebar(t *testing.T) {
	sessions := []crushapi.Session{
		{ID: "s-old", Title: "Old", UpdatedAt: 1000},
		{ID: "s-new", Title: "New", UpdatedAt: 3000},
	}
	workspaces := []crushapi.Workspace{
		{ID: "ws1", Path: "/home/user/proj"},
		{ID: "ws2", Path: ""},
	}
	setCrush(t, sessionsMockHandler(sessions, workspaces))

	items, errStr := loadSidebar(context.Background(), "ws1")
	if errStr != "" {
		t.Fatalf("loadSidebar error = %q, want empty", errStr)
	}
	if len(items) != 2 {
		t.Fatalf("items = %d, want 2", len(items))
	}
	if items[0].Name != "proj" || !items[0].Active {
		t.Fatalf("items[0] = %+v, want active proj", items[0])
	}
	if len(items[0].Sessions) != 2 || items[0].Sessions[0].ID != "s-new" {
		t.Fatalf("active sessions = %+v, want s-new first", items[0].Sessions)
	}
	if items[1].Name != "ws2" || items[1].Active || items[1].Sessions != nil {
		t.Fatalf("items[1] = %+v, want inactive ws2 without sessions", items[1])
	}
}

// TestLoadSidebarNoActive:无活跃 workspace 时不拉会话,各项均不展开。
func TestLoadSidebarNoActive(t *testing.T) {
	calls := 0
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path == "/v1/workspaces" {
			json.NewEncoder(w).Encode([]crushapi.Workspace{{ID: "ws1", Path: "/p/proj"}})
			return
		}
		http.NotFound(w, r)
	})

	items, errStr := loadSidebar(context.Background(), "")
	if errStr != "" {
		t.Fatalf("loadSidebar error = %q, want empty", errStr)
	}
	if len(items) != 1 || items[0].Active || items[0].Sessions != nil {
		t.Fatalf("items = %+v, want single inactive item", items)
	}
	if calls != 1 {
		t.Fatalf("api calls = %d, want 1 (only workspaces)", calls)
	}
}

// TestLoadSidebarUnreachable:crush 不可达时返回错误串与空列表,
// 调用方照常渲染页面。
func TestLoadSidebarUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	old := api
	api = crushapi.New(url)
	t.Cleanup(func() { api = old })

	items, errStr := loadSidebar(context.Background(), "ws1")
	if items != nil {
		t.Fatalf("items = %+v, want nil", items)
	}
	if !strings.Contains(errStr, "crush server 不可达") {
		t.Fatalf("error = %q, want unreachable hint", errStr)
	}
}

// TestRelTime:相对时间按量级格式化(刚刚/Nm/Nh/Nd),超过 30 天
// 回落 MM-DD。
func TestRelTime(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name string
		ts   int64
		want string
	}{
		{"just now", now.Add(-10 * time.Second).Unix(), "刚刚"},
		{"minutes", now.Add(-5 * time.Minute).Unix(), "5m"},
		{"hours", now.Add(-11 * time.Hour).Unix(), "11h"},
		{"days", now.Add(-2 * 24 * time.Hour).Unix(), "2d"},
		{"old", now.Add(-60 * 24 * time.Hour).Unix(), now.Add(-60 * 24 * time.Hour).Local().Format("01-02")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := relTime(c.ts); got != c.want {
				t.Fatalf("relTime = %q, want %q", got, c.want)
			}
		})
	}
}

// TestSidebarFragment:片段路由渲染某 workspace 的会话列表(倒序),
// 每行含菜单挂载点(契约给 T19 的 manage-menu)。
func TestSidebarFragment(t *testing.T) {
	sessions := []crushapi.Session{
		{ID: "s-old", Title: "Old", UpdatedAt: 1000},
		{ID: "s-new", Title: "New", UpdatedAt: 2000},
	}
	setCrush(t, sessionsMockHandler(sessions, []crushapi.Workspace{{ID: "ws1", Path: "/p/proj"}}))

	rec := get(t, "/workspaces/ws1/sessions/sidebar-fragment")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`href="/workspaces/ws1/sessions/s-new"`,
		`href="/workspaces/ws1/sessions/s-old"`,
		`class="sess-menu-slot"`,
		`hx-get="/workspaces/ws1/sessions/s-new/manage-menu"`,
		`hx-trigger="click"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("fragment missing %q", want)
		}
	}
	if strings.Index(body, "s-new") > strings.Index(body, "s-old") {
		t.Error("fragment should list s-new (updated_at desc) before s-old")
	}
}

// TestSidebarFragmentNoSessions:空会话列表渲染"暂无会话"占位,不报错。
func TestSidebarFragmentNoSessions(t *testing.T) {
	setCrush(t, sessionsMockHandler(nil, []crushapi.Workspace{{ID: "ws1", Path: "/p/proj"}}))

	rec := get(t, "/workspaces/ws1/sessions/sidebar-fragment")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "暂无会话") {
		t.Errorf("fragment = %q, want 暂无会话 placeholder", rec.Body.String())
	}
}

// TestSidebarFragmentUpstreamError:上游不可达时片段 200 + 错误文案
// (侧边栏不因会话拉取失败 500)。
func TestSidebarFragmentUpstreamError(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	old := api
	api = crushapi.New(url)
	t.Cleanup(func() { api = old })

	rec := get(t, "/workspaces/ws1/sessions/sidebar-fragment")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "crush server 不可达") {
		t.Errorf("fragment = %q, want unreachable hint", rec.Body.String())
	}
}

// TestSidebarTemplateShape:workspace 行是手风琴 button(不再导航链接),
// 行内含 badge 挂点,active 展开区预填会话并带菜单挂点,非 active 展开
// 区初始隐藏,brand 指向 /recent(T18 契约)。
func TestSidebarTemplateShape(t *testing.T) {
	items := []sidebarItem{
		{
			ID: "ws1", Name: "proj", Path: "/p/proj", Active: true,
			Sessions: []sessionItem{{ID: "s1", Title: "Sess", Rel: "刚刚"}},
		},
		{ID: "ws2", Name: "other", Path: "/p/other"},
	}
	rec := httptest.NewRecorder()
	renderFragment(rec, []string{"partials/sidebar.html"}, "sidebar", pageData{
		WorkspaceID:     "ws1",
		ActiveSessionID: "s1",
		Sidebar:         items,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`href="/recent"`,
		`<button type="button" class="ws-link" aria-expanded="true"`,
		`<button type="button" class="ws-link" aria-expanded="false"`,
		`<span class="ws-badge" data-ws="ws1" hidden>`,
		`<span class="ws-badge" data-ws="ws2" hidden>`,
		`class="ws ws-active open" data-ws="ws1"`,
		`data-loaded="1"`,
		`class="ws-sessions" data-ws-sessions="ws2" hidden>`,
		`class="sess-menu-slot"`,
		`hx-get="/workspaces/ws1/sessions/s1/manage-menu"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("sidebar missing %q", want)
		}
	}
	if strings.Contains(body, `<a class="ws-link"`) {
		t.Error("ws-link should be a button, not an anchor")
	}
	if strings.Contains(body, `href="/workspaces/ws2/sessions/s1"`) {
		t.Error("inactive workspace must not prefill sessions")
	}
}
