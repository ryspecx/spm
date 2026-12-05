package server

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"strings"
)

// encContentType 标记加密信封载荷，区别于普通 application/json。
const encContentType = "application/vnd.spm.enc+json"

// envelope 是前端与后端共用的加密信封：
//   - bootstrap（创建/解锁/刷新会话密钥）：k 为 RSA-OAEP 包装的一次性 AES 密钥；
//   - 会话期请求/响应：省略 k，使用已协商的会话 AES 密钥。
//
// iv 与 data 均为标准 Base64。
type envelope struct {
	K    string `json:"k,omitempty"`
	IV   string `json:"iv"`
	Data string `json:"data"`
}

type jwkPublic struct {
	Kty string `json:"kty"`
	N   string `json:"n"`
	E   string `json:"e"`
	Alg string `json:"alg"`
	Ext bool   `json:"ext"`
}

func generateKeyPair() (*rsa.PrivateKey, error) {
	return rsa.GenerateKey(rand.Reader, 4096)
}

func publicKeyJWK(pub *rsa.PublicKey) jwkPublic {
	return jwkPublic{
		Kty: "RSA",
		N:   base64.RawURLEncoding.EncodeToString(pub.N.Bytes()),
		E:   base64.RawURLEncoding.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
		Alg: "RSA-OAEP-256",
		Ext: true,
	}
}

func rsaUnwrap(priv *rsa.PrivateKey, wrapped []byte) ([]byte, error) {
	return rsa.DecryptOAEP(sha256.New(), rand.Reader, priv, wrapped, nil)
}

func gcmDecrypt(key, nonce, ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return g.Open(nil, nonce, ciphertext, nil)
}

func gcmEncrypt(key, plaintext []byte) (nonce, ciphertext []byte, err error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	g, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, g.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, err
	}
	ciphertext = g.Seal(nil, nonce, plaintext, nil)
	return nonce, ciphertext, nil
}

type contextKey int

const sessionKeyCtx contextKey = iota

func sessionKeyFromContext(r *http.Request) []byte {
	if v, ok := r.Context().Value(sessionKeyCtx).([]byte); ok {
		return v
	}
	return nil
}

// decryptRequest 解析加密信封并返回明文。
// 当信封含 k 时用 RSA 私钥解出一次性 AES 密钥（bootstrap），并从明文里
// 提取前端附带的 sessionKey 返回给调用方存入会话；否则使用请求上下文中
// 已协商的会话密钥。
func (s *Server) decryptRequest(r *http.Request) (plain []byte, sessionKey []byte, err error) {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), encContentType) {
		return nil, nil, errors.New("请求必须为加密信封")
	}
	body, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, maxBodyBytes))
	if err != nil {
		return nil, nil, errors.New("读取请求体失败")
	}
	var env envelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, nil, errors.New("信封格式不合法")
	}
	iv, err := base64.StdEncoding.DecodeString(env.IV)
	if err != nil {
		return nil, nil, errors.New("IV 解码失败")
	}
	data, err := base64.StdEncoding.DecodeString(env.Data)
	if err != nil {
		return nil, nil, errors.New("密文解码失败")
	}

	var aesKey []byte
	bootstrap := false
	if env.K != "" {
		bootstrap = true
		wrapped, err := base64.StdEncoding.DecodeString(env.K)
		if err != nil {
			return nil, nil, errors.New("密钥解码失败")
		}
		aesKey, err = rsaUnwrap(s.priv, wrapped)
		if err != nil {
			return nil, nil, errors.New("密钥解密失败")
		}
	} else {
		aesKey = sessionKeyFromContext(r)
		if len(aesKey) == 0 {
			return nil, nil, errors.New("会话密钥缺失")
		}
	}

	plain, err = gcmDecrypt(aesKey, iv, data)
	if err != nil {
		return nil, nil, errors.New("载荷解密失败")
	}

	if bootstrap {
		var probe struct {
			SessionKey string `json:"sessionKey"`
		}
		if json.Unmarshal(plain, &probe) == nil && probe.SessionKey != "" {
			if sk, err := base64.StdEncoding.DecodeString(probe.SessionKey); err == nil && len(sk) == 32 {
				sessionKey = sk
			}
		}
	}
	return plain, sessionKey, nil
}

// decrypt 是敏感写接口的统一入口：校验并解密信封后，把明文还原成
// application/json 的请求体，业务 Handler 无需感知加密细节。
func (s *Server) decrypt(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plain, sessionKey, err := s.decryptRequest(r)
		if err != nil {
			writeError(w, http.StatusBadRequest, "请求解密失败")
			return
		}
		if len(sessionKey) > 0 {
			r = r.WithContext(context.WithValue(r.Context(), sessionKeyCtx, sessionKey))
		}
		r.Body = io.NopCloser(bytes.NewReader(plain))
		r.ContentLength = int64(len(plain))
		r.Header.Set("Content-Type", "application/json")
		next(w, r)
	})
}

// writeEncrypted 用会话密钥加密响应体，仅用于按需返回口令等敏感字段。
func writeEncrypted(w http.ResponseWriter, status int, key []byte, body any) {
	plain, err := json.Marshal(body)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "响应序列化失败")
		return
	}
	iv, data, err := gcmEncrypt(key, plain)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "响应加密失败")
		return
	}
	w.Header().Set("Content-Type", encContentType)
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{
		IV:   base64.StdEncoding.EncodeToString(iv),
		Data: base64.StdEncoding.EncodeToString(data),
	})
}
