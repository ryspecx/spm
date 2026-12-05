// Package server 提供本地 HTTP API 与前端静态资源服务。
//
// 会话模型：解锁成功后签发一个仅存在于内存的随机会话 Cookie（HttpOnly +
// SameSite=Strict），主密码本身从不落盘、也不回传前端。空闲超时后自动
// 清空会话并锁定保险库。
package server

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ryspecx/spm/internal/config"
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
	store      *vault.Vault
	ui         http.Handler
	sess       *sessions
	guard      *guard
	idle       time.Duration
	priv       *rsa.PrivateKey // 进程内内存驻留，重启即轮换
	cfg        config.Config
	listenPort int // 启动时实际绑定的端口，运行期不变（保存新端口需重启才生效）
}

func New(store *vault.Vault, ui http.Handler, cfg config.Config) *Server {
	priv, err := generateKeyPair()
	if err != nil {
		log.Fatalf("生成 RSA 密钥对失败: %v", err)
	}
	return &Server{
		store:      store,
		ui:         ui,
		sess:       newSessions(),
		guard:      &guard{},
		idle:       idleTimeout,
		priv:       priv,
		cfg:        cfg,
		listenPort: cfg.Port,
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
	mux.HandleFunc("GET /api/crypto/public-key", s.handlePublicKey)
	mux.Handle("POST /api/session/key", s.auth(s.decrypt(s.handleSetSessionKey)))
	mux.Handle("POST /api/vault/create", s.decrypt(s.handleCreateVault))
	mux.Handle("POST /api/vault/unlock", s.decrypt(s.handleUnlock))
	mux.HandleFunc("POST /api/vault/lock", s.handleLock)
	mux.Handle("POST /api/vault/password", s.auth(s.decrypt(s.handleChangePassword)))

	mux.Handle("GET /api/entries", s.auth(http.HandlerFunc(s.handleListEntries)))
	mux.Handle("GET /api/entries/{id}/password", s.auth(http.HandlerFunc(s.handleGetPassword)))
	mux.Handle("GET /api/entries/{id}/notes", s.auth(http.HandlerFunc(s.handleGetNotes)))
	mux.Handle("POST /api/entries", s.auth(s.decrypt(s.handleAddEntry)))
	mux.Handle("PUT /api/entries/{id}", s.auth(s.decrypt(s.handleUpdateEntry)))
	mux.Handle("DELETE /api/entries/{id}", s.auth(http.HandlerFunc(s.handleDeleteEntry)))

	mux.Handle("GET /api/categories", s.auth(http.HandlerFunc(s.handleListCategories)))
	mux.Handle("POST /api/categories", s.auth(http.HandlerFunc(s.handleAddCategory)))
	mux.Handle("PUT /api/categories/{name}", s.auth(http.HandlerFunc(s.handleRenameCategory)))
	mux.Handle("DELETE /api/categories/{name}", s.auth(http.HandlerFunc(s.handleDeleteCategory)))

	mux.Handle("GET /api/settings", s.auth(http.HandlerFunc(s.handleGetSettings)))
	mux.Handle("PUT /api/settings/port", s.auth(http.HandlerFunc(s.handleUpdatePort)))
	mux.Handle("PUT /api/settings/clipboard-clear", s.auth(http.HandlerFunc(s.handleUpdateClipboardClear)))

	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "接口不存在")
	})
	mux.Handle("/", s.ui)

	return securityHeaders(logRequests(s.originGuard(mux)))
}

// originGuard 对所有写操作（非 GET/HEAD/OPTIONS）校验 Origin，
// 仅允许来自本机回环地址的请求，纵深防御 CSRF。同源请求可能不带 Origin 头，此时放行。
func (s *Server) originGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && !s.isAllowedOrigin(origin) {
			writeError(w, http.StatusForbidden, "非法来源")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) isAllowedOrigin(origin string) bool {
	for _, host := range []string{"127.0.0.1", "localhost"} {
		if origin == "http://"+host+":"+strconv.Itoa(s.listenPort) {
			return true
		}
	}
	return false
}

type statusResponse struct {
	Initialized bool   `json:"initialized"`
	Unlocked    bool   `json:"unlocked"`
	IdleSeconds int    `json:"idleSeconds"`
	Version     string `json:"version"`
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	unlocked := false
	if c, err := r.Cookie(cookieName); err == nil {
		if _, ok := s.sess.touch(c.Value); ok {
			unlocked = true
		}
	}
	writeJSON(w, http.StatusOK, statusResponse{
		Initialized: s.store.Exists(),
		Unlocked:    unlocked,
		IdleSeconds: int(s.idle.Seconds()),
		Version:     Version,
	})
}

type settingsResponse struct {
	Port                  int `json:"port"`
	ClipboardClearSeconds int `json:"clipboard_clear_seconds"`
}

// handleGetSettings 返回当前应用配置（解锁后可见）。
func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, settingsResponse{
		Port:                  s.cfg.Port,
		ClipboardClearSeconds: s.cfg.ClipboardClearSeconds,
	})
}

type updatePortRequest struct {
	Port int `json:"port"`
}

// handleUpdatePort 修改监听端口并写入配置；需重启后生效。
func (s *Server) handleUpdatePort(w http.ResponseWriter, r *http.Request) {
	var req updatePortRequest
	if err := decodeJSON(w, r, &req); err != nil {
		return
	}
	next := s.cfg
	next.Port = req.Port
	if err := next.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Port == s.cfg.Port {
		writeJSON(w, http.StatusOK, map[string]any{"restartRequired": false})
		return
	}
	if err := config.Save(next); err != nil {
		log.Printf("保存配置失败: %v", err)
		writeError(w, http.StatusInternalServerError, "保存配置失败")
		return
	}
	s.cfg = next
	writeJSON(w, http.StatusOK, map[string]any{"restartRequired": true})
}

type updateClipboardClearRequest struct {
	ClipboardClearSeconds int `json:"clipboard_clear_seconds"`
}

// handleUpdateClipboardClear 修改剪贴板自动清空延时（秒）并写入配置；即时生效，无需重启。
func (s *Server) handleUpdateClipboardClear(w http.ResponseWriter, r *http.Request) {
	var req updateClipboardClearRequest
	if err := decodeJSON(w, r, &req); err != nil {
		return
	}
	next := s.cfg
	next.ClipboardClearSeconds = req.ClipboardClearSeconds
	if err := next.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.ClipboardClearSeconds == s.cfg.ClipboardClearSeconds {
		writeJSON(w, http.StatusOK, map[string]any{"saved": true})
		return
	}
	if err := config.Save(next); err != nil {
		log.Printf("保存配置失败: %v", err)
		writeError(w, http.StatusInternalServerError, "保存配置失败")
		return
	}
	s.cfg = next
	writeJSON(w, http.StatusOK, map[string]any{"saved": true})
}

// handlePublicKey 向前端下发 RSA 公钥（JWK），用于加密会话密钥与主密码。
func (s *Server) handlePublicKey(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, publicKeyJWK(&s.priv.PublicKey))
}

// handleSetSessionKey 在已有会话上协商/刷新会话密钥，供页面刷新后恢复端到端加密。
func (s *Server) handleSetSessionKey(w http.ResponseWriter, r *http.Request) {
	key := sessionKeyFromContext(r)
	c, err := r.Cookie(cookieName)
	if err != nil || len(key) == 0 {
		writeError(w, http.StatusBadRequest, "会话密钥缺失")
		return
	}
	if !s.sess.setKey(c.Value, key) {
		writeError(w, http.StatusUnauthorized, "保险库已锁定")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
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
	if err := s.issueSession(w, sessionKeyFromContext(r)); err != nil {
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
	if err := s.issueSession(w, sessionKeyFromContext(r)); err != nil {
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

// entryView 是条目对外的可见字段：列表与写回响应不携带口令与备注，二者均按需拉取。
type entryView struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Category  string    `json:"category"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toView(e vault.Entry) entryView {
	return entryView{
		ID: e.ID, Title: e.Title, Category: e.Category, Username: e.Username,
		Email: e.Email, Phone: e.Phone,
		CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	}
}

func (s *Server) handleListEntries(w http.ResponseWriter, r *http.Request) {
	entries, err := s.store.Entries()
	if err != nil {
		writeVaultError(w, err)
		return
	}
	views := make([]entryView, 0, len(entries))
	for _, e := range entries {
		views = append(views, toView(e))
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": views})
}

func (s *Server) handleGetPassword(w http.ResponseWriter, r *http.Request) {
	key := sessionKeyFromContext(r)
	if len(key) == 0 {
		writeError(w, http.StatusUnauthorized, "保险库已锁定")
		return
	}
	pw, err := s.store.EntryPassword(r.PathValue("id"))
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeEncrypted(w, http.StatusOK, key, map[string]string{"password": pw})
}

func (s *Server) handleGetNotes(w http.ResponseWriter, r *http.Request) {
	key := sessionKeyFromContext(r)
	if len(key) == 0 {
		writeError(w, http.StatusUnauthorized, "保险库已锁定")
		return
	}
	notes, err := s.store.EntryNotes(r.PathValue("id"))
	if err != nil {
		writeVaultError(w, err)
		return
	}
	writeEncrypted(w, http.StatusOK, key, map[string]string{"notes": notes})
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
	writeJSON(w, http.StatusCreated, toView(entry))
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
	writeJSON(w, http.StatusOK, toView(entry))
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

// auth 校验会话 Cookie 是否有效；有效则顺延空闲计时，并把会话密钥放入上下文。
func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(cookieName)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "保险库已锁定")
			return
		}
		key, ok := s.sess.touch(c.Value)
		if !ok {
			writeError(w, http.StatusUnauthorized, "保险库已锁定")
			return
		}
		if len(key) > 0 {
			r = r.WithContext(context.WithValue(r.Context(), sessionKeyCtx, key))
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) issueSession(w http.ResponseWriter, key []byte) error {
	token, err := s.sess.create(key)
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

type session struct {
	seen time.Time
	key  []byte // 会话 AES 密钥，仅驻留内存
}

// sessions 是一张内存中的令牌表，令牌与会话密钥都不落盘。
type sessions struct {
	mu sync.Mutex
	m  map[string]*session
}

func newSessions() *sessions {
	return &sessions{m: make(map[string]*session)}
}

func (s *sessions) create(key []byte) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	s.mu.Lock()
	s.m[token] = &session{seen: time.Now(), key: append([]byte(nil), key...)}
	s.mu.Unlock()
	return token, nil
}

func (s *sessions) touch(token string) ([]byte, bool) {
	if token == "" {
		return nil, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.m[token]
	if !ok {
		return nil, false
	}
	sess.seen = time.Now()
	return sess.key, true
}

func (s *sessions) setKey(token string, key []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.m[token]
	if !ok {
		return false
	}
	sess.key = append([]byte(nil), key...)
	sess.seen = time.Now()
	return true
}

func (s *sessions) drop(token string) {
	s.mu.Lock()
	delete(s.m, token)
	s.mu.Unlock()
}

func (s *sessions) clear() {
	s.mu.Lock()
	s.m = make(map[string]*session)
	s.mu.Unlock()
}

func (s *sessions) reap(idle time.Duration) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	deadline := time.Now().Add(-idle)
	for token, sess := range s.m {
		if sess.seen.Before(deadline) {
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
