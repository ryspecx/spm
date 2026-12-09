package vault

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ryspecx/spm/internal/alg"
)

// Service 管理密码仓库的完整生命周期：初始化、解锁、锁定、读写与自动锁定。
type Service struct {
	mu     sync.RWMutex
	path   string
	logger *log.Logger

	baseKey            []byte
	vaultEnvelopeKey   []byte
	privacyEnvelopeKey []byte
	vaultKey           []byte

	data         *Data
	unlocked     bool
	lastActivity time.Time

	cache map[string]cacheItem
	now   func() time.Time
}

// cacheItem 保存后端明文缓存及其过期时间。
type cacheItem struct {
	value     string
	expiresAt time.Time
}

// NewService 创建仓库服务实例。
func NewService(path string, logger *log.Logger) *Service {
	if logger == nil {
		logger = log.Default()
	}
	return &Service{
		path:   path,
		logger: logger,
		cache:  make(map[string]cacheItem),
		now:    time.Now,
	}
}

// Path 返回仓库文件路径。
func (s *Service) Path() string { return s.path }

// Initialized 判断仓库文件是否已存在。
func (s *Service) Initialized() bool {
	info, err := os.Stat(s.path)
	return err == nil && info.Size() > 0
}

// Status 返回仓库的初始化与解锁状态。
func (s *Service) Status() (initialized bool, unlocked bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Initialized(), s.unlocked
}

// Init 初始化密码仓库文件并立即解锁。
func (s *Service) Init(passphrase string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := validatePassphrase(passphrase); err != nil {
		return err
	}
	if s.Initialized() {
		return ErrAlreadyInit
	}

	salt, err := alg.RandomBytes(alg.SaltLen)
	if err != nil {
		return err
	}
	baseKey, err := alg.DeriveBaseKey(passphrase, salt)
	if err != nil {
		return err
	}
	vaultEnvelopeKey, err := alg.DeriveSubKey(baseKey, alg.InfoVaultEnvelope)
	if err != nil {
		return err
	}
	privacyEnvelopeKey, err := alg.DeriveSubKey(baseKey, alg.InfoPrivacyEnvelope)
	if err != nil {
		return err
	}
	vaultKey, err := alg.RandomBytes(alg.KeyLen)
	if err != nil {
		return err
	}

	data := &Data{
		Version:        DataVersion,
		Uncategory:     Uncategory,
		Categories:     DefaultCategories(),
		CategoryColors: DefaultCategoryColors(),
		Settings:       DefaultSettings(),
		Entries:        []Entry{},
	}
	data.applyDefaults()

	if err := s.writeFileLocked(data, salt, vaultKey, vaultEnvelopeKey); err != nil {
		return err
	}

	s.baseKey = baseKey
	s.vaultEnvelopeKey = vaultEnvelopeKey
	s.privacyEnvelopeKey = privacyEnvelopeKey
	s.vaultKey = vaultKey
	s.data = data
	s.unlocked = true
	s.lastActivity = s.now()
	s.cache = make(map[string]cacheItem)
	s.logger.Printf("密码仓库初始化成功: %s", s.path)
	return nil
}

// Unlock 使用用户口令解锁密码仓库。
func (s *Service) Unlock(passphrase string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := validatePassphrase(passphrase); err != nil {
		return err
	}
	if !s.Initialized() {
		return ErrNotInitialized
	}
	raw, err := readVaultFile(s.path)
	if err != nil {
		return fmt.Errorf("读取密码仓库文件失败: %w", err)
	}
	container, err := ParseContainer(raw)
	if err != nil {
		return err
	}

	baseKey, err := alg.DeriveBaseKeyWithParams(passphrase, container.Header.Salt,
		container.Header.Memory, container.Header.Iterations, container.Header.Threads)
	if err != nil {
		return err
	}
	vaultEnvelopeKey, err := alg.DeriveSubKey(baseKey, alg.InfoVaultEnvelope)
	if err != nil {
		return err
	}
	privacyEnvelopeKey, err := alg.DeriveSubKey(baseKey, alg.InfoPrivacyEnvelope)
	if err != nil {
		return err
	}

	aad := container.Header.AAD()
	vaultKey, err := alg.Open(vaultEnvelopeKey, container.VaultKey, aad)
	if err != nil {
		s.logger.Printf("解锁失败：仓库密钥解密失败（口令错误或文件被篡改）")
		return ErrInvalidPass
	}
	plain, err := alg.Open(vaultKey, container.VaultData, aad)
	if err != nil {
		s.logger.Printf("解锁失败：仓库数据解密失败，文件可能被篡改")
		return ErrTampered
	}
	var data Data
	if err := json.Unmarshal(plain, &data); err != nil {
		s.logger.Printf("解锁失败：仓库数据解析失败: %v", err)
		return ErrTampered
	}
	if data.Version != DataVersion {
		s.logger.Printf("解锁失败：仓库数据版本不支持: %s", data.Version)
		return ErrTampered
	}
	data.applyDefaults()

	s.baseKey = baseKey
	s.vaultEnvelopeKey = vaultEnvelopeKey
	s.privacyEnvelopeKey = privacyEnvelopeKey
	s.vaultKey = append([]byte(nil), vaultKey...)
	s.data = &data
	s.unlocked = true
	s.lastActivity = s.now()
	s.cache = make(map[string]cacheItem)
	s.logger.Printf("密码仓库解锁成功: %s", s.path)
	return nil
}

// Lock 锁定仓库并清理内存中的密钥、数据与明文缓存。
func (s *Service) Lock() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lockLocked("锁定仓库")
}

// lockLocked 在持锁状态下执行清理。
func (s *Service) lockLocked(reason string) {
	if !s.unlocked && s.data == nil {
		return
	}
	zero(s.baseKey)
	zero(s.vaultEnvelopeKey)
	zero(s.privacyEnvelopeKey)
	zero(s.vaultKey)
	s.baseKey = nil
	s.vaultEnvelopeKey = nil
	s.privacyEnvelopeKey = nil
	s.vaultKey = nil
	s.data = nil
	s.unlocked = false
	s.cache = make(map[string]cacheItem)
	if reason != "" {
		s.logger.Printf("密码仓库已锁定: %s", reason)
	}
}

// Touch 刷新仓库最后活动时间。
func (s *Service) Touch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.unlocked {
		s.lastActivity = s.now()
	}
}

// IdleRemainingSeconds 返回距离空闲自动锁定的剩余秒数，未解锁或已到期时返回 0。
func (s *Service) IdleRemainingSeconds() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.unlocked || s.data == nil {
		return 0
	}
	idle := s.data.Settings.IdleTimeoutSeconds
	if idle <= 0 {
		return 0
	}
	left := time.Duration(idle)*time.Second - s.now().Sub(s.lastActivity)
	if left <= 0 {
		return 0
	}
	return int(math.Ceil(left.Seconds()))
}

// StartAutoLock 启动空闲自动锁定巡检，ctx 结束时退出。
func (s *Service) StartAutoLock(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			if s.unlocked && s.data != nil {
				idle := s.data.Settings.IdleTimeoutSeconds
				if idle > 0 && s.now().Sub(s.lastActivity) >= time.Duration(idle)*time.Second {
					s.lockLocked("空闲超时")
				}
			}
			s.mu.Unlock()
		}
	}
}

// Snapshot 返回当前仓库视图（仅非隐私字段）。
func (s *Service) Snapshot() (*Snapshot, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := s.ensureUnlockedLocked(); err != nil {
		return nil, err
	}
	return s.snapshotLocked(), nil
}

// ensureUnlockedLocked 校验解锁状态。
func (s *Service) ensureUnlockedLocked() error {
	if !s.unlocked || s.data == nil {
		return ErrLocked
	}
	return nil
}

// saveLocked 重新加密并持久化仓库数据（调用方需持写锁）。
func (s *Service) saveLocked() error {
	if err := s.ensureUnlockedLocked(); err != nil {
		return err
	}
	raw, err := readVaultFile(s.path)
	if err != nil {
		return fmt.Errorf("读取密码仓库文件失败: %w", err)
	}
	container, err := ParseContainer(raw)
	if err != nil {
		return err
	}
	if err := s.writeFileLocked(s.data, container.Header.Salt, s.vaultKey, s.vaultEnvelopeKey); err != nil {
		return err
	}
	s.lastActivity = s.now()
	return nil
}

// writeFileLocked 将仓库数据写入文件（原子替换）。
func (s *Service) writeFileLocked(data *Data, salt, vaultKey, vaultEnvelopeKey []byte) error {
	plain, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("序列化仓库数据失败: %w", err)
	}
	cipherLen := keyBlobSize + alg.NonceLen + len(plain) + alg.TagLen
	aad := BuildAAD(alg.DefaultArgon2Memory, alg.DefaultArgon2Time, alg.DefaultArgon2Threads, salt, uint32(cipherLen))

	vaultKeyEnc, err := alg.Seal(vaultEnvelopeKey, vaultKey, aad)
	if err != nil {
		return err
	}
	dataEnc, err := alg.Seal(vaultKey, plain, aad)
	if err != nil {
		return err
	}
	container := &Container{
		Header: Header{
			Memory:     alg.DefaultArgon2Memory,
			Iterations: alg.DefaultArgon2Time,
			Threads:    alg.DefaultArgon2Threads,
			Salt:       salt,
			CipherLen:  uint32(cipherLen),
		},
		VaultKey:  vaultKeyEnc,
		VaultData: dataEnc,
	}
	raw, err := container.Marshal()
	if err != nil {
		return err
	}
	return writeFileAtomic(s.path, raw)
}

// BackupInfo 描述一次仓库备份的结果。
type BackupInfo struct {
	Filename string `json:"filename"`
	Size     int    `json:"size"`
	Hash     string `json:"hash"`
}

// Backup 把当前仓库文件备份到同目录，文件名形如 vault.spm.YYYYMMDD，
// 并把该文件的 SHA-256 记入 vault.spm.sha256 清单，便于恢复时核对文件是否变化。
func (s *Service) Backup() (*BackupInfo, error) {
	s.mu.RLock()
	if err := s.ensureUnlockedLocked(); err != nil {
		s.mu.RUnlock()
		return nil, err
	}
	path := s.path
	s.mu.RUnlock()

	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("读取仓库文件失败: %w", err)
	}
	sum := sha256.Sum256(raw)
	hash := hex.EncodeToString(sum[:])
	dir := filepath.Dir(path)
	name := filepath.Base(path) + "." + time.Now().Format("20060102")
	if err := writeFileAtomic(filepath.Join(dir, name), raw); err != nil {
		return nil, err
	}
	if err := upsertChecksum(filepath.Join(dir, filepath.Base(path)+".sha256"), name, hash); err != nil {
		return nil, err
	}
	return &BackupInfo{Filename: name, Size: len(raw), Hash: hash}, nil
}

// upsertChecksum 在 sha256sum 兼容的清单中新增或替换指定文件的哈希行。
func upsertChecksum(path, name, hash string) error {
	var lines []string
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("读取哈希清单失败: %w", err)
	}
	if err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasSuffix(line, "  "+name) || strings.HasSuffix(line, " *"+name) {
				continue
			}
			lines = append(lines, line)
		}
	}
	lines = append(lines, hash+"  "+name)
	return writeFileAtomic(path, []byte(strings.Join(lines, "\n")+"\n"))
}

// validatePassphrase 校验用户口令长度（至少 6 个字符，不做 trim）。
func validatePassphrase(passphrase string) error {
	if utf8.RuneCountInString(passphrase) < 6 {
		return ValidationError("仓库密码至少需要 6 个字符")
	}
	return nil
}

// readVaultFile 在大小限制内读取仓库文件，避免异常文件导致内存问题。
func readVaultFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > maxCipherSize+headerSize {
		return nil, fmt.Errorf("%w: 仓库文件过大", ErrTampered)
	}
	return os.ReadFile(path)
}

// writeFileAtomic 原子写入文件并设置 0600 权限。
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".vault-*.tmp")
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入仓库文件失败: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("替换仓库文件失败: %w", err)
	}
	return nil
}

// zero 覆写切片内容，降低密钥在内存中的残留风险。
func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// snapshotLocked 组装仓库视图并按“分类顺序 + 标题”排序。
func (s *Service) snapshotLocked() *Snapshot {
	order := make(map[string]int, len(s.data.Categories))
	for i, c := range s.data.Categories {
		order[c] = i
	}
	entries := make([]EntryView, 0, len(s.data.Entries))
	for _, e := range s.data.Entries {
		entries = append(entries, e.View())
	}
	sortEntryViews(entries, order)

	colors := make(map[string]string, len(s.data.CategoryColors))
	for k, v := range s.data.CategoryColors {
		colors[k] = v
	}
	return &Snapshot{
		Version:        s.data.Version,
		Uncategory:     s.data.Uncategory,
		Categories:     append([]string(nil), s.data.Categories...),
		CategoryColors: colors,
		Settings:       s.data.Settings,
		Entries:        entries,
	}
}

// sortEntryViews 按分类顺序与标题排序。
func sortEntryViews(entries []EntryView, order map[string]int) {
	for i := 1; i < len(entries); i++ {
		for j := i; j > 0; j-- {
			if lessEntry(entries[j], entries[j-1], order) {
				entries[j], entries[j-1] = entries[j-1], entries[j]
				continue
			}
			break
		}
	}
}

// lessEntry 判断两个条目的排序关系。
func lessEntry(a, b EntryView, order map[string]int) bool {
	ai, aok := order[a.Category]
	bi, bok := order[b.Category]
	if aok && bok && ai != bi {
		return ai < bi
	}
	if a.Category != b.Category {
		return a.Category < b.Category
	}
	if a.Title != b.Title {
		return a.Title < b.Title
	}
	return a.ID < b.ID
}
