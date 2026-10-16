package controllers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/models/vo"
	"github.com/engigu/baihu-panel/internal/services/tasks"
	wh "github.com/engigu/baihu-panel/internal/services/webhook"
	"github.com/engigu/baihu-panel/internal/utils"
	core "github.com/engigu/baihu-panel/internal/webhook"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type WebhookController struct {
	Service *wh.Service
	readers chan struct{}
	rateMu  sync.Mutex
	tokens  float64
	last    time.Time
}

func NewWebhookController(s *wh.Service) *WebhookController {
	return &WebhookController{Service: s, readers: make(chan struct{}, 16), tokens: 100, last: time.Now()}
}
func (h *WebhookController) allow() bool {
	h.rateMu.Lock()
	defer h.rateMu.Unlock()
	now := time.Now()
	h.tokens += now.Sub(h.last).Seconds() * 50
	if h.tokens > 100 {
		h.tokens = 100
	}
	h.last = now
	if h.tokens < 1 {
		return false
	}
	h.tokens--
	return true
}
func webhookError(c *gin.Context, e error) {
	status, code, msg := 503, "unavailable", "Webhook 服务暂不可用"
	var fault *core.Fault
	if errors.As(e, &fault) {
		status, code, msg = fault.Status, fault.Code, fault.Message
	} else if errors.Is(e, gorm.ErrRecordNotFound) {
		status, code, msg = 404, "not_found", "记录不存在"
	}
	if status == 429 || status == 503 {
		c.Header("Retry-After", "2")
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(status, gin.H{"code": status, "msg": msg, "error": code})
}
func (h *WebhookController) Trigger(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if c.Request.Method != http.MethodPost {
		c.Header("Allow", "POST")
		webhookError(c, core.NewFault(405, "method_not_allowed", "只支持 POST"))
		return
	}
	if h == nil || h.Service == nil || !h.Service.Ready() {
		webhookError(c, core.ErrUnavailable)
		return
	}
	if !h.allow() {
		webhookError(c, core.ErrCapacity)
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 10*time.Second)
	defer cancel()
	trigger, e := h.Service.Resolve(ctx, c.Param("endpoint"), c.Param("token"))
	if e != nil {
		webhookError(c, e)
		return
	}
	select {
	case h.readers <- struct{}{}:
		defer func() { <-h.readers }()
	default:
		webhookError(c, core.ErrCapacity)
		return
	}
	input, e := core.ReadInput(c.Request, wh.SettingsOf(trigger))
	if e != nil {
		webhookError(c, e)
		return
	}
	d, dup, e := h.Service.Accept(ctx, trigger, input, "", "")
	if e != nil {
		webhookError(c, e)
		return
	}
	status := http.StatusAccepted
	if dup {
		status = http.StatusOK
	}
	var logID any
	if d.LatestLogID != "" {
		logID = d.LatestLogID
	}
	c.JSON(status, gin.H{"accepted": true, "duplicate": dup, "delivery_id": d.ID, "status": d.Status, "log_id": logID})
}
func (h *WebhookController) admin(c *gin.Context) bool {
	c.Header("Cache-Control", "no-store")
	if c.GetString("role") != constant.AdminRole {
		webhookError(c, core.NewFault(403, "forbidden", "需要管理员权限"))
		return false
	}
	if h == nil || h.Service == nil || !h.Service.Ready() {
		webhookError(c, core.ErrUnavailable)
		return false
	}
	return true
}
func (h *WebhookController) GetConfig(c *gin.Context) {
	if !h.admin(c) {
		return
	}
	v, e := h.Service.GetConfig(c.Request.Context(), c.Param("id"))
	if e != nil {
		webhookError(c, e)
		return
	}
	utils.Success(c, v)
}
func (h *WebhookController) UpdateConfig(c *gin.Context) { h.updateConfig(c, false) }
func (h *WebhookController) Rotate(c *gin.Context)       { h.updateConfig(c, true) }
func (h *WebhookController) updateConfig(c *gin.Context, rotate bool) {
	if !h.admin(c) {
		return
	}
	var cfg core.Settings
	if e := c.ShouldBindJSON(&cfg); e != nil {
		webhookError(c, core.NewFault(400, "invalid_json", "配置 JSON 无效"))
		return
	}
	v, e := h.Service.UpdateConfig(c.Request.Context(), c.Param("id"), cfg, rotate)
	if e != nil {
		webhookError(c, e)
		return
	}
	utils.Success(c, v)
}
func (h *WebhookController) List(c *gin.Context) {
	if !h.admin(c) {
		return
	}
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if offset < 0 || offset > 10000 {
		webhookError(c, core.NewFault(400, "invalid_offset", "分页参数无效"))
		return
	}
	v, e := h.Service.List(c.Request.Context(), c.Param("id"), offset)
	if e != nil {
		webhookError(c, e)
		return
	}
	utils.Success(c, v)
}
func (h *WebhookController) GetDelivery(c *gin.Context) {
	if !h.admin(c) {
		return
	}
	v, e := h.Service.Delivery(c.Request.Context(), c.Param("delivery"))
	if e != nil {
		webhookError(c, e)
		return
	}
	// Raw body is intentionally opt-in and must be rendered as text by the UI.
	if c.Query("include_body") == "true" {
		utils.Success(c, gin.H{"delivery": v, "body": v.BodyRaw})
		return
	}
	utils.Success(c, v)
}
func (h *WebhookController) Replay(c *gin.Context) {
	if !h.admin(c) {
		return
	}
	v, e := h.Service.Replay(c.Request.Context(), c.Param("delivery"), c.GetString("userID"))
	if e != nil {
		webhookError(c, e)
		return
	}
	utils.Success(c, v)
}

func (tc *TaskController) SetNativeWebhook(h *WebhookController) { tc.nativeWebhook = h }
func (tc *TaskController) handleWebhookCreate(c *gin.Context, r *vo.TaskCreateReq) bool {
	if !core.ValidTrigger(r.TriggerType) {
		webhookError(c, core.NewFault(400, "invalid_trigger", "触发类型无效"))
		return true
	}
	if r.TriggerType != core.TriggerType {
		return false
	}
	if tc.nativeWebhook == nil || !tc.nativeWebhook.admin(c) {
		if tc.nativeWebhook == nil {
			webhookError(c, core.ErrUnavailable)
		}
		return true
	}
	if !strings.HasSuffix(c.FullPath(), "/api/v1/tasks") {
		webhookError(c, core.NewFault(400, "unsupported_entry", "请使用任务管理页面创建 Webhook"))
		return true
	}
	p := &tasks.TaskParam{Name: r.Name, Remark: r.Remark, Command: r.Command, PreCommand: r.PreCommand, PostCommand: r.PostCommand, Tags: r.Tags, Type: r.Type, UnifiedConfig: r.UnifiedConfig, Schedule: r.Schedule, Timeout: r.Timeout, WorkDir: r.WorkDir, CleanConfig: r.CleanConfig, Envs: r.Envs, Languages: r.Languages, AgentID: r.AgentID, TriggerType: r.TriggerType, RetryCount: r.RetryCount, RetryInterval: r.RetryInterval, RandomRange: r.RandomRange, PinType: r.PinType, Enabled: true}
	t, v, e := tc.nativeWebhook.Service.SaveTask(c.Request.Context(), "", p, r.Webhook)
	if e != nil {
		webhookError(c, e)
		return true
	}
	c.Header("Cache-Control", "no-store")
	utils.Success(c, struct {
		*vo.TaskVO
		Webhook *wh.ConfigView `json:"webhook,omitempty"`
	}{vo.ToTaskVO(t), v})
	return true
}
func (tc *TaskController) handleWebhookUpdate(c *gin.Context, r *vo.TaskUpdateReq) bool {
	if !core.ValidTrigger(r.TriggerType) {
		webhookError(c, core.NewFault(400, "invalid_trigger", "触发类型无效"))
		return true
	}
	existing := tc.taskService.GetTaskByID(c.Param("id"))
	if r.TriggerType != core.TriggerType && (existing == nil || existing.TriggerType != core.TriggerType) {
		return false
	}
	if tc.nativeWebhook == nil || !tc.nativeWebhook.admin(c) {
		if tc.nativeWebhook == nil {
			webhookError(c, core.ErrUnavailable)
		}
		return true
	}
	if !strings.HasSuffix(c.FullPath(), "/api/v1/tasks/:id") {
		webhookError(c, core.NewFault(400, "unsupported_entry", "请使用任务管理页面编辑 Webhook"))
		return true
	}
	if r.TriggerType == "" && existing != nil {
		r.TriggerType = existing.TriggerType
	}
	p := &tasks.TaskParam{Name: r.Name, Remark: r.Remark, Command: r.Command, PreCommand: r.PreCommand, PostCommand: r.PostCommand, Tags: r.Tags, Type: r.Type, UnifiedConfig: r.UnifiedConfig, Schedule: r.Schedule, Timeout: r.Timeout, WorkDir: r.WorkDir, CleanConfig: r.CleanConfig, Envs: r.Envs, Languages: r.Languages, AgentID: r.AgentID, TriggerType: r.TriggerType, RetryCount: r.RetryCount, RetryInterval: r.RetryInterval, RandomRange: r.RandomRange, PinType: r.PinType, Enabled: r.Enabled}
	t, v, e := tc.nativeWebhook.Service.SaveTask(c.Request.Context(), c.Param("id"), p, r.Webhook)
	if e != nil {
		webhookError(c, e)
		return true
	}
	c.Header("Cache-Control", "no-store")
	utils.Success(c, struct {
		*vo.TaskVO
		Webhook *wh.ConfigView `json:"webhook,omitempty"`
	}{vo.ToTaskVO(t), v})
	return true
}
