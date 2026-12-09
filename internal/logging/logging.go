// Package logging 提供同时写入文件与控制台的日志器。
package logging

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
)

// New 创建日志器，日志同时写入 spm.log 与控制台。
func New(path string) (*log.Logger, func(), error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, nil, fmt.Errorf("创建日志目录失败: %w", err)
		}
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, fmt.Errorf("打开日志文件失败: %w", err)
	}
	writer := io.MultiWriter(os.Stdout, file)
	logger := log.New(writer, "", log.LstdFlags|log.Lmsgprefix)
	logger.SetPrefix("[spm] ")
	closeFn := func() { _ = file.Close() }
	return logger, closeFn, nil
}
