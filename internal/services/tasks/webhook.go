package tasks

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/executor"
	"github.com/engigu/baihu-panel/internal/logger"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/utils"
	core "github.com/engigu/baihu-panel/internal/webhook"
)

func (es *ExecutorService) SetWebhookRuntime(runtime executor.WebhookRuntime) {
	es.webhookMu.Lock()
	defer es.webhookMu.Unlock()
	es.webhookRuntime = runtime
}
func eligibleWebhook(t *models.Task) bool {
	return t != nil && t.Type == constant.TaskTypeNormal && t.TriggerType == core.TriggerType && utils.DerefBool(t.Enabled, true) && (t.AgentID == nil || *t.AgentID == "") && t.RetryCount == 0
}

// SubmitWebhook serializes with Stop/Reload. Controllers never cache a Scheduler pointer.
func (es *ExecutorService) SubmitWebhook(taskID string, x *executor.WebhookExecution) error {
	es.webhookMu.RLock()
	defer es.webhookMu.RUnlock()
	if es.webhookRuntime == nil || es.webhookStopped {
		return core.ErrUnavailable
	}
	task := es.taskService.GetTaskByID(taskID)
	if !eligibleWebhook(task) {
		return core.ErrNotFound
	}
	req := es.CreateExecutionRequest(task, executor.TaskTypeWebhook, nil)
	if e := core.ReservedEnv(req.Envs); e != nil {
		return core.NewFault(400, "reserved_environment", e.Error())
	}
	req.Metadata.Webhook = x
	return es.scheduler.Enqueue(req)
}
func (es *ExecutorService) prepareWebhook(req *executor.ExecutionRequest) error {
	if req.Metadata.Webhook == nil {
		return nil
	}
	if es.webhookRuntime == nil {
		return core.ErrUnavailable
	}
	extra, e := es.webhookRuntime.Prepare(req.Metadata.Webhook, req.LogID, req.Envs, req.Command)
	if e != nil {
		return e
	}
	req.Envs = append(req.Envs, extra...)
	return nil
}
func (es *ExecutorService) deferWebhook(req *executor.ExecutionRequest) {
	if req.Metadata.Webhook != nil && es.webhookRuntime != nil {
		if e := es.webhookRuntime.Defer(req.Metadata.Webhook); e != nil {
			logger.Errorf("[Webhook] requeue failed: %v", e)
		}
	}
}
func (es *ExecutorService) completeWebhook(req *executor.ExecutionRequest, r *executor.ExecutionResult) {
	if req.Metadata.Webhook == nil || es.webhookRuntime == nil {
		return
	}
	code := ""
	if !r.Success {
		code = "execution_" + r.Status
	}
	if e := es.webhookRuntime.Finish(req.Metadata.Webhook, core.ResultStatus(r.Status), code); e != nil {
		logger.Errorf("[Webhook] final state write failed (delivery=%s): %v", req.Metadata.Webhook.DeliveryID, e)
	}
}
func (es *ExecutorService) failWebhook(req *executor.ExecutionRequest, err error) {
	if req.Metadata.Webhook == nil || es.webhookRuntime == nil {
		return
	}
	if errors.Is(err, core.ErrStale) {
		return
	}
	status := core.Failed
	if errors.Is(err, core.ErrNotFound) {
		status = core.Cancelled
	}
	if e := es.webhookRuntime.Finish(req.Metadata.Webhook, status, "execution_failed"); e != nil {
		logger.Errorf("[Webhook] failure state write failed (delivery=%s): %v", req.Metadata.Webhook.DeliveryID, e)
	}
}
func (es *ExecutorService) executeWebhookLocal(ctx context.Context, req *executor.ExecutionRequest, task *models.Task, stdout, stderr io.Writer) (*executor.Result, error) {
	if !eligibleWebhook(task) {
		return nil, core.ErrNotFound
	}
	if req.Metadata.Webhook == nil || req.Metadata.Webhook.ContextDir == "" {
		return nil, fmt.Errorf("missing prepared webhook context")
	}
	// Keep the admitted command/environment snapshot. Do not switch to a newly selected Agent.
	return executor.ExecuteWithHooks(ctx, executor.Request{
		Command: req.Command, PreCommand: req.PreCommand, PostCommand: req.PostCommand,
		WorkDir: req.WorkDir, Envs: req.Envs, Timeout: req.Timeout, Languages: req.Languages, UseMise: req.UseMise,
	}, stdout, stderr, &LocalTaskHooks{es: es, logID: req.LogID})
}

// Called before starting the aggregate SQL transaction; do not query the global DB inside it.
func (es *ExecutorService) ValidateWebhookEnvs(task *models.Task) error {
	req := es.CreateExecutionRequest(task, executor.TaskTypeWebhook, nil)
	if req == nil {
		return core.ErrNotFound
	}
	if e := core.ReservedEnv(req.Envs); e != nil {
		return core.NewFault(400, "reserved_environment", e.Error())
	}
	return nil
}

func webhookUnavailable() error { return core.ErrNotFound }
