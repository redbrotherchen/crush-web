package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// cancelMockHandler 构造 mock crush 分发:GET /v1/workspaces/ws1/sessions
// 返回 sessions;POST 取消接口按 cancelStatus 响应(0 = 200 空 body)。
func cancelMockHandler(sessions []crushapi.Session, cancelStatus int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/workspaces/ws1/sessions":
			json.NewEncoder(w).Encode(sessions)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/workspaces/ws1/agent/sessions/s1/cancel":
			if cancelStatus == 0 {
				w.WriteHeader(http.StatusOK)
				return
			}
			http.Error(w, "cancel failed", cancelStatus)
		default:
			http.NotFound(w, r)
		}
	}
}

// TestRunControlsBusy:busy 会话片段含「运行中」徽标与「停止」按钮;按钮
// 为 btn-danger,hx-post 指向 cancel 路由,hx-target #run-controls,
// hx-swap outerHTML。
func TestRunControlsBusy(t *testing.T) {
	sessions := []crushapi.Session{
		{ID: "s1", IsBusy: true},
		{ID: "s2"},
	}
	setCrush(t, cancelMockHandler(sessions, 0))

	rec := get(t, "/workspaces/ws1/sessions/s1/run-controls")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<div id="run-controls">`,
		"运行中",
		`<span class="badge badge-busy">`,
		"停止",
		`class="btn btn-danger"`,
		`hx-post="/workspaces/ws1/sessions/s1/cancel"`,
		`hx-target="#run-controls"`,
		`hx-swap="outerHTML"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("busy fragment missing %q", want)
		}
	}
}

// TestRunControlsIdle:非 busy 会话片段只含空 #run-controls 容器,无按钮。
func TestRunControlsIdle(t *testing.T) {
	setCrush(t, cancelMockHandler([]crushapi.Session{{ID: "s1"}}, 0))

	rec := get(t, "/workspaces/ws1/sessions/s1/run-controls")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `<div id="run-controls"></div>`) {
		t.Fatalf("idle fragment not empty: %q", body)
	}
	if strings.Contains(body, "停止") || strings.Contains(body, "btn-danger") {
		t.Fatalf("idle fragment should have no stop button: %q", body)
	}
}

// TestRunControlsSessionMissing:会话不存在视为非 busy,返回空片段且不报错。
func TestRunControlsSessionMissing(t *testing.T) {
	setCrush(t, cancelMockHandler([]crushapi.Session{{ID: "other"}}, 0))

	rec := get(t, "/workspaces/ws1/sessions/ghost/run-controls")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `<div id="run-controls"></div>`) {
		t.Fatalf("missing session fragment not empty: %q", body)
	}
	if strings.Contains(body, "error-card") || strings.Contains(body, "btn-danger") {
		t.Fatalf("missing session fragment should not error: %q", body)
	}
}

// TestCancelSuccess:POST cancel 成功返回 200 与「停止中…」禁用按钮片段;
// mock 收到一次对取消接口的 POST。
func TestCancelSuccess(t *testing.T) {
	cancelled := 0
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v1/workspaces/ws1/agent/sessions/s1/cancel" {
			cancelled++
			w.WriteHeader(http.StatusOK)
			return
		}
		http.NotFound(w, r)
	})

	rec := postForm(t, "/workspaces/ws1/sessions/s1/cancel", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"停止中…",
		"disabled",
		`class="btn btn-danger"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("cancelling fragment missing %q", want)
		}
	}
	if cancelled != 1 {
		t.Fatalf("cancel calls = %d, want 1", cancelled)
	}
}

// TestCancelCrush404:crush 返回 404 时片段内错误提示 + 重试按钮。
func TestCancelCrush404(t *testing.T) {
	setCrush(t, cancelMockHandler(nil, http.StatusNotFound))

	rec := postForm(t, "/workspaces/ws1/sessions/s1/cancel", "")
	assertCancelErrorFragment(t, rec)
	if !strings.Contains(rec.Body.String(), "unexpected status") {
		t.Fatalf("404 fragment missing status error: %q", rec.Body.String())
	}
}

// TestCancelCrush500:crush 返回 500 时片段内错误提示 + 重试按钮。
func TestCancelCrush500(t *testing.T) {
	setCrush(t, cancelMockHandler(nil, http.StatusInternalServerError))

	rec := postForm(t, "/workspaces/ws1/sessions/s1/cancel", "")
	assertCancelErrorFragment(t, rec)
	if !strings.Contains(rec.Body.String(), "unexpected status") {
		t.Fatalf("500 fragment missing status error: %q", rec.Body.String())
	}
}

// TestCancelCrushUnreachable:crush 不可达时片段内错误提示含「crush server
// 不可达」+ 重试按钮。
func TestCancelCrushUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // 关掉后 api 指向的地址必然连不上
	old := api
	api = crushapi.New(url)
	t.Cleanup(func() { api = old })

	rec := postForm(t, "/workspaces/ws1/sessions/s1/cancel", "")
	assertCancelErrorFragment(t, rec)
	if !strings.Contains(rec.Body.String(), "crush server 不可达") {
		t.Fatalf("unreachable fragment missing hint: %q", rec.Body.String())
	}
}

// assertCancelErrorFragment 断言取消失败片段:HTTP 200 + 错误提示 + 重试
// 按钮(hx-post 同 cancel 路由,target/swap 与停止按钮一致)。
func assertCancelErrorFragment(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<div id="run-controls">`,
		"error-card",
		"重试",
		`class="btn btn-danger"`,
		`hx-post="/workspaces/ws1/sessions/s1/cancel"`,
		`hx-target="#run-controls"`,
		`hx-swap="outerHTML"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("cancel error fragment missing %q: %s", want, body)
		}
	}
}
