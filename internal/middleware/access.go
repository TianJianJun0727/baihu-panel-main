package middleware

import (
	"strings"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/logger"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/utils"
	"github.com/gin-gonic/gin"
)

// 按 Gin 匹配的路由模板授权，未知权限默认拒绝。
func SharedAccess(base string) gin.HandlerFunc {
	return func(c *gin.Context) {
		role := c.GetString("role")
		path := strings.TrimPrefix(c.FullPath(), base)
		if role == constant.AdminRole || ((role == constant.OperatorRole || role == constant.ViewerRole) && sharedAllowed(c, role, path)) {
			c.Next()
			return
		}
		utils.Forbidden(c, "当前账号无权执行此操作")
		c.Abort()
	}
}

func sharedAllowed(c *gin.Context, role, path string) bool {
	switch c.Request.Method + " " + path {
	case "GET /tasks", "GET /logs", "GET /logs/:id", "GET /logs/sse", "POST /settings/password":
		return true
	}
	if role != constant.OperatorRole {
		return false
	}
	switch strings.SplitN(strings.TrimPrefix(path, "/"), "/", 2)[0] {
	case "tasks", "files", "scripts", "execute", "env", "tags":
		return true
	}
	switch c.Request.Method + " " + path {
	case "GET /settings/paths", "GET /mise/ls":
		return true
	case "GET /settings/:section", "PUT /settings/:section":
		return c.Param("section") == "task_qviews" || c.Param("section") == "ui"
	case "GET /settings/:section/:key":
		return c.Param("section") == "ui" && c.Param("key") == "file_sort_method"
	}
	return false
}

func AuditOperations(base string) gin.HandlerFunc {
	return func(c *gin.Context) {
		path := strings.TrimPrefix(c.FullPath(), base)
		if c.Request.Method == "GET" && path != "/terminal/ws" && path != "/settings/backup/download" && path != "/auth/sso/bind" {
			c.Next()
			return
		}
		entry := models.OperationLog{ID: utils.GenerateID(), UserID: c.GetString("userID"), Username: c.GetString("username"), Method: c.Request.Method, Route: path, Target: c.Param("id"), CreatedAt: models.Now()}
		if entry.Target == "" {
			entry.Target = c.Param("logID")
		}
		c.Next()
		if target := c.GetString("auditTarget"); target != "" {
			entry.Target = target
		}
		entry.Status = c.Writer.Status()
		if err := database.DB.Create(&entry).Error; err != nil {
			logger.Errorf("写入操作日志失败: %v", err)
		}
	}
}
