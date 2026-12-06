package web

import (
	"context"
	"log"
	"net/http"
	"time"
)

// healthPollTimeout 是 /healthz/status 单次健康轮询的超时:轮询每 5s
// 一次,短超时避免请求堆积;crush 不可达时连接错误会立即返回,超时
// 只是兜底。
const healthPollTimeout = 3 * time.Second

// init 注册健康轮询路由:GET /healthz/status 返回横幅片段,供页面
// 每 5s 轮询(T13,见 docs/tickets/13-conn-ux.md)。
func init() {
	mux.HandleFunc("GET /healthz/status", handleHealthzStatus)
}

// handleHealthzStatus 调 crush /v1/health 检查连接状态。成功写 200
// 空片段(HTMX innerHTML 替换后横幅消失);失败渲染 connbanner 横幅
// 片段(页面本身仍 200,不触发 htmx 错误 toast)。
func handleHealthzStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), healthPollTimeout)
	defer cancel()

	if err := api.Health(ctx); err != nil {
		log.Printf("Health: %v", err)
		renderFragment(w, []string{"partials/conn_banner.html"}, "connbanner", nil)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
}
