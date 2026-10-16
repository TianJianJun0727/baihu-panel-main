package webhook

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/services/tasks"
	core "github.com/engigu/baihu-panel/internal/webhook"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	glog "gorm.io/gorm/logger"
)

// These tests use a file-backed SQLite and the real GORM models, not an in-memory
// substitute. They require the upstream Go toolchain and dependencies.
type testRunner struct{ envError error }

func (*testRunner) SubmitWebhook(string, *core.Execution) error { return core.ErrUnavailable }
func (*testRunner) ValidateCron(v string) error {
	if v == "" {
		return errors.New("missing cron")
	}
	return nil
}
func (r *testRunner) ValidateWebhookEnvs(*models.Task) error { return r.envError }
func (*testRunner) RemoveCronTask(string)                    {}
func (*testRunner) AddCronTask(*models.Task) error           { return nil }

type fixture struct {
	s      *Service
	db     *gorm.DB
	runner *testRunner
	root   string
}

func setup(t *testing.T) fixture {
	t.Helper()
	root := t.TempDir()
	db, err := gorm.Open(sqlite.Open(filepath.Join(root, "test.db")+"?_busy_timeout=5000"), &gorm.Config{Logger: glog.Default.LogMode(glog.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	for _, sql := range []string{"PRAGMA journal_mode=WAL", "PRAGMA synchronous=FULL"} {
		if e := db.Exec(sql).Error; e != nil {
			t.Fatal(e)
		}
	}
	all := []any{&models.Task{}, &models.DataRelation{}, &models.DataStorage{}, &models.WebhookTrigger{}, &models.WebhookDelivery{}, &models.WebhookAttempt{}, &models.WebhookControl{}}
	for i := 0; i < 2; i++ {
		if e := db.AutoMigrate(all...); e != nil {
			t.Fatal(e)
		}
	}
	r := &testRunner{}
	s, err := New(db, r, "https://hooks.example.test", "/baihu", filepath.Join(root, "context"))
	if err != nil {
		t.Fatal(err)
	}
	// Most tests drive dispatch deterministically. Start/Stop are tested separately.
	s.ready.Store(true)
	return fixture{s, db, r, root}
}
func (f fixture) create(t *testing.T) (models.WebhookTrigger, string) {
	t.Helper()
	p := &tasks.TaskParam{Name: "事件同步", Command: "echo test", Type: constant.TaskTypeNormal, TriggerType: core.TriggerType, Enabled: true, Timeout: 1}
	task, v, e := f.s.SaveTask(context.Background(), "", p, nil)
	if e != nil {
		t.Fatal(e)
	}
	if task.Schedule != "" || task.NextRun != nil {
		t.Fatal("webhook registered a schedule")
	}
	var trigger models.WebhookTrigger
	if e := f.db.Where("task_id = ?", task.ID).First(&trigger).Error; e != nil {
		t.Fatal(e)
	}
	if v.URLOnce == "" {
		t.Fatal("missing one-time URL")
	}
	token := v.URLOnce[strings.LastIndex(v.URLOnce, "/")+1:]
	if trigger.TokenHash == token || !core.VerifyToken(token, trigger.TokenHash) {
		t.Fatal("invalid stored credential")
	}
	return trigger, token
}
func input(t *testing.T, body, key string) core.Input {
	t.Helper()
	r := httptest.NewRequest("POST", "https://example.test/", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	in, e := core.ReadInput(r, core.Settings{MaxBodyBytes: core.DefaultBodyLimit})
	if e != nil {
		t.Fatal(e)
	}
	return in
}
func record(t *testing.T, f fixture, id string) models.WebhookDelivery {
	t.Helper()
	var d models.WebhookDelivery
	if e := f.db.First(&d, "id = ?", id).Error; e != nil {
		t.Fatal(e)
	}
	return d
}
func accept(t *testing.T, f fixture, tr models.WebhookTrigger, in core.Input) models.WebhookDelivery {
	t.Helper()
	d, dup, e := f.s.Accept(context.Background(), tr, in, "", "")
	if e != nil || dup {
		t.Fatalf("accept: dup=%v err=%v", dup, e)
	}
	return d
}
func TestConcurrentIdempotency(t *testing.T) {
	f := setup(t)
	tr, _ := f.create(t)
	in := input(t, `{"orderId":"001"}`, "event-1")
	var wg sync.WaitGroup
	ids := make(chan string, 100)
	errs := make(chan error, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, _, e := f.s.Accept(context.Background(), tr, in, "", "")
			if e != nil {
				errs <- e
				return
			}
			ids <- d.ID
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	unique := map[string]bool{}
	for id := range ids {
		unique[id] = true
	}
	if len(unique) != 1 {
		t.Fatalf("deliveries=%d", len(unique))
	}
	var count int64
	f.db.Model(&models.WebhookDelivery{}).Count(&count)
	if count != 1 {
		t.Fatalf("rows=%d", count)
	}
}
func TestIdempotencyConflictAndNullableKey(t *testing.T) {
	f := setup(t)
	tr, _ := f.create(t)
	accept(t, f, tr, input(t, `1`, "same"))
	if _, _, e := f.s.Accept(context.Background(), tr, input(t, `2`, "same"), "", ""); !errors.Is(e, core.ErrConflict) {
		t.Fatalf("conflict=%v", e)
	}
	a := accept(t, f, tr, input(t, `1`, ""))
	b := accept(t, f, tr, input(t, `1`, ""))
	if a.ID == b.ID {
		t.Fatal("missing keys must not deduplicate")
	}
}
func TestQuotaUnderConcurrency(t *testing.T) {
	f := setup(t)
	tr, _ := f.create(t)
	in := input(t, `{}`, "")
	var wg sync.WaitGroup
	errs := make(chan error, 100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, e := f.s.Accept(context.Background(), tr, in, "", "")
			if e != nil && !errors.Is(e, core.ErrCapacity) {
				errs <- e
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
	var count int64
	f.db.Model(&models.WebhookDelivery{}).Count(&count)
	if count != 50 {
		t.Fatalf("expected task quota 50, got %d", count)
	}
}
func TestClaimCancellationCommits(t *testing.T) {
	f := setup(t)
	tr, _ := f.create(t)
	d := accept(t, f, tr, input(t, `{}`, ""))
	if e := f.db.Model(&models.Task{}).Where("id = ?", tr.TaskID).Update("enabled", false).Error; e != nil {
		t.Fatal(e)
	}
	_, e := f.s.claim()
	if !errors.Is(e, gorm.ErrRecordNotFound) {
		t.Fatal(e)
	}
	if got := record(t, f, d.ID).Status; got != core.Cancelled {
		t.Fatalf("cancellation rolled back: %s", got)
	}
}
func TestDispatchFenceAndPayload(t *testing.T) {
	f := setup(t)
	tr, _ := f.create(t)
	raw := `{"大整数":9007199254740993}`
	original := accept(t, f, tr, input(t, raw, ""))
	first, e := f.s.claim()
	if e != nil {
		t.Fatal(e)
	}
	old := &core.Execution{DeliveryID: first.ID, DispatchToken: first.DispatchToken}
	if e = f.s.ResetQueued(); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Prepare(old, "old-log", nil, "echo"); !errors.Is(e, core.ErrStale) {
		t.Fatalf("stale=%v", e)
	}
	second, e := f.s.claim()
	if e != nil {
		t.Fatal(e)
	}
	x := &core.Execution{DeliveryID: second.ID, DispatchToken: second.DispatchToken}
	env, e := f.s.Prepare(x, "log-1", nil, "echo")
	if e != nil {
		t.Fatal(e)
	}
	if len(env) != 4 || x.ContextDir == "" {
		t.Fatal("context not prepared")
	}
	b, e := os.ReadFile(filepath.Join(x.ContextDir, "body.bin"))
	if e != nil || string(b) != raw {
		t.Fatalf("payload=%s err=%v", b, e)
	}
	if got := record(t, f, original.ID); got.Status != core.Running || got.LatestLogID != "log-1" {
		t.Fatalf("state=%+v", got)
	}
	if e = f.s.Finish(old, core.Failed, "stale"); e != nil {
		t.Fatal(e)
	}
	if got := record(t, f, original.ID).Status; got != core.Running {
		t.Fatal("stale request changed current execution")
	}
	if e = f.s.Finish(x, core.Succeeded, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = os.Stat(x.ContextDir); !os.IsNotExist(e) {
		t.Fatalf("context not removed: %v", e)
	}
	if got := record(t, f, original.ID).Status; got != core.Succeeded {
		t.Fatal(got)
	}
}
func TestPerTaskSerialDispatch(t *testing.T) {
	f := setup(t)
	tr, _ := f.create(t)
	accept(t, f, tr, input(t, `1`, ""))
	accept(t, f, tr, input(t, `2`, ""))
	first, e := f.s.claim()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.claim(); !errors.Is(e, gorm.ErrRecordNotFound) {
		t.Fatalf("second request dispatched: %v", e)
	}
	if e = f.s.Finish(&core.Execution{DeliveryID: first.ID, DispatchToken: first.DispatchToken}, core.Failed, "test"); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.claim(); e != nil {
		t.Fatal(e)
	}
}
func TestRotationAndDuplicate(t *testing.T) {
	f := setup(t)
	tr, token := f.create(t)
	d := accept(t, f, tr, input(t, `{}`, "stable-event"))
	cfg := SettingsOf(tr)
	v, e := f.s.UpdateConfig(context.Background(), tr.TaskID, cfg, true)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Resolve(context.Background(), tr.EndpointID, token); !errors.Is(e, core.ErrNotFound) {
		t.Fatalf("old token: %v", e)
	}
	newToken := v.URLOnce[strings.LastIndex(v.URLOnce, "/")+1:]
	fresh, e := f.s.Resolve(context.Background(), tr.EndpointID, newToken)
	if e != nil {
		t.Fatal(e)
	}
	again, dup, e := f.s.Accept(context.Background(), fresh, input(t, `{}`, "stable-event"), "", "")
	if e != nil || !dup || again.ID != d.ID {
		t.Fatalf("rotation reset idempotency: %v", e)
	}
	if _, e = f.s.UpdateConfig(context.Background(), tr.TaskID, cfg, true); e == nil {
		t.Fatal("stale config version accepted")
	}
	normal, e := f.s.GetConfig(context.Background(), tr.TaskID)
	if e != nil || normal.URLOnce != "" {
		t.Fatalf("GET revealed credential: %v", e)
	}
}
func TestAggregateRollback(t *testing.T) {
	f := setup(t)
	table := models.WebhookTrigger{}.TableName()
	if e := f.db.Exec(fmt.Sprintf(`CREATE TRIGGER reject_wh BEFORE INSERT ON "%s" BEGIN SELECT RAISE(ABORT,'test rejection'); END;`, table)).Error; e != nil {
		t.Fatal(e)
	}
	_, _, e := f.s.SaveTask(context.Background(), "", &tasks.TaskParam{Name: "rollback", Command: "echo", Type: constant.TaskTypeNormal, TriggerType: core.TriggerType, Enabled: true, Tags: "new-tag"}, nil)
	if e == nil {
		t.Fatal("expected SQL error")
	}
	for _, m := range []any{&models.Task{}, &models.DataRelation{}, &models.DataStorage{}, &models.WebhookTrigger{}} {
		var n int64
		if e := f.db.Model(m).Count(&n).Error; e != nil || n != 0 {
			t.Fatalf("partial aggregate %T count=%d err=%v", m, n, e)
		}
	}
}
func TestDisabledConfigurationCancelsQueue(t *testing.T) {
	f := setup(t)
	tr, _ := f.create(t)
	d := accept(t, f, tr, input(t, `{}`, ""))
	if _, e := f.s.claim(); e != nil {
		t.Fatal(e)
	}
	cfg := SettingsOf(tr)
	cfg.Enabled = false
	if _, e := f.s.UpdateConfig(context.Background(), tr.TaskID, cfg, false); e != nil {
		t.Fatal(e)
	}
	if got := record(t, f, d.ID).Status; got != core.Cancelled {
		t.Fatal(got)
	}
}
func TestRequireDurabilityBeforeAccept(t *testing.T) {
	f := setup(t)
	tr, _ := f.create(t)
	if e := f.db.Exec("PRAGMA synchronous=NORMAL").Error; e != nil {
		t.Fatal(e)
	}
	if _, _, e := f.s.Accept(context.Background(), tr, input(t, `{}`, ""), "", ""); !errors.Is(e, core.ErrUnavailable) {
		t.Fatalf("accepted without FULL: %v", e)
	}
}
func TestGracefulCloseCanFinishButRestoreCannot(t *testing.T) {
	f := setup(t)
	tr, _ := f.create(t)
	d := accept(t, f, tr, input(t, `{}`, ""))
	q, e := f.s.claim()
	if e != nil {
		t.Fatal(e)
	}
	x := &core.Execution{DeliveryID: q.ID, DispatchToken: q.DispatchToken}
	if _, e = f.s.Prepare(x, "log-1", nil, "echo"); e != nil {
		t.Fatal(e)
	}
	f.s.ready.Store(false)
	if e = f.s.Finish(x, core.Succeeded, ""); e != nil {
		t.Fatal(e)
	}
	if record(t, f, d.ID).Status != core.Succeeded {
		t.Fatal("normal shutdown lost final result")
	}
	f.s.PauseAfterRestore(f.db)
	if e = f.s.Finish(x, core.Failed, "late"); !errors.Is(e, core.ErrUnavailable) {
		t.Fatal(e)
	}
}
func TestRestorePauseSurvivesRestart(t *testing.T) {
	f := setup(t)
	f.s.PauseAfterRestore(f.db)
	var control models.WebhookControl
	if err := f.db.First(&control, "id = ?", "state").Error; err != nil {
		t.Fatalf("restore pause was not persisted: %v", err)
	}
	if !control.Paused {
		t.Fatal("restore pause was cleared")
	}
	fresh, err := New(f.db, f.runner, f.s.baseURL, f.s.prefix, f.s.contextRoot)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("BH_WEBHOOK_RESUME_AFTER_RESTORE", "false")
	if err = fresh.Start(); err == nil {
		fresh.Stop()
		fresh.CloseLease()
		t.Fatal("restart resumed without operator acknowledgement")
	}
	t.Setenv("BH_WEBHOOK_RESUME_AFTER_RESTORE", "true")
	if err = fresh.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { fresh.Stop(); fresh.CloseLease() }()
	if err = f.db.First(&control, "id = ?", "state").Error; err != nil || control.Paused {
		t.Fatalf("explicit resume did not clear pause: paused=%v err=%v", control.Paused, err)
	}
}

func TestFailedRecoveryKeepsRestorePause(t *testing.T) {
	f := setup(t)
	tr, _ := f.create(t)
	accept(t, f, tr, input(t, `{}`, ""))
	q, err := f.s.claim()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.s.Prepare(&core.Execution{DeliveryID: q.ID, DispatchToken: q.DispatchToken}, "log-1", nil, "echo"); err != nil {
		t.Fatal(err)
	}
	if err = f.db.Create(&models.WebhookControl{ID: "state", Paused: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err = f.db.Exec(fmt.Sprintf(`CREATE TRIGGER reject_recovery BEFORE UPDATE ON "%s" BEGIN SELECT RAISE(ABORT,'test recovery rejection'); END;`, (models.WebhookDelivery{}).TableName())).Error; err != nil {
		t.Fatal(err)
	}
	fresh, err := New(f.db, f.runner, f.s.baseURL, f.s.prefix, f.s.contextRoot)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("BH_WEBHOOK_RESUME_AFTER_RESTORE", "true")
	if err = fresh.Start(); err == nil {
		fresh.Stop()
		fresh.CloseLease()
		t.Fatal("recovery SQL failure was ignored")
	}
	var control models.WebhookControl
	if err = f.db.First(&control, "id = ?", "state").Error; err != nil || !control.Paused {
		t.Fatalf("failed recovery cleared restore pause: paused=%v err=%v", control.Paused, err)
	}
}

func TestRestartDoesNotReplayRunning(t *testing.T) {
	f := setup(t)
	tr, _ := f.create(t)
	d := accept(t, f, tr, input(t, `{}`, ""))
	q, e := f.s.claim()
	if e != nil {
		t.Fatal(e)
	}
	x := &core.Execution{DeliveryID: q.ID, DispatchToken: q.DispatchToken}
	if _, e = f.s.Prepare(x, "log-1", nil, "echo"); e != nil {
		t.Fatal(e)
	}
	fresh, e := New(f.db, f.runner, f.s.baseURL, f.s.prefix, f.s.contextRoot)
	if e != nil {
		t.Fatal(e)
	}
	if e = fresh.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { fresh.Stop(); fresh.CloseLease() }()
	if got := record(t, f, d.ID).Status; got != core.Interrupted {
		t.Fatal(got)
	}
	if _, e = os.Stat(x.ContextDir); !os.IsNotExist(e) {
		t.Fatal("orphan context survived recovery")
	}
	second, e := New(f.db, f.runner, f.s.baseURL, f.s.prefix, f.s.contextRoot)
	if e != nil {
		t.Fatal(e)
	}
	if e = second.Start(); e == nil {
		second.Stop()
		second.CloseLease()
		t.Fatal("second process acquired the lease")
	}
}
func TestReplayAndRetention(t *testing.T) {
	f := setup(t)
	tr, _ := f.create(t)
	d := accept(t, f, tr, input(t, `{"x":1}`, "event"))
	q, e := f.s.claim()
	if e != nil {
		t.Fatal(e)
	}
	if e = f.s.Finish(&core.Execution{DeliveryID: q.ID, DispatchToken: q.DispatchToken}, core.Failed, "test"); e != nil {
		t.Fatal(e)
	}
	replay, e := f.s.Replay(context.Background(), d.ID, "admin-test")
	if e != nil || replay.ID == d.ID || replay.ReplayOf != d.ID || replay.ReplayActor != "admin-test" {
		t.Fatalf("replay=%+v err=%v", replay, e)
	}
	f.db.Model(&models.WebhookDelivery{}).Where("id = ?", d.ID).Update("finished_at", time.Now().Add(-25*time.Hour).UnixMilli())
	if e = f.s.cleanup(); e != nil {
		t.Fatal(e)
	}
	if got := record(t, f, d.ID); got.PayloadAvailable || got.BodyRaw != "" {
		t.Fatal("expired payload retained")
	}
	if _, e = f.s.Replay(context.Background(), d.ID, "admin-test"); e == nil {
		t.Fatal("expired payload replayed")
	}
}
