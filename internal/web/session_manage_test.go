package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// manageMock 构造会话管理路由的 mock(crush 的 /v1/workspaces/{id}/sessions
// /{sid}):GET 回显给定会话,PUT 记录请求体并回显,DELETE 记 200;ops 按
// 调用顺序记录 "get"/"put"/"del"。
func manageMock(sess crushapi.Session) (http.HandlerFunc, *[]string, *crushapi.Session) {
	var ops []string
	var putBody crushapi.Session
	h := func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			ops = append(ops, "get")
			json.NewEncoder(w).Encode(sess)
		case http.MethodPut:
			ops = append(ops, "put")
			if err := json.NewDecoder(r.Body).Decode(&putBody); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			json.NewEncoder(w).Encode(putBody)
		case http.MethodDelete:
			ops = append(ops, "del")
			w.WriteHeader(http.StatusOK)
		default:
			http.NotFound(w, r)
		}
	}
	return h, &ops, &putBody
}

// postDelete 以 POST 发起删除请求,可携带 HX-Current-URL 模拟 htmx 提交
// 时所在的页面(为空则不带头);始终带 HX-Request 头(htmx 提交特征)。
func postDelete(t *testing.T, target, currentURL string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(""))
	req.Header.Set("HX-Request", "true")
	if currentURL != "" {
		req.Header.Set("HX-Current-URL", currentURL)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// TestSessionManageMenu:菜单 GET 渲染会话管理菜单片段:⋯ 按钮、重命名
// (输入框预填当前标题)、删除(二次确认按钮),两个表单 hx-post 到 T19 路
// 由并以 outerHTML 替换整个菜单(hx-target="closest .sess-menu")。
func TestSessionManageMenu(t *testing.T) {
	h, _, _ := manageMock(crushapi.Session{ID: "s1", Title: "原标题", MessageCount: 7})
	setCrush(t, h)

	rec := get(t, "/workspaces/ws1/sessions/s1/manage-menu")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<details class="sess-menu"`,
		`<summary class="sess-menu-btn"`,
		`value="原标题"`,
		`name="title"`,
		"重命名",
		"删除",
		"确认删除",
		"保存",
		"取消",
		`hx-post="/workspaces/ws1/sessions/s1/rename"`,
		`hx-post="/workspaces/ws1/sessions/s1/delete"`,
		`hx-target="closest .sess-menu"`,
		`hx-swap="outerHTML"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("menu fragment missing %q", want)
		}
	}
}

// TestSessionManageMenuTitleFallback:GetSession 失败(如 crush 不可达)时
// 菜单仍 200 渲染,重命名输入框预填 sid,动作可用。
func TestSessionManageMenuTitleFallback(t *testing.T) {
	setCrush(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })

	rec := get(t, "/workspaces/ws1/sessions/s1/manage-menu")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`value="s1"`,
		`hx-post="/workspaces/ws1/sessions/s1/rename"`,
		`hx-post="/workspaces/ws1/sessions/s1/delete"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("menu fragment missing %q", want)
		}
	}
}

// TestSessionRename:重命名成功——先 GetSession 拿全量再 UpdateSession 回
// 传(调用序 get→put),PUT body 只改 Title、其余字段(含 todos)原样,响应
// 带 HX-Refresh:true 全页刷新。
func TestSessionRename(t *testing.T) {
	const todo = `{"content":"fix model switch","status":"in_progress","active_form":"x"}`
	h, ops, putBody := manageMock(crushapi.Session{
		ID: "s1", Title: "旧标题", MessageCount: 7, IsBusy: true,
		Todos: []json.RawMessage{json.RawMessage(todo)},
	})
	setCrush(t, h)

	form := url.Values{"title": {"新标题"}}.Encode()
	rec := postForm(t, "/workspaces/ws1/sessions/s1/rename", form)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Header().Get("HX-Refresh") != "true" {
		t.Fatalf("HX-Refresh = %q, want %q", rec.Header().Get("HX-Refresh"), "true")
	}
	if len(*ops) != 2 || (*ops)[0] != "get" || (*ops)[1] != "put" {
		t.Fatalf("api call sequence = %v, want [get put]", *ops)
	}
	if putBody.Title != "新标题" {
		t.Fatalf("PUT title = %q, want %q", putBody.Title, "新标题")
	}
	if putBody.ID != "s1" || putBody.MessageCount != 7 || !putBody.IsBusy {
		t.Fatalf("PUT body = %+v, want full session with only Title changed", putBody)
	}
	if len(putBody.Todos) != 1 || string(putBody.Todos[0]) != todo {
		t.Fatalf("PUT todos = %s, want original todo preserved", putBody.Todos)
	}
}

// TestSessionRenameTrimsTitle:表单 title 首尾空白在 trim 后提交。
func TestSessionRenameTrimsTitle(t *testing.T) {
	h, _, putBody := manageMock(crushapi.Session{ID: "s1", Title: "旧"})
	setCrush(t, h)

	form := url.Values{"title": {"  新标题  "}}.Encode()
	rec := postForm(t, "/workspaces/ws1/sessions/s1/rename", form)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if putBody.Title != "新标题" {
		t.Fatalf("PUT title = %q, want trimmed %q", putBody.Title, "新标题")
	}
}

// TestSessionRenameEmptyTitle:空 title(含纯空白)直接 400 并给出提示,
// 不发起任何 API 调用。
func TestSessionRenameEmptyTitle(t *testing.T) {
	calls := 0
	setCrush(t, func(w http.ResponseWriter, r *http.Request) { calls++ })

	for _, form := range []string{"title=", url.Values{"title": {"   "}}.Encode()} {
		rec := postForm(t, "/workspaces/ws1/sessions/s1/rename", form)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("empty title form %q: status = %d, want %d", form, rec.Code, http.StatusBadRequest)
		}
		if !strings.Contains(rec.Body.String(), "标题不能为空") {
			t.Fatalf("empty title form %q: body = %q, want 标题不能为空 hint", form, rec.Body.String())
		}
	}
	if calls != 0 {
		t.Fatalf("api calls = %d, want 0", calls)
	}
}

// TestSessionRenameGetError:GetSession 失败时渲染菜单片段内错误,重命名
// 输入展开并保留已输入标题,无 HX-Refresh。
func TestSessionRenameGetError(t *testing.T) {
	setCrush(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })

	form := url.Values{"title": {"新标题"}}.Encode()
	rec := postForm(t, "/workspaces/ws1/sessions/s1/rename", form)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Header().Get("HX-Refresh") != "" {
		t.Fatalf("HX-Refresh = %q, want empty", rec.Header().Get("HX-Refresh"))
	}
	body := rec.Body.String()
	for _, want := range []string{
		`<details class="sess-menu" open`,
		`<details class="sess-rename" open`,
		`value="新标题"`,
		"重命名失败",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("error fragment missing %q", want)
		}
	}
}

// TestSessionRenamePutError:GetSession 成功但 UpdateSession 失败时同样
// 渲染片段内错误并保留输入。
func TestSessionRenamePutError(t *testing.T) {
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			json.NewEncoder(w).Encode(crushapi.Session{ID: "s1", Title: "旧标题"})
			return
		}
		http.Error(w, "boom", http.StatusInternalServerError)
	})

	form := url.Values{"title": {"新标题"}}.Encode()
	rec := postForm(t, "/workspaces/ws1/sessions/s1/rename", form)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"重命名失败",
		`value="新标题"`,
		`<details class="sess-rename" open`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("error fragment missing %q", want)
		}
	}
}

// TestSessionDelete:删除成功(当前不在该会话页)返回 HX-Refresh:true 全页
// 刷新,DELETE 恰好调用一次。
func TestSessionDelete(t *testing.T) {
	h, ops, _ := manageMock(crushapi.Session{ID: "s1"})
	setCrush(t, h)

	rec := postForm(t, "/workspaces/ws1/sessions/s1/delete", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Header().Get("HX-Refresh") != "true" {
		t.Fatalf("HX-Refresh = %q, want %q", rec.Header().Get("HX-Refresh"), "true")
	}
	if len(*ops) != 1 || (*ops)[0] != "del" {
		t.Fatalf("api calls = %v, want [del]", *ops)
	}
}

// TestSessionDeleteCurrent:删除当前正在浏览的会话(HX-Current-URL 落在该
// 会话页面路径下,含子路径/带 query/完整 URL)时返回 HX-Redirect 让 htmx
// 整页跳回会话列表(htmx 透明跟随 302 但地址栏不变,故不用 302);无
// HX-Refresh、无 Location。
func TestSessionDeleteCurrent(t *testing.T) {
	cases := []struct {
		name string
		url  string
	}{
		{"session page", "/workspaces/ws1/sessions/s1"},
		{"session subpage", "http://localhost:8080/workspaces/ws1/sessions/s1/files"},
		{"with query", "/workspaces/ws1/sessions/s1?x=1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			setCrush(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

			rec := postDelete(t, "/workspaces/ws1/sessions/s1/delete", c.url)
			if rec.Code != http.StatusOK {
				t.Fatalf("current url %q: status = %d, want %d", c.url, rec.Code, http.StatusOK)
			}
			if loc := rec.Header().Get("HX-Redirect"); loc != "/workspaces/ws1/sessions" {
				t.Fatalf("current url %q: HX-Redirect = %q, want %q", c.url, loc, "/workspaces/ws1/sessions")
			}
			if rec.Header().Get("HX-Refresh") != "" {
				t.Fatalf("current url %q: HX-Refresh = %q, want empty", c.url, rec.Header().Get("HX-Refresh"))
			}
		})
	}
}

// TestSessionDeleteCurrentNonHTMX:非 htmx 请求(无 HX-Request 头)删除
// 当前会话时回退 302 到会话列表。
func TestSessionDeleteCurrentNonHTMX(t *testing.T) {
	setCrush(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

	req := httptest.NewRequest(http.MethodPost, "/workspaces/ws1/sessions/s1/delete", strings.NewReader(""))
	req.Header.Set("HX-Current-URL", "/workspaces/ws1/sessions/s1")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if loc := rec.Header().Get("Location"); loc != "/workspaces/ws1/sessions" {
		t.Fatalf("Location = %q, want %q", loc, "/workspaces/ws1/sessions")
	}
}

// TestSessionDeleteNotCurrent:删除时正浏览其他会话页/非会话页(或没有
// HX-Current-URL)时走 HX-Refresh,不 302。
func TestSessionDeleteNotCurrent(t *testing.T) {
	for _, u := range []string{
		"/workspaces/ws1/sessions/s2",
		"/workspaces/ws1/sessions",
		"/workspaces/ws1/sessions/s1x", // 前缀相似但不是本会话
		"/",
		"",
	} {
		setCrush(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

		rec := postDelete(t, "/workspaces/ws1/sessions/s1/delete", u)
		if rec.Code != http.StatusOK {
			t.Fatalf("current url %q: status = %d, want %d", u, rec.Code, http.StatusOK)
		}
		if rec.Header().Get("HX-Refresh") != "true" {
			t.Fatalf("current url %q: HX-Refresh = %q, want true", u, rec.Header().Get("HX-Refresh"))
		}
	}
}

// TestSessionDeleteError:删除失败渲染菜单片段内错误,删除确认保持展开。
func TestSessionDeleteError(t *testing.T) {
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})

	rec := postForm(t, "/workspaces/ws1/sessions/s1/delete", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Header().Get("HX-Refresh") != "" {
		t.Fatalf("HX-Refresh = %q, want empty", rec.Header().Get("HX-Refresh"))
	}
	body := rec.Body.String()
	for _, want := range []string{
		"删除失败",
		`<details class="sess-menu" open`,
		`<details class="sess-del" open`,
		"确认删除",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("error fragment missing %q", want)
		}
	}
}
