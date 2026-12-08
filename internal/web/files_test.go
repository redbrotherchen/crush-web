package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// filesMockHandler 构造响应 workspace 列表与 filetracker 文件列表的 mock
// 分发:wsPath 是 ws1 的根路径,listed 是接口返回的 tracked 文件路径。
func filesMockHandler(wsPath string, listed []string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/workspaces":
			json.NewEncoder(w).Encode([]crushapi.Workspace{{ID: "ws1", Path: wsPath}})
		case "/v1/workspaces/ws1/sessions/s1/filetracker/files":
			json.NewEncoder(w).Encode(listed)
		default:
			http.NotFound(w, r)
		}
	}
}

// getFileContent 请求文件内容片段路由,p 为未编码的原始文件路径。
func getFileContent(t *testing.T, p string) *httptest.ResponseRecorder {
	t.Helper()
	target := "/workspaces/ws1/sessions/s1/file?path=" + url.QueryEscape(p)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// writeTestFile 在目录下写一个真实文件。
func writeTestFile(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

// TestFilesListRender:列表页展示 basename、原始路径与编码后的内容链接,
// 含返回会话链接与内容挂载点。
func TestFilesListRender(t *testing.T) {
	dir := t.TempDir()
	listed := []string{"main.go", filepath.Join("sub", "中文 文件.go")}
	setCrush(t, filesMockHandler(dir, listed))

	rec := get(t, "/workspaces/ws1/sessions/s1/files")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET files status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"<title>Files · Crush</title>",
		"main.go",
		"中文 文件.go",
		"← 返回会话",
		`href="/workspaces/ws1/sessions/s1"`,
		`hx-get="/workspaces/ws1/sessions/s1/file?path=main.go"`,
		`hx-target="#file-content"`,
		`id="file-content"`,
		"点击左侧文件查看内容",
		`?path=` + strings.ReplaceAll(url.QueryEscape(filepath.Join("sub", "中文 文件.go")), "+", "&#43;"),
	} {
		if !strings.Contains(body, want) {
			t.Errorf("files page missing %q", want)
		}
	}
}

// TestFilesListFragment:HTMX 局部刷新(HX-Request)只返回 content 片段,
// 不含 base 壳。
func TestFilesListFragment(t *testing.T) {
	dir := t.TempDir()
	setCrush(t, filesMockHandler(dir, []string{"main.go"}))

	req := httptest.NewRequest(http.MethodGet, "/workspaces/ws1/sessions/s1/files", nil)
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
	if !strings.Contains(body, "main.go") {
		t.Fatalf("fragment missing file list")
	}
}

// TestFilesContent:真实文件内容经片段渲染,含 <pre class="file-content">,
// 不含 base 壳。
func TestFilesContent(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "hello.go", []byte("package main\n\nfunc main() {}\n"))
	setCrush(t, filesMockHandler(dir, []string{"hello.go"}))

	rec := getFileContent(t, "hello.go")
	if rec.Code != http.StatusOK {
		t.Fatalf("file fragment status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{"hello.go", `<pre class="file-content">`, "package main", "func main() {}"} {
		if !strings.Contains(body, want) {
			t.Errorf("fragment missing %q", want)
		}
	}
	for _, forbid := range []string{"<!DOCTYPE html>", `class="sidebar"`} {
		if strings.Contains(body, forbid) {
			t.Errorf("fragment should not contain %q", forbid)
		}
	}
}

// TestFilesContentEscaping:内容含 <script> 时按原样展示但 HTML 转义,
// 不产生可执行脚本节点。
func TestFilesContentEscaping(t *testing.T) {
	dir := t.TempDir()
	content := "const x = \"<script>alert('xss')</script>\";\n"
	writeTestFile(t, dir, "xss.js", []byte(content))
	setCrush(t, filesMockHandler(dir, []string{"xss.js"}))

	rec := getFileContent(t, "xss.js")
	if rec.Code != http.StatusOK {
		t.Fatalf("file fragment status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if strings.Contains(body, "<script>") {
		t.Fatalf("fragment contains raw <script>, not escaped")
	}
	if !strings.Contains(body, "&lt;script&gt;") {
		t.Fatalf("fragment missing escaped &lt;script&gt;")
	}
}

// TestFilesForbidden:列表外路径一律 403 片段——未列出文件、相对穿越与
// 任意绝对路径。
func TestFilesForbidden(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "main.go", []byte("package main"))
	setCrush(t, filesMockHandler(dir, []string{"main.go"}))

	outside := filepath.Join(os.TempDir(), "outside.txt")
	cases := map[string]string{
		"未列出文件": "main2.go",
		"相对穿越":  filepath.Join("..", "..", "etc", "passwd"),
		"绝对路径":  outside,
		"空路径":   "",
	}
	for name, p := range cases {
		rec := getFileContent(t, p)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: status = %d, want %d", name, rec.Code, http.StatusForbidden)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "不允许访问该文件") {
			t.Errorf("%s: body missing deny copy", name)
		}
		if strings.Contains(body, "<!DOCTYPE html>") {
			t.Errorf("%s: deny body should be fragment, not full page", name)
		}
	}
}

// TestFilesTruncated:超过 1MB 只读前 1MB 并提示截断,文件尾标记不出现。
func TestFilesTruncated(t *testing.T) {
	dir := t.TempDir()
	big := strings.Repeat("x", 1<<20) + "TAIL_MARKER_END"
	writeTestFile(t, dir, "big.txt", []byte(big))
	setCrush(t, filesMockHandler(dir, []string{"big.txt"}))

	rec := getFileContent(t, "big.txt")
	if rec.Code != http.StatusOK {
		t.Fatalf("file fragment status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "文件过大,已截断") {
		t.Fatalf("truncated fragment missing notice")
	}
	if strings.Contains(body, "TAIL_MARKER_END") {
		t.Fatalf("truncated fragment contains tail beyond 1MB")
	}
	open := strings.Index(body, `<pre class="file-content">`)
	if open < 0 {
		t.Fatalf("truncated fragment missing pre")
	}
	open += len(`<pre class="file-content">`)
	close := strings.LastIndex(body, "</pre>")
	if close < open {
		t.Fatalf("truncated fragment missing pre close tag")
	}
	if n := close - open; n != 1<<20 {
		t.Fatalf("truncated pre content = %d bytes, want exactly 1MB", n)
	}
}

// TestFilesBinary:含 NUL 字节与图片签名的文件都按二进制处理,不渲染内容。
func TestFilesBinary(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "bin.dat", []byte{'H', 0x00, 'I', 'J'})
	// PNG 魔数前 8 字节无 NUL,走 http.DetectContentType 判定路径。
	writeTestFile(t, dir, "img.png", []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 'a', 'b'})
	setCrush(t, filesMockHandler(dir, []string{"bin.dat", "img.png"}))

	for _, name := range []string{"bin.dat", "img.png"} {
		rec := getFileContent(t, name)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want %d", name, rec.Code, http.StatusOK)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "二进制文件,不支持预览") {
			t.Errorf("%s: missing binary copy", name)
		}
		if strings.Contains(body, `<pre class="file-content">`) {
			t.Errorf("%s: binary content rendered in pre", name)
		}
	}
}

// TestFilesEmptyList:无 tracked 文件时空态文案,无内容链接。
func TestFilesEmptyList(t *testing.T) {
	dir := t.TempDir()
	setCrush(t, filesMockHandler(dir, []string{}))

	rec := get(t, "/workspaces/ws1/sessions/s1/files")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET files status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "本会话暂无文件记录") {
		t.Fatalf("empty list missing empty-state copy")
	}
	if strings.Contains(body, "?path=") {
		t.Fatalf("empty list should not render file links")
	}
	if !strings.Contains(body, `id="file-content"`) {
		t.Fatalf("empty list missing content mount point")
	}
}

// TestFilesCrushUnreachable:crush 不可达时列表页 200 + 错误卡片 + 重试,
// 内容片段返回读取失败文案而非文件内容。
func TestFilesCrushUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close() // 关掉后 api 指向的地址必然连不上
	old := api
	api = crushapi.New(url)
	t.Cleanup(func() { api = old })

	rec := get(t, "/workspaces/ws1/sessions/s1/files")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET files status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"error-card",
		"crush server 不可达",
		`hx-get="/workspaces/ws1/sessions/s1/files"`,
		`hx-target="main.main"`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("unreachable page missing %q", want)
		}
	}

	rec = getFileContent(t, "main.go")
	if rec.Code != http.StatusOK {
		t.Fatalf("file fragment status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), "读取文件列表失败") {
		t.Fatalf("file fragment missing list-failure copy")
	}
}

// TestFilesReadError:文件已删除时片段返回读取失败文案,不 500 白页。
func TestFilesReadError(t *testing.T) {
	dir := t.TempDir()
	setCrush(t, filesMockHandler(dir, []string{"gone.txt"}))

	rec := getFileContent(t, "gone.txt")
	if rec.Code != http.StatusOK {
		t.Fatalf("file fragment status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "读取文件失败") {
		t.Fatalf("missing read-failure copy")
	}
	if strings.Contains(body, `<pre class="file-content">`) {
		t.Fatalf("should not render pre on read failure")
	}
}

// TestFilesWorkspaceNotFound:workspace 根路径解析失败(找不到 id)时
// fail closed,返回 403。
func TestFilesWorkspaceNotFound(t *testing.T) {
	dir := t.TempDir()
	setCrush(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/workspaces":
			json.NewEncoder(w).Encode([]crushapi.Workspace{{ID: "other", Path: dir}})
		case "/v1/workspaces/ws1/sessions/s1/filetracker/files":
			json.NewEncoder(w).Encode([]string{"main.go"})
		default:
			http.NotFound(w, r)
		}
	})

	rec := getFileContent(t, "main.go")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
	if !strings.Contains(rec.Body.String(), "不允许访问该文件") {
		t.Fatalf("missing deny copy")
	}
}

// TestFilesChineseSpaceFilename:中文与空格文件名经 URL 编码往返后能正常
// 读取内容。
func TestFilesChineseSpaceFilename(t *testing.T) {
	dir := t.TempDir()
	name := "中文 文件.go"
	writeTestFile(t, dir, name, []byte("hello 世界"))
	setCrush(t, filesMockHandler(dir, []string{name}))

	rec := getFileContent(t, name)
	if rec.Code != http.StatusOK {
		t.Fatalf("file fragment status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "hello 世界") {
		t.Fatalf("fragment missing content")
	}
	if !strings.Contains(body, "中文 文件.go") {
		t.Fatalf("fragment missing filename")
	}
}

// TestFilesAllowedPath:路径规范化与列表成员判断(相对/绝对/大小写/穿越)。
func TestFilesAllowedPath(t *testing.T) {
	ws, err := filepath.Abs(filepath.Join("home", "user", "proj"))
	if err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(ws, "main.go")

	cases := []struct {
		name   string
		listed []string
		req    string
		want   bool
	}{
		{"相对路径命中", []string{"main.go"}, "main.go", true},
		{"相对子目录命中", []string{filepath.Join("sub", "main.go")}, filepath.Join("sub", "main.go"), true},
		{"./ 变体命中", []string{filepath.Join("sub", "main.go")}, filepath.Join(".", "sub", "main.go"), true},
		{"列表相对+请求绝对", []string{"main.go"}, abs, true},
		{"列表绝对+请求相对", []string{abs}, "main.go", true},
		{"大小写不敏感命中", []string{strings.ToUpper("main.go")}, "main.go", true},
		{"列表外拒绝", []string{"main.go"}, "other.go", false},
		{"相对穿越拒绝", []string{"main.go"}, filepath.Join("..", "..", "etc", "passwd"), false},
		{"空请求拒绝", []string{"main.go"}, "", false},
		{"空列表拒绝", nil, "main.go", false},
		{"尾部斜杠命中", []string{filepath.Join("sub", "main.go") + string(filepath.Separator)}, filepath.Join("sub", "main.go"), true},
		{"子串不误放", []string{"main.go"}, "main.go.bak", false},
	}
	for _, tc := range cases {
		if got := isAllowedPath(ws, tc.listed, tc.req); got != tc.want {
			t.Errorf("%s: isAllowedPath(%q) = %v, want %v", tc.name, tc.req, got, tc.want)
		}
	}
}

// TestFilesCleanPath:cleanPath 对相对路径拼根并 Clean,绝对路径原样 Clean。
func TestFilesCleanPath(t *testing.T) {
	ws := filepath.Join("home", "proj")

	if got := cleanPath(ws, filepath.Join("a", "b")); got != filepath.Join(ws, "a", "b") {
		t.Errorf("relative cleanPath = %q, want %q", got, filepath.Join(ws, "a", "b"))
	}
	if got := cleanPath(ws, filepath.Join("a", "..", "b")); got != filepath.Join(ws, "b") {
		t.Errorf("dotdot cleanPath = %q, want %q", got, filepath.Join(ws, "b"))
	}
	abs, err := filepath.Abs("x")
	if err != nil {
		t.Fatal(err)
	}
	if got := cleanPath(ws, abs); got != filepath.Clean(abs) {
		t.Errorf("absolute cleanPath = %q, want %q", got, filepath.Clean(abs))
	}
}
