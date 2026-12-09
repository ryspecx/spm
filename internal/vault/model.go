// Package vault 实现密码仓库的数据模型、文件格式与业务操作。
package vault

import (
	"fmt"
	"strings"
)

// 仓库版本与默认值。
const (
	DataVersion     = "2.0"
	Uncategory      = "未分类"
	DefaultIdle     = 60
	DefaultClip     = 60
	DefaultCache    = 60
	DefaultAutoHide = 10
	DefaultFont     = "normal"
)

// 分类名称与条目字段长度限制。
const (
	MaxTitleLen    = 32
	MaxCategoryLen = 32
	MaxAccountLen  = 64
	MaxPasswordLen = 128
	MaxEmailLen    = 64
	MaxPhoneLen    = 32
	MaxPhoneShort  = 11
	MaxNoteLen     = 1024
)

// PasswordMask 与 NoteMask 用于修改条目时表示“不修改”。
const (
	PasswordMask = "******"
	NoteMask     = "********"
)

// 错误码，供 API 层映射为提示信息与 HTTP 状态码。
const (
	CodeLocked            = "locked"
	CodeNotInitialized    = "not_initialized"
	CodeAlreadyInit       = "already_initialized"
	CodeInvalidPassphrase = "invalid_passphrase"
	CodeNotFound          = "not_found"
	CodeConflict          = "conflict"
	CodeValidation        = "validation"
	CodeTampered          = "tampered"
	CodeInternal          = "internal"
	CodeUnauthorized      = "unauthorized"
)

// Error 是带业务错误码的错误类型。
type Error struct {
	Code    string
	Message string
}

// Error 实现 error 接口。
func (e *Error) Error() string { return e.Message }

// NewError 创建带错误码的业务错误。
func NewError(code, message string) *Error {
	return &Error{Code: code, Message: message}
}

// ValidationError 创建参数校验错误。
func ValidationError(format string, args ...any) *Error {
	return NewError(CodeValidation, fmt.Sprintf(format, args...))
}

// 常用业务错误。
var (
	ErrLocked         = NewError(CodeLocked, "仓库已锁定，请重新解锁")
	ErrNotInitialized = NewError(CodeNotInitialized, "密码仓库尚未初始化")
	ErrAlreadyInit    = NewError(CodeAlreadyInit, "密码仓库已存在，无法重复初始化")
	ErrInvalidPass    = NewError(CodeInvalidPassphrase, "仓库密码错误")
	ErrNotFound       = NewError(CodeNotFound, "密码条目不存在")
	ErrTampered       = NewError(CodeTampered, "密码仓库文件已被篡改或损坏，拒绝解锁")
)

// Settings 是仓库设置。
type Settings struct {
	IdleTimeoutSeconds int    `json:"idle_timeout_seconds"`
	ClipTimeoutSeconds int    `json:"clip_timeout_seconds"`
	CacheExpireSeconds int    `json:"cache_expire_seconds"`
	AutoHideSeconds    int    `json:"auto_hide_seconds"`
	FontSize           string `json:"font_size"`
}

// DefaultSettings 返回默认仓库设置。
func DefaultSettings() Settings {
	return Settings{
		IdleTimeoutSeconds: DefaultIdle,
		ClipTimeoutSeconds: DefaultClip,
		CacheExpireSeconds: DefaultCache,
		AutoHideSeconds:    DefaultAutoHide,
		FontSize:           DefaultFont,
	}
}

// Entry 是密码条目的存储结构（含密文字段）。
type Entry struct {
	ID                  string `json:"id"`
	Title               string `json:"title"`
	Category            string `json:"category"`
	Account             string `json:"account"`
	PasswordEncrypted   string `json:"password_encrypted_base64"`
	BindEmail           string `json:"bind_email"`
	BindPhone           string `json:"bind_phone"`
	NoteEncrypted       string `json:"note_encrypted_base64"`
	PrivacyKeyEncrypted string `json:"privacy_key_encrypted_base64"`
	CreatedAt           string `json:"created_at"`
	UpdatedAt           string `json:"updated_at"`
}

// Data 是解密后的密码仓库数据。
type Data struct {
	Version        string            `json:"version"`
	Uncategory     string            `json:"uncategory"`
	Categories     []string          `json:"categories"`
	CategoryColors map[string]string `json:"category_colors"`
	Settings       Settings          `json:"settings"`
	Entries        []Entry           `json:"entries"`
}

// DefaultCategories 返回系统初始分类。
func DefaultCategories() []string {
	return []string{"邮箱", "金融", "网站", "系统", "应用"}
}

// DefaultCategoryColors 返回与初始分类数量匹配的默认颜色。
func DefaultCategoryColors() map[string]string {
	colors := ColorPalette()
	out := make(map[string]string)
	for i, name := range DefaultCategories() {
		out[name] = colors[i%len(colors)]
	}
	return out
}

// ColorPalette 返回互不重复的分类颜色候选列表。
func ColorPalette() []string {
	return []string{
		"#6366F1", "#F59E0B", "#10B981", "#EF4444",
		"#06B6D4", "#8B5CF6", "#EC4899", "#84CC16",
		"#F97316", "#14B8A6", "#3B82F6", "#A855F7",
	}
}

// EntryView 是返回给前端的条目视图，只包含非隐私字段。
type EntryView struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Category  string `json:"category"`
	Account   string `json:"account"`
	BindEmail string `json:"bind_email"`
	BindPhone string `json:"bind_phone"`
	HasNote   bool   `json:"has_note"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// Snapshot 是前端渲染所需的完整仓库视图。
type Snapshot struct {
	Version        string            `json:"version"`
	Uncategory     string            `json:"uncategory"`
	Categories     []string          `json:"categories"`
	CategoryColors map[string]string `json:"category_colors"`
	Settings       Settings          `json:"settings"`
	Entries        []EntryView       `json:"entries"`
}

// EntryInput 是新增/修改密码条目的输入。
type EntryInput struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Category  string `json:"category"`
	Account   string `json:"account"`
	Password  string `json:"password"`
	BindEmail string `json:"bind_email"`
	BindPhone string `json:"bind_phone"`
	Note      string `json:"note"`
}

// View 将存储条目转换为前端视图。
func (e Entry) View() EntryView {
	return EntryView{
		ID:        e.ID,
		Title:     e.Title,
		Category:  e.Category,
		Account:   e.Account,
		BindEmail: e.BindEmail,
		BindPhone: e.BindPhone,
		HasNote:   e.NoteEncrypted != "",
		CreatedAt: e.CreatedAt,
		UpdatedAt: e.UpdatedAt,
	}
}

// applyDefaults 为缺失或非法的设置项补齐默认值，并对分类做规范化。
func (d *Data) applyDefaults() {
	if d.Version == "" {
		d.Version = DataVersion
	}
	if d.Uncategory == "" {
		d.Uncategory = Uncategory
	}
	if d.CategoryColors == nil {
		d.CategoryColors = make(map[string]string)
	}
	if len(d.Categories) == 0 {
		d.Categories = DefaultCategories()
	}
	// 确保“未分类”存在且始终位于最后。
	filtered := make([]string, 0, len(d.Categories)+1)
	seen := make(map[string]bool)
	for _, c := range d.Categories {
		if c == "" || c == d.Uncategory || seen[c] {
			continue
		}
		seen[c] = true
		filtered = append(filtered, c)
	}
	filtered = append(filtered, d.Uncategory)
	d.Categories = filtered

	// 保证每个分类都有合法颜色；用户自定义颜色（允许与其他分类重复）保持不变。
	used := make(map[string]bool)
	for _, c := range d.Categories {
		color := strings.ToUpper(strings.TrimSpace(d.CategoryColors[c]))
		if !isHexColor(color) {
			delete(d.CategoryColors, c)
			continue
		}
		d.CategoryColors[c] = color
		used[color] = true
	}
	palette := ColorPalette()
	pi := 0
	for _, c := range d.Categories {
		if _, ok := d.CategoryColors[c]; ok {
			continue
		}
		color := ""
		for tries := 0; tries < len(palette); tries++ {
			candidate := palette[pi%len(palette)]
			pi++
			if !used[candidate] {
				color = candidate
				break
			}
		}
		if color == "" {
			color = palette[pi%len(palette)]
			pi++
		}
		d.CategoryColors[c] = color
		used[color] = true
	}
	// 清理已删除分类的颜色记录。
	for name := range d.CategoryColors {
		if !seenCategory(d.Categories, name) {
			delete(d.CategoryColors, name)
		}
	}

	d.Settings = normalizeSettings(d.Settings)

	// 兜底修正条目的分类，避免指向不存在的分类。
	if d.Entries == nil {
		d.Entries = []Entry{}
	}
	for i := range d.Entries {
		if !seenCategory(d.Categories, d.Entries[i].Category) {
			d.Entries[i].Category = d.Uncategory
		}
	}
}

// seenCategory 判断分类是否存在于列表中。
func seenCategory(list []string, name string) bool {
	for _, c := range list {
		if c == name {
			return true
		}
	}
	return false
}
