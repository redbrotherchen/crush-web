package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// setCrush 把包级 api 指向 mock crush server,测试结束自动关闭并还原。
func setCrush(t *testing.T, handle http.HandlerFunc) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(handle)
	t.Cleanup(srv.Close)
	old := api
	api = crushapi.New(srv.URL)
	t.Cleanup(func() { api = old })
	return srv
}

// postForm 以表单编码 POST 到 mux,返回响应。
func postForm(t *testing.T, target, form string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(form))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// sessionsMockHandler 构造响应会话列表与 workspace 列表的 mock 分发。
func sessionsMockHandler(sessions []crushapi.Session, workspaces []crushapi.Workspace) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/workspaces/ws1/sessions":
			json.NewEncoder(w).Encode(sessions)
		case "/v1/workspaces":
			json.NewEncoder(w).Encode(workspaces)
		default:
			http.NotFound(w, r)
		}
	}
}

// TestSessionsListRender:列表页渲染 title/消息数/busy 徽标/本地时区时间,
// 按 UpdatedAt 倒序,顶栏显示 workspace 名,项链接指向 T08 会话页路由。
func TestSessionsListRender(t *testing.T) {
	sessions := []crushapi.Session{
		{ID: "s-old", Title: "Old session", MessageCount: 5, UpdatedAt: 1000},
		{ID: "s-new", Title: "Busy session", MessageCount: 12, IsBusy: true, UpdatedAt: 3000},
		{ID: "s-mid", Title: "Mid session", MessageCount: 7, UpdatedAt: 2000},
	}
	setCrush(t, sessionsMockHandler(sessions, []crushapi.Workspace{{ID: "ws1", Path: "/home/user/proj"}}))

	rec := get(t, "/workspaces/ws1/sessions")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"<title>Sessions · Crush</title>",
		"Old session",
		"Busy session",
		"Mid session",
		"12 条消息",
		"5 条消息",
		`href="/workspaces/ws1/sessions/s-new"`,
		`href="/workspaces/ws1/sessions/s-mid"`,
		`href="/workspaces/ws1/sessions/s-old"`,
		`<span class="badge badge-busy">运行中</span>`,
		"proj", // topbar workspace 名 = filepath.Base(path)
		`action="/workspaces/ws1/sessions"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q", want)
		}
	}
	if n := strings.Count(body, "badge-busy"); n != 1 {
		t.Fatalf("badge-busy count = %d, want 1", n)
	}

	// 倒序:新会话(s-new)在前,旧会话(s-old)在后。
	idx := map[string]int{}
	for _, id := range []string{"s-new", "s-mid", "s-old"} {
		idx[id] = strings.Index(body, "/sessions/"+id)
	}
	if idx["s-new"] == -1 || idx["s-mid"] == -1 || idx["s-old"] == -1 {
		t.Fatalf("session links missing: %v", idx)
	}
	if !(idx["s-new"] < idx["s-mid"] && idx["s-mid"] < idx["s-old"]) {
		t.Fatalf("sessions not sorted by UpdatedAt desc, link order: %v", idx)
	}

	// 时间格式:本地时区 "01-02 15:04"。
	for _, s := range sessions {
		want := time.Unix(s.UpdatedAt, 0).Local().Format("01-02 15:04")
		if !strings.Contains(body, want) {
			t.Fatalf("body missing formatted time %q", want)
		}
	}
}

// TestSessionsListFragment:HTMX 局部刷新(HX-Request)只返回 content 片段,
// 不含 base 壳。
func TestSessionsListFragment(t *testing.T) {
	sessions := []crushapi.Session{{ID: "s1", Title: "Frag session", MessageCount: 3, UpdatedAt: 9000}}
	setCrush(t, sessionsMockHandler(sessions, nil))

	req := httptest.NewRequest(http.MethodGet, "/workspaces/ws1/sessions", nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("GET fragment status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, forbid := range []string{"<!DOCTYPE html>", `class="sidebar"`, "htmx.min.js"} {
		if strings.Contains(body, forbid) {
			t.Fatalf("fragment should not contain %q", forbid)
		}
	}
	if !strings.Contains(body, "Frag session") {
		t.Fatalf("fragment missing session content")
	}
}

// TestSessionsCreate:POST 新建成功 303 重定向到新会话页,Location 指向
// T08 路由;mock 收到表单 title。
func TestSessionsCreate(t *testing.T) {
	var gotTitle string
	created := 0
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/workspaces/ws1/sessions" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		created++
		var body struct {
			Title string `json:"title"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		gotTitle = body.Title
		fmt.Fprintf(w, `{"id":"s-new","title":%q}`, body.Title)
	})

	rec := postForm(t, "/workspaces/ws1/sessions", "title=My+Session")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST status = %d, want %d (Location %q)", rec.Code, http.StatusSeeOther, rec.Header().Get("Location"))
	}
	if loc := rec.Header().Get("Location"); loc != "/workspaces/ws1/sessions/s-new" {
		t.Fatalf("Location = %q, want %q", loc, "/workspaces/ws1/sessions/s-new")
	}
	if created != 1 {
		t.Fatalf("create calls = %d, want 1", created)
	}
	if gotTitle != "My Session" {
		t.Fatalf("create title = %q, want %q", gotTitle, "My Session")
	}
}

// TestSessionsCreateDefaultTitle:空 title(含纯空白)提交不落校验错误,
// 一律以默认标题"新会话"创建并 303 重定向(侧边栏快捷新建无起名环节,
// crush 会在首轮对话后自动改题)。
func TestSessionsCreateDefaultTitle(t *testing.T) {
	var titles []string
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/workspaces/ws1/sessions":
			if r.Method != http.MethodPost {
				json.NewEncoder(w).Encode([]crushapi.Session{})
				return
			}
			var body struct {
				Title string `json:"title"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			titles = append(titles, body.Title)
			fmt.Fprintf(w, `{"id":"s-new","title":%q}`, body.Title)
		case "/v1/workspaces":
			json.NewEncoder(w).Encode([]crushapi.Workspace{{ID: "ws1", Path: "/home/user/proj"}})
		default:
			http.NotFound(w, r)
		}
	})

	for _, form := range []string{"title=", "title=%20%20", ""} {
		rec := postForm(t, "/workspaces/ws1/sessions", form)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("empty title form %q: status = %d, want %d", form, rec.Code, http.StatusSeeOther)
		}
		if loc := rec.Header().Get("Location"); loc != "/workspaces/ws1/sessions/s-new" {
			t.Fatalf("empty title form %q: Location = %q, want %q", form, loc, "/workspaces/ws1/sessions/s-new")
		}
	}
	if len(titles) != 3 {
		t.Fatalf("create calls = %d, want 3", len(titles))
	}
	for i, title := range titles {
		if title != "新会话" {
			t.Fatalf("create title[%d] = %q, want %q", i, title, "新会话")
		}
	}
}

// TestSessionsCrushUnreachable:crush 不可达时列表页返回 200 并渲染错误
// 卡片与重试按钮(hx-get 当前路径局部刷新,target 对齐 base.html 的
// main.main)。
func TestSessionsCrushUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // 关掉后 api 指向的地址必然连不上
	old := api
	api = crushapi.New(url)
	t.Cleanup(func() { api = old })

	rec := get(t, "/workspaces/ws1/sessions")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"error-card",
		"crush server 不可达",
		`hx-get="/workspaces/ws1/sessions"`,
		`hx-target="main.main"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("unreachable body missing %q", want)
		}
	}
}
