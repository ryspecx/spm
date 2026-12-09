package vault

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ryspecx/spm/internal/alg"
)

// 可查看的隐私字段。
const (
	FieldPassword = "password"
	FieldNote     = "note"
)

// CreateEntry 新增密码条目。
func (s *Service) CreateEntry(in EntryInput) (*EntryView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureUnlockedLocked(); err != nil {
		return nil, err
	}

	entry, err := s.buildEntryLocked(in, nil)
	if err != nil {
		return nil, err
	}
	now := time.Now().Format(time.RFC3339)
	entry.ID = newUUID()
	entry.CreatedAt = now
	entry.UpdatedAt = now

	s.data.Entries = append(s.data.Entries, entry)
	if err := s.saveLocked(); err != nil {
		s.data.Entries = s.data.Entries[:len(s.data.Entries)-1]
		return nil, err
	}
	view := entry.View()
	return &view, nil
}

// UpdateEntry 修改密码条目，密码或备注传入掩码时保持原值。
func (s *Service) UpdateEntry(in EntryInput) (*EntryView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureUnlockedLocked(); err != nil {
		return nil, err
	}
	idx := s.findEntryIndexLocked(in.ID)
	if idx < 0 {
		return nil, ErrNotFound
	}
	old := s.data.Entries[idx]
	updated, err := s.buildEntryLocked(in, &old)
	if err != nil {
		return nil, err
	}
	updated.ID = old.ID
	updated.CreatedAt = old.CreatedAt
	updated.UpdatedAt = time.Now().Format(time.RFC3339)

	s.data.Entries[idx] = updated
	if err := s.saveLocked(); err != nil {
		s.data.Entries[idx] = old
		return nil, err
	}
	s.dropCacheLocked(updated.ID)
	view := updated.View()
	return &view, nil
}

// DeleteEntry 删除密码条目。
func (s *Service) DeleteEntry(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureUnlockedLocked(); err != nil {
		return err
	}
	idx := s.findEntryIndexLocked(id)
	if idx < 0 {
		return ErrNotFound
	}
	removed := s.data.Entries[idx]
	s.data.Entries = append(s.data.Entries[:idx], s.data.Entries[idx+1:]...)
	if err := s.saveLocked(); err != nil {
		s.data.Entries = append(s.data.Entries, Entry{})
		copy(s.data.Entries[idx+1:], s.data.Entries[idx:])
		s.data.Entries[idx] = removed
		return err
	}
	s.dropCacheLocked(id)
	return nil
}

// Reveal 解密并返回指定条目的密码或备注明文，同时写入后端缓存。
func (s *Service) Reveal(id, field string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureUnlockedLocked(); err != nil {
		return "", err
	}
	if field != FieldPassword && field != FieldNote {
		return "", ValidationError("不支持的字段: %s", field)
	}
	if v, ok := s.cacheValueLocked(id, field); ok {
		s.lastActivity = s.now()
		return v, nil
	}
	idx := s.findEntryIndexLocked(id)
	if idx < 0 {
		return "", ErrNotFound
	}
	entry := s.data.Entries[idx]
	if field == FieldNote && entry.NoteEncrypted == "" {
		return "", nil
	}

	privacyKey, err := s.decryptPrivacyKeyLocked(entry)
	if err != nil {
		return "", err
	}
	defer zero(privacyKey)

	encoded := entry.PasswordEncrypted
	if field == FieldNote {
		encoded = entry.NoteEncrypted
	}
	sealed, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", NewError(CodeTampered, "密文字段格式损坏")
	}
	plain, err := alg.Open(privacyKey, sealed, nil)
	if err != nil {
		s.logger.Printf("条目 %s 的 %s 解密失败: %v", id, field, err)
		return "", NewError(CodeTampered, "解密失败，数据可能已损坏")
	}
	value := string(plain)
	s.storeCacheLocked(id, field, value)
	s.lastActivity = s.now()
	return value, nil
}

// Hide 清除指定条目的明文缓存。
func (s *Service) Hide(id, field string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cache, cacheKey(id, field))
	return nil
}

// buildEntryLocked 校验输入并生成新的存储条目（不含 ID 与时间）。
func (s *Service) buildEntryLocked(in EntryInput, old *Entry) (Entry, error) {
	title := strings.TrimSpace(in.Title)
	category := strings.TrimSpace(in.Category)
	if category == "" {
		category = s.data.Uncategory
	}
	account := strings.TrimSpace(in.Account)
	email := strings.TrimSpace(in.BindEmail)
	phone := normalizePhone(in.BindPhone)
	note := normalizeNote(in.Note)

	if n := utf8.RuneCountInString(title); n < 1 || n > MaxTitleLen {
		return Entry{}, ValidationError("标题长度需为 1~%d 个字符", MaxTitleLen)
	}
	if n := utf8.RuneCountInString(category); n < 1 || n > MaxCategoryLen {
		return Entry{}, ValidationError("分类长度需为 1~%d 个字符", MaxCategoryLen)
	}
	if !seenCategory(s.data.Categories, category) {
		return Entry{}, ValidationError("分类不存在: %s", category)
	}
	if n := utf8.RuneCountInString(account); n < 1 || n > MaxAccountLen {
		return Entry{}, ValidationError("账号长度需为 1~%d 个字符", MaxAccountLen)
	}
	if email != "" {
		if n := utf8.RuneCountInString(email); n < 1 || n > MaxEmailLen {
			return Entry{}, ValidationError("绑定邮箱长度需为 1~%d 个字符", MaxEmailLen)
		}
	}
	if phone != "" {
		if n := utf8.RuneCountInString(phone); n < MaxPhoneShort || n > MaxPhoneLen {
			return Entry{}, ValidationError("绑定手机号长度需为 %d~%d 个字符", MaxPhoneShort, MaxPhoneLen)
		}
		if !isDigits(strings.TrimPrefix(phone, "+")) {
			return Entry{}, ValidationError("绑定手机号格式不正确，应为 +8613800080008 形式")
		}
	}
	if n := utf8.RuneCountInString(note); n > MaxNoteLen {
		return Entry{}, ValidationError("备注长度不能超过 %d 个字符", MaxNoteLen)
	}
	if err := s.checkUniqueLocked(category, account, in.ID); err != nil {
		return Entry{}, err
	}

	password := in.Password
	keepPassword := old != nil && password == PasswordMask
	if !keepPassword {
		if n := utf8.RuneCountInString(password); n < 1 || n > MaxPasswordLen {
			return Entry{}, ValidationError("密码长度需为 1~%d 个字符", MaxPasswordLen)
		}
	}
	keepNote := old != nil && note == NoteMask

	entry := Entry{
		Title:     title,
		Category:  category,
		Account:   account,
		BindEmail: email,
		BindPhone: phone,
	}

	var privacyKey []byte
	if old != nil && (keepPassword || keepNote) {
		// 保留原有密文字段时必须沿用旧隐私密钥，否则保留的密文将无法解密。
		key, err := s.decryptPrivacyKeyLocked(*old)
		if err != nil {
			return Entry{}, err
		}
		privacyKey = key
		entry.PrivacyKeyEncrypted = old.PrivacyKeyEncrypted
	} else {
		key, err := alg.RandomBytes(alg.KeyLen)
		if err != nil {
			return Entry{}, err
		}
		privacyKey = key
		privacyKeyEnc, err := alg.Seal(s.privacyEnvelopeKey, privacyKey, nil)
		if err != nil {
			return Entry{}, err
		}
		entry.PrivacyKeyEncrypted = base64.StdEncoding.EncodeToString(privacyKeyEnc)
	}
	defer zero(privacyKey)
	if keepPassword {
		entry.PasswordEncrypted = old.PasswordEncrypted
	} else {
		sealed, err := alg.Seal(privacyKey, []byte(password), nil)
		if err != nil {
			return Entry{}, err
		}
		entry.PasswordEncrypted = base64.StdEncoding.EncodeToString(sealed)
	}
	if keepNote {
		entry.NoteEncrypted = old.NoteEncrypted
	} else if note != "" {
		sealed, err := alg.Seal(privacyKey, []byte(note), nil)
		if err != nil {
			return Entry{}, err
		}
		entry.NoteEncrypted = base64.StdEncoding.EncodeToString(sealed)
	}
	return entry, nil
}

// decryptPrivacyKeyLocked 解密条目的隐私密钥。
func (s *Service) decryptPrivacyKeyLocked(entry Entry) ([]byte, error) {
	sealed, err := base64.StdEncoding.DecodeString(entry.PrivacyKeyEncrypted)
	if err != nil {
		return nil, NewError(CodeTampered, "隐私密钥密文格式损坏")
	}
	key, err := alg.Open(s.privacyEnvelopeKey, sealed, nil)
	if err != nil {
		return nil, NewError(CodeTampered, "隐私密钥解密失败，数据可能已损坏")
	}
	return key, nil
}

// checkUniqueLocked 校验“分类 + 账号”唯一性。
func (s *Service) checkUniqueLocked(category, account, exceptID string) error {
	for _, e := range s.data.Entries {
		if e.ID == exceptID {
			continue
		}
		if e.Category == category && e.Account == account {
			return NewError(CodeConflict, "该分类下已存在相同账号的密码条目")
		}
	}
	return nil
}

// findEntryIndexLocked 查找条目下标，未找到返回 -1。
func (s *Service) findEntryIndexLocked(id string) int {
	for i, e := range s.data.Entries {
		if e.ID == id {
			return i
		}
	}
	return -1
}

// cacheKey 生成缓存键。
func cacheKey(id, field string) string { return id + ":" + field }

// cacheValueLocked 读取未过期的缓存值，过期则删除。
func (s *Service) cacheValueLocked(id, field string) (string, bool) {
	key := cacheKey(id, field)
	item, ok := s.cache[key]
	if !ok {
		return "", false
	}
	if !item.expiresAt.IsZero() && s.now().After(item.expiresAt) {
		delete(s.cache, key)
		return "", false
	}
	return item.value, true
}

// storeCacheLocked 写入明文缓存并设置过期时间。
func (s *Service) storeCacheLocked(id, field, value string) {
	seconds := s.data.Settings.CacheExpireSeconds
	if seconds <= 0 {
		seconds = DefaultCache
	}
	s.cache[cacheKey(id, field)] = cacheItem{
		value:     value,
		expiresAt: s.now().Add(time.Duration(seconds) * time.Second),
	}
}

// dropCacheLocked 删除条目的全部明文缓存。
func (s *Service) dropCacheLocked(id string) {
	delete(s.cache, cacheKey(id, FieldPassword))
	delete(s.cache, cacheKey(id, FieldNote))
}

// normalizePhone 为 11 位手机号补充 +86 前缀。
func normalizePhone(raw string) string {
	phone := strings.TrimSpace(raw)
	if phone == "" {
		return ""
	}
	phone = strings.ReplaceAll(phone, " ", "")
	digits := strings.TrimPrefix(phone, "+")
	if len(phone) == MaxPhoneShort && isDigits(digits) {
		return "+86" + phone
	}
	return phone
}

// isDigits 判断字符串是否全部为数字。
func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// normalizeNote 统一换行符为 \n。
func normalizeNote(note string) string {
	note = strings.ReplaceAll(note, "\r\n", "\n")
	return strings.ReplaceAll(note, "\r", "\n")
}

// newUUID 生成 UUID v4 字符串。
func newUUID() string {
	b, err := alg.RandomBytes(16)
	if err != nil {
		// 随机源不可用时退化到时间戳，仍保证唯一性足够日常使用。
		now := time.Now().UnixNano()
		return fmt.Sprintf("00000000-0000-4000-8000-%012x", now&0xFFFFFFFFFFFF)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
