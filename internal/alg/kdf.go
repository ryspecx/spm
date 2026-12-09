// Package alg 提供密码管理器使用的密钥派生与对称加密原语。
package alg

import (
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
)

// 密钥与盐值长度（字节）。
const (
	KeyLen  = 32
	SaltLen = 16
)

// Argon2id 官方推荐参数。
const (
	DefaultArgon2Memory  uint32 = 64 * 1024 // 64 MiB，单位 KiB
	DefaultArgon2Time    uint32 = 3
	DefaultArgon2Threads uint8  = 4
)

// HKDF 派生信息（info）。
const (
	InfoVaultEnvelope   = "hkdf/sha256/vault/envelope"
	InfoPrivacyEnvelope = "hkdf/sha256/privacy/envelope"
)

// RandomBytes 生成指定长度的密码学安全随机字节。
func RandomBytes(n int) ([]byte, error) {
	if n <= 0 {
		return nil, errors.New("随机字节长度必须大于 0")
	}
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return nil, fmt.Errorf("生成随机字节失败: %w", err)
	}
	return buf, nil
}

// DeriveBaseKey 使用 Argon2id 从用户口令派生基础密钥（BaseKey）。
func DeriveBaseKey(passphrase string, salt []byte) ([]byte, error) {
	return DeriveBaseKeyWithParams(passphrase, salt, DefaultArgon2Memory, DefaultArgon2Time, DefaultArgon2Threads)
}

// DeriveBaseKeyWithParams 使用指定的 Argon2id 参数派生基础密钥，
// 解锁时需要读取文件头中保存的参数以保证派生结果一致。
func DeriveBaseKeyWithParams(passphrase string, salt []byte, memory, iterations uint32, threads uint8) ([]byte, error) {
	if len(salt) == 0 {
		return nil, errors.New("盐值不能为空")
	}
	if memory == 0 || iterations == 0 || threads == 0 {
		return nil, errors.New("Argon2id 参数无效")
	}
	key := deriveArgon2id([]byte(passphrase), salt, memory, iterations, threads)
	if len(key) != KeyLen {
		return nil, errors.New("Argon2id 派生密钥长度异常")
	}
	return key, nil
}

// DeriveSubKey 使用 HKDF-SHA256（无盐值）从基础密钥派生子密钥。
func DeriveSubKey(baseKey []byte, info string) ([]byte, error) {
	if len(baseKey) == 0 {
		return nil, errors.New("基础密钥不能为空")
	}
	if info == "" {
		return nil, errors.New("HKDF info 不能为空")
	}
	reader, err := hkdf.Key(sha256.New, baseKey, nil, info, KeyLen)
	if err != nil {
		return nil, fmt.Errorf("HKDF 派生失败: %w", err)
	}
	return reader, nil
}

// SHA256Sum 计算 SHA256 摘要。
func SHA256Sum(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}
