package web

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/redbrotherchen/crush-web/internal/notify"
)

// notifyFrame 构造一个双层信封 SSE 帧 JSON,喂给 notify 中枢模拟
// prewarm 收到的真实帧。
func notifyFrame(outerType, innerType, inner string) []byte {
	return []byte(`{"type":"` + outerType + `","payload":{"type":"` + innerType + `","payload":` + inner + `}}`)
}

// TestPendingRequests:/pending-requests 以规定 JSON 形状暴露 notify
// 中枢的待审批摘要(workspaces 按 wsID 分桶 + total)。
func TestPendingRequests(t *testing.T) {
	notify.Ingest("ws-t1", notifyFrame("permission_request", "created",
		`{"session_id":"s1","tool_call_id":"tc1"}`))
	notify.Ingest("ws-t1", notifyFrame("question_batch_request", "created",
		`{"session_id":"s1","id":"qb1"}`))
	notify.Ingest("ws-t2", notifyFrame("permission_request", "created",
		`{"session_id":"s2","tool_call_id":"tc2"}`))

	rec := get(t, "/pending-requests")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}

	var resp struct {
		Workspaces map[string]notify.PendingInfo `json:"workspaces"`
		Total      int                           `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	ws1, ok := resp.Workspaces["ws-t1"]
	if !ok {
		t.Fatalf("workspaces = %+v, missing ws-t1", resp.Workspaces)
	}
	if ws1.Count != 2 || ws1.SessionID != "s1" {
		t.Fatalf("ws-t1 = %+v, want count=2 session_id=s1", ws1)
	}
	if ws2 := resp.Workspaces["ws-t2"]; ws2.Count != 1 || ws2.SessionID != "s2" {
		t.Fatalf("ws-t2 = %+v, want count=1 session_id=s2", ws2)
	}
	sum := 0
	for _, info := range resp.Workspaces {
		sum += info.Count
	}
	if resp.Total != sum {
		t.Fatalf("total = %d, want sum of workspace counts = %d", resp.Total, sum)
	}
}
