# T05 web 基础:路由框架、base 布局、样式

## 目标

建立 `internal/web` 的完整骨架:模板引擎 + 渲染 helper(全站契约)、base 布局、响应式 CSS、htmx 引入、导航条、auth 接线。后续所有页面 ticket 的宿主。

## 范围

- 删除 `internal/web/server_stub.go`,新建 `internal/web/server.go`:
  - `type Config struct{ CrushURL, Password, Addr string }`(继承 T01 契约)
  - `func NewServer(cfg Config) (*http.Server, error)`:
    1. `api = crushapi.New(cfg.CrushURL)`(给 T01 契约的包级变量赋值)
    2. 返回 `&http.Server{Addr: cfg.Addr, Handler: auth.Middleware(cfg.Password)(mux)}`(mux 是 T01 契约的包级变量;auth.Middleware 此时可能是 stub 透传,T02 合并后自动生效,无需改动)
  - embed 声明:
    ```go
    //go:embed ../templates
    var templateFS embed.FS
    //go:embed ../static
    var staticFS embed.FS
    ```
    (embed 路径相对源文件;若 `../` 不被 embed 允许,改用 `embed.FS` 放在 `internal/templates/templates.go` / `internal/static/static.go` 各自包里导出——implement 自选,但后续 ticket 引用的入口必须唯一并在完成说明写明)
  - 静态资源:init() 里 `mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(staticFS 的子 FS)))`
  - **模板渲染 helper(全站契约,00-index §C,签名钉死)**:
    ```go
    // renderPage 解析 base.html + files(相对 templates 根),执行 "base" 模板,写 200。
    func renderPage(w http.ResponseWriter, files []string, data any)
    // renderFragment 只解析 files,执行名为 name 的 define(HTMX 片段,不含 base),写 200。
    func renderFragment(w http.ResponseWriter, files []string, name string, data any)
    ```
    每次请求现解析(MVP 不做缓存);解析/执行错误时 `http.Error(w, err.Error(), 500)` 并记日志。
  - 页面数据契约:`type pageData struct{ Title, WorkspaceID, WorkspaceName string }`(各页面 data 结构可组合扩展)
  - 文件顶部注释写清 init() 注册模式铁律(00-index §2)
- `internal/web/health.go`:init() 注册 `GET /healthz`,返回 200 纯文本 `ok`
- `internal/templates/base.html`:
  - `{{define "base"}}` 完整 HTML:头部导航(标题「Crush」+ `{{.WorkspaceName}}` + 「← Workspaces」链接 `/workspaces`……**注意**:workspaces 页路由是 `GET /`(T06),导航链接用 `/`)+ `{{template "content" .}}` + 底部 htmx script
  - `{{define "content"}}默认空{{end}}`(子模板覆写)
  - htmx:`<script src="/static/htmx.min.js"></script>` + inline `<script>htmx.config.defaultSwapStyle='innerHTML'</script>`
  - viewport meta;预留 `<div id="conn-banner-slot"></div>`(T13 横幅挂载点,本 ticket 放空)
- `internal/static/style.css`:极简暗色(prefers-color-scheme 跟随系统),移动端 100vw 无横向滚动;class 清单(后续 ticket 复用,名字钉死):`.list`、`.card`、`.btn`、`.btn-primary`、`.btn-danger`、`.badge`、`.badge-busy`、`.toast`、`.conn-banner`、`.messages`、`.msg`、`.msg-user`、`.msg-assistant`、`.msg-tool`、`.composer`、`.approval-card`、`.empty`、`.error-card`、`.file-list`、`.file-content`

## 不做

- 任何具体页面(T06+)、连接横幅逻辑(T13,只留挂载点与样式)

## 前置依赖

T01(mux/api/Config 契约、auth.Middleware stub、crushapi.New stub)

## 涉及文件(独占)

- `internal/web/server.go`、`internal/web/health.go`、`internal/web/server_test.go`
- `internal/templates/base.html`
- `internal/static/style.css`
- 删除 `internal/web/server_stub.go`

## 实现要点

- 构建命令见 00-index §6(钉死工具链)
- 手机优先:导航条高度 ≥44px 触控区;无固定像素宽容器
- 模板文件路径约定:renderPage/renderFragment 的 files 参数相对 templates 根,如 `[]string{"workspaces.html"}`、`[]string{"session/messages.html"}`

## 验收标准

1. `go build ./...` + `go vet ./...` 零告警
2. `GET /healthz` 200 `ok`;`/static/htmx.min.js` 200;`/static/style.css` 200
3. 模板断言单测:base 布局含导航条、htmx script、content block 可被子模板覆写
4. renderPage/renderFragment 单测:用一个最小测试模板断言两者行为差异(含/不含 base 壳)
5. 375px 视口无横向滚动(代码审查 CSS:无 >100vw 固定宽)

## 测试要求

- `internal/web/server_test.go`:httptest 断言 `/healthz`、`/static/`;renderPage/renderFragment 渲染 smoke
