package web

import "net/http"

// init 注册健康检查路由:GET /healthz 返回 200 纯文本 ok。
func init() {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte("ok"))
	})
}
