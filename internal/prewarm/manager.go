package prewarm

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Manager 管理"哪些项目被 crush-web 保活成 workspace"。
//
// crush server 的 workspace 是运行时 claim 制的:POST /v1/workspaces 激活、
// 保持一条 events SSE 流才存在。Manager 对每个项目跑一个保活 worker,并
// 把项目清单同步写进 crush 自己的 projects.json ——这样 TUI 与 web 看到
// 的是同一份历史项目列表,任一侧增删都一致。
//
// 生命周期:Start 读取 projects.json 起全部 worker;Add/Remove 在运行中
// 增删单个项目(写盘 + 启停 worker + 释放 claim)。
type Manager struct {
	crushURL string

	mu      sync.Mutex
	root    context.Context
	workers map[string]*worker
}

// worker 是一个项目的保活协程。wsID 由保活循环在每次激活后写入,供
// Remove 释放 claim 时使用(server 重启会换 id,不能缓存旧值)。
type worker struct {
	path   string
	cancel context.CancelFunc
	done   chan struct{}

	mu   sync.Mutex
	wsID string
}

func (w *worker) setID(id string) {
	w.mu.Lock()
	w.wsID = id
	w.mu.Unlock()
}

func (w *worker) id() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.wsID
}

// NewManager 构造管理器(未启动)。crushURL 是 crush server 的 base URL。
func NewManager(crushURL string) *Manager {
	return &Manager{crushURL: strings.TrimRight(crushURL, "/"), workers: map[string]*worker{}}
}

// Start 读取 projects.json 并为每个项目起保活 worker。尽力而为:读不到
// 项目清单只记日志,不影响主进程。
func (m *Manager) Start(ctx context.Context) {
	m.mu.Lock()
	m.root = ctx
	m.mu.Unlock()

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
		m.spawn(p)
	}
}

// Add 把一个项目纳入保活:校验目录 → 写 projects.json → 启动 worker。
// 已存在时幂等(只保证 worker 在跑)。
func (m *Manager) Add(path string) error {
	clean, err := validateProjectPath(path)
	if err != nil {
		return err
	}
	if err := editProjects(func(list []map[string]any) ([]map[string]any, error) {
		for _, item := range list {
			if got, _ := item["path"].(string); filepath.Clean(got) == clean {
				return list, nil
			}
		}
		return append(list, map[string]any{
			"path":          clean,
			"last_accessed": time.Now().UTC().Format(time.RFC3339),
		}), nil
	}); err != nil {
		return fmt.Errorf("写入 projects.json 失败: %w", err)
	}
	m.spawn(clean)
	return nil
}

// Remove 把一个项目移出保活:写 projects.json 删除 → 停 worker → 释放
// 我们的 claim。若没有别的 client 还持有该 workspace,它会从
// GET /v1/workspaces 消失。会话数据不受影响(在各项目 .crush/crush.db)。
func (m *Manager) Remove(path string) error {
	clean := filepath.Clean(path)
	if err := editProjects(func(list []map[string]any) ([]map[string]any, error) {
		out := make([]map[string]any, 0, len(list))
		for _, item := range list {
			if got, _ := item["path"].(string); filepath.Clean(got) == clean {
				continue
			}
			out = append(out, item)
		}
		return out, nil
	}); err != nil {
		return fmt.Errorf("写入 projects.json 失败: %w", err)
	}

	wsID := m.stop(clean)
	if wsID == "" {
		// worker 不存在(例如进程刚重启还没激活):按路径在 server 的
		// 当前列表里找一次,尽量把自己的 claim 也放掉。
		wsID = findWorkspaceIDByPath(m.crushURL, clean)
	}
	if wsID != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := releaseWorkspace(ctx, m.crushURL, wsID); err != nil {
			log.Printf("prewarm: release workspace %s: %v", clean, err)
		}
	}
	return nil
}

// Managed 返回当前由本进程保活的项目路径集合(侧栏可据此标注)。
func (m *Manager) Managed() map[string]bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]bool, len(m.workers))
	for p := range m.workers {
		out[p] = true
	}
	return out
}

// spawn 启动一个项目的保活 worker(已存在则复用)。
func (m *Manager) spawn(path string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.workers[path]; ok {
		return
	}
	root := m.root
	if root == nil {
		root = context.Background()
	}
	ctx, cancel := context.WithCancel(root)
	w := &worker{path: path, cancel: cancel, done: make(chan struct{})}
	m.workers[path] = w
	go func() {
		defer close(w.done)
		keepAliveWith(ctx, m.crushURL, path, w.setID)
	}()
}

// stop 停止项目的 worker 并返回它最近一次激活的 workspace id。
func (m *Manager) stop(path string) string {
	m.mu.Lock()
	w, ok := m.workers[path]
	if ok {
		delete(m.workers, path)
	}
	m.mu.Unlock()
	if !ok {
		return ""
	}
	wsID := w.id()
	w.cancel()
	<-w.done
	return wsID
}

// validateProjectPath 校验用户输入的项目目录:必须是已存在的绝对路径。
func validateProjectPath(path string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", fmt.Errorf("目录不能为空")
	}
	if strings.HasPrefix(path, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			path = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(path, "~"), "/"))
		}
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("请填写绝对路径,例如 /vol1/projects/demo")
	}
	clean := filepath.Clean(path)
	info, err := os.Stat(clean)
	if err != nil {
		return "", fmt.Errorf("目录不存在或不可访问: %s", clean)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("不是目录: %s", clean)
	}
	return clean, nil
}

// editProjects 读-改-写 projects.json,保留条目里的未知字段(只动
// "projects" 数组)。写盘走临时文件 + rename,避免崩溃时留下半个文件。
//
// 与 crush 自身写同一份文件,但没有跨进程 flock —— 并发窗口只在用户
// 点"添加/移除"的一瞬间,冲突概率极低;真冲突时以最后一次 rename 为准。
func editProjects(fn func([]map[string]any) ([]map[string]any, error)) error {
	path := projectsPath()
	doc := map[string]any{}
	if data, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("解析 %s: %w", path, err)
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	list, err := fn(projectEntries(doc))
	if err != nil {
		return err
	}
	doc["projects"] = list

	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// projectEntries 把 doc["projects"] 归一成 []map[string]any,丢弃无法
// 识别的条目(理论上不存在)。
func projectEntries(doc map[string]any) []map[string]any {
	raw, _ := doc["projects"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}
