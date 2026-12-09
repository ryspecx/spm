package api

import (
	"encoding/json"

	"github.com/ryspecx/spm/internal/vault"
)

// revealRequest 是查看隐私字段的请求。
type revealRequest struct {
	ID    string `json:"id"`
	Field string `json:"field"`
}

// route 执行具体业务接口。
func (s *Server) route(p string, payload []byte) (any, error) {
	switch p {
	case "/api/status":
		initialized, unlocked := s.vault.Status()
		return map[string]any{
			"initialized":            initialized,
			"unlocked":               unlocked,
			"idle_remaining_seconds": s.vault.IdleRemainingSeconds(),
			"version":                AppVersion,
			"author":                 AppAuthor,
			"repo":                   AppRepo,
		}, nil

	case "/api/vault/heartbeat":
		var req struct {
			Active bool `json:"active"`
		}
		if err := decodePayload(payload, &req); err != nil {
			return nil, err
		}
		if req.Active {
			s.vault.Touch()
		}
		_, unlocked := s.vault.Status()
		return map[string]any{
			"unlocked":               unlocked,
			"idle_remaining_seconds": s.vault.IdleRemainingSeconds(),
		}, nil

	case "/api/vault/init":
		var req struct {
			Passphrase string `json:"passphrase"`
		}
		if err := decodePayload(payload, &req); err != nil {
			return nil, err
		}
		if err := s.vault.Init(req.Passphrase); err != nil {
			return nil, err
		}
		return s.vault.Snapshot()

	case "/api/vault/unlock":
		var req struct {
			Passphrase string `json:"passphrase"`
		}
		if err := decodePayload(payload, &req); err != nil {
			return nil, err
		}
		if err := s.vault.Unlock(req.Passphrase); err != nil {
			s.vault.Lock()
			return nil, err
		}
		return s.vault.Snapshot()

	case "/api/vault/lock":
		s.vault.Lock()
		return map[string]any{"locked": true}, nil

	case "/api/vault/snapshot":
		return s.vault.Snapshot()

	case "/api/vault/backup":
		return s.vault.Backup()

	case "/api/entries/create":
		var in vault.EntryInput
		if err := decodePayload(payload, &in); err != nil {
			return nil, err
		}
		entry, err := s.vault.CreateEntry(in)
		if err != nil {
			return nil, err
		}
		snap, err := s.vault.Snapshot()
		if err != nil {
			return nil, err
		}
		return map[string]any{"entry": entry, "snapshot": snap}, nil

	case "/api/entries/update":
		var in vault.EntryInput
		if err := decodePayload(payload, &in); err != nil {
			return nil, err
		}
		if in.ID == "" {
			return nil, vault.ValidationError("缺少密码条目 ID")
		}
		entry, err := s.vault.UpdateEntry(in)
		if err != nil {
			return nil, err
		}
		snap, err := s.vault.Snapshot()
		if err != nil {
			return nil, err
		}
		return map[string]any{"entry": entry, "snapshot": snap}, nil

	case "/api/entries/delete":
		var req struct {
			ID string `json:"id"`
		}
		if err := decodePayload(payload, &req); err != nil {
			return nil, err
		}
		if err := s.vault.DeleteEntry(req.ID); err != nil {
			return nil, err
		}
		return s.vault.Snapshot()

	case "/api/entries/reveal":
		var req revealRequest
		if err := decodePayload(payload, &req); err != nil {
			return nil, err
		}
		value, err := s.vault.Reveal(req.ID, req.Field)
		if err != nil {
			return nil, err
		}
		return map[string]any{"value": value}, nil

	case "/api/entries/hide":
		var req revealRequest
		if err := decodePayload(payload, &req); err != nil {
			return nil, err
		}
		if err := s.vault.Hide(req.ID, req.Field); err != nil {
			return nil, err
		}
		return map[string]any{"hidden": true}, nil

	case "/api/categories/add":
		var req struct {
			Name string `json:"name"`
		}
		if err := decodePayload(payload, &req); err != nil {
			return nil, err
		}
		return s.vault.AddCategory(req.Name)

	case "/api/categories/delete":
		var req struct {
			Name string `json:"name"`
		}
		if err := decodePayload(payload, &req); err != nil {
			return nil, err
		}
		return s.vault.DeleteCategory(req.Name)

	case "/api/categories/reorder":
		var req struct {
			Order []string `json:"order"`
		}
		if err := decodePayload(payload, &req); err != nil {
			return nil, err
		}
		return s.vault.ReorderCategories(req.Order)

	case "/api/categories/color":
		var req struct {
			Name  string `json:"name"`
			Color string `json:"color"`
		}
		if err := decodePayload(payload, &req); err != nil {
			return nil, err
		}
		return s.vault.SetCategoryColor(req.Name, req.Color)

	case "/api/settings/update":
		var in vault.Settings
		if err := decodePayload(payload, &in); err != nil {
			return nil, err
		}
		return s.vault.UpdateSettings(in)

	case "/api/meta":
		return map[string]any{
			"name":       AppName,
			"version":    AppVersion,
			"author":     AppAuthor,
			"repository": AppRepo,
			"donations": []map[string]string{
				{"method": "alipay", "label": "支付宝", "image": "assets/donate-alipay.svg"},
				{"method": "wechat", "label": "微信", "image": "assets/donate-wechat.svg"},
			},
		}, nil

	default:
		return nil, vault.NewError(vault.CodeNotFound, "接口不存在")
	}
}

// decodePayload 解析加密请求中的 JSON 载荷。
func decodePayload(payload []byte, v any) error {
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	if err := json.Unmarshal(payload, v); err != nil {
		return vault.ValidationError("请求参数格式错误")
	}
	return nil
}
