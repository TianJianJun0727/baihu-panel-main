package controllers

import (
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/utils"
	"github.com/gin-gonic/gin"
)

func (ac *AuthController) ListAccounts(c *gin.Context) {
	var rows []struct {
		ID         string `json:"id"`
		Username   string `json:"username"`
		Role       string `json:"role"`
		Disabled   bool   `json:"disabled"`
		OtpEnabled bool   `json:"otp_enabled"`
	}
	if database.DB.Model(&models.User{}).Select("id,username,role,disabled,otp_enabled").Order("created_at").Find(&rows).Error != nil {
		utils.ServerError(c, "读取账号失败")
		return
	}
	utils.Success(c, rows)
}

func (ac *AuthController) CreateAccount(c *gin.Context) { ac.saveAccount(c, "") }
func (ac *AuthController) UpdateAccount(c *gin.Context) { ac.saveAccount(c, c.Param("id")) }
func (ac *AuthController) saveAccount(c *gin.Context, id string) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Role     string `json:"role" binding:"required,oneof=admin operator viewer"`
		Disabled *bool  `json:"disabled"`
	}
	if c.ShouldBindJSON(&req) != nil || (id != "" && req.Disabled == nil) {
		utils.BadRequest(c, "请确认角色和账号状态")
		return
	}
	target, err := ac.userService.SaveAccount(c.GetString("userID"), id, req.Username, req.Role, req.Password, req.Disabled != nil && *req.Disabled)
	if err != nil {
		utils.BadRequest(c, err.Error())
		return
	}
	c.Set("auditTarget", target)
	utils.Success(c, gin.H{"id": target})
}

func (ac *AuthController) ListOperations(c *gin.Context) {
	p := utils.ParsePagination(c)
	q := database.DB.Model(&models.OperationLog{})
	if id := c.Query("user_id"); id != "" {
		q = q.Where("user_id = ?", id)
	}
	switch c.Query("result") {
	case "success":
		q = q.Where("status < ?", 400)
	case "failure":
		q = q.Where("status >= ?", 400)
	}
	var total int64
	var rows []models.OperationLog
	if q.Count(&total).Error != nil || q.Order("created_at desc, id desc").Limit(p.PageSize).Offset((p.Page-1)*p.PageSize).Find(&rows).Error != nil {
		utils.ServerError(c, "读取操作日志失败")
		return
	}
	utils.PaginatedResponse(c, rows, total, p)
}
