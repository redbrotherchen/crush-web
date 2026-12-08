package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// recentMockHandler 按路径分发 workspace 列表与各 workspace 的会话列表
// (stub web.api 包级变量,既有 setCrush 模式);sessions 表里缺失的
// workspace 返回 500,模拟该 workspace 的 ListSessions 失败。
func recentMockHandler(workspaces []crushapi.Workspace, sessions map[string][]crushapi.Session) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/workspaces" {
			json.NewEncoder(w).Encode(workspaces)
			return
		}
		wsID := strings.TrimPrefix(r.URL.Path, "/v1/workspaces/")
		wsID = strings.TrimSuffix(wsID, "/sessions")
		ss, ok := sessions[wsID]
		if !ok {
			http.Error(w, "sessions unavailable", http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(ss)
	}
}

// getRecent 请求 GET /recent,断言 302 状态码与 Location 头。
func getRecent(t *testing.T, wantLoc string) {
	t.Helper()
	rec := get(t, "/recent")
	if rec.Code != http.StatusFound {
		t.Fatalf("GET /recent status = %d, want %d", rec.Code, http.StatusFound)
	}
	if loc := rec.Header().Get("Location"); loc != wantLoc {
		t.Fatalf("GET /recent Location = %q, want %q", loc, wantLoc)
	}
}

// TestRecentMultipleWorkspaces:多个 workspace 各有会话时,302 到全
// workspace 中 updated_at 最大的一条。
func TestRecentMultipleWorkspaces(t *testing.T) {
	setCrush(t, recentMockHandler(
		[]crushapi.Workspace{{ID: "ws1", Path: "/a"}, {ID: "ws2", Path: "/b"}},
		map[string][]crushapi.Session{
			"ws1": {{ID: "s1a", UpdatedAt: 1000}, {ID: "s1b", UpdatedAt: 4000}},
			"ws2": {{ID: "s2a", UpdatedAt: 2000}, {ID: "s2b", UpdatedAt: 3000}},
		},
	))
	getRecent(t, "/workspaces/ws1/sessions/s1b")
}

// TestRecentSingleWorkspace:只有一个 workspace 时取它的最新会话。
func TestRecentSingleWorkspace(t *testing.T) {
	setCrush(t, recentMockHandler(
		[]crushapi.Workspace{{ID: "ws1", Path: "/a"}},
		map[string][]crushapi.Session{
			"ws1": {{ID: "s-old", UpdatedAt: 100}, {ID: "s-new", UpdatedAt: 900}},
		},
	))
	getRecent(t, "/workspaces/ws1/sessions/s-new")
}

// TestRecentNoSessions:所有 workspace 都没有会话时 302 到首页。
func TestRecentNoSessions(t *testing.T) {
	setCrush(t, recentMockHandler(
		[]crushapi.Workspace{{ID: "ws1", Path: "/a"}, {ID: "ws2", Path: "/b"}},
		map[string][]crushapi.Session{"ws1": {}, "ws2": {}},
	))
	getRecent(t, "/")
}

// TestRecentListWorkspacesFailed:ListWorkspaces 失败时 302 到首页。
func TestRecentListWorkspacesFailed(t *testing.T) {
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	getRecent(t, "/")
}

// TestRecentAllSessionsFailed:每个 workspace 的 ListSessions 都失败时
// 302 到首页。
func TestRecentAllSessionsFailed(t *testing.T) {
	setCrush(t, recentMockHandler(
		[]crushapi.Workspace{{ID: "ws1", Path: "/a"}, {ID: "ws2", Path: "/b"}},
		nil, // 表里没有任一 workspace,全部 500
	))
	getRecent(t, "/")
}

// TestRecentPartialSessionsFailed:单个 workspace 的 ListSessions 失败只
// 跳过它,其余 workspace 的会话仍参与取最新。
func TestRecentPartialSessionsFailed(t *testing.T) {
	// ws1 故意不在表里→ListSessions 500 被跳过;ws2 正常,取它的最新。
	setCrush(t, recentMockHandler(
		[]crushapi.Workspace{{ID: "ws1", Path: "/a"}, {ID: "ws2", Path: "/b"}},
		map[string][]crushapi.Session{
			"ws2": {{ID: "s2", UpdatedAt: 2000}, {ID: "s2b", UpdatedAt: 3000}},
		},
	))
	getRecent(t, "/workspaces/ws2/sessions/s2b")
}
