# T02 认证与绑定(SPEC D5)

## 目标

实现 Basic Auth:凭证生成/持久化、认证中间件、绑定地址 flags。让 crush-web 成为"有认证的壳",满足 handoff 安全红线。

## 范围

- `internal/auth/`:
  - `LoadOrCreate(passwordFile string) (string, error)`(签名继承 T01 契约):文件存在则读取,不存在则生成 16 位 hex 随机密码写入(0o600 权限;Windows 上忽略权限位,仅尽力),返回密码
  - 优先级:`CRUSH_WEB_PASSWORD` 环境变量 > 密码文件 > 生成新密码并持久化
  - `Middleware(password string) func(http.Handler) http.Handler`:Basic Auth 校验,失败 401 + `WWW-Authenticate: Basic realm="crush-web"`;用 `subtle.ConstantTimeCompare` 防时序攻击
  - 认证失败记录 slog 日志(不打密码)
- `main.go`(与 T01 契约一致,替换 auth stub 调用):
  - `--password-file` 默认:Windows `%USERPROFILE%\.config\crush-web\password`,其他 `~/.config/crush-web/password`
  - 启动日志打印密码文件路径(不打印密码本身);`--print-password` flag 可选打印密码便于首次手机配置
  - `--bind` 默认 `127.0.0.1:8080`;**禁止 0.0.0.0**(校验并拒绝)

## 不做

- 页面路由(T05+)、多用户、token 轮换、TLS(经 Tailscale 或 localhost 使用)

## 前置依赖

T01(契约:auth.LoadOrCreate 签名、main.go 接线点)

## 涉及文件(独占)

- `internal/auth/password.go`、`internal/auth/middleware.go`、`internal/auth/password_test.go`、`internal/auth/middleware_test.go`
- 删除 `internal/auth/auth_stub.go`(T01 的占位,含 `LoadOrCreate` 与 `Middleware` 两个 stub,由本 ticket 用同名同签名真实实现替换)
- `main.go` **仅追加两段**:`--bind` 为 0.0.0.0 时拒绝退出;`--print-password` 打印后退出(LoadOrCreate 调用点 T01 已接好,不动)

## 实现要点

- 凭证优先级:env > 文件 > 生成;生成后立即写文件,避免重启丢密码(SPEC D5 固定凭证)
- 中间件必须作用于所有路由含静态资源与 SSE(SPEC §9 安全检查第 5 条)
- 错误日志:401 不区分"无凭证/错凭证"(防枚举),统一 `unauthorized`

## 验收标准

1. 无凭证请求 `/` 返回 401 + WWW-Authenticate 头
2. 错误密码 401;正确密码 200/404(路由未建则 404 也算通过)
3. 重启进程两次,`--password-file` 指向同一路径,密码不变(SPEC D5)
4. `CRUSH_WEB_PASSWORD=abc123` 时忽略文件
5. `--bind 0.0.0.0:8080` 被拒绝并报错退出
6. 静态文件路径(`/static/htmx.min.js`)同样要求认证

## 测试要求

- 单测:`LoadOrCreate`(生成/复用/env 优先/文件权限)、`Middleware`(401/200/时序比较/静态资源路径)用 `httptest`
- `go test ./internal/auth/` 全绿
