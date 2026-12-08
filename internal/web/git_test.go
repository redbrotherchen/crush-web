package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
	"github.com/redbrotherchen/crush-web/internal/gitinfo"
)

// setGitStatusGet 替换包级 gitStatusGet 注入点,测试结束自动还原。
func setGitStatusGet(t *testing.T, f func(ctx context.Context, dir string) gitinfo.Info) {
	t.Helper()
	old := gitStatusGet
	gitStatusGet = f
	t.Cleanup(func() { gitStatusGet = old })
}

// TestGitStatusFragment 覆盖 chip 片段四态:有分支、带 worktree 根、
// 非 git 空片段、workspace 404 空片段(API 失败同样空片段)。
func TestGitStatusFragment(t *testing.T) {
	workspaces := []crushapi.Workspace{{ID: "ws1", Path: "/home/user/proj"}}

	cases := []struct {
		name      string
		info      gitinfo.Info
		listErr   bool
		want      []string
		forbidden []string
	}{
		{
			name:      "branch only, root equals path",
			info:      gitinfo.Info{Branch: "main", WorktreeRoot: "/home/user/proj"},
			want:      []string{`<span class="git-chip"`, "⎇ main", `title="/home/user/proj"`},
			forbidden: []string{"⌂"},
		},
		{
			name: "worktree root differs from workspace path",
			info: gitinfo.Info{Branch: "feat/git", WorktreeRoot: "/home/user/repo"},
			want: []string{
				`<span class="git-chip"`,
				"⎇ feat/git",
				`title="/home/user/repo"`,
				"⌂ /home/user/repo",
			},
		},
		{
			name: "non-git directory returns empty fragment",
			info: gitinfo.Info{},
		},
		{
			name: "workspace not found returns empty fragment",
			info: gitinfo.Info{Branch: "main", WorktreeRoot: "/home/user/proj"},
			// 用另一个 workspace id 请求,列表里没有
			want: nil,
		},
		{
			name:    "list workspaces failure returns empty fragment",
			info:    gitinfo.Info{Branch: "main", WorktreeRoot: "/home/user/proj"},
			listErr: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			handle := func(w http.ResponseWriter, r *http.Request) {
				if c.listErr {
					http.Error(w, "boom", http.StatusInternalServerError)
					return
				}
				switch r.URL.Path {
				case "/v1/workspaces":
					json.NewEncoder(w).Encode(workspaces)
				default:
					http.NotFound(w, r)
				}
			}
			setCrush(t, http.HandlerFunc(handle))
			setGitStatusGet(t, func(_ context.Context, dir string) gitinfo.Info {
				if dir != "/home/user/proj" {
					t.Fatalf("git queried at %q, want %q", dir, "/home/user/proj")
				}
				return c.info
			})

			target := "/workspaces/ws1/git-status"
			if c.name == "workspace not found returns empty fragment" {
				target = "/workspaces/ws-missing/git-status"
			}
			rec := get(t, target)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET status = %d, want %d", rec.Code, http.StatusOK)
			}
			body := rec.Body.String()
			if len(c.want) == 0 {
				if strings.TrimSpace(body) != "" {
					t.Fatalf("fragment = %q, want empty", body)
				}
				return
			}
			for _, want := range c.want {
				if !strings.Contains(body, want) {
					t.Fatalf("fragment missing %q in %q", want, body)
				}
			}
			for _, forbid := range c.forbidden {
				if strings.Contains(body, forbid) {
					t.Fatalf("fragment should not contain %q: %q", forbid, body)
				}
			}
		})
	}
}

// TestSamePath:路径归一化比较(斜杠统一、清洗、Windows 大小写)。
func TestSamePath(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"/home/user/proj", "/home/user/proj", true},
		{"/home/user/proj", "/home/user/proj/", true},
		{"/home/user/proj", "/home/user/proj/sub/..", true},
		{"/home/user/proj", "/home/user/other", false},
		{`C:\Users\alice\repo`, `C:/Users/alice/repo`, true},
	}
	for _, c := range cases {
		if got := samePath(c.a, c.b); got != c.want {
			t.Fatalf("samePath(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
