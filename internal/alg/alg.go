// Package alg 提供密码管理器所需的密码学原语：
// 使用 Argon2id 从主密码派生 256 位密钥，使用 AES-256-GCM 做认证加密。
package alg

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

const (
	KeySize   = 32
	SaltSize  = 16
	NonceSize = 12
)

// 默认 Argon2id 参数：64 MiB 内存、3 次迭代、4 线程。
// 单次派生在桌面环境约需数百毫秒，显著提高离线爆破成本。
const (
	DefaultTime    uint32 = 3
	DefaultMemory  uint32 = 64 * 1024 // KiB
	DefaultThreads uint8  = 4
)

// ErrCiphertext 表示密文长度不足以包含随机数。
var ErrCiphertext = errors.New("密文格式不合法")

// KDFParams 是随保险库一同保存的口令派生参数。
// 参数写入文件头并参与 GCM 的附加认证数据，篡改会导致解密失败。
type KDFParams struct {
	Time    uint32
	Memory  uint32
	Threads uint8
	Salt    []byte
}

// NewParams 生成带随机盐值的默认参数。
func NewParams() (KDFParams, error) {
	salt := make([]byte, SaltSize)
	if _, err := rand.Read(salt); err != nil {
		return KDFParams{}, fmt.Errorf("生成盐值失败: %w", err)
	}
	return KDFParams{
		Time:    DefaultTime,
		Memory:  DefaultMemory,
		Threads: DefaultThreads,
		Salt:    salt,
	}, nil
}

func (p KDFParams) validate() error {
	if len(p.Salt) != SaltSize {
		return errors.New("盐值长度不合法")
	}
	if p.Time == 0 || p.Memory < 8 || p.Threads == 0 {
		return errors.New("KDF 参数不合法")
	}
	return nil
}

// DeriveKey 用 Argon2id 派生 32 字节密钥。
func DeriveKey(password string, p KDFParams) ([]byte, error) {
	if err := p.validate(); err != nil {
		return nil, err
	}
	return argon2.IDKey([]byte(password), p.Salt, p.Time, p.Memory, p.Threads, KeySize), nil
}

// Seal 使用 AES-256-GCM 加密明文，返回 nonce||ciphertext。
func Seal(key, plaintext, aad []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("生成随机数失败: %w", err)
	}
	return gcm.Seal(nonce, nonce, plaintext, aad), nil
}

// Open 校验并解密密文（格式为 nonce||ciphertext）。
func Open(key, blob, aad []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(blob) < gcm.NonceSize() {
		return nil, ErrCiphertext
	}
	nonce, ciphertext := blob[:gcm.NonceSize()], blob[gcm.NonceSize():]
	return gcm.Open(nil, nonce, ciphertext, aad)
}

// Wipe 覆盖敏感字节切片。
func Wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != KeySize {
		return nil, errors.New("密钥长度必须为 32 字节")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
