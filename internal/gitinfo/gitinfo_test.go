package gitinfo

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

// setRunGit 替换包级 runGit 注入点,测试结束自动还原。
func setRunGit(t *testing.T, f func(ctx context.Context, dir string, args ...string) ([]byte, error)) {
	t.Helper()
	old := runGit
	runGit = f
	t.Cleanup(func() { runGit = old })
}

// TestGetNormal:正常两行输出(分支 + 仓库根),并核对传给 git 的参数。
func TestGetNormal(t *testing.T) {
	var gotDir string
	var gotArgs []string
	setRunGit(t, func(_ context.Context, dir string, args ...string) ([]byte, error) {
		gotDir, gotArgs = dir, args
		return []byte("feat/git\nC:/repo/root\n"), nil
	})

	info := Get(context.Background(), "C:/repo/root/sub")
	if want := (Info{Branch: "feat/git", WorktreeRoot: "C:/repo/root"}); info != want {
		t.Fatalf("Get = %+v, want %+v", info, want)
	}
	if gotDir != "C:/repo/root/sub" {
		t.Fatalf("git -C dir = %q, want %q", gotDir, "C:/repo/root/sub")
	}
	wantArgs := []string{"rev-parse", "--abbrev-ref", "HEAD", "--show-toplevel"}
	if !reflect.DeepEqual(gotArgs, wantArgs) {
		t.Fatalf("git args = %v, want %v", gotArgs, wantArgs)
	}
}

// TestGetFailure:git 执行失败(非 git 仓库 / git 不在 PATH / 退出码非 0)
// 返回零值,不返回错误。
func TestGetFailure(t *testing.T) {
	setRunGit(t, func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return nil, errors.New("fatal: not a git repository")
	})
	if info := Get(context.Background(), "/tmp/not-a-repo"); info != (Info{}) {
		t.Fatalf("Get = %+v, want zero value", info)
	}
}

// TestGetTimeout:git 挂起时 Get 尊重上下文超时,返回零值。测试用短
// 超时的 ctx(而非等满 3s),验证超时路径接线正确。
func TestGetTimeout(t *testing.T) {
	setRunGit(t, func(ctx context.Context, _ string, _ ...string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if info := Get(ctx, "/repo"); info != (Info{}) {
		t.Fatalf("Get = %+v, want zero value on timeout", info)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("Get did not honor context deadline, took %v", elapsed)
	}
}

// TestGetDetachedHead:detached HEAD 输出 "HEAD",分支名归一为空;
// 仓库根保留。
func TestGetDetachedHead(t *testing.T) {
	setRunGit(t, func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte("HEAD\n/repo/root\n"), nil
	})
	info := Get(context.Background(), "/repo/root")
	if want := (Info{Branch: "", WorktreeRoot: "/repo/root"}); info != want {
		t.Fatalf("Get = %+v, want %+v", info, want)
	}
}

// TestGetEmptyOutput:git 成功但输出为空(极端情况),返回零值。
func TestGetEmptyOutput(t *testing.T) {
	setRunGit(t, func(_ context.Context, _ string, _ ...string) ([]byte, error) {
		return []byte(" \n "), nil
	})
	if info := Get(context.Background(), "/repo"); info != (Info{}) {
		t.Fatalf("Get = %+v, want zero value", info)
	}
}
