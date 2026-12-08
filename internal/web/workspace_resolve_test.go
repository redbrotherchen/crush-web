package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// resolveMock 模拟 server 重启后的上游：/v1/workspaces 返回新 id，
// /v1/workspaces/new/sessions/<sid> 返回该会话（归属 new），旧 id 全部 404。
func resolveMock(t *testing.T, workspaces []crushapi.Workspace, ownedSids map[string]bool) {
	t.Helper()
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/v1/workspaces":
			json.NewEncoder(w).Encode(workspaces)
		case strings.HasPrefix(r.URL.Path, "/v1/workspaces/new/sessions/") && !strings.HasSuffix(r.URL.Path, "/messages"):
			sid := strings.TrimPrefix(r.URL.Path, "/v1/workspaces/new/sessions/")
			if ownedSids[sid] {
				json.NewEncoder(w).Encode(crushapi.Session{ID: sid})
				return
			}
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}

// resolver 下游只回显改写后看到的 id，便于断言中间件确实换了路径。
// 从 URL.Path 取而非 PathValue：后者只有 ServeMux 匹配时才填充，
// 这里的下游 handler 不经 mux。
func echoID(nextID *string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/workspaces/"), "/")
		if len(parts) > 0 {
			*nextID = parts[0]
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})
}

// TestResolveBySessionID：带 sid 的请求，旧 ws id 应换成拥有该会话的新 id。
func TestResolveBySessionID(t *testing.T) {
	resolveMock(t,
		[]crushapi.Workspace{{ID: "new", Path: "/home/dev/project"}},
		map[string]bool{"s1": true},
	)
	r := newWorkspaceResolver("") // 不落盘
	var seen string
	h := r.wrap(echoID(&seen))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workspaces/old/sessions/s1/messages", nil))
	if seen != "new" {
		t.Fatalf("handler saw ws id %q, want new", seen)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

// TestResolveByPath：无 sid 的 SSE 请求，靠 id→path 映射找回新 id。
func TestResolveByPath(t *testing.T) {
	resolveMock(t,
		[]crushapi.Workspace{{ID: "new", Path: "/home/dev/project"}},
		map[string]bool{},
	)
	r := newWorkspaceResolver("")
	// 预置旧 id → path（模拟重启前记住的映射，跨进程持久化由 load 完成）。
	r.mu.Lock()
	r.byID["old"] = "/home/dev/project"
	r.mu.Unlock()

	var seen string
	h := r.wrap(echoID(&seen))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workspaces/old/events/stream", nil))
	if seen != "new" {
		t.Fatalf("handler saw ws id %q, want new", seen)
	}
}

// TestResolveValidIDUntouched：id 仍有效时不改写路径。
func TestResolveValidIDUntouched(t *testing.T) {
	resolveMock(t,
		[]crushapi.Workspace{{ID: "new", Path: "/home/dev/project"}},
		map[string]bool{},
	)
	r := newWorkspaceResolver("")
	var seen string
	h := r.wrap(echoID(&seen))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workspaces/new/sessions", nil))
	if seen != "new" {
		t.Fatalf("handler saw ws id %q, want new", seen)
	}
}

// TestResolveNoMatchLeavesPath：既无会话归属也无 path 映射时保持原路径，
// 让下游 handler 渲染自己的错误态。
func TestResolveNoMatchLeavesPath(t *testing.T) {
	resolveMock(t,
		[]crushapi.Workspace{{ID: "new", Path: "/home/dev/project"}},
		map[string]bool{},
	)
	r := newWorkspaceResolver("")
	var seen string
	h := r.wrap(echoID(&seen))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workspaces/ghost/sessions/s9", nil))
	if seen != "ghost" {
		t.Fatalf("handler saw ws id %q, want ghost (unchanged)", seen)
	}
}

// TestResolvePersistsMap：remember 把新 id→path 写盘，进程重启后能加载。
func TestResolvePersistsMap(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/ids.json"
	r := newWorkspaceResolver(path)
	r.remember([]crushapi.Workspace{{ID: "new", Path: "/home/dev/project"}})

	r2 := newWorkspaceResolver(path)
	if got := r2.pathOf("new"); got != "/home/dev/project" {
		t.Fatalf("loaded path = %q, want /home/dev/project", got)
	}
}

// TestResolveUpstreamDown：上游不可达时放行，不 panic、不改写。
func TestResolveUpstreamDown(t *testing.T) {
	setCrush(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	r := newWorkspaceResolver("")
	var seen string
	h := r.wrap(echoID(&seen))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/workspaces/old/sessions/s1", nil))
	if seen != "old" {
		t.Fatalf("handler saw ws id %q, want old (unchanged)", seen)
	}
}
