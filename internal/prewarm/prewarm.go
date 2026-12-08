// Package prewarm 在 crush-web 启动后激活本机历史项目的 workspace 并
// 保持 SSE attach。
//
// crush server 的 workspace 是运行时 claim 制的:只有被客户端 POST
// /v1/workspaces 激活、且保持一条 events SSE 流的 workspace 才存在,
// 否则过 grace 期被回收——这就是 crush-web 首页在 server 重启后
// "读不到工作区和历史会话"的根因(会话数据本身在各项目 .crush/crush.db,
// 不丢)。本包读 crush 全局 projects.json(本机所有跑过 crush 的项目),
// 逐个激活并维持 SSE 长连接,替代原来需要手动运行的
// scripts/prewarm_workspaces.py。
//
// 维持连接的同时,流内的 SSE 事件帧会被解析并转发给 internal/notify
// 中枢——全局待审批角标的数据源(历史语义"只保活不消费"由此打破)。
package prewarm

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/redbrotherchen/crush-web/internal/notify"
)

// ClientID 是预热的固定 client_id:server 按 client_id 幂等复用
// workspace,多实例重复启动不会产生重复 workspace(与旧 python 脚本
// 使用同一 ID,两者可无缝交替)。
const ClientID = "6f4c2f9e-8b3a-4d1e-9c7f-1a2b3c4d5e6f"

// Start 后台激活 projects.json 里的全部历史项目并保持 SSE attach。
// 预热是尽力而为:任何失败只记日志、不中断主进程;ctx 取消时全部
// 连接退出。
func Start(ctx context.Context, crushURL string) {
	paths, err := loadProjects()
	if err != nil {
		log.Printf("prewarm: skip, %v", err)
		return
	}
	if len(paths) == 0 {
		return
	}
	log.Printf("prewarm: activating %d historical projects", len(paths))
	for _, p := range paths {
		go keepAlive(ctx, crushURL, p)
	}
}

// retryDelay 是激活失败/连接断开后的重试间隔(测试中缩短)。
var retryDelay = 5 * time.Second

// keepAlive 循环:激活 workspace 后维持 SSE 流,断开(server 重启、
// 网络抖动)后重连;激活失败(server 未就绪)每 retryDelay 重试。
// 固定 client_id 保证重连时的 POST 复用同一 workspace。
func keepAlive(ctx context.Context, crushURL, path string) {
	keepAliveWith(ctx, crushURL, path, nil)
}

// keepAliveWith 是 keepAlive 的可观测版本:每次激活/断开时用 onActivate
// 回调当前 workspace id(断开时回传空串),供 Manager 在移除项目时精确
// 释放自己持有的 claim。onActivate 为 nil 时行为与 keepAlive 一致。
func keepAliveWith(ctx context.Context, crushURL, path string, onActivate func(string)) {
	for {
		if ctx.Err() != nil {
			return
		}
		wsID := createWorkspace(ctx, crushURL, path)
		if wsID != "" {
			log.Printf("prewarm: activated %s", path)
			if onActivate != nil {
				onActivate(wsID)
			}
			attachUntilClosed(ctx, crushURL, wsID, path)
			if onActivate != nil {
				onActivate("")
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(retryDelay):
		}
	}
}

// createWorkspace POST /v1/workspaces 激活一个项目;失败返回空串。
func createWorkspace(ctx context.Context, crushURL, path string) string {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	body, err := json.Marshal(map[string]string{"path": path, "client_id": ClientID})
	if err != nil {
		return ""
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(crushURL, "/")+"/v1/workspaces", strings.NewReader(string(body)))
	if err != nil {
		return ""
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("prewarm: create workspace %s: %v", path, err)
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("prewarm: create workspace %s: HTTP %d", path, resp.StatusCode)
		return ""
	}
	var v struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&v); err != nil || v.ID == "" {
		log.Printf("prewarm: create workspace %s: bad response: %v", path, err)
		return ""
	}
	return v.ID
}

// ingestFrame 是收到一个完整 SSE data 帧时的回调:默认转发给 notify
// 中枢维护全局待审批状态;测试可替换。
var ingestFrame = notify.Ingest

// attachUntilClosed 阻塞读一条 events SSE 流直到断开或 ctx 取消。
// 这条流的存在本身就把 workspace 保持在 server 里(claim 制);流内的
// 事件帧转发给 ingestFrame,审批语义额外交给 watchPermission。
func attachUntilClosed(ctx context.Context, crushURL, wsID, wsPath string) {
	u := strings.TrimRight(crushURL, "/") + "/v1/workspaces/" +
		url.PathEscape(wsID) + "/events?client_id=" + ClientID
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return
	}

	// 长连接:不能套用有超时的 DefaultClient。
	hc := &http.Client{Timeout: 0}
	resp, err := hc.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	readFrames(resp.Body, crushURL, wsID, wsPath)
}

// readFrames 逐行读 SSE 流,每凑齐一个 data 帧(空行结尾)就调
// ingestFrame 与 watchPermission;解析约定与 internal/events 一致
// (只认 data: 行,忽略 event:/注释行等其他行)。
func readFrames(r io.Reader, crushURL, wsID, wsPath string) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	var data []string
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if line == "" {
			if len(data) > 0 {
				frame := []byte(strings.Join(data, "\n"))
				ingestFrame(wsID, frame)
				watchPermission(crushURL, wsID, wsPath, frame)
				data = data[:0]
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			data = append(data, strings.TrimSpace(line[len("data:"):]))
		}
	}
}

// loadProjects 读 crush 全局 projects.json,返回全部项目路径。
func loadProjects() ([]string, error) {
	data, err := os.ReadFile(projectsPath())
	if err != nil {
		return nil, err
	}
	var v struct {
		Projects []struct {
			Path string `json:"path"`
		} `json:"projects"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return nil, fmt.Errorf("parse projects.json: %w", err)
	}
	var paths []string
	for _, p := range v.Projects {
		if p.Path != "" {
			paths = append(paths, p.Path)
		}
	}
	return paths, nil
}

// projectsPath 返回 crush 全局 projects.json 路径(与 crush 的
// config.GlobalWorkspaceDir 布局一致;可用 CRUSH_PROJECTS_JSON 覆盖)。
func projectsPath() string {
	if p := os.Getenv("CRUSH_PROJECTS_JSON"); p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		if base := os.Getenv("LOCALAPPDATA"); base != "" {
			return filepath.Join(base, "crush", "projects.json")
		}
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		if home, err := os.UserHomeDir(); err == nil {
			base = filepath.Join(home, ".local", "share")
		}
	}
	return filepath.Join(base, "crush", "projects.json")
}

// releaseWorkspace 释放本进程固定 client_id 对某个 workspace 的 claim。
// 没有其他 client 持有时,server 会把 workspace teardown,它随即从
// GET /v1/workspaces 消失(会话数据仍在项目自己的 .crush/crush.db)。
func releaseWorkspace(ctx context.Context, crushURL, wsID string) error {
	u := strings.TrimRight(crushURL, "/") + "/v1/workspaces/" + url.PathEscape(wsID) +
		"?client_id=" + url.QueryEscape(ClientID)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, u, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("DELETE workspace: HTTP %d", resp.StatusCode)
	}
	return nil
}

// findWorkspaceIDByPath 在当前 workspace 列表里按项目路径找 id。用于
// worker 尚未激活(进程刚启动)时仍能释放 claim。
func findWorkspaceIDByPath(crushURL, path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		strings.TrimRight(crushURL, "/")+"/v1/workspaces", nil)
	if err != nil {
		return ""
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ""
	}
	var list []struct {
		ID   string `json:"id"`
		Path string `json:"path"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		return ""
	}
	for _, ws := range list {
		if filepath.Clean(ws.Path) == path {
			return ws.ID
		}
	}
	return ""
}
