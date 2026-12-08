package web

import (
	"log"
	"net/http"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// permToggleData 是权限按钮片段(define "perm-toggle")的渲染数据。
type permToggleData struct {
	pageData
	Skip bool
}

// init 注册 composer 设置区的两个 POST 路由(T15,路由契约见 00-index
// §D3):权限模式切换与模型设置。
func init() {
	mux.HandleFunc("POST /workspaces/{id}/permission-mode", handlePermissionMode)
	mux.HandleFunc("POST /workspaces/{id}/model", handleModelSet)
}

// handlePermissionMode 处理权限模式切换:表单字段 skip=1(自主)/0(询问),
// 成功返回新按钮片段供 htmx 替换按钮自身,失败 500(htmx 全局 toast 展示
// 错误体)。
func handlePermissionMode(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("id")
	skipStr := r.FormValue("skip")
	if skipStr != "0" && skipStr != "1" {
		http.Error(w, "参数错误:skip 必须是 0 或 1。", http.StatusBadRequest)
		return
	}
	skip := skipStr == "1"
	if err := api.SetPermissionsSkip(r.Context(), wsID, skip); err != nil {
		log.Printf("SetPermissionsSkip: %v", err)
		http.Error(w, "切换权限模式失败:"+err.Error(), http.StatusInternalServerError)
		return
	}
	renderFragment(w, []string{composerTemplate}, "perm-toggle", permToggleData{
		pageData: pageData{WorkspaceID: wsID},
		Skip:     skip,
	})
}

// handleModelSet 处理模型切换:表单字段 model_type(large|small)、provider、
// model,POST 到 server 的 config/model(scope=workspace,线上为 int 1),成功
// 后再 POST agent/update 让 coordinator 立即重载模型配置(与 TUI 切换流程
// 一致;否则 GET /agent 的 model_cfg 会一直显示旧模型,直到下次 run 前才
// 刷新)。server 语义:新模型对后续 run 生效,当前运行不打断。
func handleModelSet(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("id")
	modelType := r.FormValue("model_type")
	provider := r.FormValue("provider")
	model := r.FormValue("model")
	if modelType != "large" && modelType != "small" {
		http.Error(w, "参数错误:model_type 必须是 large 或 small。", http.StatusBadRequest)
		return
	}
	if provider == "" || model == "" {
		http.Error(w, "参数错误:provider 与 model 不能为空。", http.StatusBadRequest)
		return
	}
	sel := crushapi.SelectedModelInfo{Model: model, Provider: provider}
	if err := api.SetModel(r.Context(), wsID, modelType, crushapi.ScopeWorkspace, sel); err != nil {
		log.Printf("SetModel: %v", err)
		http.Error(w, "切换模型失败:"+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := api.UpdateAgent(r.Context(), wsID); err != nil {
		log.Printf("UpdateAgent: %v", err)
		http.Error(w, "切换模型失败:"+err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}
