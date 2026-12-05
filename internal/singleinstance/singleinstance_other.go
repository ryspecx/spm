//go:build !windows

// Package singleinstance 保证同一时刻只有一个 SPM 实例运行。
// 非 Windows 平台用锁文件 + 进程存活检测实现（崩溃后通过 PID 校验清理残留）。
package singleinstance

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Acquire 尝试在 dataDir 下创建独占锁文件。若已存在且对应进程存活，则判定已有实例。
// 返回：释放函数、是否已有实例在运行、错误。
func Acquire(dataDir string) (func(), bool, error) {
	lockPath := filepath.Join(dataDir, ".spm-lock")
	if data, err := os.ReadFile(lockPath); err == nil {
		if pid, perr := strconv.Atoi(strings.TrimSpace(string(data))); perr == nil && pid > 0 && processAlive(pid) {
			return nil, true, nil
		}
		_ = os.Remove(lockPath) // 残留锁（进程已退出），清理后继续
	}
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		// 文件刚被另一实例创建：视为已有实例。
		return nil, true, nil
	}
	if _, werr := fmt.Fprintf(f, "%d", os.Getpid()); werr != nil {
		_ = f.Close()
		_ = os.Remove(lockPath)
		return nil, false, werr
	}
	_ = f.Close()
	return func() { _ = os.Remove(lockPath) }, false, nil
}

func processAlive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return p.Signal(syscall.Signal(0)) == nil
}
