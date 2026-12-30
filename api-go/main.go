package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"demosite-api/config"
	"demosite-api/controller"
	"demosite-api/database"
	"demosite-api/middleware"
	"demosite-api/model"
	"demosite-api/pkg/blocklist"
	"demosite-api/pkg/classifier"
	"demosite-api/pkg/clickbuffer"
	"demosite-api/pkg/clientip"
	"demosite-api/pkg/cloakcache"
	"demosite-api/pkg/deltacounter"
	"demosite-api/pkg/deviceclassifier"
	"demosite-api/pkg/geoip"
	"demosite-api/pkg/installer"
	"demosite-api/pkg/linkcache"
	"demosite-api/pkg/linkcounter"
	"demosite-api/pkg/platformcfg"
	"demosite-api/pkg/rrcounter"
	"demosite-api/pkg/selfguard"
	"demosite-api/pkg/uvtracker"
	"demosite-api/router"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

func main() {
	// 离线一次性词典回填模式（不杀在途服务进程，不监听端口，执行完自动退出）
	for _, arg := range os.Args[1:] {
		if arg == "--backfill-catalog" {
			runCatalogBackfillCLI()
			return
		}
	}

	// 启动最先做的事:SIGKILL 掉所有同名同路径的僵尸进程
	// (systemd/宝塔/supervisor 多重守护 or ptrace 冻在 t 状态的残留)
	selfguard.KillStaleSiblings()

	cfg := config.Load()

	// JWT 密钥(release 模式必须显式设置)
	releaseMode := os.Getenv("GIN_MODE") == "release"
	if releaseMode {
		gin.SetMode(gin.ReleaseMode)
	}
	middleware.SetJWTSecret(os.Getenv("JWT_SECRET"), releaseMode)

	// 未安装 → 进入网页安装向导:不连数据库也能起来,只出安装页 + 安装接口。
	// 装完写好 .env + installed.lock 后自我重启,再走下面的正常流程。
	if !installer.IsInstalled(cfg) {
		log.Println("[demosite] 未检测到安装,进入网页安装向导模式")
		runInstallMode(cfg)
		return
	}

	runApp(cfg)
}

// runCatalogBackfillCLI 离线批量分析更新设备指纹库（含 Excel 444 款词典补全）、运营商分类库，
// 并同步回填历史 click_logs 与 package_install_logs 的品牌/型号/IP 类型。
func runCatalogBackfillCLI() {
	cfg := config.Load()
	database.Init(cfg)
	if err := database.DB.AutoMigrate(
		&model.DeviceFingerprint{},
		&model.ClickLog{},
		&model.PackageInstallLog{},
		&model.Conversion{},
		&model.CloakCondition{},
	); err != nil {
		log.Fatalf("[backfill] automigrate schema failed: %v", err)
	}

	devScanned, devUpdated, err := deviceclassifier.BackfillCatalogDB(database.DB, nil)
	if err != nil {
		log.Fatalf("[backfill] device_fingerprints catalog classify failed: %v", err)
	}
	devSeeded, err := deviceclassifier.SeedCatalogModels(database.DB)
	if err != nil {
		log.Fatalf("[backfill] device_fingerprints excel seed failed: %v", err)
	}
	ispScanned, ispUpdated, err := classifier.BackfillCatalogDB(database.DB, nil)
	if err != nil {
		log.Fatalf("[backfill] isp_classifications catalog classify failed: %v", err)
	}
	clickDevUpd, instDevUpd, err := deviceclassifier.BackfillHistoricalLogs(database.DB)
	if err != nil {
		log.Fatalf("[backfill] historical device logs backfill failed: %v", err)
	}
	clickIPUpd, instIPUpd, err := classifier.BackfillHistoricalIPTypes(database.DB)
	if err != nil {
		log.Fatalf("[backfill] historical ip_type logs backfill failed: %v", err)
	}
	log.Printf("[backfill] DONE devices(scanned=%d, updated=%d, seeded=%d) isps(scanned=%d, updated=%d) click_logs(device=%d, ip_type=%d) install_logs(device=%d, ip_type=%d)",
		devScanned, devUpdated, devSeeded, ispScanned, ispUpdated, clickDevUpd, clickIPUpd, instDevUpd, instIPUpd)
}

// runApp 已安装状态下的正常启动流程。
func runApp(cfg *config.Config) {
	releaseMode := os.Getenv("GIN_MODE") == "release"

	// 初始化数据库
	database.Init(cfg)

	// 建表 + 历史数据规整(与安装向导共用同一份模型列表)
	// 建表失败直接退出:带着空库继续跑只会让用户看到一堆语义无关的报错
	if err := controller.BootstrapSchema(); err != nil {
		log.Fatalf("数据库初始化失败: %v", err)
	}

	// 从环境变量或数据库恢复持久化 JWT 签名密钥,确保重启后端不丢失管理员登录态
	middleware.InitPersistentJWTSecret(database.DB, os.Getenv("JWT_SECRET"), releaseMode)

	if err := controller.RequireAdmin(); err != nil {
		log.Fatalf("检查管理员失败: %v", err)
	}
	// 历史链接补齐 RoutingRule
	controller.BackfillRoutingRules()
	// 历史斗篷规则迁移到分组
	controller.BackfillCloakGroups()

	// 初始化 Redis(可选)
	if cfg.Redis.Addr != "" {
		rdb := redis.NewClient(&redis.Options{
			Addr:     cfg.Redis.Addr,
			Password: cfg.Redis.Password,
			DB:       cfg.Redis.DB,
		})
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := rdb.Ping(ctx).Err(); err != nil {
			log.Printf("[demosite] Redis 连接失败,禁用 L2 缓存: %v", err)
		} else {
			log.Printf("[demosite] Redis 连接成功: %s db=%d", cfg.Redis.Addr, cfg.Redis.DB)
			database.Redis = rdb
		}
		cancel()
	}

	// 加载平台模块配置(DB 覆盖 env 默认)并热启动
	store := platformcfg.New(database.DB)

	// GeoIP: DB → fallback 到 env 默认
	geoipCfg := platformcfg.DefaultGeoIPConfig()
	// env 默认映射到 DB 初始值
	geoipCfg.Providers = cfg.GeoIP.Providers
	geoipCfg.Strategy = cfg.GeoIP.Strategy
	geoipCfg.L1TTL = int(cfg.GeoIP.L1TTL.Seconds())
	geoipCfg.L1Size = cfg.GeoIP.L1Size
	geoipCfg.L2TTL = int(cfg.GeoIP.L2TTL.Seconds())
	geoipCfg.Timeout = int(cfg.GeoIP.Timeout.Milliseconds())
	geoipCfg.Keys = map[string]string{
		platformcfg.KeyBigDataCloud:  cfg.GeoIP.BigDataCloudKey,
		platformcfg.KeyIPAPIPro:      cfg.GeoIP.IPAPIProKey,
		platformcfg.KeyIPAPICo:       cfg.GeoIP.IPAPICoKey,
		platformcfg.KeyIPInfo:        cfg.GeoIP.IPInfoToken,
		platformcfg.KeyIPGeolocation: cfg.GeoIP.IPGeolocationKey,
		platformcfg.KeyIPLocate:      cfg.GeoIP.IPLocateKey,
		platformcfg.KeyIP2Location:   cfg.GeoIP.IP2LocationKey,
		platformcfg.KeyIPBase:        cfg.GeoIP.IPBaseKey,
	}
	_ = store.GetJSON("geoip", &geoipCfg) // 若 DB 有记录则覆盖,否则保留 env 默认
	controller.ReloadGeoIPManager(geoipCfg)

	// AI: DB only(env 不支持 AI 配置)
	aiCfg := platformcfg.DefaultAIConfig()
	_ = store.GetJSON("ai", &aiCfg)
	controller.ReloadAIClient(aiCfg)

	// 对象存储(S3 / Cloudflare R2 / 阿里云 OSS)
	storageCfg := platformcfg.DefaultStorageConfig()
	_ = store.GetJSON("storage", &storageCfg)
	controller.ReloadStorageClient(storageCfg)

	// 启动运营商分类 worker(离线规则 + 异步 AI 评估 ASN/ISP)
	cls := classifier.New(database.DB, classifier.Options{
		HitThreshold:     5,
		BatchSize:        30,
		WorkerInterval:   5 * time.Minute,
		PendingThreshold: 50,
	})
	classifier.SetDefault(cls)
	cls.Start()
	go cls.BackfillCatalog()

	// 启动设备指纹分类 worker(异步 AI 识别设备型号 / 系统版本) + 启动时用内置词典回填已有未知设备
	dcls := deviceclassifier.New(database.DB, deviceclassifier.Options{
		HitThreshold:     3,
		BatchSize:        25,
		WorkerInterval:   5 * time.Minute,
		PendingThreshold: 30,
	})
	deviceclassifier.SetDefault(dcls)
	dcls.Start()
	go dcls.BackfillCatalog()

	// 启动 IP 黑名单服务(同步门禁 + 异步检测器)
	bl := blocklist.New(database.DB, database.Redis)
	blCfg := blocklist.DefaultConfig()
	_ = store.GetJSON("blocklist", &blCfg)
	bl.SetConfig(blCfg)
	blocklist.SetDefault(bl)
	bl.Start()

	// === 高并发优化层 ===
	// 1. clickbuffer:click_logs 异步批量写
	cb := clickbuffer.New(database.DB, clickbuffer.Options{
		Capacity:      50000,
		BatchSize:     500,
		FlushInterval: 1 * time.Second,
	})
	clickbuffer.SetDefault(cb)
	cb.Start()
	controller.StartGeoIPEnricher()

	// 2. linkcounter:total_clicks 内存累加 + 5s flush
	lc := linkcounter.New(database.DB, 5*time.Second)
	linkcounter.SetDefault(lc)
	lc.Start()

	// 3. linkcache:Link by short_code 两级缓存
	lkc := linkcache.New(database.DB, database.Redis, 1*time.Hour)
	linkcache.SetDefault(lkc)

	// 4. uvtracker:Redis SET 独立访客 + 日终聚合(写入走有界 worker 池)
	uvt := uvtracker.New(database.DB, database.Redis)
	uvtracker.SetDefault(uvt)
	uvt.Start()

	// 5. cloakcache:斗篷分组/规则/条件全量内存快照
	//    改造前每次跳转都要打 3 条 SQL 查斗篷(哪怕链接一条规则都没绑),
	//    现在每 30 秒全量重载一次,跳转热路径 0 次 DB 查询。
	//    管理端增删改会调 Invalidate 立即重载,保证后台操作所见即所得。
	ckc, err := cloakcache.New(database.DB, 30*time.Second)
	if err != nil {
		log.Fatalf("[demosite] 斗篷规则加载失败,拒绝以「斗篷全部失效」的状态启动: %v", err)
	}
	cloakcache.SetDefault(ckc)
	ckc.Start()

	// 6. rrcounter:roundrobin 轮询计数走内存原子自增,定期回写 links.rr_counter
	rrc := rrcounter.New(database.DB, 5*time.Second)
	rrcounter.SetDefault(rrc)
	rrc.Start()

	// 7. deltacounter:规则命中数合并回写,替掉热路径上的裸 goroutine + 逐次 UPDATE
	ruleClicks := deltacounter.New(database.DB, "routing_rules", "clicks", 5*time.Second)
	controller.SetRuleClickCounter(ruleClicks)
	ruleClicks.Start()

	cloakMatches := deltacounter.New(database.DB, "cloak_rules", "match_count", 5*time.Second)
	controller.SetCloakMatchCounter(cloakMatches)
	cloakMatches.Start()

	// Gin 引擎(release 模式已在 main 里设置)
	r := gin.Default()

	// 可信代理:只有从这些 IP 来的请求,gin 才会读 X-Forwarded-For 推断真实客户端 IP
	// 默认信任 127.0.0.1 / ::1 / RFC1918 私网(常见反代部署位置)
	// 生产可通过 TRUSTED_PROXIES 环境变量覆盖,逗号分隔
	if err := r.SetTrustedProxies(parseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))); err != nil {
		log.Fatalf("[security] SetTrustedProxies: %v", err)
	}

	// 真实 IP 检测器:自动识别 Cloudflare / Akamai / nginx 等 CDN 的特殊头
	// 默认 auto 模式开箱即用,生产可在后台 Settings → 网络与代理 切换
	// 兼容旧的 TRUSTED_PLATFORM env 作为初始值
	initialMode := networkMode(database.DB)
	if envMode := networkModeFromEnv(); envMode != "" {
		initialMode = envMode
	}
	detector := clientip.New(initialMode)
	clientip.SetDefault(detector)
	r.Use(detector.Middleware())
	// 从根源全局禁止中国大陆 IP 访问(短链分流器/安装包分发/像素/大屏/管理端全覆盖;本地回环与私网豁免)
	r.Use(middleware.BlockMainlandChina())
	// 协商 UA Client Hints (HTTPS 下引导 Android Chromium 主动上报真实设备型号与系统版本,突破 Android 10; K 冻结)
	r.Use(func(c *gin.Context) {
		c.Header("Accept-CH", "Sec-CH-UA-Model, Sec-CH-UA-Platform, Sec-CH-UA-Platform-Version, Sec-CH-UA-Mobile, Sec-CH-UA-Arch")
		c.Header("Permissions-Policy", "ch-ua-model=(self), ch-ua-platform-version=(self)")
		c.Next()
	})
	log.Printf("[security] real-ip detector mode = %s (mainland-CN root block active)", detector.Mode())

	// CORS:从 env CORS_ALLOWED_ORIGINS 读取白名单(逗号分隔)
	// 未设置时:dev 模式默认允许 localhost:9100(Vite),release 模式禁止跨域
	//
	// 例外:像素采集端点必须允许任意来源(广告主的落地页域名不可预知)
	// 所以命中 /api/c/*, /p/*, /pixel.js 的请求会直接返回 wildcard CORS
	allowedOrigins := parseAllowedOrigins(os.Getenv("CORS_ALLOWED_ORIGINS"), releaseMode)
	r.Use(func(c *gin.Context) {
		path := c.Request.URL.Path
		isPixelPath := strings.HasPrefix(path, "/api/c/") ||
			strings.HasPrefix(path, "/p/") ||
			path == "/pixel.js"
		isPublicPackageAPI := strings.HasPrefix(path, "/d/") &&
			(strings.HasSuffix(path, "/latest.json") ||
				strings.HasSuffix(path, "/releases.json") ||
				strings.HasSuffix(path, "/tauri.json"))

		if isPixelPath || isPublicPackageAPI {
			c.Header("Access-Control-Allow-Origin", "*")
			c.Header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Content-Type, Accept")
			c.Header("Access-Control-Max-Age", "86400")
			if c.Request.Method == "OPTIONS" {
				c.AbortWithStatus(204)
				return
			}
			c.Next()
			return
		}

		origin := c.GetHeader("Origin")
		if origin != "" && isOriginAllowed(origin, allowedOrigins) {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Credentials", "true")
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
		c.Header("Access-Control-Max-Age", "86400")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	// 注册路由
	router.Setup(r, database.DB)

	// 静态文件 + SPA 回退(与安装向导模式共用)
	mountStatic(r)

	// === 优雅停机:监听 SIGINT/SIGTERM,先停 HTTP 再 flush buffer ===
	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: r,
	}

	go func() {
		log.Printf("[demosite] 服务启动 :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[demosite] 启动失败: %v", err)
		}
	}()

	// 等待退出信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("[demosite] 收到退出信号,开始优雅停机...")

	// 1. 先停 HTTP server,拒绝新请求
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("[demosite] HTTP shutdown error: %v", err)
	}

	// 2. flush 所有内存 buffer 到 DB
	controller.StopGeoIPEnricher() // 先排空异步 GeoIP 补全池到 clickbuffer
	cb.Stop()                      // click_logs 残余 flush
	geoip.Default().Stop()         // 落库 L3 ip_geo_cache 残余并停止 L1 sweeper
	lc.Stop()                      // total_clicks 残余 flush
	ruleClicks.Stop()              // routing_rules.clicks 残余 flush
	cloakMatches.Stop()            // cloak_rules.match_count 残余 flush
	rrc.Stop()                     // rr_counter 最新值回写
	bl.Stop()
	dcls.Stop()
	cls.Stop()
	uvt.Stop() // 等 worker 把 UV 队列排空
	lkc.Stop() // linkcache sweeper 退出
	ckc.Stop() // cloakcache 定时重载退出

	log.Println("[demosite] 已优雅停机")
}

// parseAllowedOrigins 解析 CORS_ALLOWED_ORIGINS 环境变量
// 未设置时 dev 模式默认允许本地 Vite,release 模式默认空(必须显式配置)
func parseAllowedOrigins(env string, releaseMode bool) []string {
	if env == "" {
		if releaseMode {
			log.Println("[security] ⚠️ CORS_ALLOWED_ORIGINS 未设置,生产模式下所有跨域请求将被拒绝")
			return nil
		}
		return []string{
			"http://localhost:9100",
			"http://127.0.0.1:9100",
		}
	}
	parts := strings.Split(env, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// isOriginAllowed 精确匹配,避免子串绕过
func isOriginAllowed(origin string, allowed []string) bool {
	for _, a := range allowed {
		if a == "*" || a == origin {
			return true
		}
	}
	return false
}

// networkMode 从 platform_configs 读真实 IP 检测器的初始 mode
// 没存过就返回 auto
func networkMode(db *gorm.DB) clientip.Mode {
	store := platformcfg.New(db)
	var cfg struct {
		Mode string `json:"mode"`
	}
	if err := store.GetJSON("network", &cfg); err == nil && cfg.Mode != "" {
		return clientip.Mode(cfg.Mode)
	}
	return clientip.ModeAuto
}

// networkModeFromEnv 兼容旧的 TRUSTED_PLATFORM 环境变量
// (向后兼容,新部署建议在后台配置)
func networkModeFromEnv() clientip.Mode {
	switch strings.ToLower(os.Getenv("TRUSTED_PLATFORM")) {
	case "cloudflare", "cf":
		return clientip.ModeCloudflare
	case "akamai":
		return clientip.ModeAkamai
	case "nginx":
		return clientip.ModeNginx
	case "direct":
		return clientip.ModeDirect
	}
	return ""
}

// parseTrustedProxies 解析 TRUSTED_PROXIES 环境变量
// 未设置时返回默认值(localhost + RFC1918 私网),覆盖大多数反代场景
func parseTrustedProxies(env string) []string {
	if env == "" {
		return []string{
			"127.0.0.1",
			"::1",
			"10.0.0.0/8",
			"172.16.0.0/12",
			"192.168.0.0/16",
			"fc00::/7",
		}
	}
	parts := strings.Split(env, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// mountStatic 挂载前端静态资源 + SPA 回退。正常模式与安装向导模式共用,
// 保证安装页(同一个 SPA build 里的 /install 路由)在未安装时也能加载。
func mountStatic(r *gin.Engine) {
	// 优先 ./dist/,兼容 ./web/dist/
	distDir := filepath.Join(".", "dist")
	if _, err := os.Stat(distDir); err != nil {
		distDir = filepath.Join(".", "web", "dist")
	}
	if _, err := os.Stat(distDir); err != nil {
		return
	}
	r.Static("/assets", filepath.Join(distDir, "assets"))
	// NoRoute 兼顾两件事:
	// 1) Vue Router SPA 回退到 index.html(/dashboard /links /install 等)
	// 2) web/public/ 下任意根级文件直出(/logo-icon.png /favicon.png 等)
	r.NoRoute(func(c *gin.Context) {
		if c.Request.Method != "GET" && c.Request.Method != "HEAD" {
			c.Status(http.StatusNotFound)
			return
		}
		reqPath := c.Request.URL.Path
		if strings.Contains(reqPath, "..") {
			c.Status(http.StatusBadRequest)
			return
		}
		if reqPath != "/" {
			candidate := filepath.Join(distDir, filepath.Clean(reqPath))
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				c.File(candidate)
				return
			}
		}
		c.File(filepath.Join(distDir, "index.html"))
	})
}

// runInstallMode 网页安装向导模式:不连数据库,只提供安装接口 + 安装页。
// 完成安装后由 installer.Restart() 自我重启进入 runApp。
func runInstallMode(cfg *config.Config) {
	r := gin.New()
	r.Use(gin.Recovery())

	if err := r.SetTrustedProxies(parseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))); err != nil {
		log.Fatalf("[security] SetTrustedProxies: %v", err)
	}

	// 安装阶段以同源访问为主,给一个宽松 CORS 兜底
	r.Use(func(c *gin.Context) {
		if o := c.GetHeader("Origin"); o != "" {
			c.Header("Access-Control-Allow-Origin", o)
			c.Header("Vary", "Origin")
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	})

	ic := &controller.InstallController{Port: cfg.Port}
	r.GET("/api/install/status", ic.StatusInstall)
	r.POST("/api/install/test-db", ic.TestDB)
	r.POST("/api/install", ic.Install)

	mountStatic(r)

	srv := &http.Server{Addr: ":" + cfg.Port, Handler: r}
	log.Printf("[demosite] 安装向导已启动 :%s —— 浏览器打开站点按提示完成安装", cfg.Port)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("[demosite] 安装模式启动失败: %v", err)
	}
}
