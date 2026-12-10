// spm 是本地安全密码管理器的启动入口。
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ryspecx/spm/internal/api"
	"github.com/ryspecx/spm/internal/logging"
	"github.com/ryspecx/spm/internal/vault"
)

// 端口自适应尝试范围。
const (
	startPort = 8080
	maxPort   = 8100
)

func main() {
	var (
		vaultPath = flag.String("vault", "vault.spm", "密码仓库文件路径")
		logPath   = flag.String("log", "spm.log", "日志文件路径")
		host      = flag.String("host", "127.0.0.1", "监听地址")
		port      = flag.Int("port", startPort, "监听端口，被占用时自动递增")
	)
	flag.Parse()

	if err := run(*vaultPath, *logPath, *host, *port); err != nil {
		fmt.Fprintf(os.Stderr, "启动失败: %v\n", err)
		os.Exit(1)
	}
}

// run 启动服务并阻塞直到收到退出信号。
func run(vaultPath, logPath, host string, port int) error {
	logger, closeLog, err := logging.New(logPath)
	if err != nil {
		return err
	}
	defer closeLog()

	absVault, err := filepath.Abs(vaultPath)
	if err != nil {
		return err
	}
	logger.Printf("%s v%s", api.AppName, api.AppVersion)
	logger.Printf("作者: %s  仓库: %s", api.AppAuthor, api.AppRepo)
	logger.Printf("密码仓库文件: %s", absVault)

	service := vault.NewService(absVault, logger)
	autoLockCtx, stopAutoLock := context.WithCancel(context.Background())
	defer stopAutoLock()
	go service.StartAutoLock(autoLockCtx)

	server, err := api.NewServer(service, logger)
	if err != nil {
		return err
	}

	listener, actualPort, err := listen(host, port)
	if err != nil {
		return err
	}
	defer listener.Close()

	httpServer := &http.Server{
		Handler:           server.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	url := fmt.Sprintf("http://%s:%d", displayHost(host), actualPort)
	fmt.Printf("\n  spm 服务已启动\n")
	fmt.Printf("  访问地址: %s\n", url)
	fmt.Printf("  仓库文件: %s\n", absVault)
	fmt.Printf("  日志文件: %s\n", absLogPath(logPath))
	fmt.Printf("  按 Ctrl+C 停止服务\n\n")
	logger.Printf("HTTP 服务监听 %s", url)

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	select {
	case sig := <-sigCh:
		logger.Printf("收到信号 %v，正在停止服务", sig)
	case err := <-errCh:
		logger.Printf("HTTP 服务异常退出: %v", err)
		service.Lock()
		return err
	}

	stopAutoLock()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(shutdownCtx)
	server.RevokeAll()
	service.Lock()
	logger.Printf("服务已停止")
	return nil
}

// listen 从指定端口开始尝试监听，直到找到可用端口。
func listen(host string, port int) (net.Listener, int, error) {
	lastErr := error(nil)
	for p := port; p <= maxPort; p++ {
		addr := fmt.Sprintf("%s:%d", host, p)
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln, p, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用端口")
	}
	return nil, 0, fmt.Errorf("在 %d~%d 范围内未找到可用端口: %w", port, maxPort, lastErr)
}

// displayHost 将监听地址转换为可访问地址。
func displayHost(host string) string {
	if host == "" || host == "0.0.0.0" || host == "::" {
		return "localhost"
	}
	return host
}

// absLogPath 返回日志文件绝对路径用于展示。
func absLogPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return strings.TrimSpace(abs)
}
