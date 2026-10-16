package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/services/tasks"
	"github.com/engigu/baihu-panel/internal/utils"
	core "github.com/engigu/baihu-panel/internal/webhook"
	"gorm.io/gorm"
)

type ConfigView struct {
	core.Settings
	EndpointID string `json:"endpoint_id"`
	URL        string `json:"url"`
	URLOnce    string `json:"url_once,omitempty"`
}

func (s *Service) view(t models.WebhookTrigger, token string) (ConfigView, error) {
	masked, e := s.URL(t, "[redacted]")
	if e != nil {
		return ConfigView{}, e
	}
	v := ConfigView{Settings: SettingsOf(t), EndpointID: t.EndpointID, URL: masked}
	if token != "" {
		v.URLOnce, e = s.URL(t, token)
	}
	return v, e
}
func (s *Service) GetConfig(ctx context.Context, taskID string) (ConfigView, error) {
	var t models.WebhookTrigger
	e := s.db.WithContext(ctx).Where("task_id = ?", taskID).First(&t).Error
	if e != nil {
		return ConfigView{}, e
	}
	return s.view(t, "")
}

// SaveTask is the aggregate writer for local ordinary tasks involving Webhook.
// Every SQL write, including tags and environment relations, uses the same transaction.
func (s *Service) SaveTask(ctx context.Context, id string, p *tasks.TaskParam, settings *core.Settings) (*models.Task, *ConfigView, error) {
	if !s.Ready() {
		return nil, nil, core.ErrUnavailable
	}
	if p.Type == "" {
		p.Type = constant.TaskTypeNormal
	}
	if p.TriggerType == "" {
		p.TriggerType = constant.TriggerTypeCron
	}
	if !core.ValidTrigger(p.TriggerType) || p.Type != constant.TaskTypeNormal || (p.AgentID != nil && *p.AgentID != "") {
		return nil, nil, core.NewFault(400, "invalid_task", "Webhook 仅适用于本地普通任务")
	}
	if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Command) == "" {
		return nil, nil, core.NewFault(400, "invalid_task", "任务名称和命令不能为空")
	}
	if p.TriggerType == core.TriggerType {
		if p.RetryCount != 0 || p.RandomRange != 0 {
			return nil, nil, core.NewFault(400, "retry_disabled", "Webhook V1 不支持自动重试或随机调度")
		}
		p.Schedule = ""
		if p.Timeout == 0 {
			p.Timeout = 30
		}
		if p.Timeout < 1 || p.Timeout > 1440 {
			return nil, nil, core.NewFault(400, "invalid_timeout", "Webhook 超时范围为 1–1440 分钟")
		}
		if e := s.runner.ValidateWebhookEnvs(&models.Task{ID: id, Command: models.BigText(p.Command), Type: p.Type, Envs: models.BigText(p.Envs), Languages: p.Languages, UnifiedConfig: models.BigText(p.UnifiedConfig)}); e != nil {
			return nil, nil, e
		}
	} else if p.TriggerType == constant.TriggerTypeCron {
		if e := s.runner.ValidateCron(p.Schedule); e != nil {
			return nil, nil, core.NewFault(400, "invalid_cron", "Cron 表达式无效")
		}
	} else {
		p.Schedule = ""
	}
	if settings != nil {
		if e := settings.Validate(); e != nil {
			return nil, nil, e
		}
	}
	task := &models.Task{}
	s.txMu.Lock()
	defer s.txMu.Unlock()
	var view *ConfigView
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		oldType := ""
		if id != "" {
			if e := tx.Where("id = ?", id).First(task).Error; e != nil {
				return e
			}
			if task.Type != constant.TaskTypeNormal {
				return core.NewFault(400, "invalid_task", "只能修改普通任务")
			}
			oldType = task.TriggerType
		} else {
			task.ID = utils.GenerateID()
			task.CreatedAt = models.Now()
		}
		task.Name = p.Name
		task.Remark = p.Remark
		task.Command = models.BigText(p.Command)
		task.PreCommand = models.BigText(p.PreCommand)
		task.PostCommand = models.BigText(p.PostCommand)
		task.Type = p.Type
		task.TriggerType = p.TriggerType
		task.Schedule = p.Schedule
		task.Timeout = p.Timeout
		task.WorkDir = constant.NormalizeScriptPath(p.WorkDir)
		task.CleanConfig = p.CleanConfig
		task.Languages = p.Languages
		task.AgentID = nil
		task.Enabled = utils.BoolPtr(p.Enabled)
		task.RetryCount = p.RetryCount
		task.RetryInterval = p.RetryInterval
		task.RandomRange = p.RandomRange
		task.PinType = p.PinType
		if task.PinType == "" {
			task.PinType = constant.PinTypeNone
		}
		task.UnifiedConfig = models.BigText(p.UnifiedConfig)
		task.UpdatedAt = models.Now()
		task.NextRun = nil
		if e := tx.Select("*").Save(task).Error; e != nil {
			return e
		}
		if e := saveRelationsTx(tx, task.ID, constant.RelationTypeTaskEnv, p.Envs, false); e != nil {
			return e
		}
		if e := saveRelationsTx(tx, task.ID, constant.RelationTypeTaskTag, p.Tags, true); e != nil {
			return e
		}
		if p.TriggerType != core.TriggerType {
			if e := tx.Model(&models.WebhookTrigger{}).Where("task_id = ?", task.ID).Updates(map[string]any{"enabled": false, "token_hash": "", "credential_version": gorm.Expr("credential_version + 1"), "updated_at": time.Now().UnixMilli()}).Error; e != nil {
				return e
			}
			return cancelPendingTx(tx, task.ID, "trigger_changed")
		}
		var t models.WebhookTrigger
		found := tx.Where("task_id = ?", task.ID).First(&t).Error
		if found != nil && !errors.Is(found, gorm.ErrRecordNotFound) {
			return found
		}
		newCredential := found != nil || oldType != core.TriggerType || t.TokenHash == ""
		if !newCredential && settings != nil && settings.Version != t.CredentialVersion {
			return core.NewFault(409, "version_conflict", "配置已修改，请刷新")
		}
		cfg := core.Settings{Enabled: true, MaxBodyBytes: core.DefaultBodyLimit, IdempotencyMode: "optional"}
		if found == nil {
			cfg = SettingsOf(t)
		}
		if settings != nil {
			cfg = *settings
		}
		if e := cfg.Validate(); e != nil {
			return e
		}
		token := ""
		if found != nil {
			var e error
			t.ID, e = core.RandomID(16)
			if e != nil {
				return e
			}
			t.EndpointID, e = core.RandomID(12)
			if e != nil {
				return e
			}
			t.TaskID = task.ID
			t.CreatedAt = time.Now().UnixMilli()
		}
		if newCredential {
			var e error
			token, t.TokenHash, e = core.NewToken()
			if e != nil {
				return e
			}
		}
		t.CredentialVersion++
		t.Enabled = cfg.Enabled
		t.MaxBodyBytes = cfg.MaxBodyBytes
		t.IdempotencyMode = cfg.IdempotencyMode
		hs, _ := json.Marshal(cfg.HeaderAllowlist)
		qs, _ := json.Marshal(cfg.QueryAllowlist)
		t.HeadersJSON = string(hs)
		t.QueryJSON = string(qs)
		t.UpdatedAt = time.Now().UnixMilli()
		if e := tx.Select("*").Save(&t).Error; e != nil {
			return e
		}
		if !t.Enabled || !p.Enabled {
			if e := cancelPendingTx(tx, task.ID, "disabled"); e != nil {
				return e
			}
		}
		v, e := s.view(t, token)
		view = &v
		return e
	})
	if e != nil {
		return nil, nil, e
	}
	task.Tags = p.Tags
	task.Envs = models.BigText(p.Envs)
	s.runner.RemoveCronTask(task.ID)
	if task.TriggerType == constant.TriggerTypeCron && p.Enabled {
		if e = s.runner.AddCronTask(task); e != nil {
			return task, view, e
		}
	}
	s.signal()
	return task, view, nil
}
func saveRelationsTx(tx *gorm.DB, id, kind, csv string, tags bool) error {
	if e := tx.Where("data_id = ? AND type = ?", id, kind).Delete(&models.DataRelation{}).Error; e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, item := range strings.Split(csv, ",") {
		item = strings.TrimSpace(item)
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		ref := item
		if tags {
			var st models.DataStorage
			e := tx.Where("type = ? AND name = ?", kind, item).First(&st).Error
			if errors.Is(e, gorm.ErrRecordNotFound) {
				st = models.DataStorage{ID: utils.GenerateID(), Type: kind, Name: item, CreatedAt: models.Now(), UpdatedAt: models.Now()}
				if e = tx.Create(&st).Error; e != nil {
					return e
				}
			} else if e != nil {
				return e
			}
			ref = st.ID
		}
		r := models.DataRelation{ID: utils.GenerateID(), DataID: id, RelateID: ref, Type: kind, CreatedAt: models.Now(), UpdatedAt: models.Now()}
		if e := tx.Create(&r).Error; e != nil {
			return e
		}
	}
	return nil
}
func cancelPendingTx(tx *gorm.DB, taskID, code string) error {
	return tx.Model(&models.WebhookDelivery{}).Where("task_id = ? AND status IN ?", taskID, []string{core.Pending, core.Queued}).Updates(map[string]any{"status": core.Cancelled, "finished_at": time.Now().UnixMilli(), "error_code": code}).Error
}
func (s *Service) UpdateConfig(ctx context.Context, taskID string, cfg core.Settings, rotate bool) (ConfigView, error) {
	if !s.Ready() {
		return ConfigView{}, core.ErrUnavailable
	}
	if e := cfg.Validate(); e != nil {
		return ConfigView{}, e
	}
	s.txMu.Lock()
	defer s.txMu.Unlock()
	var t models.WebhookTrigger
	token := ""
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Where("task_id = ?", taskID).First(&t).Error; e != nil {
			return e
		}
		if cfg.Version != t.CredentialVersion {
			return core.NewFault(409, "version_conflict", "配置已修改，请刷新")
		}
		if rotate {
			var e error
			token, t.TokenHash, e = core.NewToken()
			if e != nil {
				return e
			}
		} else {
			t.Enabled = cfg.Enabled
			t.MaxBodyBytes = cfg.MaxBodyBytes
			t.IdempotencyMode = cfg.IdempotencyMode
			h, _ := json.Marshal(cfg.HeaderAllowlist)
			q, _ := json.Marshal(cfg.QueryAllowlist)
			t.HeadersJSON = string(h)
			t.QueryJSON = string(q)
		}
		t.CredentialVersion++
		t.UpdatedAt = time.Now().UnixMilli()
		if e := tx.Select("*").Save(&t).Error; e != nil {
			return e
		}
		if !t.Enabled {
			return cancelPendingTx(tx, t.TaskID, "trigger_disabled")
		}
		return nil
	})
	if e != nil {
		return ConfigView{}, e
	}
	return s.view(t, token)
}
func (s *Service) List(ctx context.Context, taskID string, offset int) ([]models.WebhookDelivery, error) {
	out := []models.WebhookDelivery{}
	e := s.db.WithContext(ctx).Omit("body_raw", "headers_json", "query_json", "idempotency_hash", "request_fingerprint", "dispatch_token").Where("task_id = ?", taskID).Order("received_at DESC").Limit(50).Offset(offset).Find(&out).Error
	return out, e
}
func (s *Service) Delivery(ctx context.Context, id string) (models.WebhookDelivery, error) {
	var d models.WebhookDelivery
	e := s.db.WithContext(ctx).Where("id = ?", id).First(&d).Error
	return d, e
}
func (s *Service) Replay(ctx context.Context, id, actor string) (models.WebhookDelivery, error) {
	d, e := s.Delivery(ctx, id)
	if e != nil {
		return d, e
	}
	if !d.PayloadAvailable {
		return d, core.NewFault(410, "payload_expired", "原始请求已过期，无法重放")
	}
	if !core.IsTerminal(d.Status) {
		return d, core.NewFault(409, "delivery_active", "请求尚未结束")
	}
	var t models.WebhookTrigger
	if e = s.db.WithContext(ctx).Where("id = ?", d.TriggerID).First(&t).Error; e != nil {
		return d, e
	}
	var h, q map[string][]string
	if e = json.Unmarshal([]byte(d.HeadersJSON), &h); e != nil {
		return d, e
	}
	if e = json.Unmarshal([]byte(d.QueryJSON), &q); e != nil {
		return d, e
	}
	result, _, e := s.Accept(ctx, t, core.Input{Method: d.Method, ContentType: d.ContentType, Body: d.BodyRaw, Headers: h, Query: q}, id, actor)
	return result, e
}
