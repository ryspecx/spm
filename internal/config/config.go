// Package config 管理应用配置：监听端口等。
//
// 配置文件与保险库文件固定存放在工作目录下的 data 目录，路径集中在此包管理，
// 避免散落硬编码。端口范围 1-65535，默认 8080。
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// dataDir 是固定数据目录（工作目录下的 data）。
const dataDir = "data"

const (
	defaultPort = 8080
	minPort     = 1
	maxPort     = 65535

	defaultClipboardClearSeconds = 25
	// 0 表示不自动清空；上限 24 小时，避免误设过大值。
	maxClipboardClearSeconds = 86400
)

// Config 是持久化到 config.json 的应用配置。
type Config struct {
	Port                  int `json:"port"`
	ClipboardClearSeconds int `json:"clipboard_clear_seconds"` // 复制口令后自动清空剪贴板的延时（秒）；0 表示不清空
}

// Default 返回默认配置。
func Default() Config {
	return Config{Port: defaultPort, ClipboardClearSeconds: defaultClipboardClearSeconds}
}

// DataDir 返回数据目录路径。
func DataDir() string { return dataDir }

// Path 返回 config.json 的固定路径：data/config.json。
func Path() string { return filepath.Join(dataDir, "config.json") }

// VaultPath 返回 vault.spm 的固定路径：data/vault.spm。
func VaultPath() string { return filepath.Join(dataDir, "vault.spm") }

// Validate 校验配置合法性。
func (c Config) Validate() error {
	if c.Port < minPort || c.Port > maxPort {
		return fmt.Errorf("端口必须在 %d-%d 之间", minPort, maxPort)
	}
	if c.ClipboardClearSeconds < 0 || c.ClipboardClearSeconds > maxClipboardClearSeconds {
		return fmt.Errorf("剪贴板清空延时必须在 0-%d 秒之间（0 表示不自动清空）", maxClipboardClearSeconds)
	}
	return nil
}

// BindAddr 返回监听地址：固定回环 127.0.0.1，端口取自配置。
func (c Config) BindAddr() string {
	return "127.0.0.1:" + strconv.Itoa(c.Port)
}

// Load 读取配置；文件不存在时返回默认值。
// 文件存在但损坏/非法时返回默认值与错误，由调用方决定是否告警。
func Load() (Config, error) {
	data, err := os.ReadFile(Path())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Default(), fmt.Errorf("读取配置失败: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Default(), fmt.Errorf("解析配置失败: %w", err)
	}
	// 兼容旧配置文件：未写入 clipboard_clear_seconds 时回填默认值。
	// 0 是合法值（不自动清空），不能用零值判断字段是否缺失，故检查原始键。
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err == nil {
		if _, ok := raw["clipboard_clear_seconds"]; !ok {
			cfg.ClipboardClearSeconds = defaultClipboardClearSeconds
		}
	}
	if err := cfg.Validate(); err != nil {
		return Default(), err
	}
	return cfg, nil
}

// Save 原子写入配置，权限 0600；写入前确保数据目录存在。
func Save(cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return fmt.Errorf("创建数据目录失败: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dataDir, ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("创建配置临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()
	if err := tmp.Chmod(0o600); err != nil {
		return fmt.Errorf("设置配置文件权限失败: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("写入配置失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("同步配置失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭配置临时文件失败: %w", err)
	}
	if err := os.Rename(tmpName, Path()); err != nil {
		return fmt.Errorf("替换配置文件失败: %w", err)
	}
	return nil
}
