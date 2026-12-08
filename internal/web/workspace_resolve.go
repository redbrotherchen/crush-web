package web

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// workspaceResolver 兜底 crush server 重启导致的 workspace id 漂移。
//
// crush server 的 workspace id 每次重启都会重新生成，但浏览器里已打开的
// 页面（含 EventSource 的 URL）仍带着旧 id，于是每个请求都 404。session id
// 与项目路径是稳定的，本解析器据此把失效 id 换成当前 id：
//
//   - 带 session id 的请求（会话页、消息、composer、files…）：遍历当前全部
//     workspace，用 GetSession 找到真正拥有该会话的那个。
//   - 不带 session id 的请求（SSE、会话列表、侧栏片段…）：按 id→path 映射
//     找回项目路径，再在当前列表里找同路径的 workspace。
//
// id→path 映射持久化到磁盘，因此 crush-web 自身也重启过时，仍能解析浏览器
// 端残留的旧 id。
type workspaceResolver struct {
	mu   sync.Mutex
	byID map[string]string // workspace id -> path
	file string
}

// resolver 是包级实例，由 NewServer 初始化；测试可直接 new 自己的实例。
var resolver *workspaceResolver

func defaultResolverFile() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "crush-web", "workspace-ids.json")
}

func newWorkspaceResolver(file string) *workspaceResolver {
	r := &workspaceResolver{byID: map[string]string{}, file: file}
	r.load()
	return r
}

// load 读取上次持久化的 id→path 映射；文件不存在/损坏时按空映射启动。
func (r *workspaceResolver) load() {
	if r.file == "" {
		return
	}
	data, err := os.ReadFile(r.file)
	if err != nil {
		return
	}
	var m map[string]string
	if err := json.Unmarshal(data, &m); err != nil {
		log.Printf("workspace resolver: ignore bad map file %s: %v", r.file, err)
		return
	}
	for k, v := range m {
		r.byID[k] = v
	}
}

// saveLocked 写回映射（调用方须持锁）。仅变更时写，避免每请求落盘。
func (r *workspaceResolver) saveLocked() {
	if r.file == "" {
		return
	}
	data, err := json.Marshal(r.byID)
	if err != nil {
		return
	}
	if err := os.WriteFile(r.file, data, 0600); err != nil {
		log.Printf("workspace resolver: save %s: %v", r.file, err)
	}
}

// remember 用一份新鲜的 workspace 列表刷新并持久化映射。
func (r *workspaceResolver) remember(list []crushapi.Workspace) {
	r.mu.Lock()
	defer r.mu.Unlock()
	changed := false
	for _, ws := range list {
		if r.byID[ws.ID] != ws.Path {
			r.byID[ws.ID] = ws.Path
			changed = true
		}
	}
	if changed {
		r.saveLocked()
	}
}

func (r *workspaceResolver) pathOf(id string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.byID[id]
}

func validID(list []crushapi.Workspace, id string) bool {
	for _, ws := range list {
		if ws.ID == id {
			return true
		}
	}
	return false
}

// resolve 在 staleID 失效时返回当前 id；仍有效或无解时返回空串。
// sid 稳定，优先按会话归属定位；其次按持久化的 path 映射定位。
func (r *workspaceResolver) resolve(ctx context.Context, staleID, sid string, list []crushapi.Workspace) string {
	if validID(list, staleID) {
		return ""
	}
	if sid != "" {
		for _, ws := range list {
			if _, err := api.GetSession(ctx, ws.ID, sid); err == nil {
				return ws.ID
			}
		}
	}
	if p := r.pathOf(staleID); p != "" {
		for _, ws := range list {
			if ws.Path == p {
				return ws.ID
			}
		}
	}
	return ""
}

// wrap 是 workspace id 自愈中间件。只拦截 /workspaces/{id}/... 路径；上游
// 不可达时放行，让原 handler 渲染它自己的错误态。
func (r *workspaceResolver) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !strings.HasPrefix(req.URL.Path, "/workspaces/") {
			next.ServeHTTP(w, req)
			return
		}
		seg := strings.Split(strings.TrimPrefix(req.URL.Path, "/workspaces/"), "/")
		if len(seg) == 0 || seg[0] == "" {
			next.ServeHTTP(w, req)
			return
		}

		list, err := api.ListWorkspaces(req.Context())
		if err != nil || len(list) == 0 {
			next.ServeHTTP(w, req)
			return
		}
		r.remember(list)

		sid := ""
		if len(seg) >= 3 && seg[1] == "sessions" && seg[2] != "" && seg[2] != "sidebar-fragment" {
			sid = seg[2]
		}
		fresh := r.resolve(req.Context(), seg[0], sid, list)
		if fresh == "" {
			next.ServeHTTP(w, req)
			return
		}

		log.Printf("workspace id 自愈: %s -> %s (path segment: %s)", seg[0], fresh, strings.Join(seg[1:], "/"))
		seg[0] = fresh
		req.URL.Path = "/workspaces/" + strings.Join(seg, "/")
		req.URL.RawPath = "" // Path 变了，清掉旧的转义缓存
		next.ServeHTTP(w, req)
	})
}
