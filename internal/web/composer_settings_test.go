package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// permModeMock 构造权限开关接口 mock:校验路径/方法,把请求体解码到
// gotSkip,写指定 status 并计数调用。
func permModeMock(t *testing.T, status int, gotSkip *bool, calls *int) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/workspaces/ws1/permissions/skip" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		*calls++
		var body struct {
			Skip bool `json:"skip"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		*gotSkip = body.Skip
		w.WriteHeader(status)
	}
}

// modelSetMock 构造模型切换接口 mock:处理 config/model 与 agent/update
// 两个端点,按收到顺序把路径追加到 gotPaths,config/model 的 body 解码到
// gotBody,各端点分别返回给定 status 并计数调用。
func modelSetMock(t *testing.T, modelStatus, updateStatus int, gotBody *map[string]any, gotPaths *[]string, calls *int) http.HandlerFunc {
	t.Helper()
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/workspaces/ws1/config/model":
			*calls++
			*gotPaths = append(*gotPaths, "config/model")
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			*gotBody = body
			w.WriteHeader(modelStatus)
		case "/v1/workspaces/ws1/agent/update":
			*calls++
			*gotPaths = append(*gotPaths, "agent/update")
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			w.WriteHeader(updateStatus)
		default:
			http.NotFound(w, r)
		}
	}
}

// TestPermissionModeSuccess:skip=1/0 各切换一次,返回新按钮片段(状态
// 翻转),mock 收到 {"skip": bool}。
func TestPermissionModeSuccess(t *testing.T) {
	for _, tc := range []struct {
		form, wantLabel, wantSkipAttr string
		wantSkip                      bool
	}{
		{form: "skip=1", wantLabel: "⚡ 自主模式", wantSkipAttr: `data-skip="1"`, wantSkip: true},
		{form: "skip=0", wantLabel: "🛡 询问模式", wantSkipAttr: `data-skip="0"`, wantSkip: false},
	} {
		t.Run(tc.form, func(t *testing.T) {
			var gotSkip bool
			calls := 0
			setCrush(t, permModeMock(t, http.StatusOK, &gotSkip, &calls))

			rec := postForm(t, "/workspaces/ws1/permission-mode", tc.form)
			if rec.Code != http.StatusOK {
				t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusOK)
			}
			body := rec.Body.String()
			for _, want := range []string{
				`id="perm-toggle"`,
				tc.wantLabel,
				tc.wantSkipAttr,
				`hx-post="/workspaces/ws1/permission-mode"`,
			} {
				if !strings.Contains(body, want) {
					t.Fatalf("body missing %q", want)
				}
			}
			if calls != 1 {
				t.Fatalf("api calls = %d, want 1", calls)
			}
			if gotSkip != tc.wantSkip {
				t.Fatalf("mock got skip=%t, want %t", gotSkip, tc.wantSkip)
			}
		})
	}
}

// TestPermissionModeBadParam:skip 不是 0/1 时 400,不发上游请求。
func TestPermissionModeBadParam(t *testing.T) {
	for _, form := range []string{"skip=yes", "skip=", ""} {
		var gotSkip bool
		calls := 0
		setCrush(t, permModeMock(t, http.StatusOK, &gotSkip, &calls))

		rec := postForm(t, "/workspaces/ws1/permission-mode", form)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("form %q: status = %d, want %d", form, rec.Code, http.StatusBadRequest)
		}
		if !strings.Contains(rec.Body.String(), "参数错误") {
			t.Fatalf("form %q: body missing 参数错误", form)
		}
		if calls != 0 {
			t.Fatalf("form %q: api calls = %d, want 0", form, calls)
		}
	}
}

// TestPermissionModeUpstreamError:crush 返回 500 时路由 500 并带错误文案。
func TestPermissionModeUpstreamError(t *testing.T) {
	var gotSkip bool
	calls := 0
	setCrush(t, permModeMock(t, http.StatusInternalServerError, &gotSkip, &calls))

	rec := postForm(t, "/workspaces/ws1/permission-mode", "skip=1")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if !strings.Contains(rec.Body.String(), "切换权限模式失败") {
		t.Fatalf("body missing failure text: %q", rec.Body.String())
	}
	if calls != 1 {
		t.Fatalf("api calls = %d, want 1", calls)
	}
}

// TestModelSetSuccess:model_type=large/small 各一次,路由 200,mock 收到
// scope=1(workspace)+ 完整 model 对象,且按顺序先 config/model 后
// agent/update。
func TestModelSetSuccess(t *testing.T) {
	for _, tc := range []struct {
		form, wantType, wantProvider, wantModel string
	}{
		{form: "model_type=large&provider=moonshot&model=kimi-k2", wantType: "large", wantProvider: "moonshot", wantModel: "kimi-k2"},
		{form: "model_type=small&provider=anthropic&model=opus", wantType: "small", wantProvider: "anthropic", wantModel: "opus"},
	} {
		t.Run(tc.wantType, func(t *testing.T) {
			var got map[string]any
			var gotPaths []string
			calls := 0
			setCrush(t, modelSetMock(t, http.StatusOK, http.StatusOK, &got, &gotPaths, &calls))

			rec := postForm(t, "/workspaces/ws1/model", tc.form)
			if rec.Code != http.StatusOK {
				t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusOK)
			}
			if calls != 2 {
				t.Fatalf("api calls = %d, want 2", calls)
			}
			if len(gotPaths) != 2 || gotPaths[0] != "config/model" || gotPaths[1] != "agent/update" {
				t.Fatalf("call order = %v, want [config/model agent/update]", gotPaths)
			}
			if got["scope"] != float64(1) || got["model_type"] != tc.wantType {
				t.Fatalf("scope/model_type = %v/%v, want 1/%s", got["scope"], got["model_type"], tc.wantType)
			}
			model, ok := got["model"].(map[string]any)
			if !ok {
				t.Fatalf("model key missing or not an object: %v", got)
			}
			if model["model"] != tc.wantModel || model["provider"] != tc.wantProvider {
				t.Fatalf("model = %v, want {model:%s provider:%s}", model, tc.wantModel, tc.wantProvider)
			}
		})
	}
}

// TestModelSetBadParams:model_type 非法或 provider/model 缺失时 400,不发
// 上游请求。
func TestModelSetBadParams(t *testing.T) {
	for _, form := range []string{
		"model_type=huge&provider=moonshot&model=k3",
		"model_type=small&provider=&model=k3",
		"model_type=small&provider=moonshot&model=",
		"model_type=small",
	} {
		var got map[string]any
		var gotPaths []string
		calls := 0
		setCrush(t, modelSetMock(t, http.StatusOK, http.StatusOK, &got, &gotPaths, &calls))

		rec := postForm(t, "/workspaces/ws1/model", form)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("form %q: status = %d, want %d", form, rec.Code, http.StatusBadRequest)
		}
		if !strings.Contains(rec.Body.String(), "参数错误") {
			t.Fatalf("form %q: body missing 参数错误", form)
		}
		if calls != 0 {
			t.Fatalf("form %q: api calls = %d, want 0", form, calls)
		}
	}
}

// TestModelSetUpstreamError:crush 的 config/model 返回 500 时路由 500 并带
// 错误文案,且不再调用 agent/update。
func TestModelSetUpstreamError(t *testing.T) {
	var got map[string]any
	var gotPaths []string
	calls := 0
	setCrush(t, modelSetMock(t, http.StatusInternalServerError, http.StatusOK, &got, &gotPaths, &calls))

	rec := postForm(t, "/workspaces/ws1/model", "model_type=large&provider=moonshot&model=kimi-k2")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if !strings.Contains(rec.Body.String(), "切换模型失败") {
		t.Fatalf("body missing failure text: %q", rec.Body.String())
	}
	if calls != 1 || len(gotPaths) != 1 || gotPaths[0] != "config/model" {
		t.Fatalf("calls = %d paths = %v, want exactly one config/model call", calls, gotPaths)
	}
}

// TestModelSetUpdateError:config/model 成功但 agent/update 500 时路由 500
// 并带错误文案(配置已写入但重载失败,与 TUI 行为一致地上报错误)。
func TestModelSetUpdateError(t *testing.T) {
	var got map[string]any
	var gotPaths []string
	calls := 0
	setCrush(t, modelSetMock(t, http.StatusOK, http.StatusInternalServerError, &got, &gotPaths, &calls))

	rec := postForm(t, "/workspaces/ws1/model", "model_type=large&provider=moonshot&model=kimi-k2")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if !strings.Contains(rec.Body.String(), "切换模型失败") {
		t.Fatalf("body missing failure text: %q", rec.Body.String())
	}
	if calls != 2 || len(gotPaths) != 2 {
		t.Fatalf("calls = %d paths = %v, want config/model then agent/update", calls, gotPaths)
	}
}
