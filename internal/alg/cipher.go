package alg

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
)

// AES-256-GCM 相关长度（字节）。
const (
	NonceLen = 12
	TagLen   = 16
)

// ErrCiphertextInvalid 表示密文长度不足或格式不正确。
var ErrCiphertextInvalid = errors.New("密文格式无效")

// Seal 使用 AES-256-GCM 加密明文，返回 nonce || 密文 || 认证标签。
// aad 为附加认证数据，可为 nil。
func Seal(key, plaintext, aad []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	nonce, err := RandomBytes(NonceLen)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, NonceLen+len(plaintext)+TagLen)
	out = append(out, nonce...)
	out = gcm.Seal(out, nonce, plaintext, aad)
	return out, nil
}

// Open 使用 AES-256-GCM 解密密文（nonce || 密文 || 认证标签）。
func Open(key, sealed, aad []byte) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < NonceLen+TagLen {
		return nil, ErrCiphertextInvalid
	}
	nonce := sealed[:NonceLen]
	plaintext, err := gcm.Open(nil, nonce, sealed[NonceLen:], aad)
	if err != nil {
		return nil, fmt.Errorf("解密失败: %w", err)
	}
	return plaintext, nil
}

// newGCM 构造 AES-256-GCM 实例并校验密钥长度。
func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != KeyLen {
		return nil, fmt.Errorf("AES-256 密钥长度必须为 %d 字节", KeyLen)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("初始化 AES 失败: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("初始化 GCM 失败: %w", err)
	}
	return gcm, nil
}
