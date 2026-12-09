package vault

// 设置项合法范围。
const (
	MinIdleTimeout = 5
	MaxIdleTimeout = 300
	MinClipTimeout = 0
	MaxClipTimeout = 60
	MinCacheExpire = 1
	MaxCacheExpire = 3600
	MinAutoHide    = 1
	MaxAutoHide    = 3600
)

// 合法字体尺寸。
var validFontSizes = map[string]bool{
	"small":  true,
	"normal": true,
	"medium": true,
	"large":  true,
}

// UpdateSettings 更新仓库设置，返回最新仓库视图。
func (s *Service) UpdateSettings(in Settings) (*Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.ensureUnlockedLocked(); err != nil {
		return nil, err
	}
	next, err := validateSettings(in)
	if err != nil {
		return nil, err
	}
	old := s.data.Settings
	s.data.Settings = next
	if err := s.saveLocked(); err != nil {
		s.data.Settings = old
		return nil, err
	}
	return s.snapshotLocked(), nil
}

// validateSettings 校验设置取值范围。
func validateSettings(in Settings) (Settings, error) {
	if in.IdleTimeoutSeconds < MinIdleTimeout || in.IdleTimeoutSeconds > MaxIdleTimeout {
		return Settings{}, ValidationError("仓库自锁定时间需在 %d~%d 秒之间", MinIdleTimeout, MaxIdleTimeout)
	}
	if in.ClipTimeoutSeconds < MinClipTimeout || in.ClipTimeoutSeconds > MaxClipTimeout {
		return Settings{}, ValidationError("剪贴板清理时间需在 %d~%d 秒之间", MinClipTimeout, MaxClipTimeout)
	}
	if in.CacheExpireSeconds < MinCacheExpire || in.CacheExpireSeconds > MaxCacheExpire {
		return Settings{}, ValidationError("缓存过期时间需在 %d~%d 秒之间", MinCacheExpire, MaxCacheExpire)
	}
	if in.AutoHideSeconds < MinAutoHide || in.AutoHideSeconds > MaxAutoHide {
		return Settings{}, ValidationError("自动隐藏时间需在 %d~%d 秒之间", MinAutoHide, MaxAutoHide)
	}
	if !validFontSizes[in.FontSize] {
		return Settings{}, ValidationError("字体大小只能为 small、normal、medium、large")
	}
	return in, nil
}

// normalizeSettings 将非法或缺失的设置修正为默认值（用于读取历史仓库）。
func normalizeSettings(in Settings) Settings {
	def := DefaultSettings()
	if in.IdleTimeoutSeconds < MinIdleTimeout || in.IdleTimeoutSeconds > MaxIdleTimeout {
		in.IdleTimeoutSeconds = def.IdleTimeoutSeconds
	}
	if in.ClipTimeoutSeconds < MinClipTimeout || in.ClipTimeoutSeconds > MaxClipTimeout {
		in.ClipTimeoutSeconds = def.ClipTimeoutSeconds
	}
	if in.CacheExpireSeconds < MinCacheExpire || in.CacheExpireSeconds > MaxCacheExpire {
		in.CacheExpireSeconds = def.CacheExpireSeconds
	}
	if in.AutoHideSeconds < MinAutoHide || in.AutoHideSeconds > MaxAutoHide {
		in.AutoHideSeconds = def.AutoHideSeconds
	}
	if !validFontSizes[in.FontSize] {
		in.FontSize = def.FontSize
	}
	return in
}
