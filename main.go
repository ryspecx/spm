package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ryspecx/spm/internal/config"
	"github.com/ryspecx/spm/internal/server"
	"github.com/ryspecx/spm/internal/singleinstance"
	"github.com/ryspecx/spm/internal/vault"
	"github.com/ryspecx/spm/internal/webui"
)

func main() {
	// 单实例检测：防止多进程同时操作 vault 或绑定到不同端口。
	release, already, err := singleinstance.Acquire(config.DataDir())
	if err != nil {
		log.Fatalf("单实例检测失败: %v", err)
	}
	if already {
		log.Fatalf("检测到 SPM 已在运行，已阻止重复启动。如需更换端口，请先关闭已有实例后再启动。")
	}
	defer release()

	cfg, err := config.Load()
	if err != nil {
		log.Printf("配置读取失败，使用默认配置: %v", err)
		cfg = config.Default()
	}

	if err := os.MkdirAll(config.DataDir(), 0o700); err != nil {
		log.Fatalf("创建数据目录失败: %v", err)
	}

	store := vault.New(config.VaultPath())
	srv := server.New(store, webui.Handler(), cfg)
	srv.StartAutoLock()

	httpSrv := &http.Server{
		Addr:              cfg.BindAddr(),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("SPM 安全密码管理器已启动: http://%s", cfg.BindAddr())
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
