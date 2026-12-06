// Package vault 实现本地保险库的存储格式与读写。
//
// 存储方式选型：自定义二进制容器（SPMVAULT v2，信封加密），而非 jsonl。
//   - jsonl 每条记录单独成行，会泄露条目数量、分类、时间等元数据，
//     且逐条加密时缺乏整体完整性保护，存在记录被删除/重排而不易察觉的风险；
//   - 自定义容器把全部条目序列化后整体用 AES-256-GCM 加密，文件头
//     （魔数、版本、Argon2id 参数、盐值）作为附加认证数据（AAD），
//     任何对文件头或密文的篡改都会在解密时被发现；
//   - 写入采用同目录临时文件 + fsync + 原子重命名，避免进程中断导致
//     保险库损坏；文件权限为 0600。
//
// 信封加密：主密码经 Argon2id 派生出密钥加密密钥（KEK），KEK 只用于
// 包装一把随机生成的数据密钥（DEK）；条目载荷始终由 DEK 加密。修改主
// 密码时只需用新 KEK 重新包装同一把 DEK，载荷密文原样复用，因此无需
// 解密和重写全部条目。
//
// 文件布局（大端）：
//
//	0..8    魔数 "SPMVAULT"
//	8       格式版本 (2)
//	9..13   Argon2id 迭代次数（用于派生 KEK）
//	13..17  Argon2id 内存 (KiB)
//	17      Argon2id 并行度
//	18..34  盐值 (16)
//	34..94  KEK 包装的 DEK：nonce (12) || AES-256-GCM 密文 (48)
//	94..    载荷：nonce (12) || AES-256-GCM 密文（DEK 加密）
package vault

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ryspecx/spm/internal/alg"
)

const (
	formatVersion = 2
	// kdfHeaderLen 是魔数、版本、KDF 参数与盐值的总长度，也是 KEK 包装 DEK 的 AAD。
	kdfHeaderLen = 8 + 1 + 4 + 4 + 1 + alg.SaltSize // 34
	// dekBoxLen = nonce + DEK + GCM 认证标签。
	dekBoxLen     = alg.NonceSize + alg.KeySize + 16 // 60
	headerLen     = kdfHeaderLen + dekBoxLen         // 94
	maxFileSize   = 32 << 20
	maxCategories = 100
	// payloadVersion 是载荷 JSON 的结构版本，与容器格式版本相互独立。
	payloadVersion = 2
)

// payloadAAD 标识载荷密文的用途。它不包含任何随主密码变化的字段，
// 因此重新包装 DEK 后仍可直接复用既有载荷密文。
var payloadAAD = []byte("SPMVAULT/v2/payload")

// DefaultUncategorized 是系统保留分类：删除分类时条目会回落到这里。
const DefaultUncategorized = "未分类"

var magic = [8]byte{'S', 'P', 'M', 'V', 'A', 'U', 'L', 'T'}

func seedCategories() []string {
	return []string{"邮箱", "金融", "网站", "系统", "应用", DefaultUncategorized}
}

// 条目字段长度上限，防止异常数据把保险库撑爆。
const (
	maxTitle    = 200
	maxCategory = 60
	maxUsername = 200
	maxPassword = 512
	maxEmail    = 254
	maxPhone    = 40
	maxNotes    = 8000
)

var (
	ErrExists       = errors.New("保险库已存在")
	ErrNotFound     = errors.New("保险库不存在")
	ErrLocked       = errors.New("保险库已锁定")
	ErrBadPassword  = errors.New("主密码错误")
	ErrInvalid      = errors.New("数据不合法")
	ErrCorrupted    = errors.New("保险库文件已损坏")
	ErrEntryMissing = errors.New("条目不存在")
)

// Entry 是一条密码记录，只在内存中以明文存在。
type Entry struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Category  string    `json:"category"`
	Username  string    `json:"username"`
	Password  string    `json:"password"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	Notes     string    `json:"notes"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type payload struct {
	Version    int      `json:"version"`
	Entries    []Entry  `json:"entries"`
	Categories []string `json:"categories,omitempty"`
}

// Vault 在解锁期间持有数据密钥与明文条目；锁定时清空。
type Vault struct {
	u    sync.Mutex
	path string

	dek     []byte // 随机数据密钥，加密载荷；与主密码解耦
	dekBox  []byte // 由 KEK 包装后的 dek（nonce||密文），随文件头保存
	params  alg.KDFParams
	entries []Entry
	index   map[string]int // 条目 ID → entries 下标，让按 ID 查找为 O(1)
	cats    []string
}

func New(path string) *Vault {
	return &Vault{path: path}
}

// rebuildIndexLocked 依据当前 entries 重建 ID 下标索引，调用方必须持有锁。
func (v *Vault) rebuildIndexLocked() {
	idx := make(map[string]int, len(v.entries))
	for i := range v.entries {
		idx[v.entries[i].ID] = i
	}
	v.index = idx
}

// findLocked 返回指定 ID 在 entries 中的下标，不存在返回 -1；调用方必须持有锁。
func (v *Vault) findLocked(id string) int {
	if v.index == nil {
		v.rebuildIndexLocked()
	}
	if i, ok := v.index[id]; ok {
		return i
	}
	return -1
}

func (v *Vault) Exists() bool {
	info, err := os.Stat(v.path)
	return err == nil && !info.IsDir()
}

func (v *Vault) Unlocked() bool {
	v.u.Lock()
	defer v.u.Unlock()
	return v.dek != nil
}

// Create 用主密码初始化一个新的空保险库，成功后保持解锁状态。
func (v *Vault) Create(password string) error {
	if err := checkMasterPassword(password); err != nil {
		return err
	}

	v.u.Lock()
	defer v.u.Unlock()

	if v.Exists() {
		return ErrExists
	}

	params, err := alg.NewParams()
	if err != nil {
		return err
	}
	kek, err := alg.DeriveKey(password, params)
	if err != nil {
		return err
	}
	dek := make([]byte, alg.KeySize)
	if _, err := rand.Read(dek); err != nil {
		alg.Wipe(kek)
		return fmt.Errorf("生成数据密钥失败: %w", err)
	}
	dekBox, err := alg.Seal(kek, dek, encodeKDFHeader(params))
	alg.Wipe(kek)
	if err != nil {
		alg.Wipe(dek)
		return err
	}
	if err := os.MkdirAll(filepath.Dir(v.path), 0o700); err != nil {
		alg.Wipe(dek)
		return fmt.Errorf("创建数据目录失败: %w", err)
	}

	v.dek = dek
	v.dekBox = dekBox
	v.params = params
	v.entries = []Entry{}
	v.index = map[string]int{}
	v.cats = seedCategories()
	if err := v.persistLocked(); err != nil {
		alg.Wipe(v.dek)
		v.dek = nil
		v.dekBox = nil
		return err
	}
	return nil
}

// Unlock 校验主密码并载入全部条目。
func (v *Vault) Unlock(password string) error {
	v.u.Lock()
	defer v.u.Unlock()

	raw, err := os.ReadFile(v.path)
	if err != nil {
		if os.IsNotExist(err) {
			return ErrNotFound
		}
		return fmt.Errorf("读取保险库失败: %w", err)
	}
	if len(raw) < headerLen+alg.NonceSize || len(raw) > maxFileSize {
		return ErrCorrupted
	}

	header := raw[:kdfHeaderLen]
	params, err := decodeKDFHeader(header)
	if err != nil {
		return err
	}
	kek, err := alg.DeriveKey(password, params)
	if err != nil {
		return err
	}

	dek, err := alg.Open(kek, raw[kdfHeaderLen:headerLen], header)
	alg.Wipe(kek)
	if err != nil || len(dek) != alg.KeySize {
		alg.Wipe(dek)
		return ErrBadPassword
	}
	dekBox := append([]byte(nil), raw[kdfHeaderLen:headerLen]...)
	plain, err := alg.Open(dek, raw[headerLen:], payloadAAD)
	if err != nil {
		alg.Wipe(dek)
		return ErrCorrupted
	}

	var p payload
	if err := json.Unmarshal(plain, &p); err != nil || p.Version != payloadVersion {
		alg.Wipe(dek)
		return ErrCorrupted
	}
	if p.Entries == nil {
		p.Entries = []Entry{}
	}
	cats := normalizeCategories(p.Categories, p.Entries)
	dirty := !sameStrings(cats, p.Categories)

	alg.Wipe(v.dek)
	v.dek = dek
	v.dekBox = dekBox
	v.params = params
	v.entries = p.Entries
	v.rebuildIndexLocked()
	v.cats = cats
	if dirty {
		if err := v.persistLocked(); err != nil {
			v.clearLocked()
			return err
		}
	}
	return nil
}

// ChangePassword 用新主密码派生的 KEK 重新包装数据密钥，载荷密文
// 原样复用，因此不会解密或重写任何条目。
func (v *Vault) ChangePassword(current, next string) error {
	if err := checkMasterPassword(next); err != nil {
		return err
	}

	v.u.Lock()
	defer v.u.Unlock()
	if v.dek == nil {
		return ErrLocked
	}

	raw, err := os.ReadFile(v.path)
	if err != nil {
		if os.IsNotExist(err) {
			return ErrNotFound
		}
		return fmt.Errorf("读取保险库失败: %w", err)
	}
	if len(raw) < headerLen+alg.NonceSize || len(raw) > maxFileSize {
		return ErrCorrupted
	}

	params, err := decodeKDFHeader(raw[:kdfHeaderLen])
	if err != nil {
		return err
	}

	oldKek, err := alg.DeriveKey(current, params)
	if err != nil {
		return err
	}
	dek, err := alg.Open(oldKek, raw[kdfHeaderLen:headerLen], raw[:kdfHeaderLen])
	alg.Wipe(oldKek)
	if err != nil || subtle.ConstantTimeCompare(dek, v.dek) != 1 {
		alg.Wipe(dek)
		return ErrBadPassword
	}
	alg.Wipe(dek)

	newParams, err := alg.NewParams()
	if err != nil {
		return err
	}
	newKek, err := alg.DeriveKey(next, newParams)
	if err != nil {
		return err
	}
	kdfHeader := encodeKDFHeader(newParams)
	dekBox, err := alg.Seal(newKek, v.dek, kdfHeader)
	alg.Wipe(newKek)
	if err != nil {
		return err
	}

	buf := make([]byte, 0, len(kdfHeader)+len(dekBox)+len(raw)-headerLen)
	buf = append(buf, kdfHeader...)
	buf = append(buf, dekBox...)
	buf = append(buf, raw[headerLen:]...)
	if err := writeFileAtomic(v.path, buf); err != nil {
		return err
	}

	v.params = newParams
	v.dekBox = dekBox
	return nil
}

// Lock 丢弃密钥与明文数据。
func (v *Vault) Lock() {
	v.u.Lock()
	defer v.u.Unlock()
	v.clearLocked()
}

func (v *Vault) clearLocked() {
	alg.Wipe(v.dek)
	v.dek = nil
	v.dekBox = nil
	for i := range v.entries {
		v.entries[i] = Entry{}
	}
	v.entries = nil
	v.index = nil
	v.cats = nil
	v.params = alg.KDFParams{}
}

// Entries 返回条目快照。
func (v *Vault) Entries() ([]Entry, error) {
	v.u.Lock()
	defer v.u.Unlock()
	if v.dek == nil {
		return nil, ErrLocked
	}
	out := make([]Entry, len(v.entries))
	copy(out, v.entries)
	return out, nil
}

// EntryPassword 返回指定条目的口令，供前端按需拉取，避免列表批量暴露。
func (v *Vault) EntryPassword(id string) (string, error) {
	v.u.Lock()
	defer v.u.Unlock()
	if v.dek == nil {
		return "", ErrLocked
	}
	if i := v.findLocked(id); i >= 0 {
		return v.entries[i].Password, nil
	}
	return "", ErrEntryMissing
}

// EntryNotes 返回指定条目的备注，供前端按需拉取，避免列表批量暴露。
func (v *Vault) EntryNotes(id string) (string, error) {
	v.u.Lock()
	defer v.u.Unlock()
	if v.dek == nil {
		return "", ErrLocked
	}
	if i := v.findLocked(id); i >= 0 {
		return v.entries[i].Notes, nil
	}
	return "", ErrEntryMissing
}

// Add 新增条目并立即落盘。
func (v *Vault) Add(e Entry) (Entry, error) {
	clean, err := sanitize(e)
	if err != nil {
		return Entry{}, err
	}

	v.u.Lock()
	defer v.u.Unlock()
	if v.dek == nil {
		return Entry{}, ErrLocked
	}

	now := time.Now().UTC()
	clean.ID = newID()
	clean.CreatedAt = now
	clean.UpdatedAt = now

	prevCats := v.cats
	v.cats = withCategory(v.cats, clean.Category)
	v.entries = append(v.entries, clean)
	v.index[clean.ID] = len(v.entries) - 1
	if err := v.persistLocked(); err != nil {
		v.entries = v.entries[:len(v.entries)-1]
		delete(v.index, clean.ID)
		v.cats = prevCats
		return Entry{}, err
	}
	return clean, nil
}

// Update 覆盖已有条目，保留创建时间。
func (v *Vault) Update(e Entry) (Entry, error) {
	if e.ID == "" {
		return Entry{}, fmt.Errorf("%w: 缺少条目 ID", ErrInvalid)
	}
	clean, err := sanitize(e)
	if err != nil {
		return Entry{}, err
	}
	clean.ID = e.ID

	v.u.Lock()
	defer v.u.Unlock()
	if v.dek == nil {
		return Entry{}, ErrLocked
	}

	idx := v.findLocked(e.ID)
	if idx < 0 {
		return Entry{}, ErrEntryMissing
	}

	prev := v.entries[idx]
	prevCats := v.cats
	clean.CreatedAt = prev.CreatedAt
	clean.UpdatedAt = time.Now().UTC()
	// 前端编辑时若未拉取/修改口令，提交为空串，此时保留原口令不变。
	if clean.Password == "" {
		clean.Password = prev.Password
	}
	if clean.UpdatedAt.Before(clean.CreatedAt) {
		clean.UpdatedAt = clean.CreatedAt
	}
	v.entries[idx] = clean
	v.cats = withCategory(v.cats, clean.Category)
	if err := v.persistLocked(); err != nil {
		v.entries[idx] = prev
		v.cats = prevCats
		return Entry{}, err
	}
	return clean, nil
}

// Delete 删除条目并立即落盘。
func (v *Vault) Delete(id string) error {
	v.u.Lock()
	defer v.u.Unlock()
	if v.dek == nil {
		return ErrLocked
	}

	idx := v.findLocked(id)
	if idx < 0 {
		return ErrEntryMissing
	}

	prev := make([]Entry, len(v.entries))
	copy(prev, v.entries)

	v.entries = append(v.entries[:idx], v.entries[idx+1:]...)
	v.rebuildIndexLocked()
	if err := v.persistLocked(); err != nil {
		v.entries = prev
		v.rebuildIndexLocked()
		return err
	}
	return nil
}

// Categories 返回分类列表快照。
func (v *Vault) Categories() ([]string, error) {
	v.u.Lock()
	defer v.u.Unlock()
	if v.dek == nil {
		return nil, ErrLocked
	}
	out := make([]string, len(v.cats))
	copy(out, v.cats)
	return out, nil
}

// AddCategory 新增自定义分类；已存在时直接返回当前列表。
func (v *Vault) AddCategory(name string) ([]string, error) {
	clean, err := cleanCategoryName(name)
	if err != nil {
		return nil, err
	}

	v.u.Lock()
	defer v.u.Unlock()
	if v.dek == nil {
		return nil, ErrLocked
	}
	if !containsString(v.cats, clean) {
		if len(v.cats) >= maxCategories {
			return nil, fmt.Errorf("%w: 分类数量已达上限", ErrInvalid)
		}
		prev := v.cats
		v.cats = withCategory(v.cats, clean)
		if err := v.persistLocked(); err != nil {
			v.cats = prev
			return nil, err
		}
	}
	return append([]string(nil), v.cats...), nil
}

// RenameCategory 重命名分类，并把该分类下的条目一起迁移。
func (v *Vault) RenameCategory(from, to string) ([]string, error) {
	from = strings.TrimSpace(from)
	target, err := cleanCategoryName(to)
	if err != nil {
		return nil, err
	}
	if from == DefaultUncategorized {
		return nil, fmt.Errorf("%w: 默认分类不可重命名", ErrInvalid)
	}

	v.u.Lock()
	defer v.u.Unlock()
	if v.dek == nil {
		return nil, ErrLocked
	}
	if !containsString(v.cats, from) {
		return nil, fmt.Errorf("%w: 分类不存在", ErrInvalid)
	}
	if from == target {
		return append([]string(nil), v.cats...), nil
	}

	prevEntries := make([]Entry, len(v.entries))
	copy(prevEntries, v.entries)
	prevCats := append([]string(nil), v.cats...)

	next := make([]string, 0, len(v.cats))
	for _, name := range v.cats {
		switch name {
		case from:
			if !containsString(v.cats, target) {
				next = append(next, target)
			}
		default:
			next = append(next, name)
		}
	}
	for i := range v.entries {
		if v.entries[i].Category == from {
			v.entries[i].Category = target
		}
	}
	v.cats = next
	if err := v.persistLocked(); err != nil {
		v.entries = prevEntries
		v.cats = prevCats
		return nil, err
	}
	return append([]string(nil), v.cats...), nil
}

// DeleteCategory 删除分类，其下条目回落到默认分类。
func (v *Vault) DeleteCategory(name string) ([]string, error) {
	name = strings.TrimSpace(name)
	if name == DefaultUncategorized {
		return nil, fmt.Errorf("%w: 默认分类不可删除", ErrInvalid)
	}

	v.u.Lock()
	defer v.u.Unlock()
	if v.dek == nil {
		return nil, ErrLocked
	}
	if !containsString(v.cats, name) {
		return nil, fmt.Errorf("%w: 分类不存在", ErrInvalid)
	}

	prevEntries := make([]Entry, len(v.entries))
	copy(prevEntries, v.entries)
	prevCats := append([]string(nil), v.cats...)

	next := make([]string, 0, len(v.cats))
	for _, item := range v.cats {
		if item != name {
			next = append(next, item)
		}
	}
	for i := range v.entries {
		if v.entries[i].Category == name {
			v.entries[i].Category = DefaultUncategorized
		}
	}
	v.cats = withCategory(next, DefaultUncategorized)
	if err := v.persistLocked(); err != nil {
		v.entries = prevEntries
		v.cats = prevCats
		return nil, err
	}
	return append([]string(nil), v.cats...), nil
}

// persistLocked 将全部条目整体加密后原子写入磁盘，调用方必须持有锁。
func (v *Vault) persistLocked() error {
	entries := v.entries
	if entries == nil {
		entries = []Entry{}
	}
	cats := v.cats
	if cats == nil {
		cats = seedCategories()
	}
	plain, err := json.Marshal(payload{Version: payloadVersion, Entries: entries, Categories: cats})
	if err != nil {
		return fmt.Errorf("序列化保险库失败: %w", err)
	}
	header := encodeKDFHeader(v.params)
	if len(v.dekBox) != dekBoxLen {
		return errors.New("数据密钥包装缺失")
	}
	sealed, err := alg.Seal(v.dek, plain, payloadAAD)
	if err != nil {
		return fmt.Errorf("加密保险库失败: %w", err)
	}
	alg.Wipe(plain)

	buf := make([]byte, 0, len(header)+len(v.dekBox)+len(sealed))
	buf = append(buf, header...)
	buf = append(buf, v.dekBox...)
	buf = append(buf, sealed...)
	return writeFileAtomic(v.path, buf)
}

// normalizeCategories 去掉空值与重复项，并补齐条目中出现但列表缺少的分类。
func normalizeCategories(list []string, entries []Entry) []string {
	source := list
	if len(source) == 0 {
		source = seedCategories()
	}
	out := make([]string, 0, len(source)+4)
	seen := make(map[string]bool, len(source))
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] || len(out) >= maxCategories {
			return
		}
		seen[name] = true
		out = append(out, name)
	}
	for _, name := range source {
		add(name)
	}
	add(DefaultUncategorized)
	for _, entry := range entries {
		add(entry.Category)
	}
	// 系统分类“未分类”固定为最后一项；修复历史数据中它被新分类挤到中间的情况。
	return moveToEnd(out, DefaultUncategorized)
}

// moveToEnd 把 name 移到列表末尾；不存在或已在末尾时原样返回。
func moveToEnd(list []string, name string) []string {
	idx := slices.Index(list, name)
	if idx < 0 || idx == len(list)-1 {
		return list
	}
	out := make([]string, 0, len(list))
	out = append(out, list[:idx]...)
	out = append(out, list[idx+1:]...)
	out = append(out, name)
	return out
}

func withCategory(list []string, name string) []string {
	if name == "" || containsString(list, name) {
		return list
	}
	// 新分类插到“未分类”之前，保证系统分类始终排在最后。
	out := make([]string, 0, len(list)+1)
	if idx := slices.Index(list, DefaultUncategorized); idx >= 0 {
		out = append(out, list[:idx]...)
		out = append(out, name)
		return append(out, list[idx:]...)
	}
	out = append(out, list...)
	return append(out, name)
}

func containsString(list []string, name string) bool {
	for _, item := range list {
		if item == name {
			return true
		}
	}
	return false
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func cleanCategoryName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("%w: 分类名称不能为空", ErrInvalid)
	}
	if len([]rune(name)) > maxCategory {
		return "", fmt.Errorf("%w: 分类名称过长", ErrInvalid)
	}
	if strings.ContainsAny(name, "\r\n\t") {
		return "", fmt.Errorf("%w: 分类名称含有非法字符", ErrInvalid)
	}
	return name, nil
}

func sanitize(e Entry) (Entry, error) {
	out := Entry{
		Title:    strings.TrimSpace(e.Title),
		Category: strings.TrimSpace(e.Category),
		Username: strings.TrimSpace(e.Username),
		Password: e.Password,
		Email:    strings.TrimSpace(e.Email),
		Phone:    strings.TrimSpace(e.Phone),
		Notes:    strings.TrimSpace(e.Notes),
	}
	if out.Title == "" {
		return Entry{}, fmt.Errorf("%w: 标题不能为空", ErrInvalid)
	}
	if out.Category == "" {
		out.Category = "未分类"
	}

	limits := []struct {
		name  string
		value string
		max   int
	}{
		{"标题", out.Title, maxTitle},
		{"分类", out.Category, maxCategory},
		{"账号", out.Username, maxUsername},
		{"口令", out.Password, maxPassword},
		{"绑定邮箱", out.Email, maxEmail},
		{"绑定手机", out.Phone, maxPhone},
		{"备注", out.Notes, maxNotes},
	}
	for _, l := range limits {
		if len([]rune(l.value)) > l.max {
			return Entry{}, fmt.Errorf("%w: %s过长", ErrInvalid, l.name)
		}
	}
	return out, nil
}

const (
	minMasterPasswordRunes = 12
	maxMasterPasswordBytes = 1024
)

func checkMasterPassword(password string) error {
	if len([]rune(password)) < minMasterPasswordRunes {
		return fmt.Errorf("%w: 主密码至少 %d 个字符", ErrInvalid, minMasterPasswordRunes)
	}
	if len(password) > maxMasterPasswordBytes {
		return fmt.Errorf("%w: 主密码过长", ErrInvalid)
	}
	if isCommonPassword(password) {
		return fmt.Errorf("%w: 主密码过于常见，存在泄露风险，请更换", ErrInvalid)
	}
	return nil
}

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("crypto/rand 不可用: " + err.Error())
	}
	return hex.EncodeToString(b)
}

func encodeKDFHeader(p alg.KDFParams) []byte {
	buf := make([]byte, kdfHeaderLen)
	copy(buf[0:8], magic[:])
	buf[8] = formatVersion
	binary.BigEndian.PutUint32(buf[9:13], p.Time)
	binary.BigEndian.PutUint32(buf[13:17], p.Memory)
	buf[17] = p.Threads
	copy(buf[18:18+alg.SaltSize], p.Salt)
	return buf
}

func decodeKDFHeader(header []byte) (alg.KDFParams, error) {
	if len(header) < kdfHeaderLen {
		return alg.KDFParams{}, ErrCorrupted
	}
	if string(header[0:8]) != string(magic[:]) {
		return alg.KDFParams{}, ErrCorrupted
	}
	if header[8] != formatVersion {
		return alg.KDFParams{}, ErrCorrupted
	}
	salt := make([]byte, alg.SaltSize)
	copy(salt, header[18:18+alg.SaltSize])
	params := alg.KDFParams{
		Time:    binary.BigEndian.Uint32(header[9:13]),
		Memory:  binary.BigEndian.Uint32(header[13:17]),
		Threads: header[17],
		Salt:    salt,
	}
	// 参数来自文件，做上限校验避免恶意文件导致内存耗尽。
	if params.Time == 0 || params.Time > 16 || params.Memory < 8 || params.Memory > 1<<20 || params.Threads == 0 || params.Threads > 32 {
		return alg.KDFParams{}, ErrCorrupted
	}
	return params, nil
}

// writeFileAtomic 先写临时文件并 fsync，再原子替换目标文件。
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建数据目录失败: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".vault-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}()

	if err := tmp.Chmod(0o600); err != nil {
		return fmt.Errorf("设置文件权限失败: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("写入保险库失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("同步保险库失败: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件失败: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("替换保险库失败: %w", err)
	}
	return nil
}
