package web

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// composerTemplate 是 composer 片段的模板文件,define 名钉死 "composer"
// (00-index §C 路由契约);T15 在同文件加了 "perm-toggle" define 供权限
// 按钮片段路由复用。
const composerTemplate = "session/composer.html"

// maxPromptLength 是 prompt 的长度上限(字符数,ticket 钉死 100k)。
const maxPromptLength = 100_000

// maxAttachmentSize 是单个附件的大小上限(与 TUI 的
// common.MaxAttachmentSize 一致,5MB)。
const maxAttachmentSize = 5 * 1024 * 1024

// modelSelectValueSep 是选择器 option value 里 provider 与 model 的分隔符
// ("provider|model",ticket 钉死)。
const modelSelectValueSep = "|"

// composerData 是 composer 片段的渲染数据:WorkspaceID + SessionID 用于拼
// hx-post URL;Prompt 在失败/校验错误时保留原输入;Status/Error 分别承载
// 成功状态行与错误提示。T15 追加设置区数据:任一子数据加载失败只降级
// 对应控件(隐藏/禁用),不 500(见 loadComposerSettings)。
type composerData struct {
	pageData
	SessionID string
	Prompt    string
	Status    string
	Error     string

	PermOK bool
	Skip   bool

	ProvidersOK  bool
	RingOK       bool
	Ring         contextRing
	LargeGroups  []modelOptGroup
	LargeCurrent string
	LargeName    string
	SmallGroups  []modelOptGroup
	SmallCurrent string
	SmallName    string

	// LargeShort/SmallShort 是窄屏用的短名(见 shortModelName)。桌面端仍用
	// 完整 LargeName;手机端 CSS 用 data-short 把长名换成短名,避免胶囊被
	// 截断成两个一模一样的 "credit/tra…"。
	LargeShort string
	SmallShort string
}

// contextRing 是 context 用量圆环的数据:Used/Window 是累计 token 与
// context_window,Buffer 是末尾 compact 阈值段长度。
type contextRing struct {
	Used    int64
	Window  int64
	Buffer  int64
	Tooltip string
}

// modelOption 是模型选择器的一个选项;Value 编码为 "provider|model";
// Model 是不含 provider 的模型显示名(自定义下拉闭合态与面板显示用,
// 手机端宽度有限不显示 provider,只读面板分组标题)。
type modelOption struct {
	Value    string
	Label    string
	Model    string
	Selected bool
}

// modelOptGroup 是按 provider 分组的选项组。
type modelOptGroup struct {
	ProviderName string
	Options      []modelOption
}

// init 注册 composer 路由(T09):GET 片段由 T08 的 #composer 占位经
// hx-get hx-trigger="load" 加载;POST 处理发消息表单。
func init() {
	mux.HandleFunc("GET /workspaces/{id}/sessions/{sid}/composer", handleComposerGet)
	mux.HandleFunc("POST /workspaces/{id}/sessions/{sid}/message", handleComposerMessage)
}

// handleComposerGet 渲染 composer 表单片段(不含 base 壳,define
// "composer"),含设置区(权限开关 + 模型选择器 + context 圆环)。
func handleComposerGet(w http.ResponseWriter, r *http.Request) {
	data := composerData{
		pageData:  pageData{WorkspaceID: r.PathValue("id")},
		SessionID: r.PathValue("sid"),
	}
	loadComposerSettings(r.Context(), data.WorkspaceID, data.SessionID, &data)
	renderComposer(w, data)
}

// handleComposerMessage 处理发消息提交:trim 后为空且无附件、或超长时
// 直接渲染片段内校验错误,不发请求;SendMessage 成功渲染空输入 + 已提交
// 状态;失败渲染保留原输入 + 错误提示。附件从 multipart 表单的
// attachments 文件字段读取(见 parseAttachments)。设置区数据同样尽力
// 加载,保证替换后的片段控件不丢。
func handleComposerMessage(w http.ResponseWriter, r *http.Request) {
	wsID := r.PathValue("id")
	sid := r.PathValue("sid")
	raw := r.FormValue("prompt")
	prompt := strings.TrimSpace(raw)

	data := composerData{
		pageData:  pageData{WorkspaceID: wsID},
		SessionID: sid,
	}
	attachments, aerr := parseAttachments(r)
	if aerr != nil {
		data.Prompt, data.Error = raw, aerr.Error()
	} else if prompt == "" && len(attachments) == 0 {
		data.Prompt, data.Error = raw, "请输入内容后再发送。"
	} else if len(prompt) > maxPromptLength {
		data.Prompt, data.Error = raw, "内容过长(上限 100k 字符)。"
	} else if err := api.SendMessage(r.Context(), wsID, crushapi.AgentMessage{SessionID: sid, Prompt: prompt, Attachments: attachments}); err != nil {
		log.Printf("SendMessage: %v", err)
		data.Prompt, data.Error = raw, "发送失败:"+err.Error()
	} else {
		data.Status = "已提交,等待回复…"
	}
	loadComposerSettings(r.Context(), wsID, sid, &data)
	renderComposer(w, data)
}

// parseAttachments 读取 multipart 表单 attachments 文件字段并转为
// crushapi.Attachment(content 为 base64)。非 multipart 或无文件时返回
// nil;单个文件超过 maxAttachmentSize 报错。
func parseAttachments(r *http.Request) ([]crushapi.Attachment, error) {
	if r.MultipartForm == nil {
		return nil, nil
	}
	files := r.MultipartForm.File["attachments"]
	if len(files) == 0 {
		return nil, nil
	}
	atts := make([]crushapi.Attachment, 0, len(files))
	for _, fh := range files {
		if fh.Size > maxAttachmentSize {
			return nil, fmt.Errorf("附件 %s 超过 5MB 上限。", fh.Filename)
		}
		f, err := fh.Open()
		if err != nil {
			return nil, fmt.Errorf("读取附件 %s 失败: %w", fh.Filename, err)
		}
		content, err := io.ReadAll(f)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("读取附件 %s 失败: %w", fh.Filename, err)
		}
		mime := fh.Header.Get("Content-Type")
		if mime == "" {
			mime = http.DetectContentType(content)
		}
		atts = append(atts, crushapi.Attachment{
			FilePath: fh.Filename,
			FileName: fh.Filename,
			MimeType: mime,
			Content:  base64.StdEncoding.EncodeToString(content),
		})
	}
	return atts, nil
}

// loadComposerSettings 尽力而为地加载设置区数据:权限 skip、agent 信息、
// providers、默认小模型与当前会话 token。任一失败只记录日志并降级
// 对应控件(PermOK/RingOK/ProvidersOK 为 false 时模板隐藏或禁用),
// 绝不向上抛错。
func loadComposerSettings(ctx context.Context, wsID, sid string, data *composerData) {
	if skip, err := api.GetPermissionsSkip(ctx, wsID); err != nil {
		log.Printf("GetPermissionsSkip: %v", err)
	} else {
		data.PermOK = true
		data.Skip = skip
	}

	agent, err := api.GetAgentInfo(ctx, wsID)
	if err != nil {
		log.Printf("GetAgentInfo: %v", err)
	}

	providers, err := api.GetProviders(ctx, wsID)
	if err != nil {
		log.Printf("GetProviders: %v", err)
	} else {
		data.ProvidersOK = true
	}

	// 大模型当前值 = agent 的 model_cfg;小模型默认值 =
	// default-small-model(大模型 provider)。两个都失败时选择器只显示
	// 当前值选项。
	var large, small crushapi.SelectedModelInfo
	if agent.ModelCfg.Provider != "" || agent.ModelCfg.Model != "" {
		large = agent.ModelCfg
	}
	if large.Provider != "" {
		if sm, err := api.GetDefaultSmallModel(ctx, wsID, large.Provider); err != nil {
			log.Printf("GetDefaultSmallModel: %v", err)
		} else {
			small = sm
		}
	}
	data.LargeGroups, data.LargeCurrent = buildModelGroups(providers, large)
	data.SmallGroups, data.SmallCurrent = buildModelGroups(providers, small)
	data.LargeName = selectedModelName(data.LargeGroups)
	data.SmallName = selectedModelName(data.SmallGroups)
	data.LargeShort = shortModelName(data.LargeName)
	data.SmallShort = shortModelName(data.SmallName)

	// context 圆环:累计 prompt+completion tokens ÷ context_window。
	// buffer 段 = cw>200000 ? 20000 : 0.2*cw(crush compact 阈值口径)。
	if agent.Model.ContextWindow > 0 {
		if sess, ok := findSession(ctx, wsID, sid); ok {
			used := sess.PromptTokens + sess.CompletionTokens
			cw := agent.Model.ContextWindow
			buffer := cw / 5
			if cw > 200_000 {
				buffer = 20_000
			}
			data.RingOK = true
			data.Ring = contextRing{
				Used:    used,
				Window:  cw,
				Buffer:  buffer,
				Tooltip: fmt.Sprintf("已用 %d / 上限 %d · compact 阈值 %d · 累计口径", used, cw, buffer),
			}
		}
	}
}

// buildModelGroups 把 providers 的全部模型铺成 optgroup 结构并返回当前
// 选中值编码;current 不在列表里(providers 失败或模型被删)时补一个
// "当前" 组,保证选择器永远显示当前值。current 为空(agent 信息缺失)时
// 不补组、无选中项,浏览器回落首项。
func buildModelGroups(providers []crushapi.ProviderInfo, current crushapi.SelectedModelInfo) ([]modelOptGroup, string) {
	currentValue := current.Provider + modelSelectValueSep + current.Model
	var groups []modelOptGroup
	found := false
	for _, p := range providers {
		group := modelOptGroup{ProviderName: p.Name}
		for _, m := range p.Models {
			value := p.ID + modelSelectValueSep + m.ID
			selected := value == currentValue
			if selected {
				found = true
			}
			group.Options = append(group.Options, modelOption{
				Value:    value,
				Label:    p.Name + "/" + m.Name,
				Model:    m.Name,
				Selected: selected,
			})
		}
		if len(group.Options) > 0 {
			groups = append(groups, group)
		}
	}
	if !found && current.Provider != "" && current.Model != "" {
		groups = append([]modelOptGroup{{
			ProviderName: "当前",
			Options: []modelOption{{
				Value:    currentValue,
				Label:    current.Provider + "/" + current.Model,
				Model:    current.Model,
				Selected: true,
			}},
		}}, groups...)
	}
	return groups, currentValue
}

// selectedModelName 返回分组中选中项的模型显示名(自定义下拉闭合态展示),
// 无选中项时返回空串(模板显示占位文案,JS 初始化时回落首项)。
func selectedModelName(groups []modelOptGroup) string {
	for _, g := range groups {
		for _, o := range g.Options {
			if o.Selected {
				return o.Model
			}
		}
	}
	return ""
}

// shortModelName 把 `credit/trae/deepseek-v4.1-flash` 这类带路由前缀的模型
// 名压成末段 `deepseek-v4.1-flash`:手机端胶囊只有 ~110px,完整名会被截成
// 两个一模一样的 "credit/tra…",看不出选的是哪个模型。桌面端不调用它。
func shortModelName(name string) string {
	if i := strings.LastIndex(name, "/"); i >= 0 && i+1 < len(name) {
		return name[i+1:]
	}
	return name
}

// renderComposer 渲染 composer 片段;模板错误由 renderFragment 内部处理
// (500 + 日志)。
func renderComposer(w http.ResponseWriter, data composerData) {
	renderFragment(w, []string{composerTemplate}, "composer", data)
}
