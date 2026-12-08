package web

import (
	"log"
	"net/http"
	"regexp"
	"sort"
	"strings"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// providerIDPattern 限制 provider id 的字符集:它会被拼进配置的
// JSONPath(providers.<id>.base_url),带点号或空格的 id 会让 sjson
// 解析成错误的路径层级。
var providerIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// providerView 是设置页里单个 provider 的展示数据。APIKey 原样携带
// (本地 Basic Auth 之后的页面),模板用 password 输入框渲染。
type providerView struct {
	ID      string
	Name    string
	Type    string
	BaseURL string
	APIKey  string
	Models  []string
}

// settingsData 是设置页渲染数据。
type settingsData struct {
	pageData
	Providers []providerView
	Error     string
	Saved     bool
}

// init 注册设置页与 provider 保存路由。
func init() {
	mux.HandleFunc("GET /settings", handleSettingsPage)
	mux.HandleFunc("POST /settings/provider", handleProviderSave)
}

// handleSettingsPage 渲染 provider/model 配置页。
//
// provider 与模型是 per-workspace 的(读的是该 workspace 合并后的配置),
// 所以页面需要一个 workspace 上下文:用 ?ws= 指定,缺省取第一个。
func handleSettingsPage(w http.ResponseWriter, r *http.Request) {
	wsID := r.URL.Query().Get("ws")
	list, err := api.ListWorkspaces(r.Context())
	if err != nil {
		renderPage(w, []string{"settings.html"}, settingsData{
			pageData: pageData{Title: "设置", SidebarError: err.Error()},
			Error:    "无法连接 crush server:" + err.Error(),
		})
		return
	}
	if wsID == "" && len(list) > 0 {
		wsID = list[0].ID
	}

	cfg, err := api.GetWorkspaceRawConfig(r.Context(), wsID)
	if err != nil && len(list) > 0 && list[0].ID != wsID {
		// id 失效(server 重启过):回落到列表里的第一个。
		wsID = list[0].ID
		cfg, err = api.GetWorkspaceRawConfig(r.Context(), wsID)
	}

	data := settingsData{pageData: pageData{Title: "设置", WorkspaceID: wsID}}
	data.Saved = r.URL.Query().Get("saved") == "1"
	if err != nil {
		log.Printf("GetWorkspaceRawConfig: %v", err)
		data.Error = "读取配置失败:" + err.Error()
	} else {
		data.Providers = parseProviders(cfg)
	}
	data.Sidebar, data.SidebarError = loadSidebar(r.Context(), wsID)
	renderPage(w, []string{"settings.html"}, data)
}

// handleProviderSave 保存一个 provider 的 name/type/base_url/api_key/models。
//
// 写入走 config/set(JSONPath)+ config/provider-key(专用端点),两者都
// 落到全局配置(scope=0):用户期望"改一次所有工作区都生效"。改完调
// agent/update 让 coordinator 重建模型实例,否则要等下一轮 run 才认。
func handleProviderSave(w http.ResponseWriter, r *http.Request) {
	wsID := strings.TrimSpace(r.FormValue("ws"))
	id := strings.TrimSpace(r.FormValue("id"))
	name := strings.TrimSpace(r.FormValue("name"))
	ptype := strings.TrimSpace(r.FormValue("type"))
	baseURL := strings.TrimSpace(r.FormValue("base_url"))
	apiKey := strings.TrimSpace(r.FormValue("api_key"))
	models := parseModelLines(r.FormValue("models"))

	fail := func(msg string) {
		data := settingsData{
			pageData: pageData{Title: "设置", WorkspaceID: wsID},
			Error:    msg,
		}
		data.Sidebar, data.SidebarError = loadSidebar(r.Context(), wsID)
		if cfg, err := api.GetWorkspaceRawConfig(r.Context(), wsID); err == nil {
			data.Providers = parseProviders(cfg)
		}
		renderPage(w, []string{"settings.html"}, data)
	}

	if wsID == "" {
		fail("缺少 workspace 参数,请从侧栏重新进入设置。")
		return
	}
	if !providerIDPattern.MatchString(id) {
		fail("Provider ID 只能包含字母、数字、下划线和中划线,且不能以符号开头。")
		return
	}
	if baseURL == "" && ptype != "" {
		fail("请填写 Base URL,例如 https://api.deepseek.com/v1")
		return
	}

	// API key 单独走专用端点(server 端会对 $ENV 模板与 oauth 凭证做
	// 规范化);留空表示不修改现有 key。
	if apiKey != "" {
		if err := api.SetProviderKey(r.Context(), wsID, crushapi.ScopeGlobal, id, apiKey); err != nil {
			log.Printf("SetProviderKey: %v", err)
			fail("保存 API Key 失败:" + err.Error())
			return
		}
	}

	fields := map[string]any{
		"providers." + id + ".name":     firstNonEmpty(name, id),
		"providers." + id + ".base_url": baseURL,
	}
	if ptype != "" {
		fields["providers."+id+".type"] = ptype
	}
	if len(models) > 0 {
		list := make([]map[string]string, 0, len(models))
		for _, m := range models {
			list = append(list, map[string]string{"id": m, "name": m})
		}
		fields["providers."+id+".models"] = list
	}

	// 逐字段写入。server 每个字段写盘后都会 reload,字段数量是个位数,
	// 开销可接受;失败即停并回显已成功的部分。
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := api.SetConfigField(r.Context(), wsID, crushapi.ScopeGlobal, k, fields[k]); err != nil {
			log.Printf("SetConfigField %s: %v", k, err)
			fail("写入 " + k + " 失败:" + err.Error())
			return
		}
	}

	if err := api.UpdateAgent(r.Context(), wsID); err != nil {
		log.Printf("UpdateAgent: %v", err)
		fail("配置已写入,但重载模型失败(重启 crush server 后生效):" + err.Error())
		return
	}

	http.Redirect(w, r, "/settings?ws="+wsID+"&saved=1", http.StatusSeeOther)
}

// parseProviders 从配置的 providers 表里取出展示数据,按 id 排序保证
// 页面顺序稳定(map 遍历是随机的)。
func parseProviders(cfg map[string]any) []providerView {
	raw, _ := cfg["providers"].(map[string]any)
	if len(raw) == 0 {
		return nil
	}
	ids := make([]string, 0, len(raw))
	for id := range raw {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	out := make([]providerView, 0, len(ids))
	for _, id := range ids {
		m, _ := raw[id].(map[string]any)
		v := providerView{
			ID:      id,
			Name:    asString(m["name"]),
			Type:    asString(m["type"]),
			BaseURL: asString(m["base_url"]),
			APIKey:  asString(m["api_key"]),
		}
		if models, ok := m["models"].([]any); ok {
			for _, item := range models {
				mm, _ := item.(map[string]any)
				if mid := asString(mm["id"]); mid != "" {
					v.Models = append(v.Models, mid)
				}
			}
		}
		if v.Name == "" {
			v.Name = id
		}
		out = append(out, v)
	}
	return out
}

// asString 把 JSON 解码出来的任意值转成字符串,非字符串返回空串。
func asString(v any) string {
	s, _ := v.(string)
	return s
}

// parseModelLines 解析每行一个 model id 的多行文本。
func parseModelLines(raw string) []string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
