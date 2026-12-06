//go:build plan9 || js || wasip1

// Package singleinstance 保证同一时刻只有一个 SPM 实例运行。
// 这些平台无法运行本地 HTTP 服务（或不受支持），单实例检测退化为空实现。
package singleinstance

// Acquire 在这些平台不做单实例限制，直接返回可用的释放函数。
func Acquire(dataDir string) (func(), bool, error) {
	return func() {}, false, nil
}
