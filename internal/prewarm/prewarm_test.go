package prewarm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLoadProjects(t *testing.T) {
	t.Run("normal", func(t *testing.T) {
		dir := t.TempDir()
		p := filepath.Join(dir, "projects.json")
		if err := os.WriteFile(p, []byte(`{"projects":[{"path":"/a"},{"path":"/b"},{"path":""}]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("CRUSH_PROJECTS_JSON", p)
		paths, err := loadProjects()
		if err != nil {
			t.Fatalf("loadProjects: %v", err)
		}
		if len(paths) != 2 || paths[0] != "/a" || paths[1] != "/b" {
			t.Fatalf("paths = %v, want [/a /b]", paths)
		}
	})

	t.Run("missing file", func(t *testing.T) {
		t.Setenv("CRUSH_PROJECTS_JSON", filepath.Join(t.TempDir(), "nope.json"))
		if _, err := loadProjects(); err == nil {
			t.Fatal("loadProjects should fail on missing file")
		}
	})

	t.Run("bad json", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "projects.json")
		if err := os.WriteFile(p, []byte(`not json`), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Setenv("CRUSH_PROJECTS_JSON", p)
		if _, err := loadProjects(); err == nil {
			t.Fatal("loadProjects should fail on bad json")
		}
	})
}

// TestKeepAliveActivatesAndAttaches:启动预热后,对每个项目 POST
// /v1/workspaces(path + 固定 client_id)并维持 events SSE 流;ctx 取消
// 后连接退出。
func TestKeepAliveActivatesAndAttaches(t *testing.T) {
	var postCount, getCount atomic.Int32
	var gotPath, gotClientID, gotQuery string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/workspaces":
			var v struct {
				Path     string `json:"path"`
				ClientID string `json:"client_id"`
			}
			if err := json.NewDecoder(r.Body).Decode(&v); err != nil {
				t.Errorf("decode POST body: %v", err)
			}
			gotPath, gotClientID = v.Path, v.ClientID
			postCount.Add(1)
			fmt.Fprint(w, `{"id":"ws-1"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/workspaces/ws-1/events":
			gotQuery = r.URL.Query().Get("client_id")
			getCount.Add(1)
			fl, ok := w.(http.Flusher)
			if !ok {
				t.Error("ResponseWriter is not a Flusher")
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			for {
				select {
				case <-r.Context().Done():
					return
				case <-time.After(50 * time.Millisecond):
					fmt.Fprint(w, ": keepalive\n\n")
					fl.Flush()
				}
			}
		default:
			http.NotFound(w, r)
		}
	}))

	pj := filepath.Join(t.TempDir(), "projects.json")
	if err := os.WriteFile(pj, []byte(`{"projects":[{"path":"C:/proj/a"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CRUSH_PROJECTS_JSON", pj)

	ctx, cancel := context.WithCancel(context.Background())
	Start(ctx, srv.URL)
	waitFor(t, 5*time.Second, func() bool {
		return postCount.Load() == 1 && getCount.Load() == 1
	})
	if gotPath != "C:/proj/a" {
		t.Errorf("POST path = %q, want C:/proj/a", gotPath)
	}
	if gotClientID != ClientID {
		t.Errorf("POST client_id = %q, want %q", gotClientID, ClientID)
	}
	if gotQuery != ClientID {
		t.Errorf("events client_id query = %q, want %q", gotQuery, ClientID)
	}

	cancel() // 先取消,让阻塞的 GET handler 退出
	srv.Close()
}

// TestKeepAliveReconnects:events 流断开后自动重连(幂等 POST 复用同一
// client_id);通过缩短重试间隔让测试在毫秒级完成。
func TestKeepAliveReconnects(t *testing.T) {
	old := retryDelay
	retryDelay = 100 * time.Millisecond
	defer func() { retryDelay = old }()

	var postCount, getCount atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/workspaces":
			postCount.Add(1)
			fmt.Fprint(w, `{"id":"ws-1"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/workspaces/ws-1/events":
			n := getCount.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			if n == 1 {
				return // 第一次连接立即断开,模拟 server 重启/网络抖动
			}
			fl, ok := w.(http.Flusher)
			if !ok {
				t.Error("ResponseWriter is not a Flusher")
				return
			}
			for {
				select {
				case <-r.Context().Done():
					return
				case <-time.After(50 * time.Millisecond):
					fmt.Fprint(w, ": keepalive\n\n")
					fl.Flush()
				}
			}
		default:
			http.NotFound(w, r)
		}
	}))

	pj := filepath.Join(t.TempDir(), "projects.json")
	if err := os.WriteFile(pj, []byte(`{"projects":[{"path":"C:/proj/a"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CRUSH_PROJECTS_JSON", pj)

	ctx, cancel := context.WithCancel(context.Background())
	Start(ctx, srv.URL)
	// 重连后第二次 POST + 第二次 GET。
	waitFor(t, 10*time.Second, func() bool {
		return postCount.Load() == 2 && getCount.Load() == 2
	})

	cancel() // 先取消,让阻塞的 GET handler 退出
	srv.Close()
}

// TestAttachForwardsFrames:events 流里的 data 帧被逐帧转发给 ingest
// 钩子(带 workspace id),注释/心跳帧被忽略。
func TestAttachForwardsFrames(t *testing.T) {
	var mu sync.Mutex
	var frames []string // "wsID|rawJSON"
	oldIngest := ingestFrame
	ingestFrame = func(wsID string, raw []byte) {
		mu.Lock()
		defer mu.Unlock()
		frames = append(frames, wsID+"|"+string(raw))
	}
	t.Cleanup(func() { ingestFrame = oldIngest })

	const frameJSON = `{"type":"permission_request","payload":{"type":"created","payload":{"session_id":"s1","tool_call_id":"tc1"}}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/workspaces":
			fmt.Fprint(w, `{"id":"ws-1"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/workspaces/ws-1/events":
			fl, ok := w.(http.Flusher)
			if !ok {
				t.Error("ResponseWriter is not a Flusher")
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: "+frameJSON+"\n\n")
			fmt.Fprint(w, ": keepalive\n\n")
			fl.Flush()
			<-r.Context().Done()
		default:
			http.NotFound(w, r)
		}
	}))

	pj := filepath.Join(t.TempDir(), "projects.json")
	if err := os.WriteFile(pj, []byte(`{"projects":[{"path":"C:/proj/a"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CRUSH_PROJECTS_JSON", pj)

	ctx, cancel := context.WithCancel(context.Background())
	Start(ctx, srv.URL)
	waitFor(t, 5*time.Second, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(frames) == 1
	})

	mu.Lock()
	got := append([]string(nil), frames...)
	mu.Unlock()
	if len(got) != 1 || got[0] != "ws-1|"+frameJSON {
		t.Fatalf("frames = %q, want exactly [ws-1|%s]", got, frameJSON)
	}

	cancel() // 先取消,让阻塞的 GET handler 退出
	srv.Close()
}

func waitFor(t *testing.T, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("condition not met within %v", d)
}
