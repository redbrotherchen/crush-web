// Command crush-web 是 Crush 的手机浏览器 Web 前端:Go 服务端渲染
// (html/template + HTMX + SSE)单二进制,作为浏览器与 crush server
// (本机 HTTP API)之间的壳。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/eeljoe/crush-web/internal/auth"
	"github.com/eeljoe/crush-web/internal/prewarm"
	"github.com/eeljoe/crush-web/internal/web"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("User home directory: %w", err)
	}
	defaultPasswordFile := filepath.Join(home, ".config", "crush-web", "password")

	crushURL := flag.String("crush-url", "http://127.0.0.1:18730", "crush server base URL")
	bind := flag.String("bind", "127.0.0.1:8080", "address to listen on")
	passwordFile := flag.String("password-file", defaultPasswordFile, "path to the Basic Auth password file")
	noAuth := flag.Bool("no-auth", false, "disable Basic Auth (only allowed with a loopback bind address)")
	flag.Parse()

	// 安全检查:拒绝绑定到所有网卡(0.0.0.0、:: 或空 host)。这条
	// 绑定检查是鉴权之外的安全网——只能绑 localhost 或 Tailscale
	// 等受信网卡的地址,严禁 0.0.0.0(见 docs/SPEC.md)。
	host, _, err := net.SplitHostPort(*bind)
	if err != nil {
		return fmt.Errorf("Parse bind address %q: %w", *bind, err)
	}
	if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
		return fmt.Errorf("Refusing to bind %q: listening on all interfaces is not allowed", *bind)
	}

	var password string
	if *noAuth {
		// --no-auth 只允许回环绑定:无鉴权暴露到非回环网卡等于把
		// agent 控制权交给网络可达者。
		if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return fmt.Errorf("--no-auth is only allowed with a loopback bind address, got %q", *bind)
		}
		fmt.Println("WARNING: Basic Auth disabled (--no-auth); anyone who can reach this address has full control of the agent")
	} else {
		password, err = auth.LoadOrCreate(*passwordFile)
		if err != nil {
			return fmt.Errorf("Load or create password: %w", err)
		}
	}

	srv, err := web.NewServer(web.Config{
		CrushURL: *crushURL,
		Password: password,
		Addr:     *bind,
	})
	if err != nil {
		return fmt.Errorf("Create server: %w", err)
	}

	if password == "" {
		fmt.Printf("Listening on http://%s (no auth)\n", *bind)
	} else {
		fmt.Printf("Listening on http://%s (Basic Auth enabled)\n", *bind)
		fmt.Printf("Password file: %s\n", *passwordFile)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 预热历史项目:server 的 workspace 是运行时 claim 制的,server
	// 重启后全部消失;这里自动重新激活并保持 SSE attach,否则首页
	// 列不出历史工作区与会话(见 internal/prewarm 包文档)。
	go prewarm.Start(ctx, *crushURL)

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("Serve: %w", err)
		}
		return nil
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("Graceful shutdown: %w", err)
	}
	return nil
}
