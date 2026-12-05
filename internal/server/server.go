// Package server 提供本地 HTTP API 与前端静态资源服务。
//
// 会话模型：解锁成功后签发一个仅存在于内存的随机会话 Cookie（HttpOnly +
// SameSite=Strict），主密码本身从不落盘、也不回传前端。空闲超时后自动
// 清空会话并锁定保险库。
package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ryspecx/spm/internal/vault"
)

const (
	cookieName   = "spm_session"
	idleTimeout  = 10 * time.Minute
	maxBodyBytes = 1 << 20
	// Version 是应用版本号，随 /api/status 返回给前端展示。
	Version = "1.0.0"
)

// Server 聚合保险库、会话表与前端资源。
type Server struct {
	store *vault.Vault
	ui    http.Handler
	sess  *sessions
	guard *guard
	idle  time.Duration
}

func New(store *vault.Vault, ui http.Handler) *Server {
	return &Server{
		store: store,
		ui:    ui,
		sess:  newSessions(),
		guard: &guard{},
		idle:  idleTimeout,
	}
}

// StartAutoLock 启动后台清理：会话空闲超时后锁定保险库。
func (s *Server) StartAutoLock() {
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if s.sess.reap(s.idle) == 0 && s.store.Unlocked() {
				s.store.Lock()
			}
		}
	}()
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("POST /api/vault/create", s.handleCreateVault)
	mux.HandleFunc("POST /api/vault/unlock", s.handleUnlock)
	mux.HandleFunc("POST /api/vault/lock", s.handleLock)
	mux.Handle("POST /api/vault/password", s.auth(s.handleChangePassword))

	mux.Handle("GET /api/entries", s.auth(s.handleListEntries))
	mux.Handle("POST /api/entries", s.auth(s.handleAddEntry))
	mux.Handle("PUT /api/entries/{id}", s.auth(s.handleUpdateEntry))
	mux.Handle("DELETE /api/entries/{id}", s.auth(s.handleDeleteEntry))

	mux.Handle("GET /api/categories", s.auth(s.handleListCategories))
	mux.Handle("POST /api/categories", s.auth(s.handleAddCategory))
	mux.Handle("PUT /api/categories/{name}", s.auth(s.handleRenameCategory))
	mux.Handle("DELETE /api/categories/{name}", s.auth(s.handleDeleteCategory))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "接口不存在")
	})
	mux.Handle("/", s.ui)

	return securityHeaders(logRequests(mux))
}

type statusResponse struct {
	Initialized bool   `json:"initialized"`
	Unlocked    bool   `json:"unlocked"`
	IdleSeconds int    `json:"idleSeconds"`
	Version     string `json:"version"`
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	unlocked := false
	if c, err := r.Cookie(cookieName); err == nil && s.sess.touch(c.Value) {
		unlocked = true
	}
	writeJSON(w, http.StatusOK, statusResponse{
		Initialized: s.store.Exists(),
		Unlocked:    unlocked,
		IdleSeconds: int(s.idle.Seconds()),
		Version:     Version,
	})
}

type passwordRequest struct {
	Password string `json:"password"`
}

func (s *Server) handleCreateVault(w http.ResponseWriter, r *http.Request) {
	var req passwordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.Create(req.Password); err != nil {
		writeVaultError(w, err)
		return
	}
	if err := s.issueSession(w); err != nil {
		writeError(w, http.StatusInternalServerError, "创建会话失败")
		return
	}
	writeJSON(w, http.StatusCreated, map[string]bool{"unlocked": true})
}

func (s *Server) handleUnlock(w http.ResponseWriter, r *http.Request) {
	var req passwordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	err := s.store.Unlock(req.Password)
	if errors.Is(err, vault.ErrBadPassword) {
		s.guard.fail()
		writeError(w, http.StatusUnauthorized, "主密码错误")
		return
	}
	if err != nil {
		writeVaultError(w, err)
		return
	}

	s.guard.reset()
	if err := s.issueSession(w); err != nil {
		writeError(w, http.StatusInternalServerError, "创建会话失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"unlocked": true})
}

type changePasswordRequest struct {
	Current string `json:"currentPassword"`
	Next    string `json:"newPassword"`
}

// handleChangePassword 只重新包装数据密钥，条目密文保持不变。
func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	err := s.store.ChangePassword(req.Current, req.Next)
	if errors.Is(err, vault.ErrBadPassword) {
		// 用 400 而非 401：前端把 401 视为会话失效，而这里只是当前密码填错
		s.guard.fail()
		writeError(w, http.StatusBadRequest, "当前主密码错误")
		return
	}
	if err != nil {
		writeVaultError(w, err)
		return
	}
	s.guard.reset()
	writeJSON(w, http.StatusOK, map[string]bool{"changed": true})
}

func (s *Server) handleLock(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.sess.drop(c.Value)
	}
	s.sess.clear()
	s.store.Lock()
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"unlocked": false})
}

func (s *Server) handleListEntries(w http.ResponseWriter, r *http.Request) {
	entries, err := s.store.Entries()
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

func (s *Server) handleAddEntry(w http.ResponseWriter, r *http.Request) {
	var in vault.Entry
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	entry, err := s.store.Add(in)
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, entry)
}

func (s *Server) handleUpdateEntry(w http.ResponseWriter, r *http.Request) {
	var in vault.Entry
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	in.ID = r.PathValue("id")
	entry, err := s.store.Update(in)
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, entry)
}

func (s *Server) handleDeleteEntry(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Delete(r.PathValue("id")); err != nil {
		writeVaultError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type categoryRequest struct {
	Name string `json:"name"`
}

func (s *Server) handleListCategories(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.Categories()
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": list})
}

func (s *Server) handleAddCategory(w http.ResponseWriter, r *http.Request) {
	var req categoryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	list, err := s.store.AddCategory(req.Name)
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": list})
}

func (s *Server) handleRenameCategory(w http.ResponseWriter, r *http.Request) {
	var req categoryRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	list, err := s.store.RenameCategory(r.PathValue("name"), req.Name)
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": list})
}

func (s *Server) handleDeleteCategory(w http.ResponseWriter, r *http.Request) {
	list, err := s.store.DeleteCategory(r.PathValue("name"))
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"categories": list})
}

// auth 校验会话 Cookie 是否有效；有效则顺延空闲计时。
func (s *Server) auth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil || !s.sess.touch(c.Value) {
			writeError(w, http.StatusUnauthorized, "保险库已锁定")
			return
		}
		next(w, r)
	})
}

func (s *Server) issueSession(w http.ResponseWriter) error {
	token, err := s.sess.create()
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
	return nil
}

// sessions 是一张内存中的令牌表，令牌本身不落盘。
type sessions struct {
	mu sync.Mutex
	m  map[string]time.Time
}

func newSessions() *sessions {
	return &sessions{m: make(map[string]time.Time)}
}

func (s *sessions) create() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	s.mu.Lock()
	s.m[token] = time.Now()
	s.mu.Unlock()
	return token, nil
}

func (s *sessions) touch(token string) bool {
	if token == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.m[token]; !ok {
		return false
	}
	s.m[token] = time.Now()
	return true
}

func (s *sessions) drop(token string) {
	s.mu.Lock()
	delete(s.m, token)
	s.mu.Unlock()
}

func (s *sessions) clear() {
	s.mu.Lock()
	s.m = make(map[string]time.Time)
	s.mu.Unlock()
}

func (s *sessions) reap(idle time.Duration) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	deadline := time.Now().Add(-idle)
	for token, seen := range s.m {
		if seen.Before(deadline) {
			delete(s.m, token)
		}
	}
	return len(s.m)
}

// guard 对连续失败的主密码尝试施加指数退避，减缓在线暴力破解。
type guard struct {
	mu    sync.Mutex
	fails int
}

func (g *guard) fail() {
	g.mu.Lock()
	g.fails++
	n := g.fails
	g.mu.Unlock()

	delay := time.Duration(math.Min(math.Pow(2, float64(n))*150, 4000)) * time.Millisecond
	time.Sleep(delay)
}

func (g *guard) reset() {
	g.mu.Lock()
	g.fails = 0
	g.mu.Unlock()
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	ct := r.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") {
		return errors.New("请求必须为 application/json")
	}
	body := http.MaxBytesReader(w, r.Body, maxBodyBytes)
	if err := json.NewDecoder(body).Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("请求体为空")
		}
		return errors.New("请求体格式不合法")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeVaultError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, vault.ErrLocked):
		writeError(w, http.StatusUnauthorized, "保险库已锁定")
	case errors.Is(err, vault.ErrBadPassword):
		writeError(w, http.StatusUnauthorized, "主密码错误")
	case errors.Is(err, vault.ErrExists):
		writeError(w, http.StatusConflict, "保险库已存在")
	case errors.Is(err, vault.ErrNotFound):
		writeError(w, http.StatusNotFound, "保险库不存在，请先创建")
	case errors.Is(err, vault.ErrInvalid):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, vault.ErrEntryMissing):
		writeError(w, http.StatusNotFound, "条目不存在")
	case errors.Is(err, vault.ErrCorrupted):
		writeError(w, http.StatusUnprocessableEntity, "保险库文件已损坏或被篡改")
	default:
		log.Printf("保险库操作失败: %v", err)
		writeError(w, http.StatusInternalServerError, "服务器内部错误")
	}
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, sw.status, time.Since(start).Round(time.Millisecond))
		}
	})
}
