package controller

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	mathrand "math/rand"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"demosite-api/database"
	"demosite-api/middleware"
	"demosite-api/model"
	"demosite-api/pkg/blocklist"
	"demosite-api/pkg/classifier"
	"demosite-api/pkg/clickbuffer"
	"demosite-api/pkg/clientip"
	"demosite-api/pkg/cloakcache"
	"demosite-api/pkg/cnblock"
	"demosite-api/pkg/deviceclassifier"
	"demosite-api/pkg/geoip"
	"demosite-api/pkg/linkcache"
	"demosite-api/pkg/linkcounter"
	"demosite-api/pkg/rrcounter"
	"demosite-api/pkg/stickiness"
	"demosite-api/pkg/uvtracker"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type RedirectController struct {
	DB *gorm.DB
}

var (
	distDirOnce sync.Once
	distDirVal  string
)

// staticDistDir 解析前端 dist 目录(与 main.mountStatic 一致:优先 ./dist,兼容 ./web/dist)。
// 只解析一次并缓存。
func staticDistDir() string {
	distDirOnce.Do(func() {
		d := filepath.Join(".", "dist")
		if _, err := os.Stat(d); err != nil {
			d = filepath.Join(".", "web", "dist")
		}
		distDirVal = d
	})
	return distDirVal
}

// Handle 短链跳转入口(高并发优化版)
//
// 关键性能保证:
//   - 0 同步 DB 读(全走 linkcache + classifier 内存缓存)
//   - 0 同步 DB 写(clickbuffer + linkcounter + uvtracker 全异步)
//   - 整条快路径在 ~ 数十微秒级完成,不被 AI/统计写入拖累
func (ctl *RedirectController) Handle(c *gin.Context) {
	code := c.Param("code")
	if code == "" {
		c.String(404, "Not Found")
		return
	}

	// 根级静态资源(/logo-icon.png /favicon.png /wordmark-demosite.svg 等)优先直出。
	// 短链路由 /:code 会先于 NoRoute 吃掉根级文件名,所以在这里兜:带扩展名(含 '.')
	// 的路径先当 dist 文件返回,是文件就直出;短码不含 '.',不触发 stat,热路径零开销。
	if strings.Contains(code, ".") {
		candidate := filepath.Join(staticDistDir(), filepath.Clean("/"+code))
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			c.File(candidate)
			return
		}
	}

	// 单段前端 SPA 控制台/公开壳路径(/login /dashboard /home /install 等)优先回落至 Hash 路由，
	// 绝不进入短链 CN 拦截、短码查询或 404 扫描封禁检测器。
	if middleware.IsReservedConsoleSegment(code) {
		target := "/#/" + strings.ToLower(code)
		if rawQ := c.Request.URL.RawQuery; rawQ != "" {
			target += "?" + rawQ
		}
		c.Redirect(http.StatusFound, target)
		return
	}

	// === 第零道门:从根源禁止中国大陆 IP 访问短链分流器 ===
	clientIP := clientip.Get(c)
	if cnblock.IsMainlandChinaRequest(clientIP, clientip.TrustedCFCountry(c)) {
		c.String(http.StatusForbidden, "")
		return
	}

	// === 第一道门:IP 黑名单门禁(纯内存,纳秒级)===
	if bl := blocklist.Default(); bl != nil {
		if hit := bl.Check(clientIP); hit.Blocked {
			bl.RecordHit(hit.Entry.ID)
			c.String(http.StatusForbidden, "")
			return
		}
	}

	// === 第二步:从 link cache 拿 Link + Rules(L1 内存 → L2 Redis → DB)===
	cache := linkcache.Default()
	var cached *linkcache.Cached
	if cache != nil {
		cached = cache.GetByCode(c.Request.Context(), code)
	} else {
		// 极端情况下 cache 还没初始化,直接走 DB
		var link model.Link
		if ctl.DB.Where("short_code = ?", code).First(&link).Error == nil {
			var rules []model.RoutingRule
			if err := ctl.DB.Where("link_id = ? AND is_active = ?", link.ID, true).
				Order("id ASC").Find(&rules).Error; err != nil {
				// 规则查不出来就只用主 URL,不能当成"没有分流规则"静默处理
				log.Printf("[redirect] code=%s 加载分流规则失败,回退到主 URL: %v", code, err)
				rules = nil
			}
			cached = &linkcache.Cached{Link: link, Rules: rules}
		}
	}

	if cached == nil {
		// 短码不存在 → 喂给 detector(404 spam),立即 404
		if bl := blocklist.Default(); bl != nil {
			bl.Observe(blocklist.Observation{IP: clientIP, ShortCode: code, LinkFound: false})
		}
		c.String(404, "Not Found")
		return
	}

	link := cached.Link
	rules := cached.Rules

	if link.Status != "active" {
		c.String(403, "Link is not active")
		return
	}

	// === 第三步:收集访客信息(按斗篷需求分级:无需 GeoIP 时仅读本地缓存,零外部 HTTP 阻塞)===
	visitor, needsAsyncGeoIP := ctl.collectVisitorInfo(c, &link)

	// === 第四步:斗篷规则评估(全内存快照,0 次 DB 查询)===
	cloakAction, cloakURL, cloakRuleID := ctl.evaluateCloakRules(visitor, &link)
	if cloakAction != "" {
		// 命中 cloak 规则 → 喂 blocklist detector(异步)
		if bl := blocklist.Default(); bl != nil {
			bl.Observe(blocklist.Observation{
				IP:        clientIP,
				ShortCode: code,
				LinkFound: true,
				CloakHit:  true,
			})
		}
		switch cloakAction {
		case "show_safe":
			ctl.bufferClick(link, visitor, nil, cloakRuleID, "", needsAsyncGeoIP)
			c.Redirect(http.StatusFound, cloakURL)
			return
		case "block":
			ctl.bufferClick(link, visitor, nil, cloakRuleID, "", needsAsyncGeoIP)
			c.String(403, "Access Denied")
			return
		case "redirect":
			ctl.bufferClick(link, visitor, nil, cloakRuleID, "", needsAsyncGeoIP)
			c.Redirect(http.StatusFound, cloakURL)
			return
		case "show_offer":
			// 继续走正常分流流程
		}
	}

	// === 第五步:分流选择 ===
	targetURL := link.OriginalUrl
	var routingRuleID *uint

	if len(rules) > 0 {
		var selectedURL string
		var ruleID uint

		// 粘性分流(Redis O(1))
		useSticky := link.StickyEnabled && len(rules) > 1 && database.Redis != nil
		if useSticky {
			if stickyID := stickiness.Get(c.Request.Context(), database.Redis, link.ID, visitor.IP); stickyID != 0 {
				for _, r := range rules {
					if r.ID == stickyID {
						selectedURL = r.TargetUrl
						ruleID = r.ID
						break
					}
				}
			}
		}

		if selectedURL == "" {
			selectedURL, ruleID = ctl.selectTarget(&link, rules)
			if useSticky && selectedURL != "" {
				stickiness.Set(c.Request.Context(), database.Redis, link.ID, visitor.IP, ruleID)
			}
		}

		if selectedURL != "" {
			targetURL = selectedURL
			routingRuleID = &ruleID
			// 规则点击数:内存累加 + 定期合并回写,不再每次点击起一个 goroutine 打 DB
			if rc := ruleClickCounter(); rc != nil {
				rc.Incr(ruleID)
			} else {
				go func(id uint) {
					if err := ctl.DB.Model(&model.RoutingRule{}).Where("id = ?", id).
						UpdateColumn("clicks", gorm.Expr("clicks + 1")).Error; err != nil {
						log.Printf("[redirect] 兜底更新分流规则点击数失败 rule=%d: %v", id, err)
					}
				}(ruleID)
			}
		}
	}

	// === 第六步:生成 click_id(用于像素转化与本站安装包分发全链路归因)===
	// 格式 "{short_code}_{8 hex}" → 像素采集与本站 /d/<slug> 落地页/安装器均可直接解析并串联访客旅程
	// 仅在短链绑定了像素任务，或目标 URL 确系本站 /d/<slug> 分发路由时注入 nx_cid（严禁污染含 /d/ 的第三方外部 URL）
	clickID := ""
	if link.PixelTaskID != nil || isInternalPackageDistURL(targetURL, c.Request.Host) {
		clickID = generateClickID(link.ShortCode)
		targetURL = appendNxCid(targetURL, clickID)
	}

	// === 第七步:统计写入(全异步)===
	ctl.bufferClick(link, visitor, routingRuleID, cloakRuleID, clickID, needsAsyncGeoIP)

	// 喂 blocklist detector
	if bl := blocklist.Default(); bl != nil {
		bl.Observe(blocklist.Observation{
			IP:        clientIP,
			ShortCode: code,
			LinkFound: true,
			CloakHit:  cloakRuleID != nil,
		})
	}

	// === 第八步:302 跳转(全程 0 同步 DB 操作)===
	c.Redirect(http.StatusFound, targetURL)
}

// generateClickID "{short_code}_{8 hex chars}"
// 8 hex = 4 字节 = 2^32 空间,单链接日千万点击仍极低碰撞概率
func generateClickID(shortCode string) string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return shortCode + "_" + hex.EncodeToString(b)
}

// isInternalPackageDistURL 严格判断 targetURL 是否指向本站 /d/<slug> 应用分发路由，
// 防止将 Google Docs/Drive 等含 "/d/" 路径段的第三方外部链接误判为本站落地页而注入 nx_cid。
func isInternalPackageDistURL(rawURL, reqHost string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	if !strings.HasPrefix(u.Path, "/d/") {
		return false
	}
	slugPart := strings.Trim(strings.TrimPrefix(u.Path, "/d/"), "/")
	if slugPart == "" {
		return false
	}
	// 相对路径（无 Host）直接属于本站
	if u.Host == "" {
		return true
	}
	// 绝对 URL 仅在 Host 与当前服务 Host 一致时视为本站
	reqHost = strings.TrimSpace(reqHost)
	return reqHost != "" && strings.EqualFold(u.Host, reqHost)
}

// appendNxCid 把 nx_cid 加到目标 URL 的查询串中
// 用标准库 url.Parse 避免破坏已有锚点/参数
func appendNxCid(rawURL, clickID string) string {
	if rawURL == "" || clickID == "" {
		return rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		// URL 格式不规范时做字符串级兜底
		sep := "?"
		if strings.Contains(rawURL, "?") {
			sep = "&"
		}
		return rawURL + sep + "nx_cid=" + url.QueryEscape(clickID)
	}
	q := u.Query()
	q.Set("nx_cid", clickID)
	u.RawQuery = q.Encode()
	return u.String()
}

// === 异步 GeoIP 点击日志补全池 ===
// 当短链无需同步 GeoIP(未绑斗篷/斗篷不查地理字段/仅查 country 且 CF-IPCountry 已命中)时,
// 跳转热路径在 ~1ms 内直接 302 返回,由本固定 worker 池在后台补齐 ClickLog 的地理/运营商信息
// 并回填 L1/L2/L3 缓存后再推入 clickbuffer,兼顾极速跳转与访客日志完整度。
type geoEnrichJob struct {
	entry         model.ClickLog
	highPrecision bool
	fallbackDB    *gorm.DB
}

type clickGeoEnricher struct {
	ch       chan geoEnrichJob
	stopCh   chan struct{}
	wg       sync.WaitGroup
	stopOnce sync.Once
}

var (
	enricherMu      sync.RWMutex
	defaultEnricher *clickGeoEnricher
)

// StartGeoIPEnricher 启动后台点击日志异步 GeoIP 补全池(main.go 启动时调用)
func StartGeoIPEnricher() {
	enricherMu.Lock()
	defer enricherMu.Unlock()
	if defaultEnricher != nil {
		return
	}
	e := &clickGeoEnricher{
		ch:     make(chan geoEnrichJob, 4096),
		stopCh: make(chan struct{}),
	}
	const workers = 16
	for i := 0; i < workers; i++ {
		e.wg.Add(1)
		go e.worker()
	}
	defaultEnricher = e
	log.Printf("[geoip-enricher] started: workers=%d queue=%d", workers, cap(e.ch))
}

// StopGeoIPEnricher 优雅停机:排空剩余任务后再交由 clickbuffer 统一落库
func StopGeoIPEnricher() {
	enricherMu.Lock()
	e := defaultEnricher
	defaultEnricher = nil
	enricherMu.Unlock()
	if e == nil {
		return
	}
	e.stopOnce.Do(func() {
		close(e.stopCh)
		e.wg.Wait()
		log.Println("[geoip-enricher] stopped")
	})
}

func getGeoIPEnricher() *clickGeoEnricher {
	enricherMu.RLock()
	e := defaultEnricher
	enricherMu.RUnlock()
	return e
}

func (e *clickGeoEnricher) enqueue(job geoEnrichJob) bool {
	select {
	case <-e.stopCh:
		return false
	default:
	}
	select {
	case e.ch <- job:
		return true
	default:
		return false
	}
}

func (e *clickGeoEnricher) worker() {
	defer e.wg.Done()
	process := func(job geoEnrichJob) {
		if info, err := geoip.Default().LookupWithBudget(job.entry.IP, job.highPrecision, 2500*time.Millisecond); err == nil && info != nil {
			if info.Country != "" {
				job.entry.Country = info.Country
			}
			job.entry.Region = info.Region
			job.entry.City = info.City
			job.entry.ISP = info.ISP
			job.entry.ASN = info.ASN
			job.entry.IPType = info.IPType

			if cls := classifier.Default(); cls != nil && info.ASN != "" {
				if r := cls.Lookup(info.ASN); r.Found {
					job.entry.IPType = r.Category
				}
				cls.RecordHit(classifier.LookupInput{
					ASN:     info.ASN,
					ISP:     info.ISP,
					Org:     info.Org,
					Country: info.Country,
				})
			}
		}
		pushClickLog(job.fallbackDB, job.entry)
	}

	for {
		select {
		case <-e.stopCh:
			// 停机时不再做慢速外部 HTTP,把队列中未处理的日志立即直接推入 clickbuffer 落库
			for {
				select {
				case job := <-e.ch:
					pushClickLog(job.fallbackDB, job.entry)
				default:
					return
				}
			}
		case job := <-e.ch:
			process(job)
		}
	}
}

func pushClickLog(db *gorm.DB, entry model.ClickLog) {
	if buf := clickbuffer.Default(); buf != nil {
		buf.Push(entry)
		return
	}
	if db == nil {
		return
	}
	clickbuffer.SanitizeClickLog(&entry)
	go func() {
		if err := db.Create(&entry).Error; err != nil {
			log.Printf("[redirect] 兜底写 click_log 失败 link=%d: %v", entry.LinkID, err)
		}
	}()
}

// bufferClick 异步记录点击 + 计数器累加 + UV 追踪
// 全部走内存 channel / Redis 命令,几十纳秒返回
func (ctl *RedirectController) bufferClick(link model.Link, v visitorInfo, routingRuleID, cloakRuleID *uint, clickID string, needsAsyncGeoIP bool) {
	// 1. 构造完整 click_log,所有字段都从 visitorInfo 直取
	logEntry := model.ClickLog{
		LinkID:            link.ID,
		ShortCode:         link.ShortCode,
		IP:                v.IP,
		Country:           v.Country,
		Region:            v.Region,
		City:              v.City,
		ISP:               v.ISP,
		ASN:               v.ASN,
		IPType:            v.IPType,
		Device:            v.Device,
		DeviceBrand:       v.DeviceBrand,
		DeviceModel:       v.DeviceModel,
		DevicePriceTier:   v.DevicePriceTier,
		DeviceReleaseYear: v.DeviceReleaseYear,
		Browser:           v.Browser,
		OS:                v.OS,
		OSVersion:         v.OSVersion,
		Referrer:          v.Referrer,
		ReferrerType:      v.ReferrerType,
		RuleID:            routingRuleID,
		CloakRuleID:       cloakRuleID,
		ClickID:           clickID,
		UserAgent:         truncate(v.UserAgent, 500),
		AcceptLanguage:    truncate(v.RawAcceptLanguage, 120),
		CreatedAt:         time.Now(),
	}

	enqueued := false
	if needsAsyncGeoIP && v.IP != "" && !geoip.IsPrivateIP(v.IP) {
		if enr := getGeoIPEnricher(); enr != nil {
			enqueued = enr.enqueue(geoEnrichJob{
				entry:         logEntry,
				highPrecision: link.IPHighPrecision,
				fallbackDB:    ctl.DB,
			})
		}
	}
	if !enqueued {
		pushClickLog(ctl.DB, logEntry)
	}

	// 2. total_clicks 走内存计数器,定期 flush
	if cnt := linkcounter.Default(); cnt != nil {
		cnt.Incr(link.ID)
	} else {
		// fallback: 直接异步 update
		go ctl.DB.Model(&model.Link{}).Where("id = ?", link.ID).
			UpdateColumn("total_clicks", gorm.Expr("total_clicks + 1"))
	}

	// 3. unique visitor 用 Redis SET 去重
	//    走固定 worker 池的有界队列,不再每次点击 spawn 一个 goroutine
	if uvt := uvtracker.Default(); uvt != nil {
		uvt.TrackAsync(link.ID, v.IP)
	}
}

// === 访客信息 ===

type visitorInfo struct {
	IP                string
	Country           string // ISO-2 代码
	CountryName       string
	Region            string
	City              string
	ISP               string
	ASN               string
	IPType            string // residential / datacenter / mobile / proxy / tor / hosting / local
	IsProxy           bool
	IsVPN             bool
	IsTor             bool
	Device            string // phone / desktop / tablet (AI 命中后用 AI 值)
	DeviceModel       string // AI 识别的型号 e.g. "vivo X30"
	DeviceBrand       string // e.g. "vivo"
	DevicePriceTier   string // ultra / flagship / upper_mid / mid / entry
	DeviceReleaseYear int
	Browser           string
	OS                string // Android / iOS / Windows / macOS / Linux
	OSVersion         string // 13 / 17.0 / 11 / 14.4
	Referrer          string
	ReferrerType      string
	UserAgent         string
	Language          string // 解析后的主语言代码,如 "zh-CN"
	RawAcceptLanguage string // 完整 Accept-Language 头,用于详情展示
	QueryParams       map[string][]string
}

// extractCFCountry 从 Cloudflare 边缘注入的 CF-IPCountry 头提取合法 ISO-2 国家码。
// 安全不变量(Fail-Closed):仅当全局网络模式显式配置为 ModeCloudflare 且同时存在 CF-Connecting-IP 时才采信,
// 防止直连/Nginx/Auto 模式下攻击者伪造 CF-Connecting-IP + CF-IPCountry 头绕过国家斗篷规则。
func extractCFCountry(c *gin.Context) string {
	d := clientip.Default()
	if d == nil || d.Mode() != clientip.ModeCloudflare {
		return ""
	}
	if c == nil || strings.TrimSpace(c.GetHeader("CF-Connecting-IP")) == "" {
		return ""
	}
	cc := strings.ToUpper(strings.TrimSpace(c.GetHeader("CF-IPCountry")))
	if len(cc) != 2 || cc == "XX" || cc == "T1" {
		return ""
	}
	if cc[0] < 'A' || cc[0] > 'Z' || cc[1] < 'A' || cc[1] > 'Z' {
		return ""
	}
	return cc
}

// redirectGeoBudget 跳转热路径同步 GeoIP 查询的硬总耗时上限(避免串行外部请求拖慢跳转)
const redirectGeoBudget = 1500 * time.Millisecond

func (ctl *RedirectController) collectVisitorInfo(c *gin.Context, link *model.Link) (visitorInfo, bool) {
	ua := c.GetHeader("User-Agent")
	ref := c.GetHeader("Referer")
	rawLang := c.GetHeader("Accept-Language")
	ip := clientip.Get(c)

	v := visitorInfo{
		IP:                ip,
		Device:            detectDevice(ua),
		Browser:           detectBrowser(ua),
		OS:                detectOS(ua),
		Referrer:          ref,
		ReferrerType:      classifyReferrer(ref),
		UserAgent:         ua,
		Language:          parseLanguage(rawLang),
		RawAcceptLanguage: rawLang,
	}

	highPrecision := true
	var cloakGroupID *uint
	if link != nil {
		highPrecision = link.IPHighPrecision
		cloakGroupID = link.CloakGroupID
	}

	// 判定该短链的斗篷评估是否需要同步 GeoIP(cloakcache 未就绪时 Fail-Closed 视为 GeoIPFull)
	geoNeed := cloakcache.GeoIPFull
	needQueryParams := true
	if cc := cloakcache.Default(); cc != nil {
		geoNeed = cc.GeoIPRequirement(cloakGroupID)
		needQueryParams = cc.NeedsQueryParams()
	}
	if needQueryParams && c != nil && c.Request != nil && c.Request.URL != nil && c.Request.URL.RawQuery != "" {
		rawQ := c.Request.URL.Query()
		if len(rawQ) > 0 {
			v.QueryParams = make(map[string][]string, len(rawQ))
			for k, vals := range rawQ {
				lk := strings.ToLower(strings.TrimSpace(k))
				if lk == "" || len(vals) == 0 {
					continue
				}
				v.QueryParams[lk] = append(v.QueryParams[lk], vals...)
			}
		}
	}

	// 1. 先走纯本地缓存(L1 内存 → L2 Redis → L3 MySQL, <0.5ms, 永不打外部 API)
	mgr := geoip.Default()
	info, hit := mgr.LookupCacheOnlyWithPrecision(ip, highPrecision)
	needsAsyncGeoIP := false

	if !hit {
		cfCountry := extractCFCountry(c)
		switch {
		case geoNeed == cloakcache.GeoIPNone:
			// 无斗篷地理条件:立即放行跳转,GeoIP 交由后台补全池异步填充日志与缓存
			info = &geoip.IPInfo{IP: ip, Country: cfCountry, IPType: "unknown"}
			needsAsyncGeoIP = true
		case geoNeed == cloakcache.GeoIPCountryOnly && cfCountry != "":
			// 斗篷仅判国家且 Cloudflare 边缘已提供国家码:0ms 满足斗篷,后台异步补全完整 GeoIP
			info = &geoip.IPInfo{IP: ip, Country: cfCountry, IPType: "unknown"}
			needsAsyncGeoIP = true
		default:
			// 斗篷需完整地理/IP性质(或无 CF 国家头):同步查询,但受总预算与熔断器保护
			looked, err := mgr.LookupWithBudget(ip, highPrecision, redirectGeoBudget)
			if err == nil && looked != nil {
				info = looked
			} else {
				info = &geoip.IPInfo{IP: ip, Country: cfCountry, IPType: "unknown"}
			}
		}
	}

	v.Country = info.Country
	v.CountryName = info.CountryName
	v.Region = info.Region
	v.ASN = info.ASN
	v.City = info.City
	v.ISP = info.ISP
	v.IPType = info.IPType
	v.IsProxy = info.IsProxy
	v.IsVPN = info.IsVPN
	v.IsTor = info.IsTor

	// === 运营商 AI 分类(快路径同步查 + 慢路径异步学习)===
	if cls := classifier.Default(); cls != nil && info.ASN != "" {
		result := cls.Lookup(info.ASN)
		if result.Found {
			v.IPType = result.Category
		}
		cls.RecordHit(classifier.LookupInput{
			ASN:     info.ASN,
			ISP:     info.ISP,
			Org:     info.Org,
			Country: info.Country,
		})
	}

	// === 设备分类(Client Hints + 内置 45k/444 机型词典 + AI 分类库, 0ms 同步快路径)===
	hints := deviceclassifier.ParseHeaderHints(c.GetHeader)
	applyDeviceRes := func(dr deviceclassifier.LookupResult) {
		if !dr.Found {
			return
		}
		if dr.Category != "" {
			// 与既有斗篷/报表契约统一: 手机类别在访客/日志层保持 "mobile"（斗篷匹配亦双向兼容 phone<->mobile）
			if dr.Category == model.DeviceCategoryPhone {
				v.Device = "mobile"
			} else {
				v.Device = geoip.TruncateRunes(dr.Category, 20)
			}
		}
		if dr.OS != "" {
			v.OS = geoip.TruncateRunes(dr.OS, 50)
		}
		if dr.OSVersion != "" {
			v.OSVersion = geoip.TruncateRunes(dr.OSVersion, 30)
		}
		if dr.Brand != "" {
			v.DeviceBrand = geoip.TruncateRunes(dr.Brand, 60)
		}
		if dr.DeviceName != "" {
			v.DeviceModel = geoip.TruncateRunes(dr.DeviceName, 160)
		} else if dr.Model != "" {
			v.DeviceModel = geoip.TruncateRunes(dr.Model, 160)
		}
		if dr.PriceTier != "" {
			v.DevicePriceTier = geoip.TruncateRunes(dr.PriceTier, 20)
		}
		if dr.ReleaseYear > 0 {
			v.DeviceReleaseYear = dr.ReleaseYear
		}
	}
	if dc := deviceclassifier.Default(); dc != nil && (ua != "" || hints.Model != "") {
		applyDeviceRes(dc.LookupWithHints(ua, hints))
		dc.RecordHitWithHints(ua, hints)
	} else if ua != "" || hints.Model != "" {
		applyDeviceRes(deviceclassifier.Resolve(ua, hints))
	}
	return v, needsAsyncGeoIP
}

// === 斗篷过滤引擎 ===

// evaluateCloakRules 斗篷评估入口。
//
// 走 cloakcache 内存快照:0 次 DB 查询。命中计数也不再同步 UPDATE,
// 改成内存合并每 5 秒回写一次。
func (ctl *RedirectController) evaluateCloakRules(v visitorInfo, link *model.Link) (string, string, *uint) {
	cache := cloakcache.Default()
	if cache == nil {
		// 缓存尚未初始化(极端情况)→ 退回 DB 查询路径。
		// 斗篷是过滤/风控功能,宁可慢也不能静默失效。
		return ctl.evaluateCloakRulesDB(v, link)
	}

	var groupID *uint
	if link != nil {
		groupID = link.CloakGroupID
	}

	cv := cloakcache.Visitor{
		IP:              v.IP,
		Country:         v.Country,
		Region:          v.Region,
		City:            v.City,
		ISP:             v.ISP,
		ASN:             v.ASN,
		IPType:          v.IPType,
		Device:          v.Device,
		DeviceBrand:     v.DeviceBrand,
		DeviceModel:     v.DeviceModel,
		DevicePriceTier: v.DevicePriceTier,
		Browser:         v.Browser,
		OS:              v.OS,
		OSVersion:       v.OSVersion,
		Language:        v.Language,
		Referrer:        v.Referrer,
		UserAgent:       v.UserAgent,
		QueryParams:     v.QueryParams,
		Now:             time.Now().UTC(),
	}
	// 只有确实存在 crawler 类型条件时才解析 UA,省掉热路径上的无谓字符串扫描
	if cache.NeedsCrawler() {
		cv.Crawler = detectCrawler(v.UserAgent)
	}

	action, url, ruleID := cache.Match(groupID, &cv)
	if ruleID != nil {
		if mc := cloakMatchCounter(); mc != nil {
			mc.Incr(*ruleID)
		} else {
			go ctl.DB.Model(&model.CloakRule{}).Where("id = ?", *ruleID).
				UpdateColumn("match_count", gorm.Expr("match_count + 1"))
		}
	}
	return action, url, ruleID
}

// evaluateCloakRulesDB 改造前的 DB 版斗篷评估,仅在 cloakcache 未就绪时兜底。
func (ctl *RedirectController) evaluateCloakRulesDB(v visitorInfo, link *model.Link) (string, string, *uint) {
	// 收集候选分组:该链接绑定的分组 + 所有全局分组
	var groups []model.CloakGroup
	q := ctl.DB.Where("is_active = ?", true)
	if link != nil && link.CloakGroupID != nil {
		q = q.Where("is_global = ? OR id = ?", true, *link.CloakGroupID)
	} else {
		q = q.Where("is_global = ?", true)
	}
	if err := q.Order("priority ASC, id ASC").Find(&groups).Error; err != nil {
		// 这里就是改造前最危险的一处:错误被吞掉 → groups 为空 → 斗篷按"不命中"
		// 放行,过滤功能在数据库压力大时静默失效。现在至少要吼出来。
		log.Printf("[redirect] !! 斗篷分组查询失败,本次请求未经斗篷过滤: %v", err)
		return "", "", nil
	}
	if len(groups) == 0 {
		return "", "", nil
	}

	groupIDs := make([]uint, 0, len(groups))
	for _, g := range groups {
		groupIDs = append(groupIDs, g.ID)
	}

	// 按组顺序加载规则,组内按 priority 排
	var rules []model.CloakRule
	if err := ctl.DB.Preload("Conditions").
		Where("is_active = ? AND group_id IN ?", true, groupIDs).
		Order("group_id ASC, priority ASC, id ASC").
		Find(&rules).Error; err != nil {
		log.Printf("[redirect] !! 斗篷规则查询失败,本次请求未经斗篷过滤: %v", err)
		return "", "", nil
	}

	var groupID *uint
	if link != nil {
		groupID = link.CloakGroupID
	}
	cv := cloakcache.Visitor{
		IP:              v.IP,
		Country:         v.Country,
		Region:          v.Region,
		City:            v.City,
		ISP:             v.ISP,
		ASN:             v.ASN,
		IPType:          v.IPType,
		Device:          v.Device,
		DeviceBrand:     v.DeviceBrand,
		DeviceModel:     v.DeviceModel,
		DevicePriceTier: v.DevicePriceTier,
		Browser:         v.Browser,
		OS:              v.OS,
		OSVersion:       v.OSVersion,
		Language:        v.Language,
		Referrer:        v.Referrer,
		UserAgent:       v.UserAgent,
		Crawler:         detectCrawler(v.UserAgent),
		QueryParams:     v.QueryParams,
		Now:             time.Now().UTC(),
	}
	action, targetURL, ruleID := cloakcache.NewFromMemory(groups, rules).Match(groupID, &cv)
	if ruleID != nil {
		if err := ctl.DB.Model(&model.CloakRule{}).Where("id = ?", *ruleID).
			UpdateColumn("match_count", gorm.Expr("match_count + 1")).Error; err != nil {
			log.Printf("[redirect] 斗篷命中计数更新失败 rule=%d: %v", *ruleID, err)
		}
		return action, targetURL, ruleID
	}
	return "", "", nil
}

func (ctl *RedirectController) matchAllConditions(conditions []model.CloakCondition, v visitorInfo) bool {
	if len(conditions) == 0 {
		return false
	}

	for _, cond := range conditions {
		if !matchCondition(cond, v) {
			return false // AND 逻辑
		}
	}
	return true
}

func matchCondition(cond model.CloakCondition, v visitorInfo) bool {
	var target string
	switch cond.Type {
	case "country":
		target = v.Country
	case "device":
		target = v.Device
	case "device_model":
		target = v.DeviceModel
	case "device_brand":
		target = v.DeviceBrand
	case "browser":
		target = v.Browser
	case "os":
		target = v.OS
	case "os_version":
		target = v.OSVersion
	case "language":
		target = v.Language
	case "referer":
		target = v.Referrer
	case "crawler":
		target = detectCrawler(v.UserAgent)
	case "ip_type":
		target = v.IPType
	case "isp":
		target = v.ISP
	case "region":
		target = v.Region
	case "city":
		target = v.City
	default:
		return true
	}

	found := matchConditionValuesWithSynonyms(cond.Type, cond.Values, target)

	if cond.Operator == "include" {
		return found
	}
	return !found // exclude
}

func matchConditionValuesWithSynonyms(condType string, values []string, target string) bool {
	lowTarget := strings.ToLower(strings.TrimSpace(target))
	if lowTarget == "" {
		return false
	}
	for _, raw := range values {
		val := strings.ToLower(strings.TrimSpace(raw))
		if val == "" {
			continue
		}
		if strings.Contains(lowTarget, val) {
			return true
		}
		switch condType {
		case "device":
			if (lowTarget == "phone" && val == "mobile") || (lowTarget == "mobile" && val == "phone") {
				return true
			}
		case "ip_type":
			if (lowTarget == "hosting" && val == "datacenter") || (lowTarget == "datacenter" && val == "hosting") {
				return true
			}
		}
	}
	return false
}

// === 分流选择 ===

// selectTarget 根据 link.SplitMode 选择目标 URL
//
//	weighted   — 按权重加权随机(默认)
//	roundrobin — 原子计数器循环轮询
//	random     — 均匀随机
func (ctl *RedirectController) selectTarget(link *model.Link, rules []model.RoutingRule) (string, uint) {
	// 单目标快捷路径
	if len(rules) == 1 {
		return rules[0].TargetUrl, rules[0].ID
	}

	switch link.SplitMode {
	case "roundrobin":
		// 内存原子自增,取模决定命中索引。
		//
		// 改造前是 UPDATE + SELECT 两条 SQL:热路径两次 DB 往返,而且两条语句
		// 之间不是原子的 —— 并发请求可能读到同一个 rr_counter,轮询会退化。
		// 现在用进程内 atomic,单实例内严格递增,反而比原来准;计数值由
		// rrcounter 每 5 秒回写一次 links.rr_counter,重启后接着数。
		var n int64
		if rr := rrcounter.Default(); rr != nil {
			n = rr.Next(link.ID, link.RRCounter)
		} else {
			// 兜底:计数器未初始化时退回原来的 DB 路径
			if err := ctl.DB.Model(link).
				UpdateColumn("rr_counter", gorm.Expr("rr_counter + 1")).Error; err != nil {
				log.Printf("[redirect] rr_counter 自增失败 link=%d: %v", link.ID, err)
			}
			var fresh model.Link
			if err := ctl.DB.Select("rr_counter").First(&fresh, link.ID).Error; err != nil {
				log.Printf("[redirect] rr_counter 回读失败 link=%d,退化为首个目标: %v", link.ID, err)
				return rules[0].TargetUrl, rules[0].ID
			}
			n = fresh.RRCounter
		}
		idx := int((n - 1) % int64(len(rules)))
		if idx < 0 {
			idx = 0
		}
		return rules[idx].TargetUrl, rules[idx].ID

	case "random":
		idx := mathrand.Intn(len(rules))
		return rules[idx].TargetUrl, rules[idx].ID

	default: // "weighted"
		return selectByWeight(rules)
	}
}

// selectByWeight 加权随机选择
func selectByWeight(rules []model.RoutingRule) (string, uint) {
	totalWeight := 0
	for _, r := range rules {
		totalWeight += r.Weight
	}
	if totalWeight <= 0 {
		return rules[0].TargetUrl, rules[0].ID
	}

	roll := mathrand.Intn(totalWeight)
	cumulative := 0
	for _, r := range rules {
		cumulative += r.Weight
		if roll < cumulative {
			return r.TargetUrl, r.ID
		}
	}
	return rules[len(rules)-1].TargetUrl, rules[len(rules)-1].ID
}

// === UA 解析辅助 ===

func detectDevice(ua string) string {
	ua = strings.ToLower(ua)
	if strings.Contains(ua, "mobile") || strings.Contains(ua, "android") || strings.Contains(ua, "iphone") {
		return "mobile"
	}
	if strings.Contains(ua, "ipad") || strings.Contains(ua, "tablet") {
		return "tablet"
	}
	return "desktop"
}

func detectBrowser(ua string) string {
	low := strings.ToLower(ua)
	switch {
	// 国产 / 特殊内核浏览器放前面,避免被 Chrome 兜底吃掉
	case strings.Contains(low, "micromessenger"):
		return "WeChat"
	case strings.Contains(low, " qq/") || strings.Contains(low, "qqbrowser"):
		return "QQ"
	case strings.Contains(low, "ucbrowser") || strings.Contains(low, "ucweb"):
		return "UC"
	case strings.Contains(low, "baiduboxapp") || strings.Contains(low, "baidubrowser"):
		return "Baidu"
	case strings.Contains(low, "samsungbrowser"):
		return "Samsung Internet"
	case strings.Contains(low, "brave"):
		return "Brave"
	case strings.Contains(low, "vivaldi"):
		return "Vivaldi"
	case strings.Contains(low, "yabrowser"):
		return "Yandex"
	case strings.Contains(low, "arc/"):
		return "Arc"
	case strings.Contains(low, "duckduckgo"):
		return "DuckDuckGo"
	case strings.Contains(low, "whale"):
		return "Whale"
	case strings.Contains(low, "crios"):
		return "Chrome"
	case strings.Contains(low, "fxios"):
		return "Firefox"
	case strings.Contains(low, "edg/") || strings.Contains(low, "edga/") || strings.Contains(low, "edgios/"):
		return "Edge"
	case strings.Contains(low, "opr/") || strings.Contains(low, "opera"):
		return "Opera"
	case strings.Contains(low, "chrome") && !strings.Contains(low, "chromium"):
		return "Chrome"
	case strings.Contains(low, "chromium"):
		return "Chromium"
	case strings.Contains(low, "firefox"):
		return "Firefox"
	case strings.Contains(low, "safari"):
		return "Safari"
	default:
		return "Other"
	}
}

func detectOS(ua string) string {
	ua = strings.ToLower(ua)
	switch {
	case strings.Contains(ua, "windows"):
		return "Windows"
	case strings.Contains(ua, "mac os"):
		return "macOS"
	case strings.Contains(ua, "iphone") || strings.Contains(ua, "ipad"):
		return "iOS"
	case strings.Contains(ua, "android"):
		return "Android"
	case strings.Contains(ua, "linux"):
		return "Linux"
	default:
		return "Other"
	}
}

func detectCrawler(ua string) string {
	ua = strings.ToLower(ua)
	switch {
	case strings.Contains(ua, "googlebot"):
		return "googlebot"
	case strings.Contains(ua, "bingbot"):
		return "bingbot"
	case strings.Contains(ua, "facebookexternalhit"):
		return "facebookbot"
	case strings.Contains(ua, "twitterbot"):
		return "twitterbot"
	case strings.Contains(ua, "bot") || strings.Contains(ua, "crawl") || strings.Contains(ua, "spider"):
		return "other"
	default:
		return ""
	}
}

func classifyReferrer(ref string) string {
	if ref == "" {
		return "direct"
	}
	ref = strings.ToLower(ref)
	social := []string{"facebook", "twitter", "instagram", "linkedin", "tiktok", "weibo", "wechat", "t.co"}
	for _, s := range social {
		if strings.Contains(ref, s) {
			return "social"
		}
	}
	search := []string{"google", "bing", "baidu", "yahoo", "duckduckgo", "sogou"}
	for _, s := range search {
		if strings.Contains(ref, s) {
			return "search"
		}
	}
	return "referral"
}

func parseLanguage(header string) string {
	if header == "" {
		return ""
	}
	parts := strings.SplitN(header, ",", 2)
	lang := strings.TrimSpace(parts[0])
	if idx := strings.Index(lang, ";"); idx > 0 {
		lang = lang[:idx]
	}
	return lang
}

// truncate 截断字符串到指定长度,避免 UA / Accept-Language 过长写入失败
func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

func containsIgnoreCase(arr []string, target string) bool {
	target = strings.ToLower(target)
	for _, v := range arr {
		if strings.ToLower(v) == target || strings.Contains(target, strings.ToLower(v)) {
			return true
		}
	}
	return false
}
