package prewarm

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// permTimeout 是审批卡的等待上限,与 ccrush 保持同一口径(默认 600 秒,
// 可用 CRUSH_WEB_PERM_TIMEOUT 覆盖,便于测试)。超时后向 crush 回传
// deny:agent 的下一次工具调用拿到「权限被拒」,由它自己决定终止任务
// 还是改用别的工具。
var permTimeout = func() time.Duration {
	if v := os.Getenv("CRUSH_WEB_PERM_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			return d
		}
	}
	return 600 * time.Second
}()

// autoApproveTools 是「工作目录内可直接放行」的工具:文件读写类,
// Path 已经指到要动的目录,工作目录内的改动不必再让人点一次。
var autoApproveTools = map[string]bool{
	"write":    true,
	"edit":     true,
	"multiedit": true,
}

// permTimer 是一条待审批请求的超时守卫;payload 是事件内层原始 JSON,
// 超时 deny 时原样回传(id 与其它字段都在里面,不依赖本地结构体)。
type permTimer struct {
	timer   *time.Timer
	payload json.RawMessage
}

var permState = struct {
	mu     sync.Mutex
	timers map[string]*permTimer
}{timers: map[string]*permTimer{}}

// permKey 生成超时守卫的键:同一个 workspace 里 tool_call_id 唯一。
func permKey(wsID, toolCallID string) string { return wsID + "\x00" + toolCallID }

// watchPermission 处理一帧 SSE 里的审批语义:工作目录内的写类请求直接
// 会话级放行(不弹卡),其余请求起 permTimeout 定时器;任意客户端解决
// 请求后服务端会发 permission_notification,据此取消定时器。
//
// 解析失败、类型不认识一律静默——这是尽力而为的旁路,不能影响
// notify 中枢与 SSE 保活。
func watchPermission(crushURL, wsID, wsPath string, raw []byte) {
	var outer struct {
		Type    string `json:"type"`
		Payload struct {
			Type    string          `json:"type"`
			Payload json.RawMessage `json:"payload"`
		} `json:"payload"`
	}
	if json.Unmarshal(raw, &outer) != nil {
		return
	}
	inner := outer.Payload.Payload
	if len(inner) == 0 {
		return
	}

	switch outer.Type {
	case "permission_request":
		var p struct {
			ID         string `json:"id"`
			ToolName   string `json:"tool_name"`
			Path       string `json:"path"`
			Danger     string `json:"danger"`
			ToolCallID string `json:"tool_call_id"`
		}
		if json.Unmarshal(inner, &p) != nil || p.ID == "" {
			return
		}
		if autoApproveTools[strings.ToLower(p.ToolName)] && p.Danger == "" && insideDir(wsPath, p.Path) {
			go postGrant(crushURL, wsID, inner, "allow_session")
			return
		}
		armPermTimeout(crushURL, wsID, p.ToolCallID, inner)

	case "permission_notification":
		var n struct {
			ToolCallID string `json:"tool_call_id"`
		}
		if json.Unmarshal(inner, &n) == nil {
			cancelPermTimeout(wsID, n.ToolCallID)
		}
	}
}

// armPermTimeout 为一条请求起超时守卫(重复到达同一条请求时重置)。
func armPermTimeout(crushURL, wsID, toolCallID string, payload json.RawMessage) {
	if toolCallID == "" {
		return
	}
	key := permKey(wsID, toolCallID)
	permState.mu.Lock()
	if old, ok := permState.timers[key]; ok {
		old.timer.Stop()
	}
	permState.timers[key] = &permTimer{
		payload: payload,
		timer: time.AfterFunc(permTimeout, func() {
			permState.mu.Lock()
			delete(permState.timers, key)
			permState.mu.Unlock()
			log.Printf("prewarm: permission %s timed out after %s, denying", key, permTimeout)
			postGrant(crushURL, wsID, payload, "deny")
		}),
	}
	permState.mu.Unlock()
}

// cancelPermTimeout 在某条请求已被解决时停掉它的超时守卫。
func cancelPermTimeout(wsID, toolCallID string) {
	if toolCallID == "" {
		return
	}
	key := permKey(wsID, toolCallID)
	permState.mu.Lock()
	if t, ok := permState.timers[key]; ok {
		t.timer.Stop()
		delete(permState.timers, key)
	}
	permState.mu.Unlock()
}

// postGrant 向 crush 提交一次授权决定。permission 用原始 JSON 回传,
// 服务端只按 id 匹配 pending,其余字段原样带上即可。
func postGrant(crushURL, wsID string, permission json.RawMessage, action string) {
	body, err := json.Marshal(struct {
		Permission json.RawMessage `json:"permission"`
		Action     string          `json:"action"`
	}{Permission: permission, Action: action})
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	u := strings.TrimRight(crushURL, "/") + "/v1/workspaces/" + url.PathEscape(wsID) + "/permissions/grant"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("prewarm: grant %s: %v", action, err)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("prewarm: grant %s: HTTP %d", action, resp.StatusCode)
	}
}

// insideDir 判断 p 是否落在 dir 之内(或就是 dir)。p 可能是相对路径
// (crush 对工作目录内文件用相对 Path),一律按 dir 解析。
func insideDir(dir, p string) bool {
	if p == "" || dir == "" {
		return false
	}
	d := filepath.Clean(dir)
	abs := p
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(d, abs)
	}
	abs = filepath.Clean(abs)
	if abs == d {
		return true
	}
	return strings.HasPrefix(abs, d+string(filepath.Separator))
}
