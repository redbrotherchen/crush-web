package web

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// maxFilePreviewBytes 是文件内容预览上限:超过时只读前 1MB 并提示截断。
const maxFilePreviewBytes = 1 << 20 // 1MB

// fileItem 是文件列表里单条的展示形态:Name 取路径 basename,Path 保留
// filetracker 返回的原始路径(可能相对 workspace 根,也可能是绝对路径)。
type fileItem struct {
	Name string
	Path string
}

// filesPageData 是文件列表页的渲染数据:内嵌 pageData,外加会话 ID、文件
// 列表与错误态字段。
type filesPageData struct {
	pageData
	SessionID string
	Files     []fileItem
	Error     string // crush 不可达或列表失败时的错误文案
}

// fileContentData 是文件内容片段的渲染数据。Content 非空时模板渲染
// <pre>;Notice 是提示文案(截断/二进制/不允许访问/读取失败),模板按
// 文案区分场景,不依赖 HTTP 状态。
type fileContentData struct {
	Name    string
	Content string
	Notice  string
}

// init 注册文件列表页与文件内容片段路由(路由契约见
// docs/tickets/00-index.md §C)。
func init() {
	mux.HandleFunc("GET /workspaces/{id}/sessions/{sid}/files", handleFilesPage)
	mux.HandleFunc("GET /workspaces/{id}/sessions/{sid}/file", handleFileContent)
}

// handleFilesPage 渲染会话的 tracked files 列表;HTMX 局部刷新
// (HX-Request)时只返回 content 片段,普通请求渲染完整页面。crush 不可达
// 时渲染错误卡片(含重试按钮),页面本身仍返回 200。
func handleFilesPage(w http.ResponseWriter, r *http.Request) {
	wsID, sid := r.PathValue("id"), r.PathValue("sid")
	data := filesPageData{
		pageData:  pageData{Title: "Files", WorkspaceID: wsID},
		SessionID: sid,
	}

	// 整页请求才需要侧边栏(活跃 workspace 展开、当前会话高亮);
	// HTMX 局部刷新只渲染 content 片段,不浪费列表请求。
	if r.Header.Get("HX-Request") == "" {
		data.ActiveSessionID = sid
		data.Sidebar, data.SidebarError = loadSidebar(r.Context(), wsID)
	}

	files, err := api.ListFileTrackerFiles(r.Context(), wsID, sid)
	if err != nil {
		log.Printf("ListFileTrackerFiles: %v", err)
		data.Error = err.Error()
		renderFilesPage(w, r, data)
		return
	}

	data.WorkspaceName = resolveWorkspaceName(r.Context(), wsID)
	items := make([]fileItem, 0, len(files))
	for _, f := range files {
		items = append(items, fileItem{Name: filepath.Base(f), Path: f})
	}
	data.Files = items
	renderFilesPage(w, r, data)
}

// renderFilesPage 按请求来源渲染:HTMX 请求返回 content 片段(错误卡片
// 重试按钮局部刷新用,target 对齐 base.html 的 main.main),普通请求渲染
// 完整页面。
func renderFilesPage(w http.ResponseWriter, r *http.Request, data filesPageData) {
	if r.Header.Get("HX-Request") != "" {
		renderFragment(w, []string{"files.html"}, "content", data)
		return
	}
	renderPage(w, []string{"files.html"}, data)
}

// handleFileContent 返回单个文件内容片段。安全规则(钉死):只服务
// ListFileTrackerFiles 返回列表内的路径,列表外一律 403——请求路径与列表
// 路径统一按 workspace 根规范化(filepath.Clean)后比对,这是唯一的路径
// 穿越防护,不做其他放开。
func handleFileContent(w http.ResponseWriter, r *http.Request) {
	wsID, sid := r.PathValue("id"), r.PathValue("sid")
	reqPath := r.URL.Query().Get("path")

	data := fileContentData{}
	if reqPath != "" {
		data.Name = filepath.Base(reqPath)
	}

	// 重新拉文件列表做成员校验(不信任调用方传入的路径)。
	files, err := api.ListFileTrackerFiles(r.Context(), wsID, sid)
	if err != nil {
		log.Printf("ListFileTrackerFiles: %v", err)
		data.Notice = "读取文件列表失败: " + err.Error()
		renderFragment(w, []string{"files.html"}, "filecontent", data)
		return
	}

	// workspace 根路径解析失败(找不到 id 或 crush 不可达)时无法完成
	// 规范化校验,fail closed,一律拒绝。
	wsPath, ok := resolveWorkspacePath(r.Context(), wsID)
	if !ok {
		log.Printf("Workspace %q: cannot resolve root path, denying file access", wsID)
		denyFileAccess(w, data)
		return
	}

	if !isAllowedPath(wsPath, files, reqPath) {
		denyFileAccess(w, data)
		return
	}

	content, truncated, err := readFilePreview(cleanPath(wsPath, reqPath))
	if err != nil {
		log.Printf("Read file: %v", err)
		data.Notice = "读取文件失败: " + err.Error()
		renderFragment(w, []string{"files.html"}, "filecontent", data)
		return
	}
	if truncated {
		data.Notice = "文件过大,已截断"
	}
	if isBinary(content) {
		data.Content = ""
		data.Notice = "二进制文件,不支持预览"
		renderFragment(w, []string{"files.html"}, "filecontent", data)
		return
	}
	data.Content = string(content)
	renderFragment(w, []string{"files.html"}, "filecontent", data)
}

// resolveWorkspacePath 按 id 查 workspace 根路径;找不到或请求失败返回
// ok=false。
func resolveWorkspacePath(ctx context.Context, wsID string) (string, bool) {
	workspaces, err := api.ListWorkspaces(ctx)
	if err != nil {
		return "", false
	}
	for _, ws := range workspaces {
		if ws.ID == wsID {
			return ws.Path, true
		}
	}
	return "", false
}

// cleanPath 把路径统一规范化:相对路径先拼 workspace 根,再 filepath.Clean。
// 列表路径与请求路径都走本函数,保证两侧可比。
func cleanPath(wsPath, p string) string {
	if !filepath.IsAbs(p) {
		p = filepath.Join(wsPath, p)
	}
	return filepath.Clean(p)
}

// isAllowedPath 判断请求路径是否在 tracked 列表内:两侧各自规范化后比对。
// Windows 路径大小写不敏感,比较统一用 EqualFold(其他平台也一致,无害)。
func isAllowedPath(wsPath string, listed []string, reqPath string) bool {
	if reqPath == "" {
		return false
	}
	want := cleanPath(wsPath, reqPath)
	for _, p := range listed {
		if strings.EqualFold(cleanPath(wsPath, p), want) {
			return true
		}
	}
	return false
}

// denyFileAccess 写 403 状态 + 内容片段(「不允许访问该文件」文案)。模板
// 负责文案,不 500 白页。
func denyFileAccess(w http.ResponseWriter, data fileContentData) {
	data.Content = ""
	data.Notice = "不允许访问该文件"
	w.WriteHeader(http.StatusForbidden)
	renderFragment(w, []string{"files.html"}, "filecontent", data)
}

// readFilePreview 只读文件前 maxFilePreviewBytes+1 字节,超限时截断并返回
// truncated。大文件不整读进内存。
func readFilePreview(path string) ([]byte, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxFilePreviewBytes+1))
	if err != nil {
		return nil, false, err
	}
	if len(data) > maxFilePreviewBytes {
		return data[:maxFilePreviewBytes], true, nil
	}
	return data, false, nil
}

// isBinary 判断内容是否为二进制:前 512 字节含 NUL 即二进制;
// http.DetectContentType 非 text/* 且非常见 JSON/XML/JavaScript 文本类型
// 也算二进制。
func isBinary(data []byte) bool {
	head := data
	if len(head) > 512 {
		head = head[:512]
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return true
	}
	ct := http.DetectContentType(head)
	if strings.HasPrefix(ct, "text/") {
		return false
	}
	if strings.HasPrefix(ct, "application/json") ||
		strings.HasPrefix(ct, "application/xml") ||
		strings.Contains(ct, "javascript") {
		return false
	}
	return true
}
