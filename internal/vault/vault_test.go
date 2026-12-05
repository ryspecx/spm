package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ryspecx/spm/internal/alg"
)

const testPassword = "correct horse battery staple"

func TestVaultLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.spm")
	v := New(path)

	if err := v.Create(testPassword); err != nil {
		t.Fatalf("创建保险库失败: %v", err)
	}
	cats, err := v.Categories()
	if err != nil {
		t.Fatalf("读取分类失败: %v", err)
	}
	if len(cats) == 0 || !containsString(cats, DefaultUncategorized) {
		t.Fatalf("初始分类异常: %v", cats)
	}

	entry, err := v.Add(Entry{Title: "GitHub", Category: "开发", Username: "alice", Password: "pw"})
	if err != nil {
		t.Fatalf("新增条目失败: %v", err)
	}

	v.Lock()
	if _, err := v.Entries(); !errors.Is(err, ErrLocked) {
		t.Fatalf("锁定时应返回 ErrLocked，实际: %v", err)
	}
	if err := v.Unlock("wrong password"); !errors.Is(err, ErrBadPassword) {
		t.Fatalf("错误主密码应返回 ErrBadPassword，实际: %v", err)
	}
	if err := v.Unlock(testPassword); err != nil {
		t.Fatalf("解锁失败: %v", err)
	}
	list, err := v.Entries()
	if err != nil || len(list) != 1 || list[0].ID != entry.ID {
		t.Fatalf("解锁后条目不一致: %v %v", list, err)
	}

	// 翻转密文最后一个字节，模拟文件被篡改
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 0xff
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	v.Lock()
	if err := v.Unlock(testPassword); err == nil {
		t.Fatal("被篡改的保险库必须解锁失败")
	}
}

func TestCategoryManagement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.spm")
	v := New(path)
	if err := v.Create(testPassword); err != nil {
		t.Fatal(err)
	}

	if _, err := v.Add(Entry{Title: "Steam", Category: "游戏", Password: "pw"}); err != nil {
		t.Fatal(err)
	}
	cats, _ := v.Categories()
	if !containsString(cats, "游戏") {
		t.Fatal("条目使用的新分类应自动注册")
	}

	if _, err := v.AddCategory("游戏"); err != nil {
		t.Fatalf("重复添加分类不应失败: %v", err)
	}

	cats, err := v.RenameCategory("游戏", "娱乐")
	if err != nil {
		t.Fatalf("重命名分类失败: %v", err)
	}
	if containsString(cats, "游戏") || !containsString(cats, "娱乐") {
		t.Fatalf("重命名后分类列表异常: %v", cats)
	}
	list, _ := v.Entries()
	if list[0].Category != "娱乐" {
		t.Fatalf("条目分类未随之迁移: %s", list[0].Category)
	}

	cats, err = v.DeleteCategory("娱乐")
	if err != nil {
		t.Fatalf("删除分类失败: %v", err)
	}
	if containsString(cats, "娱乐") {
		t.Fatalf("删除后仍存在该分类: %v", cats)
	}
	list, _ = v.Entries()
	if list[0].Category != DefaultUncategorized {
		t.Fatalf("删除分类后条目应回落到默认分类: %s", list[0].Category)
	}

	if _, err := v.DeleteCategory(DefaultUncategorized); !errors.Is(err, ErrInvalid) {
		t.Fatalf("默认分类不可删除，实际: %v", err)
	}
	if _, err := v.RenameCategory(DefaultUncategorized, "其它"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("默认分类不可重命名，实际: %v", err)
	}
}

// TestChangePasswordReusesPayload 验证改主密码只重包 DEK，载荷密文不受影响。
func TestChangePasswordReusesPayload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.spm")
	v := New(path)
	if err := v.Create(testPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Add(Entry{Title: "GitHub", Category: "开发", Password: "pw"}); err != nil {
		t.Fatal(err)
	}

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	beforePayload := append([]byte(nil), before[headerLen:]...)
	beforeSalt := string(before[18 : 18+alg.SaltSize])

	next := "new master passphrase 2026"
	if err := v.ChangePassword("wrong password", next); !errors.Is(err, ErrBadPassword) {
		t.Fatalf("错误的当前主密码应返回 ErrBadPassword，实际: %v", err)
	}
	if err := v.ChangePassword(testPassword, "short"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("过短的新主密码应返回 ErrInvalid，实际: %v", err)
	}
	if err := v.ChangePassword(testPassword, next); err != nil {
		t.Fatalf("修改主密码失败: %v", err)
	}

	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(beforePayload, after[headerLen:]) {
		t.Fatal("载荷密文应原样复用，不应重新加密")
	}
	if string(after[18:18+alg.SaltSize]) == beforeSalt {
		t.Fatal("修改主密码应使用新的盐值")
	}
	if after[8] != formatVersion {
		t.Fatalf("容器版本应为 %d，实际 %d", formatVersion, after[8])
	}

	// 旧主密码失效，新主密码可解锁且数据完整
	v.Lock()
	if err := v.Unlock(testPassword); !errors.Is(err, ErrBadPassword) {
		t.Fatalf("旧主密码应失效，实际: %v", err)
	}
	if err := v.Unlock(next); err != nil {
		t.Fatalf("新主密码解锁失败: %v", err)
	}
	list, err := v.Entries()
	if err != nil || len(list) != 1 || list[0].Title != "GitHub" {
		t.Fatalf("改密后条目不一致: %v %v", list, err)
	}
}

// TestUnlockRejectsUnsupportedVersion 确认旧格式容器不再被接受。
func TestUnlockRejectsUnsupportedVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.spm")
	params, err := alg.NewParams()
	if err != nil {
		t.Fatal(err)
	}
	key, err := alg.DeriveKey(testPassword, params)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := json.Marshal(payload{
		Version: payloadVersion,
		Entries: []Entry{{ID: "legacy-id", Title: "旧条目", Category: "自定义"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	header := encodeKDFHeader(params)
	header[8] = 1
	sealed, err := alg.Seal(key, plain, header)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(header, sealed...), 0o600); err != nil {
		t.Fatal(err)
	}

	v := New(path)
	if err := v.Unlock(testPassword); !errors.Is(err, ErrCorrupted) {
		t.Fatalf("旧格式容器应被拒绝，实际: %v", err)
	}
}
