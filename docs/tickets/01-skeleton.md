# T01 项目骨架与构建基线

## 目标

建立 crush-web 可编译的最小骨架:go.mod、目录结构、main.go 启动流程、包级契约(mux/api 变量)、各 stub(签名即契约)。本 ticket 是波次 1 唯一任务,所有后续 ticket 的契约基础。

## 范围

- go.mod:module 名 **`crush-web`**(钉死,不得改),`go 1.26`。
- 目录:`internal/auth/`、`internal/crushapi/`、`internal/events/`、`internal/web/`、`internal/templates/`、`internal/static/`。
- `main.go`:
  - flags:`--crush-url`(默认 `http://127.0.0.1:18730`)、`--bind`(默认 `127.0.0.1:8080`)、`--password-file`(默认见下)、`--print-password`(bool,打印密码后退出)
  - 默认密码文件:Windows `%USERPROFILE%\.config\crush-web\password`,其他 `~/.config/crush-web/password`(用 `os.UserHomeDir()` 拼接,运行时判断 GOOS 或直接统一用 home 下 `.config`,implement 选一个简单写法)
  - 启动流程:解析 flags → `auth.LoadOrCreate(passwordFile)` → `web.NewServer(web.Config{CrushURL, Password, Addr})` → 打印 `Listening on http://<bind>` + 密码文件路径(不打印密码) → 服务 → 优雅退出(SIGINT/SIGTERM,5s Shutdown 超时)
- `internal/web/mux.go`(本 ticket 永久所有,后续任何人不得改):
  ```go
  package web

  import (
      "net/http"
      "crush-web/internal/crushapi"
  )

  // mux 是所有页面 handler 的注册中心;每个 handler 文件在自己的 init() 里
  // mux.HandleFunc(...)(并发铁律,见 docs/tickets/00-index.md)。
  var mux = http.NewServeMux()

  // api 是 crush server 客户端,由 NewServer 启动时赋值;测试可自行覆盖。
  var api *crushapi.Client
  ```
- stub 文件(签名即契约,后续 ticket 替换实现、**不改签名**):
  - `internal/auth/auth_stub.go`(T02 删除并替换):
    ```go
    // LoadOrCreate 返回明文密码。T02 替换为真实实现。
    func LoadOrCreate(passwordFile string) (string, error)
    // Middleware 返回 Basic Auth 中间件。stub 为透传。T02 替换为真实实现。
    func Middleware(password string) func(http.Handler) http.Handler
    ```
  - `internal/crushapi/client_stub.go`(T03 删除并替换):
    ```go
    type Client struct{ baseURL string; hc *http.Client }
    func New(baseURL string) *Client
    ```
  - `internal/web/server_stub.go`(T05 删除并替换):
    ```go
    type Config struct{ CrushURL, Password, Addr string }
    func NewServer(cfg Config) (*http.Server, error)  // stub:返回 &http.Server{Addr: cfg.Addr, Handler: mux}
    ```
  - `internal/events/doc.go`:包注释占位(「T04 实现」)。
- 下载 htmx.min.js(2.x,记录版本号)放入 `internal/static/htmx.min.js`;下载失败则在文件里放注释说明 CDN 来源 URL,T05 容忍缺失。

## 不做

- 认证逻辑(T02)、API 方法(T03)、SSE(T04)、模板/页面/样式(T05+)、auth 中间件接线(T05)

## 前置依赖

无

## 涉及文件(独占)

- `go.mod`、`main.go`、`internal/web/mux.go`
- `internal/static/htmx.min.js`
- `internal/auth/auth_stub.go`、`internal/crushapi/client_stub.go`、`internal/web/server_stub.go`、`internal/events/doc.go`

## 实现要点

- 构建/测试一律用钉死命令(00-index §6):`GOTOOLCHAIN=local go ...`,前缀 `GOTOOLCHAIN=local`。
- 行尾 LF;import 分组:stdlib → 外部 → 内部。
- `crushapi.New` stub 只需存 baseURL;`Client` 字段小写不导出即可(T03 会重写整个文件)。

## 验收标准

1. `go build ./...` 零错误;`go vet ./...` 零告警
2. `go run . --crush-url http://127.0.0.1:18730` 启动并打印 Listening 行;Ctrl+C 5s 内退出
3. `http://127.0.0.1:8080/` 返回 404(stub 阶段无页面)
4. `internal/static/htmx.min.js` 存在(或注释说明)
5. 全部文件 LF 行尾

## 测试要求

- stub 无逻辑,不要求单测;`go build` + `go vet` 即验收
