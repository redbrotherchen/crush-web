package auth

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
)

// Middleware 返回 Basic Auth 中间件,作用于所有路由(含静态资源与 SSE)。
// 校验失败返回 401 + WWW-Authenticate: Basic realm="crush-web",
// 响应体统一为 "unauthorized";用户名不校验,密码用常数时间比较防时序攻击。
// 401 记 slog 日志,不记录密码。
func Middleware(password string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, provided, ok := r.BasicAuth()
			if !ok || subtle.ConstantTimeCompare([]byte(provided), []byte(password)) != 1 {
				w.Header().Set("WWW-Authenticate", `Basic realm="crush-web"`)
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte("unauthorized"))
				slog.Warn("Unauthorized request", "method", r.Method, "path", r.URL.Path, "remote", r.RemoteAddr)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
