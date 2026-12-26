package router

import (
	"github.com/engigu/baihu-panel/internal/middleware"
	"github.com/gin-gonic/gin"
)

func initPublicAPIRoutes(api *gin.RouterGroup, c *Controllers) {
	api.POST("/webhook/tasks/:id/trigger", middleware.DemoGuard("演示模式下禁止触发任务"), c.Task.TriggerWebhook)
	// Health check (无需认证)
	api.GET("/ping", func(ctx *gin.Context) {
		ctx.JSON(200, gin.H{"message": "pong"})
	})

	// api.GET("/debug/goroutines", func(ctx *gin.Context) {
	// 	buf := make([]byte, 1024*1024)
	// 	n := runtime.Stack(buf, true)
	// 	ctx.Data(200, "text/plain; charset=utf-8", buf[:n])
	// })

	// Authentication routes (无需认证)
	auth := api.Group("/auth")
	{
		auth.POST("/login", c.Auth.Login)
		auth.POST("/login/otp", c.Auth.VerifyOTP)
		// auth.POST("/register", c.Auth.Register)
	}

	// OIDC 单点登录（浏览器重定向流程，不参与 API 认证）
	authOidc := api.Group("/auth/oidc")
	{
		authOidc.GET("/login", middleware.DemoGuard("演示模式下禁止使用单点登录"), c.Auth.OidcLogin)
		authOidc.GET("/callback", middleware.DemoGuard("演示模式下禁止使用单点登录"), c.Auth.OidcCallback)
		authOidc.POST("/test", middleware.DemoGuard("演示模式下禁止测试"), c.Auth.OidcTest)
	}

	// 通用 OAuth 2.0 单点登录（浏览器重定向流程，支持多身份源并行）
	authOAuth2 := api.Group("/auth/oauth2")
	{
		authOAuth2.GET("/login", middleware.DemoGuard("演示模式下禁止使用单点登录"), c.Auth.OAuth2Login)
		authOAuth2.GET("/callback", middleware.DemoGuard("演示模式下禁止使用单点登录"), c.Auth.OAuth2Callback)
		authOAuth2.POST("/test", middleware.DemoGuard("演示模式下禁止测试"), c.Auth.OAuth2Test)
	}

	// 公开的站点元数据与 SSO 状态（无需认证，Public 控制器统一托管）
	api.GET("/public/settings", c.Public.GetPublicSettings)

	// 内部使用的 API（仅限本地调用，无需 Bearer 认证）
	internalAPI := api.Group("/internal")
	internalAPI.Use(middleware.LocalhostOnly())
	{
		internalAPI.POST("/tasks/sync-repo-status", c.Task.SyncRepoTasks)
		internalAPI.POST("/tasks/execute/:id", c.Executor.ExecuteTask)
		internalAPI.POST("/tasks/toggle/:id", c.Task.ToggleTask)
	}
}

func initAuthorizedAPIRoutes(api *gin.RouterGroup, c *Controllers) {
	authorized := api.Group("")
	authorized.Use(middleware.AuthRequired())
	{
		// 获取当前用户 (普通用户即可访问)
		authorized.GET("/auth/me", c.Auth.GetCurrentUser)
		authorized.POST("/auth/logout", c.Auth.Logout)

		// OTP 两步验证管理 (普通用户即可访问，非 adminOnly)
		otp := authorized.Group("/auth/otp")
		{
			otp.GET("/status", c.Auth.GetOTPStatus)
			otp.POST("/generate", middleware.DemoGuard("演示模式下无法操作两步验证"), c.Auth.GenerateOTP)
			otp.POST("/enable", middleware.DemoGuard("演示模式下无法操作两步验证"), c.Auth.EnableOTP)
			otp.POST("/disable", middleware.DemoGuard("演示模式下无法操作两步验证"), c.Auth.DisableOTP)
		}

		// SSO 身份绑定管理 (查看列表、解绑、发起授权绑定)
		sso := authorized.Group("/auth/sso")
		{
			sso.GET("/bindings", c.Auth.GetSSOBindings)
			sso.DELETE("/bindings/:id", middleware.DemoGuard("演示模式下禁止解除绑定"), c.Auth.DeleteSSOBinding)
			sso.GET("/bind", middleware.DemoGuard("演示模式下禁止发起授权绑定"), c.Auth.StartSSOBind)
		}

		// 以下管理接口需要管理员权限
		adminOnly := authorized.Group("")
		adminOnly.Use(middleware.AdminRequired())
		{
			registerDashboardRoutes(adminOnly, c)
			registerTaskRoutes(adminOnly, c)
			registerEnvRoutes(adminOnly, c)
			registerScriptRoutes(adminOnly, c)
			registerFileRoutes(adminOnly, c)
			registerLogRoutes(adminOnly, c)
			registerTerminalRoutes(adminOnly, c)
			registerSettingsRoutes(adminOnly, c)
			registerDependencyRoutes(adminOnly, c)
			registerMiseRoutes(adminOnly, c)
			registerNotificationRoutes(adminOnly, c)
			registerAppLogRoutes(adminOnly, c)
			registerSystemWSRoutes(adminOnly, c)
			registerWebUIRoutes(adminOnly, c)
			registerMonitorRoutes(adminOnly, c)
			registerSystemRoutes(adminOnly, c)
			registerTagRoutes(adminOnly, c)
		}
	}

	// 通知发送 API（使用通知 Token 认证，供脚本调用）
	notifyAPI := api.Group("/notify")
	notifyAPI.Use(middleware.NotifyTokenAuth())
	{
		notifyAPI.POST("/send", c.Notification.SendNotification)
	}
}

func registerDashboardRoutes(g *gin.RouterGroup, c *Controllers) {
	g.GET("/stats", c.Dashboard.GetStats)
	g.GET("/sentence", c.Dashboard.GetSentence)
	g.GET("/sendstats", c.Dashboard.GetSendStats)
	g.GET("/taskstats", c.Dashboard.GetTaskStats)
}

func registerTaskRoutes(g *gin.RouterGroup, c *Controllers) {
	tasks := g.Group("/tasks")
	{
		tasks.POST("", c.Task.CreateTask)
		tasks.POST("/:id/webhook-secret", middleware.DemoGuard("演示模式下禁止生成密钥"), c.Task.RotateWebhookSecret)
		tasks.GET("", c.Task.GetTasks)
		tasks.GET("/:id", c.Task.GetTask)
		tasks.POST("/bulk_save", c.Task.BulkSaveTask)
		tasks.PUT("/:id", c.Task.UpdateTask)
		tasks.DELETE("/:id", c.Task.DeleteTask)
		tasks.POST("/batch-delete", c.Task.BatchDeleteTasks)
		tasks.POST("/batch-update", c.Task.BatchUpdateTasks)
		tasks.DELETE("/batch-by-query", c.Task.BatchDeleteByQuery)
		tasks.POST("/stop/:logID", c.Task.StopTask)
		tasks.GET("/tags", c.Task.GetTags)
	}

	execution := g.Group("/execute")
	{
		execution.POST("/task/:id", c.Executor.ExecuteTask)
		execution.POST("/command", c.Executor.ExecuteCommand)
		execution.GET("/results", c.Executor.GetLastResults)
	}
}

func registerEnvRoutes(g *gin.RouterGroup, c *Controllers) {
	env := g.Group("/env")
	{
		env.GET("/secret-status", c.Env.GetSecretStatus)
		env.GET("/tags", c.Env.GetTags)
		env.POST("", c.Env.CreateEnvVar)
		env.POST("/bulk_save", c.Env.BulkSaveEnv)
		env.GET("", c.Env.GetEnvVars)
		env.GET("/all", c.Env.GetAllEnvVars)
		env.GET("/:id", c.Env.GetEnvVar)
		env.GET("/:id/tasks", c.Env.GetAssociatedTasks)
		env.PUT("/:id", c.Env.UpdateEnvVar)
		env.DELETE("/:id", c.Env.DeleteEnvVar)
		env.POST("/:id/decrypt", c.Env.DecryptSecret)
		env.POST("/:id", c.Env.DecryptSecret) // 向后兼容
	}
}

func registerScriptRoutes(g *gin.RouterGroup, c *Controllers) {
	scripts := g.Group("/scripts")
	{
		scripts.POST("", c.Script.CreateScript)
		scripts.GET("", c.Script.GetScripts)
		scripts.GET("/:id", c.Script.GetScript)
		scripts.PUT("/:id", c.Script.UpdateScript)
		scripts.DELETE("/:id", c.Script.DeleteScript)
	}
}

func registerFileRoutes(g *gin.RouterGroup, c *Controllers) {
	files := g.Group("/files")
	{
		files.GET("/tree", c.File.GetFileTree)
		files.GET("/trees", c.File.GetFileTrees)
		files.GET("/search", c.File.SearchFiles)
		files.GET("/content", c.File.GetFileContent)
		files.GET("/download", c.File.DownloadFile)
		files.GET("/download-zip", c.File.DownloadZip)
		files.POST("/content", c.File.SaveFileContent)
		files.POST("/create", c.File.CreateFile)
		files.POST("/delete", c.File.DeleteFile)
		files.POST("/rename", c.File.RenameFile)
		files.POST("/move", c.File.MoveFile)
		files.POST("/copy", c.File.CopyFile)
		files.POST("/upload", c.File.UploadArchive)
		files.POST("/uploadfiles", c.File.UploadFiles)
	}
}

func registerLogRoutes(g *gin.RouterGroup, c *Controllers) {
	logs := g.Group("/logs")
	{
		logs.GET("", c.Log.GetLogs)
		logs.POST("/clear", c.Log.ClearLogs)
		logs.GET("/sse", c.LogSSE.StreamLog)
		logs.GET("/:id", c.Log.GetLogDetail)
		logs.DELETE("/:id", c.Log.DeleteLog)
	}
}

func registerTerminalRoutes(g *gin.RouterGroup, c *Controllers) {
	g.GET("/terminal/ws", middleware.DemoGuard("终端功能已禁用"), c.Terminal.HandleWebSocket)
	// g.POST("/terminal/exec", c.Terminal.ExecuteShellCommand) // 暂未使用，已注释
	g.GET("/terminal/cmds", c.Terminal.GetCommands)
}

func registerSettingsRoutes(g *gin.RouterGroup, c *Controllers) {
	settings := g.Group("/settings")
	{
		settings.POST("/password", middleware.DemoGuard("演示模式下不能修改账号或密码"), c.Settings.ChangePassword)
		settings.GET("/site", c.Settings.GetSiteSettings)
		settings.PUT("/site", c.Settings.UpdateSiteSettings)
		settings.POST("/site/openapi-token/generate", middleware.DemoGuard("演示模式下禁止生成 OpenAPI Token"), c.Settings.GenerateOpenapiToken)
		settings.POST("/site/trim-cache", middleware.DemoGuard("演示模式下禁止清理缓存"), c.Settings.TrimCache)
		settings.GET("/paths", c.Settings.GetPaths)
		settings.GET("/scheduler", c.Settings.GetSchedulerSettings)
		settings.PUT("/scheduler", middleware.DemoGuard("演示模式下禁止修改调度参数"), c.Settings.UpdateSchedulerSettings)
		settings.GET("/about", c.Settings.GetAbout)
		settings.GET("/changelog", c.Settings.GetChangelog)
		settings.GET("/loginlogs", c.Settings.GetLoginLogs)
		settings.POST("/backup", middleware.DemoGuard("演示模式下禁止创建备份"), c.Settings.CreateBackup)
		settings.GET("/backup/status", c.Settings.GetBackupStatus)
		settings.GET("/backup/download", middleware.DemoGuard("演示模式下禁止下载备份"), c.Settings.DownloadBackup)
		settings.POST("/restore", middleware.DemoGuard("演示模式下禁止恢复备份数据"), c.Settings.RestoreBackup)
		// 通用设置接口
		settings.GET("/:section", c.Settings.GetSectionSettings)
		settings.PUT("/:section", middleware.DemoGuard("演示模式下禁止修改配置"), c.Settings.UpdateSectionSettings)
		settings.GET("/:section/:key", c.Settings.GetSetting)
		settings.POST("/:section/:key/generate", middleware.DemoGuard("演示模式下禁止生成 Token"), c.Settings.GenerateSettingToken)
	}
}

func registerDependencyRoutes(g *gin.RouterGroup, c *Controllers) {
	deps := g.Group("/deps")
	{
		deps.GET("", c.Dependency.List)
		deps.POST("", c.Dependency.Create)
		deps.DELETE("/:id", c.Dependency.Delete)
		deps.POST("/install", c.Dependency.Install)
		deps.POST("/install-cmd", c.Dependency.GetInstallCommand)
		deps.POST("/uninstall/:id", c.Dependency.Uninstall)
		deps.POST("/reinstall/:id", c.Dependency.Reinstall)
		deps.POST("/reinstall-all", c.Dependency.ReinstallAll)
		deps.POST("/reinstall-all-cmd", c.Dependency.GetReinstallAllCommand)
		deps.POST("/batch-install-cmd", c.Dependency.GetBatchInstallCommand)
		deps.POST("/import", c.Dependency.ParseAndImport)
		deps.GET("/installed", c.Dependency.GetInstalled)
		deps.GET("/install-suggest-cmd", c.Dependency.GetDepInstallCommand)
	}
}

func registerMiseRoutes(g *gin.RouterGroup, c *Controllers) {
	mise := g.Group("/mise")
	{
		mise.GET("/ls", c.Mise.List)
		mise.POST("/sync", c.Mise.Sync)
		mise.GET("/plugins", c.Mise.Plugins)
		mise.GET("/versions", c.Mise.Versions)
		mise.GET("/verify-cmd", c.Mise.VerifyCommand)
		mise.POST("/use-global", c.Mise.UseGlobal)
		mise.POST("/unset-global", c.Mise.UnsetGlobal)
		mise.GET("/envs", c.Mise.Envs)
		mise.POST("/envs", c.Mise.SetEnv)
		mise.DELETE("/envs", c.Mise.UnsetEnv)
	}
}

func registerNotificationRoutes(g *gin.RouterGroup, c *Controllers) {
	notify := g.Group("/notify")
	{
		notify.GET("/types", c.Notification.GetChannelTypes)
		notify.GET("/channels", c.Notification.GetChannels)
		notify.POST("/channels", middleware.DemoGuard("演示模式下禁止修改通知渠道"), c.Notification.SaveChannel)
		notify.DELETE("/channels/:id", middleware.DemoGuard("演示模式下禁止删除通知渠道"), c.Notification.DeleteChannel)
		notify.POST("/channels/test", middleware.DemoGuard("演示模式下禁止测试通知渠道"), c.Notification.TestChannel)
		notify.GET("/bindings", c.Notification.GetBindings)
		notify.POST("/bindings", middleware.DemoGuard("演示模式下禁止修改通知绑定"), c.Notification.SaveBinding)
		notify.POST("/bindings/batch", middleware.DemoGuard("演示模式下禁止修改通知绑定"), c.Notification.BatchSaveBindings)
		notify.DELETE("/bindings/:id", middleware.DemoGuard("演示模式下禁止删除通知绑定"), c.Notification.DeleteBinding)
		notify.GET("/filters", c.Notification.GetFilters)
		notify.POST("/filters", middleware.DemoGuard("演示模式下禁止修改通知过滤规则"), c.Notification.SaveFilter)
		notify.DELETE("/filters/:id", middleware.DemoGuard("演示模式下禁止删除通知过滤规则"), c.Notification.DeleteFilter)
	}
}

func registerAppLogRoutes(g *gin.RouterGroup, c *Controllers) {
	appLogs := g.Group("/app-logs")
	{
		appLogs.GET("", c.AppLog.GetLogs)
		appLogs.POST("/read", c.AppLog.MarkAsRead)
		appLogs.POST("/clear", c.AppLog.ClearLogs)
	}
}

func registerSystemWSRoutes(g *gin.RouterGroup, c *Controllers) {
	g.GET("/ws/events", c.SystemWS.HandleEvents)
}

func registerMonitorRoutes(g *gin.RouterGroup, c *Controllers) {
	monitor := g.Group("/monitor")
	{
		monitor.GET("", c.Monitor.GetSystemMonitor)
		monitor.GET("/sse", c.Monitor.MonitorSSE)
	}
}

func registerWebUIRoutes(g *gin.RouterGroup, c *Controllers) {
	webuiGroup := g.Group("/webui")
	{
		webuiGroup.GET("", c.WebUI.GetWebUIs)
		webuiGroup.POST("/upload", c.WebUI.UploadWebUI)
		webuiGroup.PUT("/active", c.WebUI.SetActiveWebUI)
		webuiGroup.DELETE("/:name", c.WebUI.DeleteWebUI)
	}
}

func registerSystemRoutes(g *gin.RouterGroup, c *Controllers) {
	systemAPI := g.Group("/system")
	{
		systemAPI.POST("/export", c.Data.ExportBusinessData)
		systemAPI.POST("/import", c.Data.ImportBusinessData)
	}
}

func registerTagRoutes(g *gin.RouterGroup, c *Controllers) {
	tags := g.Group("/tags")
	{
		tags.GET("", c.Tag.GetTags)
		tags.POST("", c.Tag.CreateTag)
		tags.PUT("/:id", c.Tag.UpdateTag)
		tags.DELETE("/:id", c.Tag.DeleteTag)
		tags.GET("/:id/resources", c.Tag.GetTagResources)
	}
}
