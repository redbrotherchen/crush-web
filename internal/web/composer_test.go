package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// composerMockHandler 构造发消息接口 mock:校验路径/方法,把请求体解码到
// gotMsg,写指定 status 并计数调用。
func composerMockHandler(gotMsg *crushapi.AgentMessage, status int, calls *int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/workspaces/ws1/agent" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		*calls++
		if gotMsg != nil {
			if err := json.NewDecoder(r.Body).Decode(gotMsg); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		}
		w.WriteHeader(status)
	}
}

// composerSettingsStub 构造设置区依赖的 5 个 GET 接口 mock;任一接口的
// status 非 0 时该接口返回对应错误(降级测试用)。
type composerSettingsStub struct {
	skip            bool
	skipStatus      int
	agentStatus     int
	providersStatus int
	smallStatus     int
	sessionsStatus  int
}

func (s composerSettingsStub) handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/workspaces/ws1/permissions/skip":
			if s.skipStatus != 0 {
				w.WriteHeader(s.skipStatus)
				return
			}
			fmt.Fprintf(w, `{"skip":%t}`, s.skip)
		case "/v1/workspaces/ws1/agent":
			if s.agentStatus != 0 {
				w.WriteHeader(s.agentStatus)
				return
			}
			_, _ = w.Write([]byte(`{"is_busy":false,"is_ready":true,"model":{"id":"kimi-k2","name":"Kimi K2","context_window":200000},"model_cfg":{"model":"kimi-k2","provider":"moonshot"}}`))
		case "/v1/workspaces/ws1/providers":
			if s.providersStatus != 0 {
				w.WriteHeader(s.providersStatus)
				return
			}
			_, _ = w.Write([]byte(`[{"id":"moonshot","name":"Moonshot","models":[{"id":"kimi-k2","name":"Kimi K2","context_window":200000},{"id":"k3","name":"Kimi K3","context_window":65536}]},{"id":"anthropic","name":"Anthropic","models":[{"id":"opus","name":"Claude Opus","context_window":200000}]}]`))
		case "/v1/workspaces/ws1/agent/default-small-model":
			if s.smallStatus != 0 {
				w.WriteHeader(s.smallStatus)
				return
			}
			_, _ = w.Write([]byte(`{"model":"k3","provider":"moonshot"}`))
		case "/v1/workspaces/ws1/sessions":
			if s.sessionsStatus != 0 {
				w.WriteHeader(s.sessionsStatus)
				return
			}
			_, _ = w.Write([]byte(`[{"id":"s1","title":"t1","prompt_tokens":10,"completion_tokens":20}]`))
		default:
			http.NotFound(w, r)
		}
	}
}

// TestComposerGetFragment:GET 片段渲染空 composer 表单,含 textarea/发送
// 按钮/正确 hx-post、hx-target、hx-swap;纯片段不含 base 壳。
func TestComposerGetFragment(t *testing.T) {
	setCrush(t, composerSettingsStub{}.handler())

	rec := get(t, "/workspaces/ws1/sessions/s1/composer")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`id="composer"`,
		`<textarea`,
		`name="prompt"`,
		`<button`,
		"btn-primary",
		`hx-post="/workspaces/ws1/sessions/s1/message"`,
		`hx-target="#composer"`,
		`hx-swap="outerHTML"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("fragment missing %q", want)
		}
	}
	for _, forbid := range []string{"<!DOCTYPE html>", `class="sidebar"`, "htmx.min.js"} {
		if strings.Contains(body, forbid) {
			t.Fatalf("fragment should not contain %q", forbid)
		}
	}
}

// TestComposerMessageSuccess:提交成功(202)后片段含已提交状态文案,
// textarea 清空;mock 收到 {"session_id","prompt"}。
func TestComposerMessageSuccess(t *testing.T) {
	var got crushapi.AgentMessage
	calls := 0
	setCrush(t, composerMockHandler(&got, http.StatusAccepted, &calls))

	rec := postForm(t, "/workspaces/ws1/sessions/s1/message", "prompt=Hello+crush")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{"已提交,等待回复…", "></textarea>"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q", want)
		}
	}
	if strings.Contains(body, "Hello crush") {
		t.Fatalf("prompt should be cleared after submit")
	}
	if calls != 1 {
		t.Fatalf("send calls = %d, want 1", calls)
	}
	if got.SessionID != "s1" || got.Prompt != "Hello crush" {
		t.Fatalf("mock got %+v, want {s1 Hello crush}", got)
	}
}

// TestComposerMessageEmptyPrompt:空/纯空白 prompt 不发请求(mock 0 调用),
// 片段内渲染校验错误卡片。
func TestComposerMessageEmptyPrompt(t *testing.T) {
	calls := 0
	setCrush(t, composerMockHandler(nil, http.StatusAccepted, &calls))

	for _, form := range []string{"prompt=", "prompt=%20%20", ""} {
		rec := postForm(t, "/workspaces/ws1/sessions/s1/message", form)
		if rec.Code != http.StatusOK {
			t.Fatalf("form %q: status = %d, want %d", form, rec.Code, http.StatusOK)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "请输入内容后再发送。") {
			t.Fatalf("form %q: body missing validation error", form)
		}
		if !strings.Contains(body, "error-card") {
			t.Fatalf("form %q: body missing error card", form)
		}
	}
	if calls != 0 {
		t.Fatalf("send calls = %d, want 0", calls)
	}
}

// TestComposerMessageTooLong:超 100k 字符不发请求,片段内渲染超长错误。
func TestComposerMessageTooLong(t *testing.T) {
	calls := 0
	setCrush(t, composerMockHandler(nil, http.StatusAccepted, &calls))

	long := strings.Repeat("a", maxPromptLength+1)
	rec := postForm(t, "/workspaces/ws1/sessions/s1/message", "prompt="+long)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "内容过长") {
		t.Fatalf("body missing length error")
	}
	if calls != 0 {
		t.Fatalf("send calls = %d, want 0", calls)
	}
}

// TestComposerMessageServerError:crush 返回 500 时片段保留原输入并显示
// 错误提示;mock 仍收到请求体。
func TestComposerMessageServerError(t *testing.T) {
	var got crushapi.AgentMessage
	calls := 0
	setCrush(t, composerMockHandler(&got, http.StatusInternalServerError, &calls))

	rec := postForm(t, "/workspaces/ws1/sessions/s1/message", "prompt=keep+me")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{"发送失败", "error-card", ">keep me</textarea>"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q", want)
		}
	}
	if calls != 1 {
		t.Fatalf("send calls = %d, want 1", calls)
	}
	if got.SessionID != "s1" || got.Prompt != "keep me" {
		t.Fatalf("mock got %+v, want {s1 keep me}", got)
	}
}

// TestComposerMessageUnreachable:crush 不可达时片段保留原输入并显示
// 连接错误提示。
func TestComposerMessageUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // 关掉后 api 指向的地址必然连不上
	old := api
	api = crushapi.New(url)
	t.Cleanup(func() { api = old })

	rec := postForm(t, "/workspaces/ws1/sessions/s1/message", "prompt=keep+me")
	if rec.Code != http.StatusOK {
		t.Fatalf("POST status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{"发送失败", "crush server 不可达", ">keep me</textarea>"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q", want)
		}
	}
}

// TestComposerSettingsRow:composer 片段含设置行——权限按钮(询问态)、
// context 圆环数据属性、模型选择器(optgroup 分组 + 当前值选中)、
// 30s 轮询触发。S(小模型)卡片已按需求移除,只保留 L 一张。
func TestComposerSettingsRow(t *testing.T) {
	setCrush(t, composerSettingsStub{}.handler())

	rec := get(t, "/workspaces/ws1/sessions/s1/composer")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"composer-settings",
		`id="perm-toggle"`,
		"🛡 询问模式",
		`data-skip="0"`,
		`hx-post="/workspaces/ws1/permission-mode"`,
		"every 30s",
		`id="ctx-ring"`,
		`data-used="30"`,
		`data-window="200000"`,
		`data-buffer="40000"`,
		`title="已用 30 / 上限 200000 · compact 阈值 40000 · 累计口径"`,
		`id="large-model-select"`,
		`<optgroup label="Moonshot">`,
		`<optgroup label="Anthropic">`,
		`value="anthropic|opus"`,
		// 自定义下拉:闭合按钮只显示模型名(无 provider 前缀),
		// 面板保留 provider 分组标题
		"cs-selectbox",
		`aria-haspopup="listbox"`,
		`role="listbox"`,
		`<span class="cs-btn-label"><span class="l-full">Kimi K2</span><span class="l-short">Kimi K2</span></span>`,
		`data-model="Kimi K2"`,
		`<span class="cs-pop-group">Moonshot</span>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q", want)
		}
	}
	if strings.Contains(body, `value="moonshot|opus"`) {
		t.Fatalf("option with provider from another group should not exist")
	}
	if strings.Contains(body, `id="small-model-select"`) {
		t.Fatalf("small model card should be removed")
	}
	if n := strings.Count(body, `value="moonshot|kimi-k2" selected`); n != 1 {
		t.Fatalf("large current selected count = %d, want 1", n)
	}
	if strings.Contains(body, `data-ws="ws1" disabled`) {
		t.Fatalf("selects should not be disabled when providers loaded")
	}
}

// TestComposerSettingsSkipOn:skip=true 时权限按钮显示自主模式。
func TestComposerSettingsSkipOn(t *testing.T) {
	setCrush(t, composerSettingsStub{skip: true}.handler())

	rec := get(t, "/workspaces/ws1/sessions/s1/composer")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{"⚡ 自主模式", `data-skip="1"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q", want)
		}
	}
}

// TestComposerProvidersFailDegrade:providers 与 permissions 接口失败时
// composer 仍 200,选择器降级为 disabled + 只显示当前值组,权限按钮隐藏。
func TestComposerProvidersFailDegrade(t *testing.T) {
	setCrush(t, composerSettingsStub{
		skipStatus:      http.StatusInternalServerError,
		providersStatus: http.StatusInternalServerError,
		sessionsStatus:  http.StatusInternalServerError,
	}.handler())

	rec := get(t, "/workspaces/ws1/sessions/s1/composer")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d (degrade must not 500)", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"composer-settings",
		`id="large-model-select" class="cs-select" data-kind="large" data-ws="ws1" disabled`,
		`<optgroup label="当前">`,
		`value="moonshot|kimi-k2" selected`,
		`aria-expanded="false" title="kimi-k2" disabled`, // 自定义按钮同步禁用,title 保留全名
		`<span class="cs-btn-label"><span class="l-full">kimi-k2</span><span class="l-short">kimi-k2</span></span>`, // 降级组模型名回落 ID
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q", want)
		}
	}
	if strings.Contains(body, `<button type="button" id="perm-toggle"`) {
		t.Fatalf("permission toggle should be hidden when skip lookup fails")
	}
	if strings.Contains(body, `id="ctx-ring"`) {
		t.Fatalf("ring should be hidden when sessions lookup fails")
	}
}

// TestComposerSettingsUnreachable:全部子接口不可达时 composer 仍 200,
// 设置行控件全部降级,消息表单本身不受影响。
func TestComposerSettingsUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	old := api
	api = crushapi.New(url)
	t.Cleanup(func() { api = old })

	rec := get(t, "/workspaces/ws1/sessions/s1/composer")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "composer-settings") {
		t.Fatalf("body missing settings row")
	}
	if strings.Contains(body, `<button type="button" id="perm-toggle"`) || strings.Contains(body, `id="ctx-ring"`) {
		t.Fatalf("perm toggle / ring should be hidden when crush unreachable")
	}
	if !strings.Contains(body, `hx-post="/workspaces/ws1/sessions/s1/message"`) {
		t.Fatalf("message form missing")
	}
}

// 窄屏短名:带路由前缀的模型 ID 只保留末段(手机端胶囊 ~110px,
// 完整名会被截成两个一模一样的 "credit/tra…")。
func TestShortModelName(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"credit/trae/deepseek-v4.1-flash", "deepseek-v4.1-flash"},
		{"Kimi K2", "Kimi K2"},
		{"kimi-k2", "kimi-k2"},
		{"", ""},
		{"trailing/", "trailing/"},
	} {
		if got := shortModelName(tc.in); got != tc.want {
			t.Errorf("shortModelName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
