package crushapi

import (
	"context"
	"net/http"
	"net/url"
)

// CreateWorkspace 在 crush server 上激活 path 对应的 workspace 并返回它。
//
// crush 的 workspace 是运行时 claim 制的:只有被客户端 POST /v1/workspaces
// 激活、且保持一条 events SSE 流的 workspace 才存在于 GET /v1/workspaces,
// 否则过 grace 期就被回收。clientID 让 server 按 client 幂等复用同一个
// workspace,重复调用不会产生副本。
func (c *Client) CreateWorkspace(ctx context.Context, path, clientID string) (Workspace, error) {
	var ws Workspace
	body := struct {
		Path     string `json:"path"`
		ClientID string `json:"client_id,omitempty"`
	}{Path: path, ClientID: clientID}
	if err := c.do(ctx, http.MethodPost, "/v1/workspaces", body, &ws, http.StatusOK); err != nil {
		return Workspace{}, err
	}
	return ws, nil
}

// ReleaseWorkspace 放弃 clientID 对该 workspace 的 claim。
//
// 注意语义:server 端这是 releaseHold,不是删除磁盘数据。没有任何 client
// 继续 claim 时 workspace 会被 teardown 并从 GET /v1/workspaces 消失,
// 但会话数据仍留在各项目的 .crush/crush.db 里。若 crush TUI 或另一个
// client 仍持有它,workspace 会继续存在。
func (c *Client) ReleaseWorkspace(ctx context.Context, id, clientID string) error {
	q := url.Values{"client_id": {clientID}}.Encode()
	return c.do(ctx, http.MethodDelete, "/v1/workspaces/"+url.PathEscape(id)+"?"+q, nil, nil, http.StatusOK)
}

// GetWorkspaceRawConfig 返回 workspace 的完整配置(解码为通用 map)。
//
// 用 map 而非强类型结构:providers 是一张以 provider id 为键的表,且
// crush 随版本增删字段,强类型结构会在字段变化时静默丢数据。设置页只
// 读取 providers 子表,写入走 SetConfigField 的 JSONPath,不依赖结构。
func (c *Client) GetWorkspaceRawConfig(ctx context.Context, wsID string) (map[string]any, error) {
	var cfg map[string]any
	path := "/v1/workspaces/" + url.PathEscape(wsID) + "/config"
	if err := c.do(ctx, http.MethodGet, path, nil, &cfg, http.StatusOK); err != nil {
		return nil, err
	}
	return cfg, nil
}

// SetConfigField 按 JSONPath 写一个配置字段。scope 为 ScopeGlobal(0) 时
// 写全局 config.json,ScopeWorkspace(1) 时写项目内 .crush/crush.json。
//
// server 端写盘后会自动 reload,但 agent 持有的模型实例不会因此重建,
// 改 provider/model 后需要再调 UpdateAgent。
func (c *Client) SetConfigField(ctx context.Context, wsID string, scope int, key string, value any) error {
	body := struct {
		Scope int    `json:"scope"`
		Key   string `json:"key"`
		Value any    `json:"value"`
	}{Scope: scope, Key: key, Value: value}
	path := "/v1/workspaces/" + url.PathEscape(wsID) + "/config/set"
	return c.do(ctx, http.MethodPost, path, body, nil, http.StatusOK)
}

// SetProviderKey 设置某个 provider 的 API key。走专用端点而不是
// config/set,因为 server 端对 key 有额外的规范化处理(支持 oauth 凭证
// 与 $ENV 模板)。kind 目前只用 "string"。
func (c *Client) SetProviderKey(ctx context.Context, wsID string, scope int, providerID, apiKey string) error {
	body := struct {
		Scope      int    `json:"scope"`
		ProviderID string `json:"provider_id"`
		Kind       string `json:"kind"`
		APIKey     string `json:"api_key"`
	}{Scope: scope, ProviderID: providerID, Kind: "string", APIKey: apiKey}
	path := "/v1/workspaces/" + url.PathEscape(wsID) + "/config/provider-key"
	return c.do(ctx, http.MethodPost, path, body, nil, http.StatusOK)
}
