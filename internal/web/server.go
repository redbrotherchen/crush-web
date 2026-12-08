// Package web 提供 Crush 移动端 Web 壳的 HTTP 层:路由注册、
// 模板渲染 helper(全站契约)与静态资源服务。
//
// 路由注册铁律(见 docs/tickets/00-index.md 并发规则 2):本包所有
// handler 文件在各自的 init() 里向包级 mux 注册路由(mux 定义于
// mux.go,T01),禁止在 init() 之外或跨文件修改他人注册的路由。
package web

import (
	"context"
	"html/template"
	"log"
	"net/http"

	"github.com/redbrotherchen/crush-web/internal/auth"
	"github.com/redbrotherchen/crush-web/internal/crushapi"
	"github.com/redbrotherchen/crush-web/internal/prewarm"
	"github.com/redbrotherchen/crush-web/internal/static"
	"github.com/redbrotherchen/crush-web/internal/templates"
)

// Config 是 web 服务的启动配置。Password 非空时所有路由(含静态
// 资源与 SSE)走 Basic Auth;为空表示无鉴权(仅允许 main 在回环
// 绑定 + --no-auth 下传入)。
type Config struct {
	CrushURL string
	Password string
	Addr     string
}

// init 注册静态资源路由:GET /static/* 从嵌入 FS 提供文件
// (htmx.min.js、style.css 及后续静态资源)。
func init() {
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static.FS)))
}

// NewServer 构建 http.Server:给包级 api 赋值(crushapi.New 仅保存
// baseURL,不发网络请求);Password 非空时用 auth.Middleware 包装
// mux,否则裸 mux(无鉴权)。
func NewServer(cfg Config) (*http.Server, error) {
	api = crushapi.New(cfg.CrushURL)
	prewarmMgr = prewarm.NewManager(cfg.CrushURL)
	resolver = newWorkspaceResolver(defaultResolverFile())
	handler := http.Handler(mux)
	// id 自愈在鉴权内层：先校验密码，再把失效的 workspace id 换成当前 id。
	handler = resolver.wrap(handler)
	if cfg.Password != "" {
		handler = auth.Middleware(cfg.Password)(handler)
	}
	return &http.Server{Addr: cfg.Addr, Handler: handler}, nil
}

// prewarmMgr 管理"哪些项目被保活成 workspace"(见 internal/prewarm)。
// 由 NewServer 初始化,StartPrewarm 启动;测试可显式注入替身。
var prewarmMgr *prewarm.Manager

// StartPrewarm 启动保活管理器:读取 crush 的 projects.json,逐个激活并
// 保持 SSE attach。main 在 goroutine 里调用,返回即表示已在后台运行。
func StartPrewarm(ctx context.Context) {
	if prewarmMgr != nil {
		prewarmMgr.Start(ctx)
	}
}

// pageData 是页面渲染的数据契约:每个页面 data 结构内嵌本类型
// (00-index §C 页面数据约定),各页面可组合扩展自己的字段。
// Sidebar/ActiveSessionID 驱动 base 布局的侧边栏导航(见
// partials/sidebar.html);SidebarError 非空时侧边栏显示加载失败提示,
// 页面其余部分照常渲染。
type pageData struct {
	Title           string
	WorkspaceID     string
	WorkspaceName   string
	ActiveSessionID string
	Sidebar         []sidebarItem
	SidebarError    string
}

// renderPage 解析 base.html + 侧边栏片段 + files(相对 templates 根),
// 执行 "base" 模板,写 200。files 例如 []string{"workspaces.html"}。
// 侧边栏是全站骨架的一部分(base.html 里 {{template "sidebar"}}),
// 必须随每页一起解析。
func renderPage(w http.ResponseWriter, files []string, data any) {
	files = append([]string{"base.html", "partials/sidebar.html"}, files...)
	renderTemplate(w, files, "base", data)
}

// renderFragment 只解析 files,执行名为 name 的 define(HTMX 片段,
// 不含 base 壳),写 200。
func renderFragment(w http.ResponseWriter, files []string, name string, data any) {
	renderTemplate(w, files, name, data)
}

// renderTemplate 从模板嵌入 FS 解析 files(每次请求现解析,MVP 不
// 做缓存),执行名为 name 的模板;解析或执行错误时返回 500 并记日志。
func renderTemplate(w http.ResponseWriter, files []string, name string, data any) {
	t, err := template.ParseFS(templates.FS, files...)
	if err != nil {
		log.Printf("Render %q: parse: %v", name, err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := t.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("Render %q: execute: %v", name, err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
}
