package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// TestMaskParams:嵌套 map 与数组递归打码,敏感键值不泄漏,普通值保留。
func TestMaskParams(t *testing.T) {
	params := map[string]any{
		"command": "ls -la",
		"safe":    "visible",
		"apiKey":  "sk-secret-1",
		"nested": map[string]any{
			"access_token":  "tok-2",
			"client_secret": "sec-3",
			"plain":         "keep-me",
			"deeper":        map[string]any{"password": "pw-4"},
		},
		"items": []any{
			map[string]any{"Token": "tok-5", "label": "keep"},
			"plain-string",
			42,
			true,
		},
	}
	out := maskParams(params)
	for _, want := range []string{
		`"command":"ls -la"`,
		`"safe":"visible"`,
		`"plain":"keep-me"`,
		`"plain-string"`,
		"42",
		"true",
		"keep",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("maskParams output missing %q: %s", want, out)
		}
	}
	for _, forbid := range []string{"sk-secret-1", "tok-2", "sec-3", "pw-4", "tok-5"} {
		if strings.Contains(out, forbid) {
			t.Errorf("maskParams output leaks %q: %s", forbid, out)
		}
	}
	// 打码点:apiKey、access_token、client_secret、password、Token 共 5 处。
	if n := strings.Count(out, `"***"`); n != 5 {
		t.Errorf(`"***" count = %d, want 5: %s`, n, out)
	}
}

// TestMaskParamsCaseInsensitive:键名大小写混合同样命中打码。
func TestMaskParamsCaseInsensitive(t *testing.T) {
	out := maskParams(map[string]any{
		"API_KEY":     "v1",
		"SecretToken": "v2",
		"PASSWORD":    "v3",
		"UserName":    "bob",
		"command":     "echo hi",
	})
	for _, forbid := range []string{"v1", "v2", "v3"} {
		if strings.Contains(out, forbid) {
			t.Errorf("maskParams output leaks %q: %s", forbid, out)
		}
	}
	for _, want := range []string{`"UserName":"bob"`, `"command":"echo hi"`} {
		if !strings.Contains(out, want) {
			t.Errorf("maskParams output missing %q: %s", want, out)
		}
	}
	if n := strings.Count(out, `"***"`); n != 3 {
		t.Errorf(`"***" count = %d, want 3: %s`, n, out)
	}
}

// TestMaskParamsTruncate:超过 500 字符截断,多字节字符不切坏,未超限
// 原样输出。
func TestMaskParamsTruncate(t *testing.T) {
	ascii := strings.Repeat("x", 600)
	out := maskParams(map[string]any{"long": ascii})
	if len(out) != maxParamsDisplayLen {
		t.Errorf("len = %d, want %d", len(out), maxParamsDisplayLen)
	}

	cjk := strings.Repeat("中", 300) // 900 字节,截断必须落在合法 UTF-8 边界
	out = maskParams(map[string]any{"long": cjk})
	if len(out) > maxParamsDisplayLen {
		t.Errorf("len = %d > %d", len(out), maxParamsDisplayLen)
	}
	if !utf8.ValidString(out) {
		t.Errorf("truncated output not valid UTF-8: %q", out)
	}

	if short := maskParams(map[string]any{"a": "b"}); short != `{"a":"b"}` {
		t.Errorf("short output = %q, want %q", short, `{"a":"b"}`)
	}
	if null := maskParams(nil); null != "null" {
		t.Errorf("nil output = %q, want %q", null, "null")
	}
}

// TestApprovalCardPermission:permission payload 渲染卡片,含工具名/描述/
// 路径/打码参数摘要与全部隐藏字段,秘密值只出现在 params_json 隐藏字段。
func TestApprovalCardPermission(t *testing.T) {
	payload := `{"id":"p1","session_id":"s1","tool_call_id":"tc1","tool_name":"bash","description":"Run ls","action":"allow","params":{"command":"ls -la","api_key":"sk-123","nested":{"token":"tok-9"}},"path":"/home/user/proj"}`
	rec := postForm(t, "/workspaces/ws1/sessions/s1/approval-card", "payload="+url.QueryEscape(payload))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"bash",
		"Run ls",
		"/home/user/proj",
		`name="id" value="p1"`,
		`name="session_id" value="s1"`,
		`name="tool_call_id" value="tc1"`,
		`name="tool_name" value="bash"`,
		`name="description" value="Run ls"`,
		`name="action" value="allow"`,
		`name="path" value="/home/user/proj"`,
		`name="params_json" value=`,
		`name="grant" value="allow"`,
		`name="grant" value="deny"`,
		`hx-post="/workspaces/ws1/permissions/grant"`,
		`hx-swap="outerHTML"`,
		"批准",
		"拒绝",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
	if strings.Contains(body, "<!DOCTYPE") {
		t.Fatalf("fragment should not contain DOCTYPE")
	}
	// 打码:api_key 与嵌套 token 两处显示 ***;原始秘密只出现在隐藏字段。
	if n := strings.Count(body, "***"); n != 2 {
		t.Fatalf(`"***" count = %d, want 2: %s`, n, body)
	}
	for _, secret := range []string{"sk-123", "tok-9"} {
		if n := strings.Count(body, secret); n != 1 {
			t.Fatalf("%q count = %d, want 1 (hidden params_json only): %s", secret, n, body)
		}
	}
	pre := body[strings.Index(body, `<pre class="approval-params">`):]
	pre = pre[:strings.Index(pre, "</pre>")]
	for _, secret := range []string{"sk-123", "tok-9"} {
		if strings.Contains(pre, secret) {
			t.Fatalf("displayed params leak %q: %s", secret, pre)
		}
	}
}

// TestApprovalCardQuestion:question payload 渲染四种题型控件,提交/取消
// 分别指向 answer/cancel 路由。
func TestApprovalCardQuestion(t *testing.T) {
	payload := `{"id":"b1","session_id":"s1","tool_call_id":"tc2","confirm_title":"确认操作","confirm_description":"请确认以下问题","questions":[
		{"id":"q1","type":"yes_no","label":"继续?","question":"是否继续执行"},
		{"id":"q2","type":"single_choice","label":"选择方案","question":"选哪个?","choices":[{"id":"c1","label":"方案一","description":"A"},{"id":"c2","label":"方案二"}]},
		{"id":"q3","type":"multi_choice","label":"多选","choices":[{"id":"m1","label":"甲"},{"id":"m2","label":"乙"}]},
		{"id":"q4","type":"free_text","label":"补充说明","question":"请输入说明"}
	]}`
	rec := postForm(t, "/workspaces/ws1/sessions/s1/approval-card", "payload="+url.QueryEscape(payload))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"确认操作",
		"请确认以下问题",
		"继续?",
		"是否继续执行",
		"选哪个?",
		"方案一",
		"方案二",
		"多选",
		"甲",
		"乙",
		"补充说明",
		"请输入说明",
		`name="batch_request_id" value="b1"`,
		`name="qid.0" value="q1"`,
		`name="qtype.0" value="yes_no"`,
		`name="q.0" value="yes"`,
		`name="q.0" value="no"`,
		`value="yes" checked`,
		`name="qid.1" value="q2"`,
		`name="qtype.1" value="single_choice"`,
		`name="q.1" value="c1"`,
		`name="q.1" value="c2"`,
		`name="qid.2" value="q3"`,
		`name="qtype.2" value="multi_choice"`,
		`name="q.2" value="m1"`,
		`name="q.2" value="m2"`,
		`name="qid.3" value="q4"`,
		`name="qtype.3" value="free_text"`,
		`type="text" name="q.3"`,
		`hx-post="/workspaces/ws1/questions/answer"`,
		`hx-post="/workspaces/ws1/questions/cancel"`,
		"提交",
		"取消",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
	// 控件数量:yes_no 2 个 radio + single_choice 2 个 radio;checkbox 2 个;
	// text 1 个;两个表单各带一次 outerHTML。
	if n := strings.Count(body, `type="radio"`); n != 4 {
		t.Fatalf(`type="radio" count = %d, want 4`, n)
	}
	if n := strings.Count(body, `type="checkbox"`); n != 2 {
		t.Fatalf(`type="checkbox" count = %d, want 2`, n)
	}
	if n := strings.Count(body, `type="text"`); n != 1 {
		t.Fatalf(`type="text" count = %d, want 1`, n)
	}
	if n := strings.Count(body, `hx-swap="outerHTML"`); n != 2 {
		t.Fatalf(`hx-swap="outerHTML" count = %d, want 2`, n)
	}
}

// TestApprovalCardInvalidPayload:畸形 payload(含 questions 键但类型错)
// 返回 200 错误小卡片,不 500。
func TestApprovalCardInvalidPayload(t *testing.T) {
	for _, payload := range []string{"", "not-json", `{"id":1`, `{"questions":"nope"}`} {
		rec := postForm(t, "/workspaces/ws1/sessions/s1/approval-card", "payload="+url.QueryEscape(payload))
		if rec.Code != http.StatusOK {
			t.Fatalf("payload %q: status = %d, want %d", payload, rec.Code, http.StatusOK)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "审批数据异常,请在 TUI 处理") {
			t.Fatalf("payload %q: body missing error text: %s", payload, body)
		}
		if strings.Contains(body, "<!DOCTYPE") {
			t.Fatalf("payload %q: fragment should not contain DOCTYPE", payload)
		}
	}
}

// TestApprovalGrantAllow:批准表单原样回传 permission 并带 action=allow,
// 响应「已批准」。
func TestApprovalGrantAllow(t *testing.T) {
	var got crushapi.PermissionGrant
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/workspaces/ws1/permissions/grant" {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"resolved":true}`)
	})
	form := "id=p1&session_id=s1&tool_call_id=tc1&tool_name=bash&description=Run+ls&action=allow&path=/tmp/x&params_json=" +
		url.QueryEscape(`{"command":"ls","api_key":"sec"}`) + "&grant=allow"
	rec := postForm(t, "/workspaces/ws1/permissions/grant", form)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if strings.Contains(rec.Body.String(), "已批准") {
		t.Fatalf("result card must not stay visible: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("HX-Trigger"), "已批准") {
		t.Fatalf("HX-Trigger missing approve notice: %q", rec.Header().Get("HX-Trigger"))
	}
	if got.Action != "allow" {
		t.Errorf("grant action = %q, want %q", got.Action, "allow")
	}
	p := got.Permission
	if p.ID != "p1" || p.SessionID != "s1" || p.ToolCallID != "tc1" ||
		p.ToolName != "bash" || p.Description != "Run ls" || p.Action != "allow" || p.Path != "/tmp/x" {
		t.Errorf("permission not echoed: %+v", p)
	}
	params, ok := p.Params.(map[string]any)
	if !ok {
		t.Fatalf("params type = %T, want map[string]any", p.Params)
	}
	if !reflect.DeepEqual(params, map[string]any{"command": "ls", "api_key": "sec"}) {
		t.Errorf("params = %v, want %v", params, map[string]any{"command": "ls", "api_key": "sec"})
	}
}

// TestApprovalGrantDeny:拒绝表单 action=deny,响应「已拒绝」。
func TestApprovalGrantDeny(t *testing.T) {
	var got crushapi.PermissionGrant
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/workspaces/ws1/permissions/grant" {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fmt.Fprint(w, `{"resolved":true}`)
	})
	form := "id=p1&session_id=s1&tool_call_id=tc1&tool_name=bash&description=Run+ls&action=allow&path=&grant=deny"
	rec := postForm(t, "/workspaces/ws1/permissions/grant", form)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if strings.Contains(rec.Body.String(), "已拒绝") {
		t.Fatalf("result card must not stay visible: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("HX-Trigger"), "已拒绝") {
		t.Fatalf("HX-Trigger missing deny notice: %q", rec.Header().Get("HX-Trigger"))
	}
	if got.Action != "deny" {
		t.Errorf("grant action = %q, want %q", got.Action, "deny")
	}
}

// TestApprovalGrantResolvedFalse:crush 返回 resolved=false(已被其他客户
// 端处理)视为成功,文案「已被其他客户端处理」。
func TestApprovalGrantResolvedFalse(t *testing.T) {
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"resolved":false}`)
	})
	rec := postForm(t, "/workspaces/ws1/permissions/grant", "grant=allow")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if strings.Contains(rec.Body.String(), "已被其他客户端处理") {
		t.Fatalf("resolved card must not stay visible: %s", rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("HX-Trigger"), "已被其他客户端处理") {
		t.Fatalf("HX-Trigger missing resolved notice: %q", rec.Header().Get("HX-Trigger"))
	}
}

// TestApprovalGrantCrushError:crush 500 时返回错误片段(200),不 500。
func TestApprovalGrantCrushError(t *testing.T) {
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"message":"boom"}`)
	})
	rec := postForm(t, "/workspaces/ws1/permissions/grant", "grant=allow")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{"error-card", "boom"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

// TestApprovalGrantInvalidAction:非 allow/deny 的 grant 值不调 crush,
// 返回错误片段。
func TestApprovalGrantInvalidAction(t *testing.T) {
	calls := 0
	setCrush(t, func(w http.ResponseWriter, r *http.Request) { calls++ })
	rec := postForm(t, "/workspaces/ws1/permissions/grant", "grant=banana")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "无效的审批操作") {
		t.Fatalf("body missing invalid-action text: %s", rec.Body.String())
	}
	if calls != 0 {
		t.Fatalf("crush calls = %d, want 0", calls)
	}
}

// TestApprovalAnswer:四种 qtype 的表单值映射到 QuestionResponse
// (mock 校验收到的 body)。
func TestApprovalAnswer(t *testing.T) {
	cases := []struct {
		name  string
		form  string
		check func(t *testing.T, got crushapi.QuestionAnswer)
	}{
		{
			name: "yes_no yes",
			form: "batch_request_id=b1&qid.0=q1&qtype.0=yes_no&q.0=yes",
			check: func(t *testing.T, got crushapi.QuestionAnswer) {
				r := approvalRespAt(t, got, 0)
				if r.Yes == nil || !*r.Yes {
					t.Errorf("yes_no yes: Yes = %v, want true", r.Yes)
				}
				if r.SelectedIDs != nil || r.FillInText != "" {
					t.Errorf("yes_no yes: unexpected fields: %+v", r)
				}
			},
		},
		{
			name: "yes_no no",
			form: "batch_request_id=b1&qid.0=q1&qtype.0=yes_no&q.0=no",
			check: func(t *testing.T, got crushapi.QuestionAnswer) {
				r := approvalRespAt(t, got, 0)
				if r.Yes == nil || *r.Yes {
					t.Errorf("yes_no no: Yes = %v, want false", r.Yes)
				}
			},
		},
		{
			name: "single_choice",
			form: "batch_request_id=b1&qid.0=q2&qtype.0=single_choice&q.0=c2",
			check: func(t *testing.T, got crushapi.QuestionAnswer) {
				r := approvalRespAt(t, got, 0)
				if !reflect.DeepEqual(r.SelectedIDs, []string{"c2"}) {
					t.Errorf("single_choice: SelectedIDs = %v, want [c2]", r.SelectedIDs)
				}
				if r.Yes != nil || r.FillInText != "" {
					t.Errorf("single_choice: unexpected fields: %+v", r)
				}
			},
		},
		{
			name: "multi_choice",
			form: "batch_request_id=b1&qid.0=q3&qtype.0=multi_choice&q.0=a&q.0=b&q.0=c",
			check: func(t *testing.T, got crushapi.QuestionAnswer) {
				r := approvalRespAt(t, got, 0)
				if !reflect.DeepEqual(r.SelectedIDs, []string{"a", "b", "c"}) {
					t.Errorf("multi_choice: SelectedIDs = %v, want [a b c]", r.SelectedIDs)
				}
			},
		},
		{
			name: "free_text",
			form: "batch_request_id=b1&qid.0=q4&qtype.0=free_text&q.0=hello+world",
			check: func(t *testing.T, got crushapi.QuestionAnswer) {
				r := approvalRespAt(t, got, 0)
				if r.FillInText != "hello world" {
					t.Errorf("free_text: FillInText = %q, want %q", r.FillInText, "hello world")
				}
			},
		},
		{
			name: "multiple questions in order",
			form: "batch_request_id=b1&qid.0=q1&qtype.0=yes_no&q.0=yes&qid.1=q3&qtype.1=multi_choice&q.1=x&q.1=y&qid.2=q4&qtype.2=free_text&q.2=note",
			check: func(t *testing.T, got crushapi.QuestionAnswer) {
				if len(got.Responses) != 3 {
					t.Fatalf("responses len = %d, want 3", len(got.Responses))
				}
				if got.Responses[0].QuestionID != "q1" || got.Responses[0].Yes == nil || !*got.Responses[0].Yes {
					t.Errorf("response 0 = %+v, want q1 yes=true", got.Responses[0])
				}
				if got.Responses[1].QuestionID != "q3" ||
					!reflect.DeepEqual(got.Responses[1].SelectedIDs, []string{"x", "y"}) {
					t.Errorf("response 1 = %+v, want q3 [x y]", got.Responses[1])
				}
				if got.Responses[2].QuestionID != "q4" || got.Responses[2].FillInText != "note" {
					t.Errorf("response 2 = %+v, want q4 note", got.Responses[2])
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got crushapi.QuestionAnswer
			setCrush(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/workspaces/ws1/questions/answer" {
					http.NotFound(w, r)
					return
				}
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					http.Error(w, err.Error(), http.StatusBadRequest)
					return
				}
				w.WriteHeader(http.StatusOK)
			})
			rec := postForm(t, "/workspaces/ws1/questions/answer", tc.form)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if !strings.Contains(rec.Header().Get("HX-Trigger"), "已提交答案") {
				t.Fatalf("HX-Trigger missing submit notice: %q", rec.Header().Get("HX-Trigger"))
			}
			if got.BatchRequestID != "b1" {
				t.Errorf("batch_request_id = %q, want %q", got.BatchRequestID, "b1")
			}
			tc.check(t, got)
		})
	}
}

// TestApprovalAnswerCrushError:crush 500 时返回错误片段。
func TestApprovalAnswerCrushError(t *testing.T) {
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"message":"boom"}`)
	})
	rec := postForm(t, "/workspaces/ws1/questions/answer", "batch_request_id=b1")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{"error-card", "boom"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

// TestApprovalCancel:取消表单回传 batch_request_id,响应「已取消」。
func TestApprovalCancel(t *testing.T) {
	var gotBatch string
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/workspaces/ws1/questions/cancel" {
			http.NotFound(w, r)
			return
		}
		var body struct {
			BatchRequestID string `json:"batch_request_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gotBatch = body.BatchRequestID
		w.WriteHeader(http.StatusOK)
	})
	rec := postForm(t, "/workspaces/ws1/questions/cancel", "batch_request_id=b1")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Header().Get("HX-Trigger"), "已取消") {
		t.Fatalf("HX-Trigger missing cancel notice: %q", rec.Header().Get("HX-Trigger"))
	}
	if gotBatch != "b1" {
		t.Errorf("batch_request_id = %q, want %q", gotBatch, "b1")
	}
}

// TestApprovalCancelCrushError:crush 500 时返回错误片段。
func TestApprovalCancelCrushError(t *testing.T) {
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"message":"boom"}`)
	})
	rec := postForm(t, "/workspaces/ws1/questions/cancel", "batch_request_id=b1")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{"error-card", "boom"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

// approvalRespAt 取第 i 个响应,越界直接失败。
func approvalRespAt(t *testing.T, got crushapi.QuestionAnswer, i int) crushapi.QuestionResponse {
	t.Helper()
	if len(got.Responses) <= i {
		t.Fatalf("responses len = %d, want > %d", len(got.Responses), i)
	}
	return got.Responses[i]
}
