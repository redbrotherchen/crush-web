// Package notify 是 crush-web 的全局待审批/待回答中枢:prewarm 的 SSE
// 读帧循环把每个 workspace 的原始事件帧喂进来(Ingest),本包解析双层
// 信封、按 workspace/会话累积待处理卡片,并在对应的 notification 或
// run_complete 到达时清理。侧边栏红点(GET /pending-requests)与会话页
// 待处理卡片(T17)都从这里读取。
//
// API 签名是跨 ticket 契约(docs/tickets/00-index.md §D2),不要改动。
package notify

import (
	"encoding/json"
	"sync"
)

// 外层 PayloadType 判别值(与 crush internal/pubsub/events.go 全集
// 的相关子集,见 docs/tickets/00-index.md §B)。
const (
	typePermissionRequest      = "permission_request"
	typePermissionNotification = "permission_notification"
	typeQuestionRequest        = "question_batch_request"
	typeQuestionNotification   = "question_batch_notification"
	typeRunComplete            = "run_complete"
)

// 内层信封判别值:created/updated 累积(幂等 upsert),deleted 移除。
const (
	innerCreated = "created"
	innerUpdated = "updated"
	innerDeleted = "deleted"
)

// PendingInfo 是一个 workspace 的待处理摘要。
type PendingInfo struct {
	Count     int    `json:"count"`
	SessionID string `json:"session_id"` // 首个待处理会话(红点跳转目标)
}

// PendingCard 是会话页落地渲染用的待处理卡片。Payload 是事件内层
// payload 的原始字节(proto.PermissionRequest / question 对象)。
type PendingCard struct {
	Kind    string          `json:"kind"` // "permission" | "question"
	Payload json.RawMessage `json:"payload"`
}

// card 是中枢内部的一张待处理卡:key 是清理时匹配用的 ID(permission
// 用 tool_call_id,question 用 batch id)。
type card struct {
	kind    string
	key     string
	payload json.RawMessage
}

// wsState 是一个 workspace 的待处理状态。order 记录会话到达顺序
// (map 无序,PendingSummary 的"首个待处理会话"依赖它)。
type wsState struct {
	order []string
	cards map[string][]card
}

// hub 是全局状态:mutex 保护,所有公开函数并发安全。
var hub = struct {
	mu sync.Mutex
	ws map[string]*wsState
}{ws: map[string]*wsState{}}

// Ingest 消费一个 workspace 的 SSE 整帧 data JSON(prewarm 收到帧时
// 调用),解析双层信封并维护待处理卡片。非法 JSON、未知类型、缺关键
// 字段的帧一律静默忽略——尽力而为,不打断调用方。
func Ingest(wsID string, raw []byte) {
	var outer struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	if json.Unmarshal(raw, &outer) != nil || outer.Type == "" {
		return
	}
	var inner struct {
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	if json.Unmarshal(outer.Payload, &inner) != nil {
		return
	}

	switch outer.Type {
	case typePermissionRequest:
		ingestCard(wsID, "permission", strField(inner.Payload, "tool_call_id"),
			strField(inner.Payload, "session_id"), inner.Type, inner.Payload)
	case typeQuestionRequest:
		ingestCard(wsID, "question", strField(inner.Payload, "id"),
			strField(inner.Payload, "session_id"), inner.Type, inner.Payload)
	case typePermissionNotification:
		removeByKey(wsID, strField(inner.Payload, "tool_call_id"))
	case typeQuestionNotification:
		removeByKey(wsID, strField(inner.Payload, "batch_id"))
	case typeRunComplete:
		removeSession(wsID, strField(inner.Payload, "session_id"))
	}
}

// PendingSummary 返回各 workspace 的待处理计数与首要会话(红点数据源)。
func PendingSummary() map[string]PendingInfo {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	out := map[string]PendingInfo{}
	for wsID, s := range hub.ws {
		var info PendingInfo
		for _, sid := range s.order {
			if len(s.cards[sid]) == 0 {
				continue
			}
			info.Count += len(s.cards[sid])
			if info.SessionID == "" {
				info.SessionID = sid
			}
		}
		if info.Count > 0 {
			out[wsID] = info
		}
	}
	return out
}

// PendingCards 返回某会话当前待处理的卡片,按到达顺序。
func PendingCards(wsID, sid string) []PendingCard {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	s := hub.ws[wsID]
	if s == nil {
		return nil
	}
	cards := s.cards[sid]
	out := make([]PendingCard, len(cards))
	for i, c := range cards {
		out[i] = PendingCard{Kind: c.kind, Payload: c.payload}
	}
	return out
}

// ingestCard 累积或移除一张待处理卡。created/updated 按 key 幂等
// upsert(同 key 重复到达不产生重复卡),deleted 移除;key 或 sid 为空的
// 畸形帧丢弃。
func ingestCard(wsID, kind, key, sid, innerType string, payload json.RawMessage) {
	if key == "" || sid == "" {
		return
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if innerType == innerDeleted {
		if s := hub.ws[wsID]; s != nil {
			removeKeyLocked(s, key)
		}
		return
	}
	if innerType != innerCreated && innerType != innerUpdated {
		return
	}
	s := hub.ws[wsID]
	if s == nil {
		s = &wsState{cards: map[string][]card{}}
		hub.ws[wsID] = s
	}
	if _, ok := s.cards[sid]; !ok {
		s.order = append(s.order, sid)
	}
	cards := s.cards[sid]
	for i := range cards {
		if cards[i].key == key {
			cards[i] = card{kind: kind, key: key, payload: payload}
			return
		}
	}
	s.cards[sid] = append(cards, card{kind: kind, key: key, payload: payload})
}

// removeByKey 移除一个 workspace 里 key 匹配的卡(跨会话:notification
// 只带 ID 不带会话)。
func removeByKey(wsID, key string) {
	if key == "" {
		return
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if s := hub.ws[wsID]; s != nil {
		removeKeyLocked(s, key)
	}
}

// removeKeyLocked 在持锁前提下跨会话移除 key 匹配的卡,空会话一并剪枝。
func removeKeyLocked(s *wsState, key string) {
	for sid, cards := range s.cards {
		kept := make([]card, 0, len(cards))
		for _, c := range cards {
			if c.key != key {
				kept = append(kept, c)
			}
		}
		if len(kept) == 0 {
			delete(s.cards, sid)
		} else {
			s.cards[sid] = kept
		}
	}
	s.order = compactOrder(s.order, s.cards)
}

// removeSession 清空某会话的全部待处理卡(run_complete 后运行已结束)。
func removeSession(wsID, sid string) {
	if sid == "" {
		return
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	s := hub.ws[wsID]
	if s == nil {
		return
	}
	delete(s.cards, sid)
	s.order = compactOrder(s.order, s.cards)
	if len(s.cards) == 0 {
		delete(hub.ws, wsID)
	}
}

// compactOrder 重建会话到达顺序:只保留仍有卡的会话。
func compactOrder(order []string, cards map[string][]card) []string {
	kept := order[:0]
	for _, sid := range order {
		if len(cards[sid]) > 0 {
			kept = append(kept, sid)
		}
	}
	return kept
}

// strField 从 JSON 对象里取一个字符串字段;缺失或类型不符返回空串。
func strField(p json.RawMessage, field string) string {
	var v map[string]any
	if json.Unmarshal(p, &v) != nil {
		return ""
	}
	s, _ := v[field].(string)
	return s
}
