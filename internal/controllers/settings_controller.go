package controllers

import (
	"path/filepath"
	"strconv"

	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/engigu/baihu-panel/internal/constant"
	"github.com/engigu/baihu-panel/internal/database"
	"github.com/engigu/baihu-panel/internal/eventbus"
	"github.com/engigu/baihu-panel/internal/memopt"
	"github.com/engigu/baihu-panel/internal/models"
	"github.com/engigu/baihu-panel/internal/models/vo"
	"github.com/engigu/baihu-panel/internal/oidc"
	"github.com/engigu/baihu-panel/internal/services"
	"github.com/engigu/baihu-panel/internal/services/tasks"
	"github.com/engigu/baihu-panel/internal/utils"

	"github.com/gin-gonic/gin"
)

type SettingsController struct {
	userService     *services.UserService
	settingsService *services.SettingsService
	loginLogService *services.LoginLogService
	backupService   *services.BackupService
	executorService *tasks.ExecutorService
}

func NewSettingsController(userService *services.UserService, loginLogService *services.LoginLogService, executorService *tasks.ExecutorService) *SettingsController {
	return &SettingsController{
		userService:     userService,
		settingsService: services.NewSettingsService(),
		loginLogService: loginLogService,
		backupService:   services.NewBackupService(),
		executorService: executorService,
	}
}

// ChangePassword 修改密码及账号信息
func (sc *SettingsController) ChangePassword(c *gin.Context) {
	var req struct {
		OldUsername string `json:"old_username"`
		Username    string `json:"username"`
		OldPassword string `json:"old_password" binding:"required"`
		NewPassword string `json:"new_password"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "参数错误")
		return
	}

	userID := c.GetString("userID")
	var user *models.User
	res := database.DB.Where("id = ?", userID).Limit(1).Find(&user)
	if res.Error != nil || res.RowsAffected == 0 {
		utils.NotFound(c, "用户不存在")
		return
	}

	if user.Password == "" {
		utils.BadRequest(c, "当前账号没有本地密码，请先联系管理员在「账号管理」中重置密码。")
		return
	}
	// 统一校验原账密
	if req.OldUsername != "" && req.OldUsername != user.Username {
		utils.BadRequest(c, "原账号不正确")
		return
	}

	if !sc.userService.AuthenticateUser(user.Username, req.OldPassword) {
		utils.BadRequest(c, "原密码错误")
		return
	}

	var updated bool
	var logoutRequired bool

	// 1. 处理用户名修改
	if req.Username != "" && req.Username != user.Username {
		if err := sc.userService.UpdateAccount(user.ID, req.Username); err != nil {
			utils.BadRequest(c, err.Error())
			return
		}
		updated = true
		logoutRequired = true
	}

	// 2. 处理密码修改
	if req.NewPassword != "" {
		if len(req.NewPassword) < 6 {
			utils.BadRequest(c, "新密码至少6位")
			return
		}
		if err := sc.userService.UpdatePassword(user.ID, req.NewPassword); err != nil {
			utils.ServerError(c, "修改密码失败")
			return
		}
		updated = true
		logoutRequired = true
	}

	if !updated {
		utils.SuccessMsg(c, "未检测到变更内容")
		return
	}

	eventbus.DefaultBus.Publish(eventbus.Event{
		Type: constant.EventPasswordChanged,
		Payload: map[string]interface{}{
			"username": user.Username,
		},
	})

	msg := "保存成功"
	if logoutRequired {
		msg += "，请重新登录"
	}
	utils.SuccessMsg(c, msg)
}

// CleanLogs 清理日志 - 已移除，改为任务级别的日志清理配置

// GetSiteSettings 获取站点设置
func (sc *SettingsController) GetSiteSettings(c *gin.Context) {
	settings := sc.settingsService.GetSection(constant.SectionSite)

	// 纠正数据库中的空值，防止因配置冲突被意外置空
	if settings[constant.KeyTitle] == "" {
		settings[constant.KeyTitle] = "白虎面板"
		sc.settingsService.Set(constant.SectionSite, constant.KeyTitle, "白虎面板")
	}
	if settings[constant.KeySubtitle] == "" {
		settings[constant.KeySubtitle] = "极致轻量、高性能的自动化任务调度平台"
		sc.settingsService.Set(constant.SectionSite, constant.KeySubtitle, "极致轻量、高性能的自动化任务调度平台")
	}
	if settings[constant.KeyIcon] == "" {
		settings[constant.KeyIcon] = constant.DefaultIcon
		sc.settingsService.Set(constant.SectionSite, constant.KeyIcon, constant.DefaultIcon)
	}

	// 2. 统一用默认配置字典兜底补齐所有空值（自动覆盖分页、Cookie以及内存回收等全部站点默认配置）
	for k, v := range constant.DefaultSettings[constant.SectionSite] {
		if settings[k] == "" {
			settings[k] = v
		}
	}

	// 解析 JSON 格式的 OpenAPI Token
	if tokenJson, ok := settings[constant.KeyOpenapiToken]; ok && tokenJson != "" {
		var tokenConfig vo.TokenConfig
		if err := json.Unmarshal([]byte(tokenJson), &tokenConfig); err == nil {
			settings["openapi_token"] = tokenConfig.Token
			settings["openapi_token_expire"] = tokenConfig.ExpireAt
			if tokenConfig.Enabled {
				settings["openapi_enabled"] = "true"
			} else {
				settings["openapi_enabled"] = "false"
			}
		}
	}

	// 获取日志清理配置
	settings["system_notice_days"] = sc.settingsService.Get(constant.SectionSystem, constant.KeySystemNoticeDays)
	settings["system_notice_max_count"] = sc.settingsService.Get(constant.SectionSystem, constant.KeySystemNoticeMaxCount)
	settings["push_log_days"] = sc.settingsService.Get(constant.SectionSystem, constant.KeyPushLogDays)
	settings["push_log_max_count"] = sc.settingsService.Get(constant.SectionSystem, constant.KeyPushLogMaxCount)
	settings["login_log_days"] = sc.settingsService.Get(constant.SectionSystem, constant.KeyLoginLogDays)
	settings["login_log_max_count"] = sc.settingsService.Get(constant.SectionSystem, constant.KeyLoginLogMaxCount)
	settings["scheduler_log_days"] = sc.settingsService.Get(constant.SectionSystem, constant.KeySchedulerLogDays)
	settings["scheduler_log_max_count"] = sc.settingsService.Get(constant.SectionSystem, constant.KeySchedulerLogMaxCount)
	settings["filter_log_days"] = sc.settingsService.Get(constant.SectionSystem, constant.KeyFilterLogDays)
	settings["filter_log_max_count"] = sc.settingsService.Get(constant.SectionSystem, constant.KeyFilterLogMaxCount)

	utils.Success(c, settings)
}

// UpdateSiteSettings 更新站点设置
func (sc *SettingsController) UpdateSiteSettings(c *gin.Context) {
	var req struct {
		Title                string `json:"title"`
		Subtitle             string `json:"subtitle"`
		Icon                 string `json:"icon"`
		PageSize             string `json:"page_size"`
		CookieDays           string `json:"cookie_days"`
		OpenapiEnabled       bool   `json:"openapi_enabled"`
		OpenapiToken         string `json:"openapi_token"`
		OpenapiTokenExpire   string `json:"openapi_token_expire"`
		CacheTrimEnabled     bool   `json:"cache_trim_enabled"`
		MemWatermarkRate     string `json:"mem_watermark_rate"`
		CacheMaxMB           string `json:"cache_max_mb"`
		CacheTrimSpec        string `json:"cache_trim_spec"`
		TaskFinishedTrim     bool   `json:"task_finished_trim"`
		SystemNoticeDays     string `json:"system_notice_days"`
		SystemNoticeMaxCount string `json:"system_notice_max_count"`
		PushLogDays          string `json:"push_log_days"`
		PushLogMaxCount      string `json:"push_log_max_count"`
		LoginLogDays         string `json:"login_log_days"`
		LoginLogMaxCount     string `json:"login_log_max_count"`
		SchedulerLogDays     string `json:"scheduler_log_days"`
		SchedulerLogMaxCount string `json:"scheduler_log_max_count"`
		FilterLogDays        string `json:"filter_log_days"`
		FilterLogMaxCount    string `json:"filter_log_max_count"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "参数错误")
		return
	}

	openapiTokenJson := ""
	if req.OpenapiToken != "" || req.OpenapiTokenExpire != "" || req.OpenapiEnabled {
		tokenConfig := vo.TokenConfig{
			Enabled:  req.OpenapiEnabled,
			Token:    req.OpenapiToken,
			ExpireAt: req.OpenapiTokenExpire,
		}
		if b, err := json.Marshal(tokenConfig); err == nil {
			openapiTokenJson = string(b)
		}
	}

	if req.PageSize == "" {
		req.PageSize = constant.DefaultSettings[constant.SectionSite][constant.KeyPageSize]
	}
	if req.CookieDays == "" {
		req.CookieDays = constant.DefaultSettings[constant.SectionSite][constant.KeyCookieDays]
	}
	if req.MemWatermarkRate == "" {
		req.MemWatermarkRate = constant.DefaultSettings[constant.SectionSite][constant.KeyMemWatermarkRate]
	}
	if req.CacheMaxMB == "" {
		req.CacheMaxMB = constant.DefaultSettings[constant.SectionSite][constant.KeyCacheMaxMB]
	}
	if req.CacheTrimSpec == "" {
		req.CacheTrimSpec = constant.DefaultSettings[constant.SectionSite][constant.KeyCacheTrimSpec]
	}

	values := map[string]string{
		constant.KeyTitle:            req.Title,
		constant.KeySubtitle:         req.Subtitle,
		constant.KeyIcon:             req.Icon,
		constant.KeyPageSize:         req.PageSize,
		constant.KeyCookieDays:       req.CookieDays,
		constant.KeyOpenapiToken:     openapiTokenJson,
		constant.KeyCacheTrimEnabled: strconv.FormatBool(req.CacheTrimEnabled),
		constant.KeyMemWatermarkRate: req.MemWatermarkRate,
		constant.KeyCacheMaxMB:       req.CacheMaxMB,
		constant.KeyCacheTrimSpec:    req.CacheTrimSpec,
		constant.KeyTaskFinishedTrim: strconv.FormatBool(req.TaskFinishedTrim),
	}

	if err := sc.settingsService.SetSection(constant.SectionSite, values); err != nil {
		utils.ServerError(c, "保存失败")
		return
	}

	// 保存日志清理配置
	sc.settingsService.Set(constant.SectionSystem, constant.KeySystemNoticeDays, req.SystemNoticeDays)
	sc.settingsService.Set(constant.SectionSystem, constant.KeySystemNoticeMaxCount, req.SystemNoticeMaxCount)
	sc.settingsService.Set(constant.SectionSystem, constant.KeyPushLogDays, req.PushLogDays)
	sc.settingsService.Set(constant.SectionSystem, constant.KeyPushLogMaxCount, req.PushLogMaxCount)
	sc.settingsService.Set(constant.SectionSystem, constant.KeyLoginLogDays, req.LoginLogDays)
	sc.settingsService.Set(constant.SectionSystem, constant.KeyLoginLogMaxCount, req.LoginLogMaxCount)
	sc.settingsService.Set(constant.SectionSystem, constant.KeySchedulerLogDays, req.SchedulerLogDays)
	sc.settingsService.Set(constant.SectionSystem, constant.KeySchedulerLogMaxCount, req.SchedulerLogMaxCount)
	sc.settingsService.Set(constant.SectionSystem, constant.KeyFilterLogDays, req.FilterLogDays)
	sc.settingsService.Set(constant.SectionSystem, constant.KeyFilterLogMaxCount, req.FilterLogMaxCount)

	utils.SuccessMsg(c, "保存成功")
}

// GenerateOpenapiToken 随机生成OpenAPI Token
func (sc *SettingsController) GenerateOpenapiToken(c *gin.Context) {
	utils.Success(c, gin.H{
		"token": strings.ToLower(utils.RandomString(32)),
	})
}

// TrimCache 手动触发容器 PageCache 与运行时内存自适应回收
func (sc *SettingsController) TrimCache(c *gin.Context) {
	_ = memopt.TryReclaimCgroupMemory(0)
	trimmedFiles := memopt.TrimContainerCache()
	memopt.Free()
	msg := fmt.Sprintf("已成功释放缓存 (清理 %d 个文件并归还内存)", trimmedFiles)
	if trimmedFiles == 0 {
		msg = "已成功完成清理 (已向系统归还空闲内存)"
	}
	utils.Success(c, gin.H{
		"message":       msg,
		"trimmed_files": trimmedFiles,
	})
}

// GetSchedulerSettings 获取调度设置
func (sc *SettingsController) GetSchedulerSettings(c *gin.Context) {
	settings := sc.settingsService.GetSection(constant.SectionScheduler)
	utils.Success(c, settings)
}

// UpdateSchedulerSettings 更新调度设置
func (sc *SettingsController) UpdateSchedulerSettings(c *gin.Context) {
	var req struct {
		WorkerCount  string `json:"worker_count"`
		QueueSize    string `json:"queue_size"`
		RateInterval string `json:"rate_interval"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		utils.BadRequest(c, "参数错误")
		return
	}

	var workerCount int
	if _, err := fmt.Sscanf(req.WorkerCount, "%d", &workerCount); err != nil || workerCount < 1 || workerCount > 1000 {
		utils.BadRequest(c, "工作线程数必须在 1 至 1000 之间")
		return
	}

	var queueSize int
	if _, err := fmt.Sscanf(req.QueueSize, "%d", &queueSize); err != nil || queueSize < 1 || queueSize > 50000 {
		utils.BadRequest(c, "等待队列容量必须在 1 至 50000 之间")
		return
	}

	var rateInterval int
	if _, err := fmt.Sscanf(req.RateInterval, "%d", &rateInterval); err != nil || rateInterval < 1 {
		utils.BadRequest(c, "限频间隔必须为正整数")
		return
	}

	values := map[string]string{
		constant.KeyWorkerCount:  req.WorkerCount,
		constant.KeyQueueSize:    req.QueueSize,
		constant.KeyRateInterval: req.RateInterval,
	}

	if err := sc.settingsService.SetSection(constant.SectionScheduler, values); err != nil {
		utils.ServerError(c, "保存失败")
		return
	}

	// 重新加载 executor service
	if sc.executorService != nil {
		sc.executorService.Reload()
	}

	utils.SuccessMsg(c, "保存成功")
}

// GetPaths 获取系统路径信息
func (sc *SettingsController) GetPaths(c *gin.Context) {
	absScriptsDir, _ := filepath.Abs(constant.ScriptsWorkDir)
	utils.Success(c, gin.H{
		"scripts_dir": absScriptsDir,
	})
}

// GetAbout 获取关于信息
func (sc *SettingsController) GetAbout(c *gin.Context) {
	utils.Success(c, gin.H{"version": constant.Version, "build_time": constant.BuildTime})
}

// GetLoginLogs 获取登录日志
func (sc *SettingsController) GetLoginLogs(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))
	username := c.Query("username")

	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 10
	}

	logs, total, err := sc.loginLogService.List(page, pageSize, username)
	if err != nil {
		utils.ServerError(c, "获取登录日志失败")
		return
	}

	// 将 AppLog 转换为 LoginLogVO 返回，保持前端兼容性
	vos := make([]*vo.LoginLogVO, len(logs))
	for i, log := range logs {
		vos[i] = &vo.LoginLogVO{
			ID:        log.ID,
			Username:  log.Title,
			IP:        log.RefID,
			UserAgent: string(log.Content),
			Status:    log.Status,
			Message:   string(log.ErrorMsg),
			CreatedAt: log.CreatedAt,
		}
	}

	utils.Success(c, utils.PaginationData{
		Data:     vos,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	})
}

// CreateBackup 创建备份
func (sc *SettingsController) CreateBackup(c *gin.Context) {
	_, err := sc.backupService.CreateBackup()
	if err != nil {
		utils.ServerError(c, "创建备份失败: "+err.Error())
		return
	}
	utils.SuccessMsg(c, "备份创建成功")
}

// GetBackupStatus 获取备份状态
func (sc *SettingsController) GetBackupStatus(c *gin.Context) {

	filePath := sc.backupService.GetBackupFile()
	var backupTime string
	if filePath != "" {
		if info, err := os.Stat(filePath); err == nil {
			backupTime = info.ModTime().Format("2006-01-02 15:04:05")
		}
	}
	utils.Success(c, gin.H{
		"has_backup":  filePath != "",
		"backup_time": backupTime,
	})
}

// DownloadBackup 下载备份文件
func (sc *SettingsController) DownloadBackup(c *gin.Context) {
	filePath := sc.backupService.GetBackupFile()
	if filePath == "" {
		utils.NotFound(c, "没有可下载的备份")
		return
	}

	// 检查文件是否存在
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		sc.backupService.ClearBackup(filePath)
		utils.NotFound(c, "备份文件不存在")
		return
	}

	// 设置响应头
	c.Header("Content-Disposition", "attachment; filename="+filepath.Base(filePath))
	c.Header("Content-Type", "application/zip")
	c.File(filePath)

	// 下载后清除备份记录和文件
	go func() {
		time.Sleep(time.Minute * 5) // 等待下载完成
		sc.backupService.ClearBackup(filePath)
	}()
}

// RestoreBackup 恢复备份
func (sc *SettingsController) RestoreBackup(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		utils.BadRequest(c, "请上传备份文件")
		return
	}

	// 保存上传的文件
	dir, err := os.MkdirTemp("", "baihu-restore-*")
	if err != nil {
		utils.ServerError(c, "创建临时目录失败")
		return
	}
	defer os.RemoveAll(dir)
	tempPath := filepath.Join(dir, "backup.zip")
	if err := c.SaveUploadedFile(file, tempPath); err != nil {
		utils.ServerError(c, "保存文件失败")
		return
	}

	// 恢复备份
	if err := sc.backupService.Restore(tempPath); err != nil {
		utils.ServerError(c, "恢复失败: "+err.Error())
		return
	}

	utils.SuccessMsg(c, "恢复成功")
}

// GetSectionSettings 获取指定 section 的所有设置
func (sc *SettingsController) GetSectionSettings(c *gin.Context) {
	section := c.Param("section")
	if section == "" {
		utils.BadRequest(c, "参数错误")
		return
	}
	settings := sc.settingsService.GetSection(section)
	utils.Success(c, oidc.MaskSecuritySection(section, settings))
}

// UpdateSectionSettings 批量更新指定 section 的设置
func (sc *SettingsController) UpdateSectionSettings(c *gin.Context) {
	section := c.Param("section")
	if section == "" {
		utils.BadRequest(c, "参数错误")
		return
	}

	var values map[string]string
	if err := c.ShouldBindJSON(&values); err != nil {
		utils.BadRequest(c, "参数错误")
		return
	}

	// security 段：客户端密钥按掩码/明文/清空分别处理
	values = oidc.PrepareSecuritySection(section, values, func(key string) string {
		return sc.settingsService.Get(section, key)
	})

	if section == constant.SectionSecurity {
		current := sc.settingsService.GetSection(section)
		for k, v := range values {
			current[k] = v
		}
		if err := oidc.ValidateFeishu(current); err != nil {
			utils.BadRequest(c, err.Error())
			return
		}
	}
	if err := sc.settingsService.SetSection(section, values); err != nil {
		utils.ServerError(c, "更新失败")
		return
	}

	utils.SuccessMsg(c, "保存成功")
}

// GetSetting 获取单个设置值
func (sc *SettingsController) GetSetting(c *gin.Context) {
	section := c.Param("section")
	key := c.Param("key")

	if section == "" || key == "" {
		utils.BadRequest(c, "参数错误")
		return
	}

	value := sc.settingsService.Get(section, key)
	utils.Success(c, oidc.MaskSecuritySection(section, map[string]string{key: value})[key])
}

// GenerateSettingToken 为指定设置生成随机token
func (sc *SettingsController) GenerateSettingToken(c *gin.Context) {
	section := c.Param("section")
	key := c.Param("key")

	if section == "" || key == "" {
		utils.BadRequest(c, "参数错误")
		return
	}

	// 生成32位随机token
	token := strings.ToLower(utils.RandomString(32))

	// 保存到数据库
	if err := sc.settingsService.Set(section, key, token); err != nil {
		utils.ServerError(c, "保存失败")
		return
	}

	utils.Success(c, token)
}
