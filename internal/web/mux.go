package web

import (
	"net/http"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// mux 是所有页面 handler 的注册中心;每个 handler 文件在自己的 init() 里
// mux.HandleFunc(...)(并发铁律,见 docs/tickets/00-index.md)。
var mux = http.NewServeMux()

// api 是 crush server 客户端,由 NewServer 启动时赋值;测试可自行覆盖。
var api *crushapi.Client
