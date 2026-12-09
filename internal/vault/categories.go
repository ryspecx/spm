package vault

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf8"
)

// AddCategory 新增分类，插入到“未分类”之前，并自动分配未占用的颜色。
func (s *Service) AddCategory(name string) (*Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureUnlockedLocked(); err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < 1 || n > MaxCategoryLen {
		return nil, ValidationError("分类名称长度需为 1~%d 个字符", MaxCategoryLen)
	}
	if name == s.data.Uncategory {
		return nil, ValidationError("“%s”为系统保留分类，不能重复创建", s.data.Uncategory)
	}
	if seenCategory(s.data.Categories, name) {
		return nil, NewError(CodeConflict, "分类名称已存在")
	}
	color := s.nextColorLocked()
	// 插入到未分类之前。
	oldCategories := s.data.Categories
	next := make([]string, 0, len(oldCategories)+1)
	next = append(next, oldCategories[:len(oldCategories)-1]...)
	next = append(next, name, s.data.Uncategory)
	s.data.Categories = next
	s.data.CategoryColors[name] = color

	if err := s.saveLocked(); err != nil {
		s.data.Categories = oldCategories
		delete(s.data.CategoryColors, name)
		return nil, err
	}
	return s.snapshotLocked(), nil
}

// DeleteCategory 删除分类，并将该分类下的条目迁移到“未分类”。
func (s *Service) DeleteCategory(name string) (*Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureUnlockedLocked(); err != nil {
		return nil, err
	}
	if name == s.data.Uncategory {
		return nil, ValidationError("“%s”为系统保留分类，不能删除", s.data.Uncategory)
	}
	if !seenCategory(s.data.Categories, name) {
		return nil, NewError(CodeNotFound, "分类不存在")
	}

	oldCategories := append([]string(nil), s.data.Categories...)
	oldEntries := append([]Entry(nil), s.data.Entries...)
	oldColor, hadColor := s.data.CategoryColors[name]

	next := make([]string, 0, len(s.data.Categories)-1)
	for _, c := range s.data.Categories {
		if c != name {
			next = append(next, c)
		}
	}
	s.data.Categories = next
	delete(s.data.CategoryColors, name)
	for i := range s.data.Entries {
		if s.data.Entries[i].Category == name {
			s.data.Entries[i].Category = s.data.Uncategory
		}
	}
	if err := s.saveLocked(); err != nil {
		s.data.Categories = oldCategories
		s.data.Entries = oldEntries
		if hadColor {
			s.data.CategoryColors[name] = oldColor
		}
		return nil, err
	}
	return s.snapshotLocked(), nil
}

// ReorderCategories 按给定顺序重排分类，“未分类”始终保持在最后。
func (s *Service) ReorderCategories(order []string) (*Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureUnlockedLocked(); err != nil {
		return nil, err
	}
	current := make(map[string]bool, len(s.data.Categories))
	for _, c := range s.data.Categories {
		if c != s.data.Uncategory {
			current[c] = true
		}
	}
	next := make([]string, 0, len(s.data.Categories))
	seen := make(map[string]bool)
	for _, c := range order {
		if c == s.data.Uncategory || seen[c] {
			continue
		}
		if !current[c] {
			return nil, ValidationError("分类不存在: %s", c)
		}
		seen[c] = true
		next = append(next, c)
	}
	if len(next) != len(current) {
		return nil, ValidationError("分类顺序必须包含全部分类")
	}
	next = append(next, s.data.Uncategory)

	old := s.data.Categories
	s.data.Categories = next
	if err := s.saveLocked(); err != nil {
		s.data.Categories = old
		return nil, err
	}
	return s.snapshotLocked(), nil
}

// SetCategoryColor 修改分类颜色，包含“未分类”在内的所有分类都支持自定义颜色。
func (s *Service) SetCategoryColor(name, color string) (*Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureUnlockedLocked(); err != nil {
		return nil, err
	}
	if !seenCategory(s.data.Categories, name) {
		return nil, NewError(CodeNotFound, "分类不存在")
	}
	color = strings.ToUpper(strings.TrimSpace(color))
	if !isHexColor(color) {
		return nil, ValidationError("颜色格式不正确，应为 #RRGGBB")
	}
	old := s.data.CategoryColors[name]
	s.data.CategoryColors[name] = color
	if err := s.saveLocked(); err != nil {
		s.data.CategoryColors[name] = old
		return nil, err
	}
	return s.snapshotLocked(), nil
}

// nextColorLocked 返回一个未被使用的分类颜色。
func (s *Service) nextColorLocked() string {
	used := make(map[string]bool, len(s.data.CategoryColors))
	for _, c := range s.data.CategoryColors {
		used[strings.ToUpper(c)] = true
	}
	for _, c := range ColorPalette() {
		if !used[c] {
			return c
		}
	}
	for i := 0; i < 64; i++ {
		b, err := randomColorBytes()
		if err != nil {
			break
		}
		c := fmt.Sprintf("#%02X%02X%02X", b[0], b[1], b[2])
		if !used[c] {
			return c
		}
	}
	return "#64748B"
}

// randomColorBytes 生成颜色随机数。
func randomColorBytes() ([]byte, error) {
	b := make([]byte, 3)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, nil
}

// isHexColor 判断颜色是否为 #RRGGBB 格式。
func isHexColor(color string) bool {
	if len(color) != 7 || color[0] != '#' {
		return false
	}
	_, err := hex.DecodeString(color[1:])
	return err == nil
}
