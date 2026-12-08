package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// mockHealth 起一个只响应 GET /v1/health、固定返回 status 的 mock
// crush server,测试结束自动关闭。
func mockHealth(t *testing.T, status int) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/health" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	return server
}

// connBannerWants 是横幅片段必须包含的文案与 class。
var connBannerWants = []string{`class="conn-banner"`, "连接中断", "正在重连"}

// TestConnUXHealthzOK:crush 健康 → /healthz/status 返回 200 空片段
// (HTMX innerHTML 替换后横幅消失)。
func TestConnUXHealthzOK(t *testing.T) {
	server := mockHealth(t, http.StatusOK)
	api = crushapi.New(server.URL)

	rec := get(t, "/healthz/status")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz/status status = %d, want %d", rec.Code, http.StatusOK)
	}
	if body := rec.Body.String(); body != "" {
		t.Fatalf("GET /healthz/status body = %q, want empty", body)
	}
}

// TestConnUXHealthzError:crush 返回 500 → 横幅片段,状态码仍 200
// (片段语义,不触发 htmx 错误 toast)。
func TestConnUXHealthzError(t *testing.T) {
	server := mockHealth(t, http.StatusInternalServerError)
	api = crushapi.New(server.URL)

	rec := get(t, "/healthz/status")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz/status status = %d, want %d", rec.Code, http.StatusOK)
	}
	for _, want := range connBannerWants {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET /healthz/status error body missing %q", want)
		}
	}
}

// TestConnUXHealthzUnreachable:crush 连接被拒 → 横幅片段。
func TestConnUXHealthzUnreachable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := server.URL
	server.Close() // 端口即关,模拟 crush server 未运行
	api = crushapi.New(url)

	rec := get(t, "/healthz/status")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /healthz/status status = %d, want %d", rec.Code, http.StatusOK)
	}
	for _, want := range connBannerWants {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("GET /healthz/status unreachable body missing %q", want)
		}
	}
}

// TestConnUXBannerFragment:connbanner define 直接渲染,精确断言结构。
func TestConnUXBannerFragment(t *testing.T) {
	rec := httptest.NewRecorder()
	renderFragment(rec, []string{"partials/conn_banner.html"}, "connbanner", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("renderFragment connbanner status = %d, want %d", rec.Code, http.StatusOK)
	}
	want := `<div class="conn-banner">连接中断,正在重连…</div>`
	if body := rec.Body.String(); body != want {
		t.Fatalf("connbanner fragment = %q, want %q", body, want)
	}
}

// TestConnUXToastFragment:toast define 渲染单条 .toast 元素,与
// base.html 内联脚本生成的元素结构一致。
func TestConnUXToastFragment(t *testing.T) {
	rec := httptest.NewRecorder()
	renderFragment(rec, []string{"partials/toast.html"}, "toast", "出错了")
	if rec.Code != http.StatusOK {
		t.Fatalf("renderFragment toast status = %d, want %d", rec.Code, http.StatusOK)
	}
	want := `<div class="toast">出错了</div>`
	if body := rec.Body.String(); body != want {
		t.Fatalf("toast fragment = %q, want %q", body, want)
	}
}

// TestConnUXBaseWiring:renderPage 输出含健康轮询接线与 toast 容器/
// 脚本,且原有 base 壳元素保持(T13 仅追加,未动导航与 content)。
func TestConnUXBaseWiring(t *testing.T) {
	rec := httptest.NewRecorder()
	renderPage(rec, []string{}, pageData{Title: "T", WorkspaceName: "ws"})
	if rec.Code != http.StatusOK {
		t.Fatalf("renderPage status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<div id="conn-banner-slot" aria-live="polite"></div>`,
		`hx-get`, `'/healthz/status'`,
		`'load, every 5s'`,
		`'hx-swap', 'innerHTML'`,
		"htmx.process(slot)",
		`id="toast-slot"`,
		"htmx:responseError",
		"htmx:sendError",
		"操作失败,请重试",
		"setTimeout",
		// 原有壳元素保持(T05 内容未动)。
		`<a class="brand" href="/recent" aria-label="Crush 首页">`,
		`<script src="/static/htmx.min.js"></script>`,
		"htmx.config.defaultSwapStyle='innerHTML'",
		"默认空",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("renderPage output missing %q", want)
		}
	}
}
