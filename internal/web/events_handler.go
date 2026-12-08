package web

import (
	"net/http"

	"github.com/redbrotherchen/crush-web/internal/events"
)

func init() {
	mux.HandleFunc("GET /workspaces/{id}/events/stream", func(w http.ResponseWriter, r *http.Request) {
		events.Handler(api.BaseURL())(w, r)
	})
}
