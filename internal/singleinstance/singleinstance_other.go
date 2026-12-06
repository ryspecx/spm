//go:build !windows && !plan9 && !js && !wasip1

// Package singleinstance 保证同一时刻只有一个 SPM 实例运行。
// 非 Windows 平台用文件锁（flock）实现：锁由内核持有，进程退出或崩溃时自动释放，
// 不依赖 PID 存活判断，因此不会因残留锁或 PID 复用而误判。
package singleinstance

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Acquire 尝试在 dataDir 下获取独占文件锁。锁被其他存活进程持有时判定已有实例。
// 返回：释放函数、是否已有实例在运行、错误。
func Acquire(dataDir string) (func(), bool, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, false, err
	}
	lockPath := filepath.Join(dataDir, ".spm-lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, true, nil
		}
		return nil, false, err
	}
	// 锁随文件描述符关闭自动释放，不删除锁文件，避免删除与新建之间的竞态。
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, false, nil
}
