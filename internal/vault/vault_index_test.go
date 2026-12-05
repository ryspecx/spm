package vault

import (
	"errors"
	"path/filepath"
	"testing"
)

// TestEntryIndexConsistency 验证 ID 下标索引在增删改、删除位移、锁定重解锁后
// 始终与 entries 保持一致，确保 O(1) 查找不会返回错误条目。
func TestEntryIndexConsistency(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.spm")
	v := New(path)
	if err := v.Create(testPassword); err != nil {
		t.Fatalf("创建保险库失败: %v", err)
	}

	const n = 2000
	ids := make([]string, 0, n)
	for i := 0; i < n; i++ {
		e, err := v.Add(Entry{Title: "T", Password: "pw", Notes: "note"})
		if err != nil {
			t.Fatalf("第 %d 条新增失败: %v", i, err)
		}
		ids = append(ids, e.ID)
	}

	// 索引与 entries 一一对应
	v.u.Lock()
	if len(v.index) != len(v.entries) {
		t.Fatalf("索引大小 %d != 条目数 %d", len(v.index), len(v.entries))
	}
	for i, e := range v.entries {
		if got := v.index[e.ID]; got != i {
			t.Fatalf("索引不一致: id=%s 期望下标 %d 实际 %d", e.ID, i, got)
		}
	}
	v.u.Unlock()

	// 按 ID 按需拉取正确
	for i, id := range ids {
		pw, err := v.EntryPassword(id)
		if err != nil || pw != "pw" {
			t.Fatalf("第 %d 条口令查找失败: %v %q", i, err, pw)
		}
		notes, err := v.EntryNotes(id)
		if err != nil || notes != "note" {
			t.Fatalf("第 %d 条备注查找失败: %v %q", i, err, notes)
		}
	}

	// 删除中间一条，其后条目下标位移，索引必须重建后仍能正确命中
	mid := ids[n/2]
	if err := v.Delete(mid); err != nil {
		t.Fatalf("删除失败: %v", err)
	}
	if _, err := v.EntryPassword(mid); !errors.Is(err, ErrEntryMissing) {
		t.Fatalf("删除后应返回 ErrEntryMissing，实际: %v", err)
	}
	for _, id := range ids[n/2+1:] {
		if _, err := v.EntryPassword(id); err != nil {
			t.Fatalf("删除后后续条目查找失败 id=%s: %v", id, err)
		}
		if _, err := v.EntryNotes(id); err != nil {
			t.Fatalf("删除后后续备注查找失败 id=%s: %v", id, err)
		}
	}

	// 更新后按需拉取返回新值
	last := ids[len(ids)-1]
	if _, err := v.Update(Entry{ID: last, Title: "T2", Password: "newpw", Notes: "newnote"}); err != nil {
		t.Fatalf("更新失败: %v", err)
	}
	if pw, _ := v.EntryPassword(last); pw != "newpw" {
		t.Fatalf("更新后口令应为 newpw，实际 %q", pw)
	}
	if notes, _ := v.EntryNotes(last); notes != "newnote" {
		t.Fatalf("更新后备注应为 newnote，实际 %q", notes)
	}

	// 锁定清空索引与明文
	v.Lock()
	v.u.Lock()
	if v.index != nil {
		t.Fatal("锁定后索引应为 nil")
	}
	v.u.Unlock()
	if _, err := v.EntryNotes(ids[0]); !errors.Is(err, ErrLocked) {
		t.Fatalf("锁定后应返回 ErrLocked，实际: %v", err)
	}

	// 重新解锁后索引重建，查找恢复正常
	if err := v.Unlock(testPassword); err != nil {
		t.Fatalf("重新解锁失败: %v", err)
	}
	if _, err := v.EntryPassword(last); err != nil {
		t.Fatalf("重新解锁后查找失败: %v", err)
	}
}
