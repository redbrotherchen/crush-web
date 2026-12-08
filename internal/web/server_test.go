package web

import (
	"bytes"
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/redbrotherchen/crush-web/internal/templates"
)

// get 对 mux 发起 GET 请求,返回响应。
func get(t *testing.T, target string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestHealthz(t *testing.T) {
	rec := get(t, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := rec.Body.String(); body != "ok" {
		t.Fatalf("GET /healthz body = %q, want %q", body, "ok")
	}
}

func TestStatic(t *testing.T) {
	rec := get(t, "/static/htmx.min.js")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /static/htmx.min.js status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "htmx") {
		t.Fatalf("GET /static/htmx.min.js body does not contain htmx")
	}

	rec = get(t, "/static/style.css")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /static/style.css status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), ".card") {
		t.Fatalf("GET /static/style.css body does not contain .card")
	}

	rec = get(t, "/static/missing.txt")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /static/missing.txt status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}

func TestNewServer(t *testing.T) {
	srv, err := NewServer(Config{CrushURL: "http://127.0.0.1:1", Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	if srv.Addr != "127.0.0.1:0" {
		t.Fatalf("srv.Addr = %q, want %q", srv.Addr, "127.0.0.1:0")
	}
	if srv.Handler == nil {
		t.Fatalf("srv.Handler is nil")
	}
	if api == nil {
		t.Fatalf("api not assigned by NewServer")
	}
}

// TestNewServerAuth:Password 非空时 NewServer 用 Basic Auth 中间件包装
// mux——无凭据 401,带凭据放行;Password 为空时无鉴权直通。
func TestNewServerAuth(t *testing.T) {
	srv, err := NewServer(Config{CrushURL: "http://127.0.0.1:1", Password: "pw", Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	rec := httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no credentials status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	if rec.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("401 response missing WWW-Authenticate header")
	}

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	req.SetBasicAuth("any", "pw")
	rec = httptest.NewRecorder()
	srv.Handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("with credentials status = %d, want %d", rec.Code, http.StatusOK)
	}

	srvNoAuth, err := NewServer(Config{CrushURL: "http://127.0.0.1:1", Addr: "127.0.0.1:0"})
	if err != nil {
		t.Fatalf("NewServer (no password): %v", err)
	}
	rec = httptest.NewRecorder()
	srvNoAuth.Handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("empty password status = %d, want %d (no auth)", rec.Code, http.StatusOK)
	}
}

// TestRenderPageShell:renderPage 产出完整 base 壳(DOCTYPE、导航、
// htmx script、横幅挂载点),默认 content 为空态文本。
func TestRenderPageShell(t *testing.T) {
	rec := httptest.NewRecorder()
	renderPage(rec, []string{}, pageData{Title: "Workspaces", WorkspaceName: "ws"})
	if rec.Code != http.StatusOK {
		t.Fatalf("renderPage status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"<!DOCTYPE html>",
		"<title>Workspaces · Crush</title>",
		`<a class="brand" href="/recent" aria-label="Crush 首页">`,
		"ws",
		`class="sidebar"`,
		`id="nav-toggle"`,
		`id="side-filter"`,
		`href="/recent"`,
		`<script src="/static/htmx.min.js"></script>`,
		"htmx.config.defaultSwapStyle='innerHTML'",
		`<div id="conn-banner-slot" aria-live="polite"></div>`,
		"viewport",
		"默认空",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("renderPage output missing %q", want)
		}
	}
}

// TestRenderFragment:renderFragment 只输出指定 define 的内容,
// 不含 base 壳(DOCTYPE/侧边栏/htmx script)。
func TestRenderFragment(t *testing.T) {
	rec := httptest.NewRecorder()
	renderFragment(rec, []string{"base.html"}, "content", pageData{Title: "T", WorkspaceName: "ws"})
	if rec.Code != http.StatusOK {
		t.Fatalf("renderFragment status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := rec.Body.String(); body != "默认空" {
		t.Fatalf("renderFragment body = %q, want %q", body, "默认空")
	}
	for _, forbid := range []string{"<!DOCTYPE html>", "sidebar", "htmx.min.js", "conn-banner-slot"} {
		if strings.Contains(rec.Body.String(), forbid) {
			t.Fatalf("renderFragment output should not contain %q", forbid)
		}
	}
}

// TestRenderPageContentOverride:子模板覆写 "content" define 后,
// renderPage 的 base 壳会渲染覆写内容(templates.FS 里只有 base.html,
// 测试用 ParseFS + 内存 define 构造,不往交付目录塞测试模板)。
func TestRenderPageContentOverride(t *testing.T) {
	tmpl, err := template.ParseFS(templates.FS, "base.html", "partials/sidebar.html")
	if err != nil {
		t.Fatalf("ParseFS: %v", err)
	}
	if _, err := tmpl.Parse(`{{define "content"}}<p id="override">hi {{.WorkspaceName}}</p>{{end}}`); err != nil {
		t.Fatalf("Parse content override: %v", err)
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "base", pageData{Title: "T", WorkspaceName: "ws"}); err != nil {
		t.Fatalf("ExecuteTemplate: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, `<p id="override">hi ws</p>`) {
		t.Fatalf("base output missing overridden content, got: %s", out)
	}
	if !strings.Contains(out, `<a class="brand" href="/recent" aria-label="Crush 首页">`) {
		t.Fatalf("base output missing nav, got: %s", out)
	}
}

// TestRenderErrors:解析/执行错误时返回 500 并带错误信息。
func TestRenderErrors(t *testing.T) {
	rec := httptest.NewRecorder()
	renderPage(rec, []string{"nonexistent.html"}, nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("renderPage parse error status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if rec.Body.String() == "" {
		t.Fatalf("renderPage parse error body is empty")
	}

	rec = httptest.NewRecorder()
	renderFragment(rec, []string{"base.html"}, "no-such-define", nil)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("renderFragment execute error status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if rec.Body.String() == "" {
		t.Fatalf("renderFragment execute error body is empty")
	}
}
