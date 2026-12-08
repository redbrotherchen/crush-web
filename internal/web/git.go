package web

import (
	"context"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/redbrotherchen/crush-web/internal/gitinfo"
)

// gitStatusData 是 git chip 片段(messages.html 的 "gitstatus" define)
// 的渲染数据:Branch 非空才渲染;Root 恒为完整仓库根(tooltip 展示),
// ShowRoot 表示根与 workspace 路径不同、需要在 chip 上显示「⌂ 根」。
type gitStatusData struct {
	Branch   string
	Root     string
	ShowRoot bool
}

// gitStatusGet 是 git 状态查询的注入点(gitinfo.Get),测试替换为假实现。
var gitStatusGet = gitinfo.Get

// init 注册 git 状态 chip 片段路由(路由契约见 docs/tickets/00-index.md
// §D3)。
func init() {
	mux.HandleFunc("GET /workspaces/{id}/git-status", handleGitStatus)
}

// handleGitStatus 渲染会话页头部的 git 状态 chip:按 workspace 路径执行
// 本机 git 查询。workspace 找不到、API 失败、非 git 目录均返回空片段
// (静默,不 500——HTMX 换入空内容即 chip 消失)。
func handleGitStatus(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("id")
	path := workspacePath(r.Context(), wsID)
	if path == "" {
		return
	}
	info := gitStatusGet(r.Context(), path)
	if info.Branch == "" {
		return
	}
	data := gitStatusData{Branch: info.Branch, Root: info.WorktreeRoot}
	if info.WorktreeRoot != "" && !samePath(info.WorktreeRoot, path) {
		data.ShowRoot = true
	}
	renderFragment(w, []string{"session/messages.html"}, "gitstatus", data)
}

// workspacePath 从 crush workspace 列表找 wsID 的路径;找不到或 API
// 失败返回空串。
func workspacePath(ctx context.Context, wsID string) string {
	workspaces, err := api.ListWorkspaces(ctx)
	if err != nil {
		return ""
	}
	for _, ws := range workspaces {
		if ws.ID == wsID {
			return ws.Path
		}
	}
	return ""
}

// samePath 判断两个本地路径是否指同一位置:统一斜杠(显式替换反斜杠,
// 跨平台一致)、清洗;Windows 上不区分大小写(盘符大小写差异)。
func samePath(a, b string) bool {
	a = filepath.Clean(strings.ReplaceAll(a, "\\", "/"))
	b = filepath.Clean(strings.ReplaceAll(b, "\\", "/"))
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
