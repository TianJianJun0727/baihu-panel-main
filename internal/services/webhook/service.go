package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/logger"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/utils"
	core "github.com/engigu/baihu-panel/internal/webhook"
	"github.com/gofrs/flock"
	"gorm.io/gorm"
	gormlog "gorm.io/gorm/logger"
)

// Service is single-process by design. txMu serializes its admission/claim transactions;
// database unique indexes remain the final guard against duplicate idempotency keys.
type Runner interface {
	SubmitWebhook(string, *core.Execution) error
	ValidateCron(string) error
	ValidateWebhookEnvs(*models.Task) error
	RemoveCronTask(string)
	AddCronTask(*models.Task) error
}

type Service struct {
	lease                        *flock.Flock
	db                           *gorm.DB
	runner                       Runner
	baseURL, prefix, contextRoot string
	leasePath                    string
	txMu                         sync.Mutex
	ready                        atomic.Bool
	paused                       atomic.Bool
	stopOnce                     sync.Once
	stop                         chan struct{}
	wake                         chan struct{}
	done                         chan struct{}
}

func New(db *gorm.DB, runner Runner, base, prefix, root string) (*Service, error) {
	if db.Dialector.Name() != "sqlite" {
		return nil, errors.New("Webhook V1 only supports single-instance SQLite")
	}
	if _, e := core.BuildURL(base, prefix, "validation", "validation"); e != nil {
		return nil, e
	}
	var syncMode int
	if e := db.Raw("PRAGMA synchronous").Scan(&syncMode).Error; e != nil || syncMode != 2 {
		return nil, errors.New("Webhook requires SQLite synchronous=FULL")
	}
	var journal string
	if e := db.Raw("PRAGMA journal_mode").Scan(&journal).Error; e != nil || journal != "wal" {
		return nil, errors.New("Webhook requires SQLite WAL mode")
	}
	var databases []struct {
		Name string
		File string
	}
	if e := db.Raw("PRAGMA database_list").Scan(&databases).Error; e != nil {
		return nil, e
	}
	dbFile := ""
	for _, item := range databases {
		if item.Name == "main" {
			dbFile = item.File
		}
	}
	if dbFile == "" {
		return nil, errors.New("Webhook requires file-backed SQLite")
	}
	resolved, e := filepath.EvalSymlinks(dbFile)
	if e != nil {
		return nil, e
	}
	return &Service{leasePath: resolved + ".webhook.lock", db: db.Session(&gorm.Session{Logger: db.Logger.LogMode(gormlog.Silent)}), runner: runner, baseURL: base, prefix: prefix, contextRoot: root, stop: make(chan struct{}), wake: make(chan struct{}, 1), done: make(chan struct{})}, nil
}
func (s *Service) Start() error {
	if err := os.MkdirAll(filepath.Dir(s.contextRoot), 0700); err != nil {
		return err
	}
	s.lease = flock.New(s.leasePath)
	locked, err := s.lease.TryLock()
	if err != nil {
		return err
	}
	if !locked {
		return errors.New("another Webhook instance owns this data directory")
	}
	success := false
	defer func() {
		if !success {
			_ = s.lease.Unlock()
		}
	}()
	var control models.WebhookControl
	err = s.db.Where("id = ?", "state").First(&control).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if control.Paused {
		if os.Getenv("BH_WEBHOOK_RESUME_AFTER_RESTORE") != "true" {
			return errors.New("Webhook paused after restore; review data then explicitly set BH_WEBHOOK_RESUME_AFTER_RESTORE=true")
		}
	}

	s.txMu.Lock()
	err = s.db.Transaction(func(tx *gorm.DB) error {
		now := time.Now().UnixMilli()
		if e := tx.Model(&models.WebhookDelivery{}).Where("status = ?", core.Running).Updates(map[string]any{"status": core.Interrupted, "finished_at": now, "error_code": "process_interrupted", "error_summary": "进程中断；需核实业务副作用后手动重放"}).Error; e != nil {
			return e
		}
		if e := tx.Model(&models.WebhookAttempt{}).Where("status = ?", core.Running).Updates(map[string]any{"status": core.Interrupted, "finished_at": now, "error_code": "process_interrupted"}).Error; e != nil {
			return e
		}
		if e := tx.Model(&models.WebhookDelivery{}).Where("status = ?", core.Queued).Updates(map[string]any{"status": core.Pending, "dispatch_token": "", "next_attempt_at": 0}).Error; e != nil {
			return e
		}
		if control.Paused {
			return tx.Model(&control).Update("paused", false).Error
		}
		return nil
	})
	s.txMu.Unlock()
	if err != nil {
		return err
	}
	// Only remove our own run directories, after recovery and with exclusive ownership.
	if entries, e := os.ReadDir(s.contextRoot); e == nil {
		for _, x := range entries {
			if x.IsDir() && len(x.Name()) > 4 && x.Name()[:4] == "run-" {
				_ = os.RemoveAll(filepath.Join(s.contextRoot, x.Name()))
			}
		}
	}
	success = true
	s.paused.Store(false)
	s.ready.Store(true)
	go s.loop()
	return nil
}
func (s *Service) Ready() bool { return s != nil && s.ready.Load() }
func (s *Service) Stop()       { s.stopOnce.Do(func() { s.ready.Store(false); close(s.stop); <-s.done }) }
func (s *Service) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *Service) taskOK(tx *gorm.DB, id string) error {
	var t models.Task
	if e := tx.Where("id = ?", id).First(&t).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return core.ErrNotFound
		}
		return e
	}
	if t.TriggerType != core.TriggerType || t.Type != constant.TaskTypeNormal || !utils.DerefBool(t.Enabled, true) || (t.AgentID != nil && *t.AgentID != "") || t.RetryCount != 0 {
		return core.ErrNotFound
	}
	return nil
}
func (s *Service) Resolve(ctx context.Context, endpoint, token string) (models.WebhookTrigger, error) {
	var t models.WebhookTrigger
	if !s.Ready() {
		return t, core.ErrUnavailable
	}
	e := s.db.WithContext(ctx).Where("endpoint_id = ?", endpoint).First(&t).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return t, core.ErrNotFound
	}
	if e != nil {
		return t, core.ErrUnavailable
	}
	if !t.Enabled || !core.VerifyToken(token, t.TokenHash) {
		return t, core.ErrNotFound
	}
	return t, nil
}
func SettingsOf(t models.WebhookTrigger) core.Settings {
	v := core.Settings{Enabled: t.Enabled, Version: t.CredentialVersion, MaxBodyBytes: t.MaxBodyBytes, IdempotencyMode: t.IdempotencyMode}
	_ = json.Unmarshal([]byte(t.HeadersJSON), &v.HeaderAllowlist)
	_ = json.Unmarshal([]byte(t.QueryJSON), &v.QueryAllowlist)
	return v
}
func (s *Service) URL(t models.WebhookTrigger, token string) (string, error) {
	return core.BuildURL(s.baseURL, s.prefix, t.EndpointID, token)
}
func (s *Service) Accept(ctx context.Context, t models.WebhookTrigger, in core.Input, replay, actor string) (models.WebhookDelivery, bool, error) {
	var result models.WebhookDelivery
	duplicate := false
	if !s.Ready() {
		return result, false, core.ErrUnavailable
	}
	id, err := core.RandomID(16)
	if err != nil {
		return result, false, err
	}
	hs, _ := json.Marshal(in.Headers)
	qs, _ := json.Marshal(in.Query)
	var kh *string
	if in.IdempotencyKey != "" {
		v := core.Hash(in.IdempotencyKey)
		kh = &v
	}
	fingerprint := in.Fingerprint()
	s.txMu.Lock()
	defer s.txMu.Unlock()
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if !s.Ready() {
			return core.ErrUnavailable
		}
		var mode int
		if e := tx.Raw("PRAGMA synchronous").Scan(&mode).Error; e != nil || mode != 2 {
			return core.ErrUnavailable
		}
		var live models.WebhookTrigger
		if e := tx.Where("id = ?", t.ID).First(&live).Error; e != nil {
			return e
		}
		if !live.Enabled || live.CredentialVersion != t.CredentialVersion {
			return core.ErrNotFound
		}
		if e := s.taskOK(tx, t.TaskID); e != nil {
			return e
		}
		if kh != nil {
			e := tx.Where("trigger_id = ? AND idempotency_hash = ?", t.ID, *kh).First(&result).Error
			if e == nil {
				if result.RequestFingerprint != fingerprint {
					return core.ErrConflict
				}
				duplicate = true
				return nil
			}
			if !errors.Is(e, gorm.ErrRecordNotFound) {
				return e
			}
		}
		var global, perTask, bytes, total, totalBytes int64
		active := []string{core.Pending, core.Queued, core.Running}
		if e := tx.Model(&models.WebhookDelivery{}).Where("status IN ?", active).Count(&global).Error; e != nil {
			return e
		}
		if e := tx.Model(&models.WebhookDelivery{}).Where("task_id = ? AND status IN ?", t.TaskID, active).Count(&perTask).Error; e != nil {
			return e
		}
		if e := tx.Model(&models.WebhookDelivery{}).Where("status IN ?", active).Select("COALESCE(SUM(body_bytes),0)").Scan(&bytes).Error; e != nil {
			return e
		}
		if e := tx.Model(&models.WebhookDelivery{}).Count(&total).Error; e != nil {
			return e
		}
		if e := tx.Model(&models.WebhookDelivery{}).Where("payload_available = ?", true).Select("COALESCE(SUM(body_bytes),0)").Scan(&totalBytes).Error; e != nil {
			return e
		}
		if global >= 200 || perTask >= 50 || bytes+int64(len(in.Body)) > 32<<20 || total >= 10000 || totalBytes+int64(len(in.Body)) > 128<<20 {
			return core.ErrCapacity
		}
		result = models.WebhookDelivery{ID: id, TriggerID: t.ID, TaskID: t.TaskID, CredentialVersion: t.CredentialVersion, ReplayOf: replay, ReplayActor: actor, IdempotencyHash: kh, RequestFingerprint: fingerprint, Method: in.Method, ContentType: in.ContentType, BodyRaw: in.Body, BodyBytes: int64(len(in.Body)), BodySHA256: core.Hash(in.Body), HeadersJSON: string(hs), QueryJSON: string(qs), Status: core.Pending, ReceivedAt: time.Now().UnixMilli(), PayloadAvailable: true}
		return tx.Select("*").Create(&result).Error
	})
	if err == nil && !duplicate {
		s.signal()
	}
	return result, duplicate, err
}
func (s *Service) claim() (models.WebhookDelivery, error) {
	var d models.WebhookDelivery
	s.txMu.Lock()
	defer s.txMu.Unlock()
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var pending []models.WebhookDelivery
		if e := tx.Where("status = ? AND next_attempt_at <= ?", core.Pending, time.Now().UnixMilli()).Order("received_at ASC").Limit(200).Find(&pending).Error; e != nil {
			return e
		}
		for _, candidate := range pending {
			if e := s.taskOK(tx, candidate.TaskID); e != nil {
				if errors.Is(e, core.ErrNotFound) {
					if e = tx.Model(&candidate).Updates(map[string]any{"status": core.Cancelled, "finished_at": time.Now().UnixMilli(), "error_code": "task_unavailable"}).Error; e != nil {
						return e
					}
					continue
				}
				return e
			}
			var t models.WebhookTrigger
			if e := tx.Where("id = ?", candidate.TriggerID).First(&t).Error; e != nil {
				return e
			}
			if !t.Enabled {
				if e := tx.Model(&candidate).Updates(map[string]any{"status": core.Cancelled, "finished_at": time.Now().UnixMilli(), "error_code": "trigger_disabled"}).Error; e != nil {
					return e
				}
				continue
			}
			var active int64
			if e := tx.Model(&models.WebhookDelivery{}).Where("task_id = ? AND status IN ?", candidate.TaskID, []string{core.Queued, core.Running}).Count(&active).Error; e != nil {
				return e
			}
			if active > 0 {
				continue
			}
			token, e := core.RandomID(16)
			if e != nil {
				return e
			}
			r := tx.Model(&models.WebhookDelivery{}).Where("id = ? AND status = ?", candidate.ID, core.Pending).Updates(map[string]any{"status": core.Queued, "dispatch_token": token})
			if r.Error != nil {
				return r.Error
			}
			if r.RowsAffected != 1 {
				continue
			}
			d = candidate
			d.Status = core.Queued
			d.DispatchToken = token
			return nil
		}
		return nil // Commit any cancellations even when no request is dispatchable.
	})
	if err == nil && d.ID == "" {
		err = gorm.ErrRecordNotFound
	}
	return d, err
}
func (s *Service) loop() {
	defer close(s.done)
	tick := time.NewTicker(250 * time.Millisecond)
	defer tick.Stop()
	cleanup := time.NewTicker(time.Minute)
	defer cleanup.Stop()
	for {
		select {
		case <-s.stop:
			return
		case <-cleanup.C:
			if !s.Ready() {
				continue
			}
			if e := s.cleanup(); e != nil {
				logger.Errorf("[Webhook] retention failed: %v", e)
			}
		case <-tick.C:
		case <-s.wake:
		}
		if !s.Ready() {
			continue
		}
		for i := 0; i < 8; i++ {
			d, e := s.claim()
			if errors.Is(e, gorm.ErrRecordNotFound) {
				break
			}
			if e != nil {
				logger.Errorf("[Webhook] dispatch claim failed: %v", e)
				break
			}
			x := &core.Execution{DeliveryID: d.ID, DispatchToken: d.DispatchToken}
			if e = s.runner.SubmitWebhook(d.TaskID, x); e != nil {
				var f *core.Fault
				if errors.Is(e, core.ErrNotFound) || (errors.As(e, &f) && f.Status == 400) {
					status := core.Failed
					if errors.Is(e, core.ErrNotFound) {
						status = core.Cancelled
					}
					if e = s.Finish(x, status, "invalid_task_configuration"); e != nil {
						logger.Errorf("[Webhook] configuration failure: %v", e)
					}
					continue
				}
				if e = s.Defer(x); e != nil {
					logger.Errorf("[Webhook] failed to return dispatch: %v", e)
				}
				break
			}
		}
	}
}
func (s *Service) Prepare(x *core.Execution, logID string, envs []string, command string) ([]string, error) {
	if !s.Ready() {
		return nil, core.ErrUnavailable
	}
	if e := core.ReservedEnv(envs); e != nil {
		return nil, e
	}
	var d models.WebhookDelivery
	if e := s.db.Where("id = ? AND status = ? AND dispatch_token = ?", x.DeliveryID, core.Queued, x.DispatchToken).First(&d).Error; e != nil {
		return nil, core.ErrStale
	}
	var h, q map[string][]string
	if e := json.Unmarshal([]byte(d.HeadersJSON), &h); e != nil {
		return nil, e
	}
	if e := json.Unmarshal([]byte(d.QueryJSON), &q); e != nil {
		return nil, e
	}
	dir, extra, e := core.WriteContext(s.contextRoot, core.Context{DeliveryID: d.ID, ReceivedAt: d.ReceivedAt, Method: d.Method, ContentType: d.ContentType, Headers: h, Query: q}, d.BodyRaw)
	if e != nil {
		return nil, e
	}
	s.txMu.Lock()
	e = s.db.Transaction(func(tx *gorm.DB) error {
		if !s.Ready() {
			return core.ErrUnavailable
		}
		if e := s.taskOK(tx, d.TaskID); e != nil {
			return e
		}
		var t models.WebhookTrigger
		if e := tx.Where("id = ?", d.TriggerID).First(&t).Error; e != nil {
			return e
		}
		if !t.Enabled {
			return core.ErrNotFound
		}
		now := time.Now().UnixMilli()
		r := tx.Model(&models.WebhookDelivery{}).Where("id = ? AND status = ? AND dispatch_token = ?", d.ID, core.Queued, x.DispatchToken).Updates(map[string]any{"status": core.Running, "started_at": now, "latest_log_id": logID, "command_sha256": core.Hash(command)})
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected != 1 {
			return core.ErrStale
		}
		return tx.Create(&models.WebhookAttempt{ID: d.ID, DeliveryID: d.ID, AttemptNo: 1, LogID: logID, Status: core.Running, StartedAt: now}).Error
	})
	s.txMu.Unlock()
	if e != nil {
		_ = os.RemoveAll(dir)
		return nil, e
	}
	x.ContextDir = dir
	return extra, nil
}
func (s *Service) Finish(x *core.Execution, status, code string) error {
	if x == nil {
		return nil
	}
	if x.ContextDir != "" {
		defer os.RemoveAll(x.ContextDir)
	}
	if s.paused.Load() {
		return core.ErrUnavailable
	}
	if !core.IsTerminal(status) {
		return errors.New("invalid terminal state")
	}
	s.txMu.Lock()
	defer s.txMu.Unlock()
	now := time.Now().UnixMilli()
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if s.paused.Load() {
			return core.ErrUnavailable
		}
		r := tx.Model(&models.WebhookDelivery{}).Where("id = ? AND dispatch_token = ? AND status IN ?", x.DeliveryID, x.DispatchToken, []string{core.Queued, core.Running}).Updates(map[string]any{"status": status, "finished_at": now, "error_code": code})
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected == 0 {
			return nil
		}
		return tx.Model(&models.WebhookAttempt{}).Where("delivery_id = ? AND status = ?", x.DeliveryID, core.Running).Updates(map[string]any{"status": status, "finished_at": now, "error_code": code}).Error
	})
	s.signal()
	return err
}
func (s *Service) Defer(x *core.Execution) error {
	if s.paused.Load() {
		return core.ErrUnavailable
	}
	s.txMu.Lock()
	defer s.txMu.Unlock()
	return s.db.Model(&models.WebhookDelivery{}).Where("id = ? AND dispatch_token = ? AND status = ?", x.DeliveryID, x.DispatchToken, core.Queued).Updates(map[string]any{"status": core.Pending, "dispatch_token": "", "next_attempt_at": time.Now().Add(time.Second).UnixMilli()}).Error
}

// Called only after old Scheduler.Stop has joined every old worker, under the submit barrier.
func (s *Service) ResetQueued() error {
	if s.paused.Load() {
		return core.ErrUnavailable
	}
	s.txMu.Lock()
	defer s.txMu.Unlock()
	return s.db.Model(&models.WebhookDelivery{}).Where("status = ?", core.Queued).Updates(map[string]any{"status": core.Pending, "dispatch_token": "", "next_attempt_at": 0}).Error
}
func (s *Service) cleanup() error {
	s.txMu.Lock()
	defer s.txMu.Unlock()
	now := time.Now()
	return s.db.Transaction(func(tx *gorm.DB) error {
		terminals := []string{core.Succeeded, core.Failed, core.TimedOut, core.Cancelled, core.Interrupted}
		if e := tx.Model(&models.WebhookDelivery{}).Where("status IN ? AND finished_at < ? AND payload_available = ?", terminals, now.Add(-24*time.Hour).UnixMilli(), true).Updates(map[string]any{"body_raw": "", "headers_json": "{}", "query_json": "{}", "payload_available": false}).Error; e != nil {
			return e
		}
		var ids []string
		if e := tx.Model(&models.WebhookDelivery{}).Where("status IN ? AND finished_at < ?", terminals, now.Add(-7*24*time.Hour).UnixMilli()).Limit(500).Pluck("id", &ids).Error; e != nil {
			return e
		}
		if len(ids) > 0 {
			if e := tx.Where("delivery_id IN ?", ids).Delete(&models.WebhookAttempt{}).Error; e != nil {
				return e
			}
			return tx.Where("id IN ?", ids).Delete(&models.WebhookDelivery{}).Error
		}
		return nil
	})
}

var _ core.Runtime = (*Service)(nil)

// CloseLease must only be called after the original executor has joined its workers.
func (s *Service) CloseLease() {
	if s.lease != nil {
		_ = s.lease.Unlock()
	}
}
func (s *Service) PauseAfterRestore(db *gorm.DB) {
	s.paused.Store(true)
	s.ready.Store(false)
	if e := db.AutoMigrate(&models.WebhookControl{}); e != nil {
		logger.Errorf("[Webhook] restore pause persistence failed: %v", e)
		return
	}
	if e := db.Save(&models.WebhookControl{ID: "state", Paused: true}).Error; e != nil {
		logger.Errorf("[Webhook] restore pause persistence failed: %v", e)
	}
}
