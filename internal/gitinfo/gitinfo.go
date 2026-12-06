// Package gitinfo 查询本地目录的 git 状态(分支名与仓库根)。
// 查询通过本机 git 命令完成,失败静默返回零值(调用方不区分
// 非 git 目录与 git 不在 PATH 等错误)。
package gitinfo

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

// Info 是单个仓库的 git 状态。
type Info struct {
	Branch       string // 当前分支名(空 = 非 git 仓库/失败)
	WorktreeRoot string // 仓库根绝对路径
}

// gitTimeout 是单次 git 查询的超时。
const gitTimeout = 3 * time.Second

// runGit 执行 git 命令并返回标准输出;测试可替换为假实现。
// 输出约定两行:第一行分支名(rev-parse --abbrev-ref HEAD),
// 第二行仓库根(rev-parse --show-toplevel)。
var runGit = func(ctx context.Context, dir string, args ...string) ([]byte, error) {
	full := append([]string{"-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	cmd.SysProcAttr = gitSysProcAttr()
	return cmd.Output()
}

// Get 在 dir 下执行 git,3s 超时,失败返回零值 Info(不返回错误,静默)。
// detached HEAD(git 输出 "HEAD")视为无分支名。
func Get(ctx context.Context, dir string) Info {
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()

	out, err := runGit(ctx, dir, "rev-parse", "--abbrev-ref", "HEAD", "--show-toplevel")
	if err != nil {
		return Info{}
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	info := Info{}
	if len(lines) >= 1 {
		info.Branch = strings.TrimSpace(lines[0])
	}
	if len(lines) >= 2 {
		info.WorktreeRoot = strings.TrimSpace(lines[1])
	}
	if info.Branch == "HEAD" { // detached HEAD 无分支名
		info.Branch = ""
	}
	if info.Branch == "" && info.WorktreeRoot == "" {
		return Info{}
	}
	return info
}
