package vault

import (
	"bytes"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"

	"github.com/ryspecx/spm/internal/alg"
)

// newTestService 创建使用临时目录的仓库服务。
func newTestService(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "vault.spm")
	return NewService(path, log.New(io.Discard, "", 0)), path
}

// TestInitUnlockRoundtrip 验证初始化、写入条目、锁定与重新解锁的完整流程。
func TestInitUnlockRoundtrip(t *testing.T) {
	svc, path := newTestService(t)

	if err := svc.Init("passphrase-123"); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("仓库文件未创建: %v", err)
	}

	snapshot, err := svc.Snapshot()
	if err != nil {
		t.Fatalf("获取仓库视图失败: %v", err)
	}
	if len(snapshot.Categories) != 6 {
		t.Fatalf("默认分类数量异常: %d", len(snapshot.Categories))
	}
	if snapshot.Categories[len(snapshot.Categories)-1] != Uncategory {
		t.Fatalf("未分类必须位于最后: %v", snapshot.Categories)
	}

	created, err := svc.CreateEntry(EntryInput{
		Title:     "GitHub",
		Category:  "网站",
		Account:   "robin",
		Password:  "s3cret!",
		BindEmail: "robin@example.com",
		BindPhone: "13800080008",
		Note:      "第一行\r\n第二行",
	})
	if err != nil {
		t.Fatalf("新增条目失败: %v", err)
	}
	if created.BindPhone != "+8613800080008" {
		t.Fatalf("手机号未自动补 +86: %s", created.BindPhone)
	}

	password, err := svc.Reveal(created.ID, FieldPassword)
	if err != nil || password != "s3cret!" {
		t.Fatalf("密码解密异常: %q, %v", password, err)
	}
	note, err := svc.Reveal(created.ID, FieldNote)
	if err != nil || note != "第一行\n第二行" {
		t.Fatalf("备注解密或换行归一化异常: %q, %v", note, err)
	}

	svc.Lock()
	if _, err := svc.Snapshot(); err == nil {
		t.Fatal("锁定后不应能访问仓库")
	}

	if err := svc.Unlock("wrong-passphrase"); err == nil {
		t.Fatal("错误口令不应解锁成功")
	}
	if err := svc.Unlock("passphrase-123"); err != nil {
		t.Fatalf("正确口令解锁失败: %v", err)
	}
	snapshot, err = svc.Snapshot()
	if err != nil || len(snapshot.Entries) != 1 {
		t.Fatalf("解锁后条目数量异常: %v, %v", snapshot, err)
	}
	password, err = svc.Reveal(snapshot.Entries[0].ID, FieldPassword)
	if err != nil || password != "s3cret!" {
		t.Fatalf("重新解锁后密码解密异常: %q, %v", password, err)
	}
}

// TestTamperDetection 验证密文被篡改后拒绝解锁。
func TestTamperDetection(t *testing.T) {
	svc, path := newTestService(t)
	if err := svc.Init("passphrase-123"); err != nil {
		t.Fatalf("初始化失败: %v", err)
	}
	svc.Lock()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)-1] ^= 0xFF
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	err = svc.Unlock("passphrase-123")
	if err == nil {
		t.Fatal("被篡改的仓库不应解锁成功")
	}
	var ve *Error
	if !errors.As(err, &ve) || ve.Code != CodeTampered {
		t.Fatalf("错误类型异常: %v", err)
	}
}

// TestEntryValidation 验证条目校验规则与唯一性约束。
func TestEntryValidation(t *testing.T) {
	svc, _ := newTestService(t)
	if err := svc.Init("passphrase-123"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateEntry(EntryInput{Title: "", Category: "网站", Account: "a", Password: "p"}); err == nil {
		t.Fatal("空标题应校验失败")
	}
	if _, err := svc.CreateEntry(EntryInput{Title: "T", Category: "不存在", Account: "a", Password: "p"}); err == nil {
		t.Fatal("不存在的分类应校验失败")
	}
	first, err := svc.CreateEntry(EntryInput{Title: "T", Category: "网站", Account: "a", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreateEntry(EntryInput{Title: "T2", Category: "网站", Account: "a", Password: "p"}); err == nil {
		t.Fatal("同分类同账号应校验失败")
	}
	updated, err := svc.UpdateEntry(EntryInput{
		ID: first.ID, Title: "T2", Category: "网站", Account: "a", Password: PasswordMask, Note: NoteMask,
	})
	if err != nil {
		t.Fatalf("使用掩码修改失败: %v", err)
	}
	if updated.Title != "T2" {
		t.Fatalf("标题未更新: %s", updated.Title)
	}
	value, err := svc.Reveal(first.ID, FieldPassword)
	if err != nil || value != "p" {
		t.Fatalf("掩码修改不应改变密码: %q, %v", value, err)
	}
}

// TestUpdateCategoryKeepsSecretsDecryptable 验证仅修改分类后密码与备注仍可解密。
func TestUpdateCategoryKeepsSecretsDecryptable(t *testing.T) {
	svc, _ := newTestService(t)
	if err := svc.Init("passphrase-123"); err != nil {
		t.Fatal(err)
	}
	entry, err := svc.CreateEntry(EntryInput{
		Title:    "邮箱账号",
		Category: "邮箱",
		Account:  "robin",
		Password: "s3cret!",
		Note:     "备注内容",
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.UpdateEntry(EntryInput{
		ID:       entry.ID,
		Title:    "邮箱账号",
		Category: "金融",
		Account:  "robin",
		Password: PasswordMask,
		Note:     NoteMask,
	}); err != nil {
		t.Fatalf("仅修改分类失败: %v", err)
	}

	password, err := svc.Reveal(entry.ID, FieldPassword)
	if err != nil || password != "s3cret!" {
		t.Fatalf("修改分类后密码解密失败: %q, %v", password, err)
	}
	note, err := svc.Reveal(entry.ID, FieldNote)
	if err != nil || note != "备注内容" {
		t.Fatalf("修改分类后备注解密失败: %q, %v", note, err)
	}
}

// TestCategoryOperations 验证分类新增、排序与删除迁移。
func TestCategoryOperations(t *testing.T) {
	svc, _ := newTestService(t)
	if err := svc.Init("passphrase-123"); err != nil {
		t.Fatal(err)
	}
	entry, err := svc.CreateEntry(EntryInput{Title: "T", Category: "邮箱", Account: "a", Password: "p"})
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := svc.AddCategory("自定义")
	if err != nil {
		t.Fatal(err)
	}
	last := snapshot.Categories[len(snapshot.Categories)-1]
	if last != Uncategory {
		t.Fatalf("新增分类后未分类不在最后: %v", snapshot.Categories)
	}
	if snapshot.Categories[len(snapshot.Categories)-2] != "自定义" {
		t.Fatalf("新增分类未插入到未分类之前: %v", snapshot.Categories)
	}

	order := []string{"自定义", "邮箱", "网站", "金融", "系统", "应用"}
	snapshot, err = svc.ReorderCategories(order)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Categories[0] != "自定义" || snapshot.Categories[len(snapshot.Categories)-1] != Uncategory {
		t.Fatalf("分类排序异常: %v", snapshot.Categories)
	}

	snapshot, err = svc.DeleteCategory("邮箱")
	if err != nil {
		t.Fatal(err)
	}
	for _, view := range snapshot.Entries {
		if view.ID == entry.ID && view.Category != Uncategory {
			t.Fatalf("删除分类后条目未迁移到未分类: %s", view.Category)
		}
	}

	if _, err := svc.DeleteCategory(Uncategory); err == nil {
		t.Fatal("未分类不允许删除")
	}
}

// TestFileFormat 验证文件头字段与完整性校验。
func TestFileFormat(t *testing.T) {
	svc, path := newTestService(t)
	if err := svc.Init("passphrase-123"); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw[:8]) != "SPMVAULT" {
		t.Fatalf("魔数错误: %q", raw[:8])
	}
	container, err := ParseContainer(raw)
	if err != nil {
		t.Fatalf("解析仓库文件失败: %v", err)
	}
	if container.Header.Memory != 64*1024 || container.Header.Iterations != 3 || container.Header.Threads != 4 {
		t.Fatalf("Argon2id 参数异常: %+v", container.Header)
	}
	if len(container.Header.Salt) != 16 {
		t.Fatalf("盐值长度异常: %d", len(container.Header.Salt))
	}
	if len(container.VaultKey) != 12+32+16 {
		t.Fatalf("仓库密钥密文长度异常: %d", len(container.VaultKey))
	}
	sum := alg.SHA256Sum(append(append([]byte(nil), container.VaultKey...), container.VaultData...))
	if !bytes.Equal(sum, container.Header.CipherSHA) {
		t.Fatal("文件头中的密文摘要与实际密文不一致")
	}

	// 篡改文件头中的盐值会导致密钥派生结果变化，解密必然失败。
	raw[19] ^= 0x01
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := svc.Unlock("passphrase-123"); err == nil {
		t.Fatal("文件头被篡改后不应解锁成功")
	}

	// 密文长度字段被篡改时解析应直接失败。
	raw[70] ^= 0xFF
	if _, err := ParseContainer(raw); err == nil {
		t.Fatal("密文长度被篡改后不应解析成功")
	}
}
