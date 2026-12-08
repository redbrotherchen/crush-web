package web

import (
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/redbrotherchen/crush-web/internal/crushapi"
)

// maxParamsDisplayLen 是卡片上参数摘要的最大展示长度(字符)。
const maxParamsDisplayLen = 500

// approvalParseErrorText 是审批 payload 解析失败的卡片文案。
const approvalParseErrorText = "审批数据异常,请在 TUI 处理"

// approvalCardData 是审批卡片模板(approval.html 的 "approvalcard")的
// 渲染数据:Permission 与 Question 二选一(另一个指针为 nil),模板按
// .Question 是否非空选择卡片分支。
type approvalCardData struct {
	Permission   *crushapi.PermissionRequest
	Question     *crushapi.QuestionRequest
	ParamsMasked string // permission 卡片的打码参数摘要
	ParamsJSON   string // permission 卡片的原始 params JSON(隐藏字段原样回传)
	WorkspaceID  string
}

// init 注册审批相关四条路由(路由契约见 docs/tickets/00-index.md §C)。
func init() {
	mux.HandleFunc("POST /workspaces/{id}/sessions/{sid}/approval-card", handleApprovalCard)
	mux.HandleFunc("POST /workspaces/{id}/permissions/grant", handlePermissionGrant)
	mux.HandleFunc("POST /workspaces/{id}/questions/answer", handleQuestionsAnswer)
	mux.HandleFunc("POST /workspaces/{id}/questions/cancel", handleQuestionsCancel)
}

// handleApprovalCard 渲染审批卡片:读表单字段 payload(SSE 事件内层
// payload JSON,由页面 JS 转发),含 questions 键渲染 question 卡片,
// 否则渲染 permission 卡片;解析失败返回 200 错误小卡片(不 500,HTMX
// 才能把错误片段换入 #approval-slot)。
func handleApprovalCard(w http.ResponseWriter, r *http.Request) {
	payload := r.FormValue("payload")
	var probe map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &probe); err != nil {
		writeApprovalError(w, approvalParseErrorText)
		return
	}
	data := approvalCardData{WorkspaceID: r.PathValue("id")}
	if _, ok := probe["questions"]; ok {
		var q crushapi.QuestionRequest
		if err := json.Unmarshal([]byte(payload), &q); err != nil {
			writeApprovalError(w, approvalParseErrorText)
			return
		}
		data.Question = &q
	} else {
		var p crushapi.PermissionRequest
		if err := json.Unmarshal([]byte(payload), &p); err != nil {
			writeApprovalError(w, approvalParseErrorText)
			return
		}
		data.Permission = &p
		if p.Params != nil {
			data.ParamsMasked = maskParams(p.Params)
		}
		data.ParamsJSON = string(probe["params"]) // 原始字节,回传时保持原样
	}
	renderFragment(w, []string{"session/approval.html"}, "approvalcard", data)
}

// handlePermissionGrant 处理批准/拒绝表单:隐藏字段逐个显式读取,原样回传
// 组装 PermissionGrant;params_json 反序列化为 any 塞进 Params;crush
// 返回 resolved=false(已被其他客户端处理)视为成功。
func handlePermissionGrant(w http.ResponseWriter, r *http.Request) {
	grant := r.FormValue("grant")
	if grant != "allow" && grant != "deny" {
		writeApprovalError(w, "无效的审批操作")
		return
	}
	var params any
	if raw := r.FormValue("params_json"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &params); err != nil {
			writeApprovalError(w, "审批参数解析失败: "+err.Error())
			return
		}
	}
	req := crushapi.PermissionGrant{
		Permission: crushapi.PermissionRequest{
			ID:          r.FormValue("id"),
			SessionID:   r.FormValue("session_id"),
			ToolCallID:  r.FormValue("tool_call_id"),
			ToolName:    r.FormValue("tool_name"),
			Description: r.FormValue("description"),
			Action:      r.FormValue("action"),
			Params:      params,
			Path:        r.FormValue("path"),
		},
		Action: grant,
	}
	resolved, err := api.GrantPermission(r.Context(), r.PathValue("id"), req)
	if err != nil {
		writeApprovalError(w, err.Error())
		return
	}
	if !resolved {
		writeApprovalResult(w, "已被其他客户端处理")
		return
	}
	if grant == "allow" {
		writeApprovalResult(w, "已批准")
	} else {
		writeApprovalResult(w, "已拒绝")
	}
}

// handleQuestionsAnswer 处理问题作答表单:batch_request_id + 每组
// qid.<i>/qtype.<i>/q.<i>,按题型把表单值映射到 QuestionResponse
// (yes_no → Yes;single_choice/multi_choice → SelectedIDs;free_text →
// FillInText)。
func handleQuestionsAnswer(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeApprovalError(w, err.Error())
		return
	}
	batchID := r.PostFormValue("batch_request_id")
	var responses []crushapi.QuestionResponse
	for i := 0; ; i++ {
		key := strconv.Itoa(i)
		qid := r.PostFormValue("qid." + key)
		if qid == "" {
			break
		}
		qtype := r.PostFormValue("qtype." + key)
		vals := r.PostForm["q."+key]
		resp := crushapi.QuestionResponse{QuestionID: qid}
		switch qtype {
		case "yes_no":
			v := ""
			if len(vals) > 0 {
				v = vals[0]
			}
			yes := strings.EqualFold(v, "yes") || strings.EqualFold(v, "true") || v == "1"
			resp.Yes = &yes
		case "single_choice":
			if len(vals) > 0 && vals[0] != "" {
				resp.SelectedIDs = []string{vals[0]}
			}
		case "multi_choice":
			resp.SelectedIDs = vals
		case "free_text":
			if len(vals) > 0 {
				resp.FillInText = vals[0]
			}
		}
		responses = append(responses, resp)
	}
	err := api.AnswerQuestions(r.Context(), r.PathValue("id"), crushapi.QuestionAnswer{
		BatchRequestID: batchID,
		Responses:      responses,
	})
	if err != nil {
		writeApprovalError(w, err.Error())
		return
	}
	writeApprovalResult(w, "已提交答案")
}

// handleQuestionsCancel 处理取消提问表单,batch_request_id 原样回传。
func handleQuestionsCancel(w http.ResponseWriter, r *http.Request) {
	batchID := r.FormValue("batch_request_id")
	if err := api.CancelQuestions(r.Context(), r.PathValue("id"), batchID); err != nil {
		writeApprovalError(w, err.Error())
		return
	}
	writeApprovalResult(w, "已取消")
}

// writeApprovalResult 写一个不可见的占位片段:outerHTML 替换后卡片从
// 页面上消失(不再用「已批准」这类可见卡长时间挡住会话),结果通过
// HX-Trigger 的 approvalResult 事件交给页面 toast 提示。
func writeApprovalResult(w http.ResponseWriter, text string) {
	if text != "" {
		payload, err := json.Marshal(map[string]any{
			"approvalResult": map[string]string{"message": text},
		})
		if err == nil {
			w.Header().Set("HX-Trigger", string(payload))
		}
	}
	fmt.Fprint(w, `<div class="approval-card approval-done" hidden></div>`)
}

// writeApprovalError 写错误提示片段,同样覆盖卡片位置;文案来自 crush
// 错误或本地校验,一律转义。
func writeApprovalError(w http.ResponseWriter, text string) {
	fmt.Fprintf(w, `<div class="approval-card error-card"><p>%s</p></div>`, template.HTMLEscapeString(text))
}

// maskParams 打码 v 后返回 JSON 摘要:在结构化值上递归复制,键名含
// key|token|secret|password(不区分大小写)的值替换为 "***",再序列化;
// 输出截断到 maxParamsDisplayLen 字符(按 UTF-8 边界截断,不切坏多字节
// 字符)。
func maskParams(v any) string {
	s, err := json.Marshal(maskValue(v))
	if err != nil {
		return ""
	}
	out := string(s)
	if len(out) > maxParamsDisplayLen {
		out = out[:maxParamsDisplayLen]
		for !utf8.ValidString(out) {
			out = out[:len(out)-1]
		}
	}
	return out
}

// maskValue 递归复制 v,把敏感键(见 isSensitiveKey)的值整体替换为
// "***"。
func maskValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, val := range t {
			if isSensitiveKey(k) {
				m[k] = "***"
			} else {
				m[k] = maskValue(val)
			}
		}
		return m
	case []any:
		s := make([]any, len(t))
		for i, val := range t {
			s[i] = maskValue(val)
		}
		return s
	default:
		return v
	}
}

// isSensitiveKey 判断键名是否包含 key/token/secret/password(不区分
// 大小写),命中即打码。
func isSensitiveKey(k string) bool {
	k = strings.ToLower(k)
	return strings.Contains(k, "key") ||
		strings.Contains(k, "token") ||
		strings.Contains(k, "secret") ||
		strings.Contains(k, "password")
}
