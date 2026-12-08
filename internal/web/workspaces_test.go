package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// mockCrush 起一个只响应 GET /v1/workspaces、固定返回 body 的 mock
// crush server,测试结束自动关闭。
func mockCrush(t *testing.T, body string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/workspaces" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

// getRoot 通过包级 mux 请求首页(走 init 注册的真实路由)。
func getRoot(t *testing.T) (int, string) {
	t.Helper()
	rec := get(t, "/")
	return rec.Code, rec.Body.String()
}

// TestWorkspacesList:正常列表,断言名称(basename)、空路径显示 ID、
// 全路径副标题与进入链接。
func TestWorkspacesList(t *testing.T) {
	server := mockCrush(t, `[{"id":"ws-1","path":"/home/dev/project-alpha"},{"id":"ws-2","path":""}]`)
	api = crushapi.New(server.URL)

	code, body := getRoot(t)
	if code != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", code, http.StatusOK)
	}
	for _, want := range []string{
		">project-alpha</strong>", // 名称 = filepath.Base(Path)
		"/home/dev/project-alpha", // 副标题 = 全路径
		">ws-2</strong>",          // 空路径显示 ID
		`href="/workspaces/ws-1/sessions"`,
		`href="/workspaces/ws-2/sessions"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / body missing %q", want)
		}
	}
}

// TestWorkspacesEmpty:空列表渲染空态文案。
func TestWorkspacesEmpty(t *testing.T) {
	server := mockCrush(t, `[]`)
	api = crushapi.New(server.URL)

	code, body := getRoot(t)
	if code != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", code, http.StatusOK)
	}
	if !strings.Contains(body, "暂无 workspace,请先在 crush TUI 中添加") {
		t.Error("GET / empty list missing empty-state copy")
	}
}

// TestWorkspacesCrushUnreachable:crush 不可达时渲染错误卡片与 HTMX
// 重试按钮;页面仍 200,不白屏。
func TestWorkspacesCrushUnreachable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := server.URL
	server.Close() // 端口即关,模拟 crush server 未运行
	api = crushapi.New(url)

	code, body := getRoot(t)
	if code != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", code, http.StatusOK)
	}
	for _, want := range []string{
		`class="error-card"`,
		"crush server 不可达",
		`hx-get="/"`,
		`hx-target="main"`,
		`hx-select="main"`,
		`hx-swap="outerHTML"`,
		"重试",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / error state missing %q", want)
		}
	}
}
