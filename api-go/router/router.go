package router

import (
	"demosite-api/controller"
	"demosite-api/middleware"
	"demosite-api/pkg/platformcfg"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func Setup(r *gin.Engine, db *gorm.DB) {
	authCtr := &controller.AuthController{DB: db}
	sysCtr := &controller.SystemController{DB: db}
	linkCtr := &controller.LinkController{DB: db}
	routingCtr := &controller.RoutingController{DB: db}
	cloakCtr := &controller.CloakController{DB: db}
	dashCtr := &controller.DashboardController{DB: db}
	redirectCtr := &controller.RedirectController{DB: db}
	platformCtr := &controller.PlatformConfigController{DB: db, Store: platformcfg.New(db)}
	tagCtr := &controller.TagController{DB: db}
	cloakGroupCtr := &controller.CloakGroupController{DB: db}
	ispCtr := &controller.IspClassificationController{DB: db}
	deviceCtr := &controller.DeviceFingerprintController{DB: db}
	visitorsCtr := &controller.VisitorsController{DB: db}
	blocklistCtr := &controller.BlocklistController{DB: db, Store: platformcfg.New(db)}
	pixelTaskCtr := &controller.PixelTaskController{DB: db}
	conversionCtr := &controller.ConversionController{DB: db}
	pixelCollectCtr := &controller.PixelCollectController{DB: db}
	cleanupCtr := &controller.CleanupController{DB: db}
	packageCtr := &controller.PackageDistController{DB: db}
	screenCtr := &controller.ScreenController{DB: db}

	api := r.Group("/api")

	// 安装状态:已安装模式恒为 true(未安装由 runInstallMode 注册的同名路由返回 false)
	api.GET("/install/status", func(c *gin.Context) {
		response.Success(c, gin.H{"installed": true})
	})

	// 健康检查(供探针与反代检测，免大陆 IP 拦截)
	api.GET("/health", func(c *gin.Context) {
		response.Success(c, gin.H{"status": "ok"})
	})

	// ============ 公开认证路由 ============
	api.POST("/admin/auth/login", authCtr.Login)

	// ============ 系统路由(需登录) ============
	sys := api.Group("/admin/system", middleware.AdminAuth(db))
	{
		sys.GET("/version", sysCtr.GetVersion)
		sys.GET("/info", sysCtr.GetSystemInfo)
		sys.GET("/updates/check", sysCtr.CheckUpdate)
		sys.POST("/updates/apply", sysCtr.ApplyUpdate)

		// GeoIP 平台配置
		sys.GET("/geoip/providers", sysCtr.GetGeoIPProviders)
		sys.GET("/geoip/test", sysCtr.TestGeoIP)
		sys.GET("/geoip/config", platformCtr.GetGeoIPConfig)
		sys.PUT("/geoip/config", platformCtr.SaveGeoIPConfig)
		sys.POST("/geoip/config/test", platformCtr.TestGeoIPConfig)
		sys.POST("/geoip/circuit/reset", platformCtr.ResetGeoIPCircuit)

		// AI 平台配置
		sys.GET("/ai/config", platformCtr.GetAIConfig)
		sys.PUT("/ai/config", platformCtr.SaveAIConfig)
		sys.POST("/ai/config/test", platformCtr.TestAIConfig)

		// 网络与代理(真实 IP 检测器)
		sys.GET("/network/config", platformCtr.GetNetworkConfig)
		sys.PUT("/network/config", platformCtr.SaveNetworkConfig)

		// 对象存储配置(S3 / R2 / OSS)
		sys.GET("/storage/config", platformCtr.GetStorageConfig)
		sys.PUT("/storage/config", platformCtr.SaveStorageConfig)
		sys.POST("/storage/test", platformCtr.TestStorageConfig)

		// 数据清理(孤儿短链数据、网站访客日志、服务运行日志、安装包存储)
		sys.GET("/cleanup/stats", cleanupCtr.GetStats)
		sys.POST("/cleanup/orphans", cleanupCtr.CleanOrphans)
		sys.POST("/cleanup/logs", cleanupCtr.CleanLogs)
		sys.POST("/cleanup/server-log", cleanupCtr.CleanServerLog)
		sys.GET("/cleanup/packages/stats", packageCtr.GetPackageCleanupStats)
		sys.POST("/cleanup/packages", packageCtr.CleanPackageStorage)
	}

	// ============ 管理路由(需登录) ============
	admin := api.Group("/admin", middleware.AdminAuth(db))
	{
		// 认证
		admin.POST("/auth/logout", authCtr.Logout)
		admin.GET("/auth/profile", authCtr.GetProfile)
		admin.PUT("/auth/profile", authCtr.UpdateProfile)

		// 链接管理
		admin.GET("/links", linkCtr.GetList)
		admin.POST("/links", linkCtr.Create)
		admin.PUT("/links/:id", linkCtr.Update)
		admin.DELETE("/links/:id", linkCtr.Delete)
		admin.PUT("/links/:id/status", linkCtr.ToggleStatus)
		admin.POST("/links/bulk-status", linkCtr.BulkStatus)
		admin.GET("/links/:id/cleanup/preview", cleanupCtr.GetLinkCleanupPreview)
		admin.POST("/links/:id/cleanup", cleanupCtr.CleanLinkData)

		// 应用安装包分发
		admin.GET("/packages", packageCtr.GetList)
		admin.POST("/packages", packageCtr.Create)
		admin.PUT("/packages/:id", packageCtr.Update)
		admin.DELETE("/packages/:id", packageCtr.Delete)
		admin.GET("/packages/:id/workspace", packageCtr.GetWorkspace)
		admin.GET("/packages/:id/install-logs", packageCtr.GetInstallLogs)
		admin.GET("/packages/:id/install-logs/export", packageCtr.ExportInstallLogs)
		admin.POST("/packages/:id/pixel", packageCtr.BindOrCreatePixel)
		admin.POST("/packages/:id/short-link", packageCtr.CreateAppShortLink)
		admin.POST("/packages/parse-apk", packageCtr.ParseAPK)
		admin.POST("/packages/:id/assets", packageCtr.CreateAsset)
		admin.PUT("/packages/assets/:assetId", packageCtr.UpdateAsset)
		admin.POST("/packages/assets/:assetId/promote", packageCtr.PromoteAsset)
		admin.DELETE("/packages/assets/:assetId", packageCtr.DeleteAsset)
		admin.POST("/packages/:id/installer/inspect-asset", packageCtr.InspectAssetAPK)
		admin.PUT("/packages/:id/installer/policy", packageCtr.UpdateInstallerPolicy)
		admin.POST("/packages/:id/installer/generate", packageCtr.GenerateInstaller)
		admin.DELETE("/packages/:id/installer", packageCtr.DeleteInstaller)

		// 标签管理
		admin.GET("/tags", tagCtr.GetList)
		admin.POST("/tags", tagCtr.Create)
		admin.PUT("/tags/:id", tagCtr.Update)
		admin.DELETE("/tags/:id", tagCtr.Delete)

		// 运营商分类(离线规则 + AI 异步学习)
		admin.GET("/isp/classifications", ispCtr.GetList)
		admin.GET("/isp/classifications/stats", ispCtr.GetStats)
		admin.POST("/isp/classifications/catalog-classify", ispCtr.CatalogClassify)
		admin.POST("/isp/classifications/backfill-logs", ispCtr.BackfillLogs)
		admin.PUT("/isp/classifications/:id", ispCtr.Update)
		admin.POST("/isp/classifications/:id/reclassify", ispCtr.Reclassify)
		admin.DELETE("/isp/classifications/:id", ispCtr.Delete)

		// 访客日志(按 ip + short_code 聚合)与全链路访客归因旅程
		admin.GET("/analytics/visitors", visitorsCtr.GetVisitors)
		admin.GET("/analytics/visitors/export", visitorsCtr.ExportVisitors)
		admin.GET("/analytics/visitors/journey", visitorsCtr.GetVisitorJourney)

		// 设备指纹分类(离线词典 + AI 异步学习)
		admin.GET("/devices/fingerprints", deviceCtr.GetList)
		admin.GET("/devices/fingerprints/stats", deviceCtr.GetStats)
		admin.POST("/devices/fingerprints/catalog-classify", deviceCtr.CatalogClassify)
		admin.POST("/devices/fingerprints/backfill-logs", deviceCtr.BackfillLogs)
		admin.PUT("/devices/fingerprints/:id", deviceCtr.Update)
		admin.POST("/devices/fingerprints/:id/reclassify", deviceCtr.Reclassify)
		admin.DELETE("/devices/fingerprints/:id", deviceCtr.Delete)

		// IP 黑/白名单
		admin.GET("/blocklist", blocklistCtr.GetList)
		admin.POST("/blocklist", blocklistCtr.Create)
		admin.PUT("/blocklist/:id", blocklistCtr.Update)
		admin.DELETE("/blocklist/:id", blocklistCtr.Delete)
		admin.POST("/blocklist/bulk-delete", blocklistCtr.BulkDelete)
		admin.GET("/blocklist/config", blocklistCtr.GetConfig)
		admin.PUT("/blocklist/config", blocklistCtr.SaveConfig)

		// 链接分流
		admin.GET("/routing", routingCtr.GetConfigs)
		admin.GET("/routing/:linkId", routingCtr.GetRules)
		admin.POST("/routing/:linkId", routingCtr.AddRule)
		admin.PUT("/routing/rule/:id", routingCtr.UpdateRule)
		admin.DELETE("/routing/rule/:id", routingCtr.DeleteRule)

		// 斗篷分组(规则的容器)
		admin.GET("/cloak/groups", cloakGroupCtr.GetList)
		admin.GET("/cloak/groups/:id", cloakGroupCtr.GetOne)
		admin.POST("/cloak/groups", cloakGroupCtr.Create)
		admin.PUT("/cloak/groups/:id", cloakGroupCtr.Update)
		admin.DELETE("/cloak/groups/:id", cloakGroupCtr.Delete)
		admin.PUT("/cloak/groups/:id/toggle", cloakGroupCtr.Toggle)

		// 斗篷规则(在分组内管理)
		admin.GET("/cloak/groups/:id/rules", func(c *gin.Context) {
			c.Params = append(c.Params, gin.Param{Key: "groupId", Value: c.Param("id")})
			cloakCtr.GetList(c)
		})
		admin.POST("/cloak/groups/:id/rules", func(c *gin.Context) {
			c.Params = append(c.Params, gin.Param{Key: "groupId", Value: c.Param("id")})
			cloakCtr.Create(c)
		})
		admin.PUT("/cloak/rules/:id", cloakCtr.Update)
		admin.DELETE("/cloak/rules/:id", cloakCtr.Delete)
		admin.PUT("/cloak/rules/:id/toggle", cloakCtr.Toggle)
		admin.POST("/cloak/simulate", cloakCtr.Simulate)
		admin.GET("/cloak/analytics", cloakCtr.GetAnalytics)

		// 数据分析
		admin.GET("/dashboard/stats", dashCtr.GetStats)
		admin.GET("/dashboard/trend", dashCtr.GetTrend)
		admin.GET("/dashboard/geo", dashCtr.GetGeo)
		admin.GET("/dashboard/device", dashCtr.GetDevice)
		admin.GET("/dashboard/device-breakdown", dashCtr.GetDeviceBreakdown)
		admin.GET("/dashboard/value-funnel", dashCtr.GetValueFunnel)
		admin.GET("/dashboard/source", dashCtr.GetSource)
		admin.GET("/analytics/ranking", dashCtr.GetRanking)
		admin.GET("/analytics/link/:id", dashCtr.GetLinkTrend)

		// 像素任务(转化追踪)
		admin.GET("/pixel-tasks", pixelTaskCtr.GetList)
		admin.POST("/pixel-tasks", pixelTaskCtr.Create)
		admin.GET("/pixel-tasks/stats", pixelTaskCtr.GetStats)
		admin.GET("/pixel-tasks/:id", pixelTaskCtr.GetOne)
		admin.PUT("/pixel-tasks/:id", pixelTaskCtr.Update)
		admin.DELETE("/pixel-tasks/:id", pixelTaskCtr.Delete)
		admin.POST("/pixel-tasks/:id/archive", pixelTaskCtr.Archive)
		admin.POST("/pixel-tasks/:id/regenerate-token", pixelTaskCtr.RegenerateToken)

		// 数据大屏与全量总览
		admin.GET("/screen/overview", screenCtr.GetAdminOverview)
		admin.GET("/screen/shares", screenCtr.ListShares)
		admin.POST("/screen/shares", screenCtr.CreateShare)
		admin.PUT("/screen/shares/:id", screenCtr.UpdateShare)
		admin.DELETE("/screen/shares/:id", screenCtr.DeleteShare)

		// 转化记录
		admin.GET("/conversions", conversionCtr.GetList)
		admin.GET("/conversions/stats", conversionCtr.GetStats)
		admin.DELETE("/conversions/:id", conversionCtr.Delete)
	}

	// ============ 公开数据大屏端点(支持公开链接或密码访问,已受中国大陆 IP 根级封锁保护)============
	api.GET("/screen/:token/meta", screenCtr.PublicMeta)
	api.POST("/screen/:token/unlock", screenCtr.PublicUnlock)
	api.GET("/screen/:token/data", screenCtr.PublicData)

	// ============ 公开采集端点(无需登录,CORS 开放)============
	r.GET("/pixel.js", pixelCollectCtr.PixelJS)
	r.GET("/p/:token", pixelCollectCtr.ImagePixel)
	r.POST("/api/c/:token", pixelCollectCtr.Collect)
	r.OPTIONS("/api/c/:token", func(c *gin.Context) { c.AbortWithStatus(204) })

	// ============ 公开安装包分发端点 ============
	r.GET("/d/:slug", packageCtr.PublicLanding)
	r.GET("/d/:slug/download", packageCtr.PublicDownload)
	r.GET("/d/:slug/download/:assetId", packageCtr.PublicDownload)
	r.GET("/d/:slug/installer.apk", packageCtr.PublicDownloadInstaller)
	r.POST("/d/:slug/telemetry", packageCtr.PublicTelemetry)
	r.OPTIONS("/d/:slug/telemetry", packageCtr.PublicTelemetry)
	r.GET("/d/:slug/manifest.plist", packageCtr.PublicIOSManifest)
	r.GET("/d/:slug/latest.json", packageCtr.PublicLatestJSON)
	r.OPTIONS("/d/:slug/latest.json", packageCtr.PublicCORSOptions)
	r.GET("/d/:slug/releases.json", packageCtr.PublicReleasesJSON)
	r.OPTIONS("/d/:slug/releases.json", packageCtr.PublicCORSOptions)
	r.GET("/d/:slug/tauri.json", packageCtr.PublicTauriJSON)
	r.OPTIONS("/d/:slug/tauri.json", packageCtr.PublicCORSOptions)

	// ============ 公开短链跳转 ============
	r.GET("/:code", redirectCtr.Handle)
}
