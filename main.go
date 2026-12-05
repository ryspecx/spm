package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/ryspecx/spm/internal/server"
	"github.com/ryspecx/spm/internal/vault"
	"github.com/ryspecx/spm/internal/webui"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP 监听地址（默认仅本机可访问）")
	dataDir := flag.String("data", "data", "保险库数据目录")
	flag.Parse()

	if err := os.MkdirAll(*dataDir, 0o700); err != nil {
		log.Fatalf("创建数据目录失败: %v", err)
	}

	store := vault.New(filepath.Join(*dataDir, "vault.spm"))
	srv := server.New(store, webui.Handler())
	srv.StartAutoLock()

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("SPM 安全密码管理器已启动: http://%s", *addr)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("服务启动失败: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(ctx); err != nil {
		log.Printf("关闭服务失败: %v", err)
	}
	store.Lock()
	log.Println("已安全退出")
}
