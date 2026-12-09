// Package api 提供本地 HTTP 服务、通信加密与业务接口。
package api

import (
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"net/http"
	"path"
	"strings"

	"github.com/ryspecx/spm/internal/vault"
	"github.com/ryspecx/spm/internal/web"
)

// maxBodySize 限制请求体大小（8 MiB）。
const maxBodySize = 8 << 20

// sessionHeader 是通信会话标识请求头。
const sessionHeader = "X-SPM-Session"

// apiResponse 是业务响应结构（加密前）。
type apiResponse struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
	Code  string `json:"code,omitempty"`
}

// Server 组装仓库服务、通信密钥与静态资源。
type Server struct {
	vault     *vault.Service
	transport *Transport
	logger    *log.Logger
	mux       *http.ServeMux
	assets    fs.FS
	indexHTML []byte
}

// NewServer 创建 HTTP 服务实例。
func NewServer(v *vault.Service, logger *log.Logger) (*Server, error) {
	transport, err := NewTransport()
	if err != nil {
		return nil, err
	}
	assets, err := web.Dist()
	if err != nil {
		return nil, err
	}
	index, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		return nil, err
	}
	s := &Server{
		vault:     v,
		transport: transport,
		logger:    logger,
		mux:       http.NewServeMux(),
		assets:    assets,
		indexHTML: index,
	}
	s.routes()
	return s, nil
}

// Handler 返回带安全响应头的 HTTP 处理器。
func (s *Server) Handler() http.Handler {
	return securityHeaders(s.mux)
}

// RevokeAll 清理全部通信会话。
func (s *Server) RevokeAll() { s.transport.RevokeAll() }

// routes 注册路由。
func (s *Server) routes() {
	s.mux.HandleFunc("/api/handshake/pubkey", s.handlePublicKey)
	s.mux.HandleFunc("/api/handshake", s.handleHandshake)
	s.mux.HandleFunc("/api/", s.handleAPI)
	s.mux.HandleFunc("/", s.handleStatic)
}

// handlePublicKey 返回后端 RSA 公钥（明文）。
func (s *Server) handlePublicKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writePlainJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "仅支持 GET 请求"})
		return
	}
	pub, err := s.transport.PublicKeyPEM()
	if err != nil {
		s.logger.Printf("导出公钥失败: %v", err)
		writePlainJSON(w, http.StatusInternalServerError, map[string]string{"error": "导出公钥失败"})
		return
	}
	writePlainJSON(w, http.StatusOK, map[string]string{
		"public_key": pub,
		"algorithm":  "RSA-OAEP-SHA256",
	})
}

// handleHandshake 接收前端用 RSA 公钥加密的 AES 通信密钥。
func (s *Server) handleHandshake(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writePlainJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "仅支持 POST 请求"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writePlainJSON(w, http.StatusBadRequest, map[string]string{"error": "读取请求失败"})
		return
	}
	var req struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.Key == "" {
		writePlainJSON(w, http.StatusBadRequest, map[string]string{"error": "握手报文格式无效"})
		return
	}
	sessionID, err := s.transport.Establish(req.Key)
	if err != nil {
		s.logger.Printf("通信握手失败: %v", err)
		writePlainJSON(w, http.StatusBadRequest, map[string]string{"error": "通信密钥交换失败"})
		return
	}
	writePlainJSON(w, http.StatusOK, map[string]string{"session_id": sessionID})
}

// handleAPI 处理加密业务请求。
func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writePlainJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "仅支持 POST 请求"})
		return
	}
	sessionID := r.Header.Get(sessionHeader)
	if sessionID == "" {
		writePlainJSON(w, http.StatusUnauthorized, map[string]string{"error": "缺少通信会话标识"})
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodySize+1))
	if err != nil || len(body) > maxBodySize {
		writePlainJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "请求体过大"})
		return
	}
	plain, err := s.transport.DecryptRequest(sessionID, body)
	if err != nil {
		writePlainJSON(w, http.StatusUnauthorized, map[string]string{"error": "通信会话已失效，请重新连接"})
		return
	}

	resp := s.dispatch(r.URL.Path, plain)
	encoded, err := json.Marshal(resp)
	if err != nil {
		s.logger.Printf("序列化响应失败: %v", err)
		writePlainJSON(w, http.StatusInternalServerError, map[string]string{"error": "服务器内部错误"})
		return
	}
	sealed, err := s.transport.EncryptResponse(sessionID, encoded)
	if err != nil {
		writePlainJSON(w, http.StatusUnauthorized, map[string]string{"error": "通信会话已失效，请重新连接"})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(sealed)
}

// dispatch 根据路径执行对应业务处理。
func (s *Server) dispatch(p string, payload []byte) (resp apiResponse) {
	defer func() {
		if rec := recover(); rec != nil {
			s.logger.Printf("接口 %s 发生异常: %v", p, rec)
			resp = apiResponse{OK: false, Error: "服务器内部错误", Code: vault.CodeInternal}
		}
	}()

	// 仅用户主动操作的接口刷新空闲计时；状态查询、心跳与明文缓存清理不得重置锁定倒计时。
	switch p {
	case "/api/status", "/api/vault/heartbeat", "/api/entries/hide":
	default:
		s.vault.Touch()
	}

	data, err := s.route(p, payload)
	if err != nil {
		return s.errorResponse(p, err)
	}
	return apiResponse{OK: true, Data: data}
}

// errorResponse 将错误转换为业务响应并记录日志。
func (s *Server) errorResponse(p string, err error) apiResponse {
	if ve, ok := err.(*vault.Error); ok {
		if ve.Code == vault.CodeInternal {
			s.logger.Printf("接口 %s 失败: %v", p, err)
		}
		return apiResponse{OK: false, Error: ve.Message, Code: ve.Code}
	}
	s.logger.Printf("接口 %s 失败: %v", p, err)
	return apiResponse{OK: false, Error: "服务器内部错误", Code: vault.CodeInternal}
}

// handleStatic 提供前端静态资源，未知路径回退到 index.html。
func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	clean := path.Clean("/" + r.URL.Path)
	name := strings.TrimPrefix(clean, "/")
	if name != "" && name != "." {
		if info, err := fs.Stat(s.assets, name); err == nil && !info.IsDir() {
			if strings.HasPrefix(name, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			http.FileServerFS(s.assets).ServeHTTP(w, r)
			return
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(s.indexHTML)
}

// writePlainJSON 输出明文 JSON（仅用于握手阶段）。
func writePlainJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// securityHeaders 设置基础安全响应头。
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy",
			"default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'self'")
		next.ServeHTTP(w, r)
	})
}
