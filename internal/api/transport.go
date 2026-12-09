package api

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ryspecx/spm/internal/alg"
)

// 握手与传输加密相关错误。
var (
	errSessionInvalid = errors.New("会话不存在或已失效")
	errPayloadInvalid = errors.New("加密报文格式无效")
)

// session 保存前端上报的通信密钥。
type session struct {
	key      []byte
	lastUsed time.Time
}

// Transport 负责 RSA4096 握手与 AES-256-GCM 通信加解密。
type Transport struct {
	mu         sync.Mutex
	privateKey *rsa.PrivateKey
	sessions   map[string]*session
	ttl        time.Duration
}

// Envelope 是加密通信报文（Base64 编码的 nonce 与密文）。
type Envelope struct {
	Nonce string `json:"n"`
	Data  string `json:"d"`
}

// NewTransport 生成后端 RSA4096 密钥对。
func NewTransport() (*Transport, error) {
	key, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		return nil, fmt.Errorf("生成 RSA4096 密钥对失败: %w", err)
	}
	return &Transport{
		privateKey: key,
		sessions:   make(map[string]*session),
		ttl:        8 * time.Hour,
	}, nil
}

// PublicKeyPEM 返回后端公钥（PEM 格式）。
func (t *Transport) PublicKeyPEM() (string, error) {
	der, err := x509.MarshalPKIXPublicKey(&t.privateKey.PublicKey)
	if err != nil {
		return "", fmt.Errorf("导出公钥失败: %w", err)
	}
	block := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	return string(block), nil
}

// Establish 使用 RSA-OAEP(SHA256) 解密前端上报的 AES 密钥并创建会话。
func (t *Transport) Establish(wrappedBase64 string) (string, error) {
	wrapped, err := base64.StdEncoding.DecodeString(wrappedBase64)
	if err != nil {
		return "", errPayloadInvalid
	}
	if len(wrapped) != t.privateKey.Size() {
		return "", errPayloadInvalid
	}
	key, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, t.privateKey, wrapped, nil)
	if err != nil {
		return "", errors.New("通信密钥解密失败")
	}
	if len(key) != alg.KeyLen {
		return "", errPayloadInvalid
	}
	idBytes, err := alg.RandomBytes(24)
	if err != nil {
		return "", err
	}
	id := hex.EncodeToString(idBytes)

	t.mu.Lock()
	defer t.mu.Unlock()
	t.cleanupLocked()
	t.sessions[id] = &session{key: key, lastUsed: time.Now()}
	return id, nil
}

// DecryptRequest 解密前端上报的请求体。
func (t *Transport) DecryptRequest(sessionID string, body []byte) ([]byte, error) {
	t.mu.Lock()
	sess, ok := t.sessions[sessionID]
	if ok && time.Since(sess.lastUsed) > t.ttl {
		delete(t.sessions, sessionID)
		ok = false
	}
	if ok {
		sess.lastUsed = time.Now()
	}
	t.mu.Unlock()
	if !ok {
		return nil, errSessionInvalid
	}

	var env Envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, errPayloadInvalid
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil || len(nonce) != alg.NonceLen {
		return nil, errPayloadInvalid
	}
	data, err := base64.StdEncoding.DecodeString(env.Data)
	if err != nil || len(data) < alg.TagLen {
		return nil, errPayloadInvalid
	}
	sealed := make([]byte, 0, len(nonce)+len(data))
	sealed = append(sealed, nonce...)
	sealed = append(sealed, data...)
	plain, err := alg.Open(sess.key, sealed, nil)
	if err != nil {
		return nil, errPayloadInvalid
	}
	return plain, nil
}

// EncryptResponse 加密后端响应体。
func (t *Transport) EncryptResponse(sessionID string, plain []byte) ([]byte, error) {
	t.mu.Lock()
	sess, ok := t.sessions[sessionID]
	if ok {
		sess.lastUsed = time.Now()
	}
	t.mu.Unlock()
	if !ok {
		return nil, errSessionInvalid
	}
	sealed, err := alg.Seal(sess.key, plain, nil)
	if err != nil {
		return nil, err
	}
	env := Envelope{
		Nonce: base64.StdEncoding.EncodeToString(sealed[:alg.NonceLen]),
		Data:  base64.StdEncoding.EncodeToString(sealed[alg.NonceLen:]),
	}
	return json.Marshal(env)
}

// RevokeAll 清空全部会话（服务退出时调用）。
func (t *Transport) RevokeAll() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for id, sess := range t.sessions {
		zeroBytes(sess.key)
		delete(t.sessions, id)
	}
}

// cleanupLocked 清理过期会话。
func (t *Transport) cleanupLocked() {
	now := time.Now()
	for id, sess := range t.sessions {
		if now.Sub(sess.lastUsed) > t.ttl {
			zeroBytes(sess.key)
			delete(t.sessions, id)
		}
	}
}

// zeroBytes 覆写密钥内存。
func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
