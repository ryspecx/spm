//go:build windows

// Package singleinstance 保证同一时刻只有一个 SPM 实例运行，
// 避免多进程同时操作 vault 数据或绑定到不同端口。
package singleinstance

import "golang.org/x/sys/windows"

// mutexName 是本机命名互斥体（Local 命名空间，对应当前登录会话）。
// 进程退出或崩溃后由操作系统自动释放，不会残留导致误判。
const mutexName = `Local\SPM_SingleInstance`

// Acquire 尝试获取单实例互斥体。dataDir 在 Windows 下未使用（保留以统一签名）。
// 返回：释放函数、是否已有实例在运行、错误。
func Acquire(dataDir string) (func(), bool, error) {
	name, err := windows.UTF16PtrFromString(mutexName)
	if err != nil {
		return nil, false, err
	}
	handle, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		// ERROR_ALREADY_EXISTS 表示已有实例：handle 仍有效，需正常关闭。
		if err == windows.ERROR_ALREADY_EXISTS {
			return func() { _ = windows.CloseHandle(handle) }, true, nil
		}
		return nil, false, err
	}
	return func() { _ = windows.CloseHandle(handle) }, false, nil
}
