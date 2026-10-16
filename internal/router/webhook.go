package router

import (
	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/controllers"
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/eventbus"
	"github.com/engigu/baihu-panel/internal/logger"
	"github.com/engigu/baihu-panel/internal/services"
	wh "github.com/engigu/baihu-panel/internal/services/webhook"
	"github.com/gin-gonic/gin"
	"os"
	"path/filepath"
)

var nativeWebhookService *wh.Service

func registerNativeWebhook(task *controllers.TaskController) *controllers.WebhookController {
	disabled := controllers.NewWebhookController(nil)
	if os.Getenv("BH_WEBHOOK_ENABLED") != "true" {
		task.SetNativeWebhook(disabled)
		return disabled
	}
	s, e := wh.New(database.DB, executorService, os.Getenv("BH_WEBHOOK_BASE_URL"), services.GetConfig().Server.URLPrefix, filepath.Join(constant.DataDir, "webhook-contexts"))
	if e != nil {
		logger.Errorf("[Webhook] disabled: %v", e)
		task.SetNativeWebhook(disabled)
		return disabled
	}
	executorService.SetWebhookRuntime(s)
	if e = s.Start(); e != nil {
		logger.Errorf("[Webhook] recovery failed; disabled: %v", e)
		executorService.SetWebhookRuntime(nil)
		task.SetNativeWebhook(disabled)
		return disabled
	}
	eventbus.DefaultBus.Subscribe(constant.EventBackupRestored, func(_ eventbus.Event) { s.PauseAfterRestore(database.DB) })
	nativeWebhookService = s
	h := controllers.NewWebhookController(s)
	task.SetNativeWebhook(h)
	return h
}
func registerWebhookAdmin(g *gin.RouterGroup, c *Controllers) {
	h := c.Webhook
	g.GET("/tasks/:id/webhook", h.GetConfig)
	g.PUT("/tasks/:id/webhook", h.UpdateConfig)
	g.POST("/tasks/:id/webhook/rotate", h.Rotate)
	g.GET("/tasks/:id/webhook/deliveries", h.List)
	g.GET("/webhook-deliveries/:delivery", h.GetDelivery)
	g.POST("/webhook-deliveries/:delivery/replay", h.Replay)
}
func registerWebhookIngress(root *gin.RouterGroup, c *Controllers) {
	root.Any("/hooks/:endpoint/:token", c.Webhook.Trigger)
}
