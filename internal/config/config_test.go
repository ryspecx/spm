package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefault(t *testing.T) {
	cfg := Default()
	if cfg.Port != 8080 {
		t.Errorf("默认端口 = %d, 期望 8080", cfg.Port)
	}
	if cfg.ClipboardClearSeconds != 25 {
		t.Errorf("默认剪贴板延时 = %d 秒, 期望 25", cfg.ClipboardClearSeconds)
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{"合法默认", Default(), false},
		{"从不清空(0)", Config{Port: 8080, ClipboardClearSeconds: 0}, false},
		{"上限值", Config{Port: 8080, ClipboardClearSeconds: 86400}, false},
		{"负数", Config{Port: 8080, ClipboardClearSeconds: -1}, true},
		{"超限", Config{Port: 8080, ClipboardClearSeconds: 86401}, true},
		{"端口非法", Config{Port: 0, ClipboardClearSeconds: 25}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.cfg.Validate()
			if (err != nil) != c.wantErr {
				t.Errorf("Validate() err = %v, wantErr = %v", err, c.wantErr)
			}
		})
	}
}

func TestLoadMissingFileReturnsDefault(t *testing.T) {
	t.Chdir(t.TempDir())
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() err = %v", err)
	}
	if cfg.Port != 8080 || cfg.ClipboardClearSeconds != 25 {
		t.Errorf("缺文件时配置 = %+v, 期望默认值", cfg)
	}
}

func TestLoadOldConfigBackfillsDefault(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("data", 0o700); err != nil {
		t.Fatal(err)
	}
	// 旧配置只含 port，没有 clipboard_clear_seconds 字段。
	if err := os.WriteFile(filepath.Join("data", "config.json"), []byte(`{"port": 8081}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() err = %v", err)
	}
	if cfg.Port != 8081 {
		t.Errorf("port = %d, 期望 8081", cfg.Port)
	}
	if cfg.ClipboardClearSeconds != 25 {
		t.Errorf("缺字段回填 = %d, 期望 25", cfg.ClipboardClearSeconds)
	}
}

func TestLoadExplicitZeroKeepsNever(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.MkdirAll("data", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("data", "config.json"), []byte(`{"port": 8080, "clipboard_clear_seconds": 0}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() err = %v", err)
	}
	if cfg.ClipboardClearSeconds != 0 {
		t.Errorf("显式 0 被读为 %d, 期望 0（不自动清空）", cfg.ClipboardClearSeconds)
	}
}

func TestSaveAndLoadRoundTrip(t *testing.T) {
	t.Chdir(t.TempDir())
	want := Config{Port: 9090, ClipboardClearSeconds: 60}
	if err := Save(want); err != nil {
		t.Fatalf("Save() err = %v", err)
	}
	got, err := Load()
	if err != nil {
		t.Fatalf("Load() err = %v", err)
	}
	if got != want {
		t.Errorf("round trip = %+v, 期望 %+v", got, want)
	}
}
