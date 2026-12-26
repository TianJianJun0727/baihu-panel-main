package controllers

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/executor"
	"github.com/engigu/baihu-panel/internal/logger"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/utils"
	"github.com/gin-gonic/gin"
)

func localWebhook(kind string, agent *string) bool {
	return (kind == "" || kind == constant.TaskTypeNormal) && (agent == nil || *agent == "")
}

func webhookDigest(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func (tc *TaskController) RotateWebhookSecret(c *gin.Context) {
	secret := rand.Text()
	res := database.DB.Model(&models.Task{}).Where("id = ? AND trigger_type = ? AND type = ? AND (agent_id IS NULL OR agent_id = '')", c.Param("id"), constant.TriggerTypeWebhook, constant.TaskTypeNormal).Update("webhook_hash", webhookDigest(secret))
	if res.Error != nil {
		utils.Error(c, 500, "密钥保存失败")
		return
	}
	if res.RowsAffected != 1 {
		utils.BadRequest(c, "请先保存本机 Webhook 任务")
		return
	}
	tc.webhooks.cancelPending(c.Param("id"))
	c.Header("Cache-Control", "no-store")
	utils.Success(c, gin.H{"secret": secret})
}

func webhookToken(h http.Header) string {
	for _, key := range []string{"X-Gitlab-Token", "X-Webhook-Token"} {
		if token := h.Get(key); token != "" {
			return token
		}
	}
	scheme, token, _ := strings.Cut(h.Get("Authorization"), " ")
	if strings.EqualFold(scheme, "Bearer") {
		return token
	}
	return ""
}

type webhookRequest struct {
	Method  string              `json:"method"`
	Path    string              `json:"path"`
	Query   string              `json:"query"`
	Headers map[string][]string `json:"headers"`
	Body    string              `json:"body"`
}

func (tc *TaskController) TriggerWebhook(c *gin.Context) {
	token := webhookToken(c.Request.Header)
	if token == "" {
		utils.Unauthorized(c, "缺少任务密钥")
		return
	}
	hash := webhookDigest(token)
	var task models.Task
	if database.DB.Where("id = ? AND trigger_type = ?", c.Param("id"), constant.TriggerTypeWebhook).Take(&task).Error != nil ||
		subtle.ConstantTimeCompare([]byte(task.WebhookHash), []byte(hash)) != 1 {
		utils.Unauthorized(c, "无效的任务密钥")
		return
	}
	if !task.AcceptsWebhook(hash) {
		utils.Forbidden(c, "任务已禁用或不支持 Webhook")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			utils.Error(c, 413, "请求体超过 1 MiB")
		} else {
			utils.BadRequest(c, "无法读取请求体")
		}
		return
	}
	if !utf8.Valid(raw) {
		utils.Error(c, 415, "请求体必须是 UTF-8")
		return
	}
	headers := map[string][]string{}
	for k, v := range c.Request.Header {
		key := strings.ToLower(k)
		switch key {
		case "authorization", "proxy-authorization", "cookie", "set-cookie", "x-api-key", "private-token", "x-auth-token", "x-gitlab-token", "x-webhook-token":
			continue
		}
		headers[key] = v
	}
	payload := webhookRequest{c.Request.Method, c.Request.URL.Path, c.Request.URL.RawQuery, headers, string(raw)}
	id := utils.GenerateID()
	due := time.Now().Add(time.Duration(task.WebhookDelay) * time.Second)
	if !tc.webhooks.submit(task.ID, due, func() {
		if err := tc.runWebhook(task.ID, hash, id, payload); err != nil {
			logger.Errorf("Webhook #%s 任务 %s: %v", id, task.ID, err)
		}
	}) {
		utils.Error(c, 429, "Webhook 队列已满")
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"task_id": task.ID, "execution_id": id, "status": "accepted", "scheduled_at": due.UTC()})
}

func (tc *TaskController) runWebhook(taskID, hash, id string, payload webhookRequest) error {
	task := tc.taskService.GetTaskByID(taskID)
	if !task.AcceptsWebhook(hash) {
		return errors.New("任务已失效，取消执行")
	}
	file, err := os.CreateTemp("", "baihu-webhook-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(payload)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	req := tc.executorService.CreateExecutionRequest(task, executor.TaskTypeWebhook, []string{"WEBHOOK_REQUEST_ID=" + id, "WEBHOOK_REQUEST_FILE=" + file.Name()})
	req.WebhookHash = hash
	logger.Infof("Webhook #%s 任务 %s 进入调度队列", id, taskID)
	return tc.executorService.GetScheduler().EnqueueAndWait(req)
}

// 每个任务按受理顺序串行，延迟从各自收到请求时计算，不占用调度器 worker。
type webhookQueue struct {
	mu    sync.Mutex
	total int
	lanes map[string]*webhookLane
}
type webhookLane struct {
	count  int
	tail   chan struct{}
	cancel chan struct{}
}

func (q *webhookQueue) cancelPending(key string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if lane := q.lanes[key]; lane != nil {
		close(lane.cancel)
		lane.cancel = make(chan struct{})
	}
}

func (q *webhookQueue) submit(key string, due time.Time, run func()) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.total >= 64 {
		return false
	}
	if q.lanes == nil {
		q.lanes = make(map[string]*webhookLane)
	}
	lane := q.lanes[key]
	if lane == nil {
		lane = &webhookLane{cancel: make(chan struct{})}
		q.lanes[key] = lane
	}
	if lane.count >= 16 {
		return false
	}
	q.total++
	lane.count++
	previous, done, cancel := lane.tail, make(chan struct{}), lane.cancel
	lane.tail = done
	go func() {
		defer func() {
			q.mu.Lock()
			defer q.mu.Unlock()
			q.total--
			lane.count--
			if lane.count == 0 {
				delete(q.lanes, key)
			}
			close(done)
		}()
		if previous != nil {
			<-previous
		}
		select {
		case <-cancel:
			return
		case <-time.After(time.Until(due)):
			run()
		}
	}()
	return true
}
