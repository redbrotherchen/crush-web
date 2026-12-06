package notify

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// frame 构造一个双层信封 SSE 帧 JSON:外层 {"type", "payload"},内层
// {"type": created|updated|deleted, "payload": <inner>}。
func frame(outerType, innerType, inner string) []byte {
	return []byte(`{"type":"` + outerType + `","payload":{"type":"` + innerType + `","payload":` + inner + `}}`)
}

// resetHub 清空中枢全部状态。notify 是全局单例,测试必须各自复位,
// 避免用例之间相互污染。
func resetHub() {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	hub.ws = map[string]*wsState{}
}

// TestIngestAccumulates:permission_request 与 question_batch_request
// 累积为卡片(剥两层信封),摘要计数与首个会话正确,payload 是内层
// payload 的原始字节。
func TestIngestAccumulates(t *testing.T) {
	resetHub()
	Ingest("ws1", frame("permission_request", "created",
		`{"session_id":"s1","tool_call_id":"tc1","tool_name":"bash"}`))
	Ingest("ws1", frame("question_batch_request", "created",
		`{"session_id":"s1","id":"qb1","questions":[]}`))

	info, ok := PendingSummary()["ws1"]
	if !ok {
		t.Fatalf("PendingSummary missing ws1: %+v", PendingSummary())
	}
	if info.Count != 2 || info.SessionID != "s1" {
		t.Fatalf("ws1 info = %+v, want count=2 session_id=s1", info)
	}
	cards := PendingCards("ws1", "s1")
	if len(cards) != 2 {
		t.Fatalf("PendingCards = %d, want 2", len(cards))
	}
	if cards[0].Kind != "permission" || cards[1].Kind != "question" {
		t.Fatalf("kinds = %q,%q, want permission,question", cards[0].Kind, cards[1].Kind)
	}
	var p struct {
		ToolCallID string `json:"tool_call_id"`
	}
	if err := json.Unmarshal(cards[0].Payload, &p); err != nil || p.ToolCallID != "tc1" {
		t.Fatalf("payload = %s (err=%v), want tool_call_id tc1", cards[0].Payload, err)
	}
}

// TestIngestPermissionNotification:permission_notification 按 tool_call_id
// 清除匹配卡,同会话其他卡不受影响。
func TestIngestPermissionNotification(t *testing.T) {
	resetHub()
	Ingest("ws1", frame("permission_request", "created", `{"session_id":"s1","tool_call_id":"tc1"}`))
	Ingest("ws1", frame("permission_request", "created", `{"session_id":"s1","tool_call_id":"tc2"}`))
	Ingest("ws1", frame("permission_notification", "created", `{"tool_call_id":"tc1","granted":true}`))

	info := PendingSummary()["ws1"]
	if info.Count != 1 {
		t.Fatalf("ws1 count = %d, want 1", info.Count)
	}
	cards := PendingCards("ws1", "s1")
	if len(cards) != 1 {
		t.Fatalf("cards = %d, want 1", len(cards))
	}
	var p struct {
		ToolCallID string `json:"tool_call_id"`
	}
	if err := json.Unmarshal(cards[0].Payload, &p); err != nil || p.ToolCallID != "tc2" {
		t.Fatalf("remaining card = %s, want tc2", cards[0].Payload)
	}
}

// TestIngestQuestionNotification:question_batch_notification 按 batch_id
// 清除匹配卡。
func TestIngestQuestionNotification(t *testing.T) {
	resetHub()
	Ingest("ws1", frame("question_batch_request", "created", `{"session_id":"s1","id":"qb1"}`))
	Ingest("ws1", frame("question_batch_notification", "created", `{"batch_id":"qb1"}`))

	if info, ok := PendingSummary()["ws1"]; ok && info.Count != 0 {
		t.Fatalf("ws1 info = %+v, want gone", info)
	}
	if cards := PendingCards("ws1", "s1"); len(cards) != 0 {
		t.Fatalf("cards = %+v, want empty", cards)
	}
}

// TestIngestRunComplete:run_complete 清空该会话全部卡片,同 workspace
// 其他会话不受影响。
func TestIngestRunComplete(t *testing.T) {
	resetHub()
	Ingest("ws1", frame("permission_request", "created", `{"session_id":"s1","tool_call_id":"tc1"}`))
	Ingest("ws1", frame("question_batch_request", "created", `{"session_id":"s1","id":"qb1"}`))
	Ingest("ws1", frame("permission_request", "created", `{"session_id":"s2","tool_call_id":"tc2"}`))
	Ingest("ws1", frame("run_complete", "created", `{"session_id":"s1","run_id":"r1"}`))

	if cards := PendingCards("ws1", "s1"); len(cards) != 0 {
		t.Fatalf("s1 cards = %+v, want empty", cards)
	}
	info := PendingSummary()["ws1"]
	if info.Count != 1 || info.SessionID != "s2" {
		t.Fatalf("ws1 info = %+v, want count=1 session_id=s2", info)
	}
}

// TestIngestWorkspaceIsolation:同名 tool_call_id/batch id 在不同
// workspace 之间互不清理;摘要按 workspace 分桶。
func TestIngestWorkspaceIsolation(t *testing.T) {
	resetHub()
	Ingest("ws1", frame("permission_request", "created", `{"session_id":"s1","tool_call_id":"tc1"}`))
	Ingest("ws2", frame("permission_request", "created", `{"session_id":"s1","tool_call_id":"tc1"}`))
	Ingest("ws2", frame("permission_notification", "created", `{"tool_call_id":"tc1"}`))

	info1, ok1 := PendingSummary()["ws1"]
	if !ok1 || info1.Count != 1 || info1.SessionID != "s1" {
		t.Fatalf("ws1 info = %+v (ok=%v), want count=1 session_id=s1", info1, ok1)
	}
	if _, ok2 := PendingSummary()["ws2"]; ok2 {
		t.Fatalf("ws2 should be gone: %+v", PendingSummary())
	}
}

// TestIngestMalformed:非法 JSON、缺 type、缺关键字段的帧全部静默忽略,
// 不 panic 不落卡。
func TestIngestMalformed(t *testing.T) {
	resetHub()
	Ingest("ws1", []byte(`not json`))
	Ingest("ws1", []byte(`{}`))
	Ingest("ws1", []byte(`{"type":"permission_request","payload":`))
	Ingest("ws1", []byte(`{"type":"permission_request","payload":{}}`))
	Ingest("ws1", frame("unknown_type", "created", `{"session_id":"s1"}`))
	Ingest("ws1", frame("permission_request", "created", `{}`))
	Ingest("ws1", frame("permission_request", "created", `{"tool_call_id":"tc1"}`))

	if len(PendingSummary()) != 0 {
		t.Fatalf("PendingSummary = %+v, want empty", PendingSummary())
	}
}

// TestIngestUpdatedUpserts:同 key 的 created→updated 幂等替换,不产生
// 重复卡。
func TestIngestUpdatedUpserts(t *testing.T) {
	resetHub()
	Ingest("ws1", frame("permission_request", "created",
		`{"session_id":"s1","tool_call_id":"tc1","description":"a"}`))
	Ingest("ws1", frame("permission_request", "updated",
		`{"session_id":"s1","tool_call_id":"tc1","description":"b"}`))

	cards := PendingCards("ws1", "s1")
	if len(cards) != 1 {
		t.Fatalf("cards = %d, want 1", len(cards))
	}
	if !strings.Contains(string(cards[0].Payload), `"b"`) {
		t.Fatalf("payload = %s, want updated description", cards[0].Payload)
	}
	if info := PendingSummary()["ws1"]; info.Count != 1 {
		t.Fatalf("count = %d, want 1", info.Count)
	}
}

// TestIngestDeletedRemoves:内层 deleted 的 request 事件移除匹配卡。
func TestIngestDeletedRemoves(t *testing.T) {
	resetHub()
	Ingest("ws1", frame("permission_request", "created", `{"session_id":"s1","tool_call_id":"tc1"}`))
	Ingest("ws1", frame("permission_request", "deleted", `{"session_id":"s1","tool_call_id":"tc1"}`))

	if len(PendingSummary()) != 0 {
		t.Fatalf("PendingSummary = %+v, want empty", PendingSummary())
	}
}

// TestConcurrentIngestAndSummary:并发 Ingest/PendingSummary/PendingCards
// 不 panic、不丢卡(普通测试即可,不需 -race)。
func TestConcurrentIngestAndSummary(t *testing.T) {
	resetHub()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				Ingest("ws1", frame("permission_request", "created",
					fmt.Sprintf(`{"session_id":"s1","tool_call_id":"tc-%d-%d"}`, n, j)))
			}
		}(i)
	}
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				_ = PendingSummary()
				_ = PendingCards("ws1", "s1")
			}
		}()
	}
	wg.Wait()

	if info := PendingSummary()["ws1"]; info.Count != 400 {
		t.Fatalf("count = %d, want 400", info.Count)
	}
}
