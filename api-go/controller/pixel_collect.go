package controller

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/classifier"
	"demosite-api/pkg/clientip"
	"demosite-api/pkg/cnblock"
	"demosite-api/pkg/deviceclassifier"
	"demosite-api/pkg/geoip"
	"demosite-api/pkg/linkcache"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 1x1 透明 GIF (43 字节,base64 预编码)
const onePixelGifB64 = "R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7"

var onePixelGif, _ = base64.StdEncoding.DecodeString(onePixelGifB64)

type PixelCollectController struct {
	DB *gorm.DB
}

// collectPayload 统一的采集入参(image/js/s2s 共用)
type collectPayload struct {
	Event         string                 `json:"event"`
	Currency      string                 `json:"currency"`
	TransactionID string                 `json:"transaction_id"`
	ClickID       string                 `json:"click_id"` // nx_cid
	PageURL       string                 `json:"page_url"`
	PageTitle     string                 `json:"page_title"`
	Referer       string                 `json:"referer"`
	ScreenWidth   int                    `json:"screen_width"`
	ScreenHeight  int                    `json:"screen_height"`
	Language      string                 `json:"language"`
	Timezone      string                 `json:"timezone"`
	Meta          map[string]interface{} `json:"meta"`

	// 仅 S2S 模式使用:由客户服务端显式传递真实终端用户
	IPOverride string `json:"ip"`
	UAOverride string `json:"user_agent"`
}

// ImagePixel: GET /p/:token.gif
//
// 查询参数:
//
//	event, value, currency, tid(transaction_id), cid(click_id)
//	返回永远是 1x1 透明 GIF 200,不让客户页面因为我们的故障而卡 UI。
func (ctl *PixelCollectController) ImagePixel(c *gin.Context) {
	// token 参数形如 "px_xxxxx.gif",剥掉 .gif 后缀
	tokenParam := c.Param("token")
	token := strings.TrimSuffix(tokenParam, ".gif")

	q := c.Request.URL.Query()
	p := collectPayload{
		Event:         q.Get("event"),
		Currency:      q.Get("currency"),
		TransactionID: q.Get("tid"),
		ClickID:       q.Get("cid"),
		PageURL:       q.Get("url"),
		PageTitle:     q.Get("title"),
		Referer:       q.Get("ref"),
	}
	if p.ClickID == "" {
		// 浏览器发 image pixel 时可能没法读 cookie,兜底用 Referer 里的 nx_cid
		p.ClickID = extractClickIDFromURL(c.GetHeader("Referer"))
	}
	if p.Referer == "" {
		p.Referer = c.GetHeader("Referer")
	}

	_, _ = ctl.record(c, token, p, "image")

	// 无条件返回 GIF
	c.Header("Content-Type", "image/gif")
	c.Header("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
	c.Header("Pragma", "no-cache")
	c.Header("Expires", "0")
	c.Header("Access-Control-Allow-Origin", "*")
	_, _ = c.Writer.Write(onePixelGif)
}

// Collect: POST /api/c/:token  (JS SDK / S2S 共用)
func (ctl *PixelCollectController) Collect(c *gin.Context) {
	token := c.Param("token")

	// 宽容解析:允许 body 为空 / 格式错误 → 记录一个最小事件
	var p collectPayload
	body, _ := io.ReadAll(c.Request.Body)
	if len(body) > 0 {
		_ = json.Unmarshal(body, &p)
	}
	if p.Event == "" {
		p.Event = "PageView"
	}
	if p.Referer == "" {
		p.Referer = c.GetHeader("Referer")
	}

	source := "js"
	// 有 ip/ua override 视为 S2S 模式
	if p.IPOverride != "" || p.UAOverride != "" {
		source = "s2s"
	}

	conv, err := ctl.record(c, token, p, source)
	c.Header("Access-Control-Allow-Origin", "*")
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": err.Error()})
		return
	}
	if conv == nil {
		// 去重命中
		c.JSON(http.StatusOK, gin.H{"ok": true, "dedup": true})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "id": conv.ID})
}

// PixelJS: GET /pixel.js  服务 JS SDK
func (ctl *PixelCollectController) PixelJS(c *gin.Context) {
	c.Header("Content-Type", "application/javascript; charset=utf-8")
	c.Header("Cache-Control", "public, max-age=600")
	c.Header("Access-Control-Allow-Origin", "*")
	c.String(http.StatusOK, pixelSDKSource)
}

// === 核心记录逻辑 ===

// record 执行一次转化记录,返回 (*Conversion, error)
// 若去重命中,返回 (nil, nil) — 调用方据此判断成功/去重
//
// 性能保证:
//   - GeoIP 只走 L1/L2 缓存,未命中则留空 + 异步补全(绝不在热路径调 provider)
//   - 去重走 DB UNIQUE INDEX + ON CONFLICT DO NOTHING,并发安全
//   - 大部分同步操作都是纯内存/索引查询,通常 < 2ms 返回
func (ctl *PixelCollectController) record(c *gin.Context, token string, p collectPayload, source string) (*model.Conversion, error) {
	if token == "" {
		return nil, errPixel("token missing")
	}

	// 1. 查任务(未来可加内存缓存,当前 conversions 量级小)
	var task model.PixelTask
	if err := ctl.DB.Where("token = ?", token).First(&task).Error; err != nil {
		return nil, errPixel("pixel task not found")
	}
	if task.Status != "active" {
		return nil, errPixel("pixel task not active")
	}

	// 2. 收集访客信息
	ip := clientip.Get(c)
	cfCountry := clientip.TrustedCFCountry(c)
	// S2S 模式:使用客户显式传入的真实终端用户 IP 时绝不复用商户服务器侧的 CF-IPCountry 边缘头
	if source == "s2s" && strings.TrimSpace(p.IPOverride) != "" {
		ip = strings.TrimSpace(p.IPOverride)
		cfCountry = ""
	}
	if cnblock.IsMainlandChinaRequest(ip, cfCountry) {
		return nil, errPixel("region restricted")
	}
	ua := c.GetHeader("User-Agent")
	if source == "s2s" && p.UAOverride != "" {
		ua = p.UAOverride
	}

	// Event type 由客户端在 fire 时指定 —— 像 Meta Pixel 一样,
	// pixel 本身不预设事件类型。空事件仍然允许,但兜底成 PageView。
	conv := model.Conversion{
		PixelTaskID:    task.ID,
		EventType:      firstNonEmpty(p.Event, "PageView"),
		Currency:       firstNonEmpty(p.Currency, task.Currency, "USD"),
		ClickID:        p.ClickID,
		IP:             ip,
		UserAgent:      truncate(ua, 500),
		AcceptLanguage: truncate(firstNonEmpty(c.GetHeader("Accept-Language"), p.Language), 120),
		Referer:        truncate(p.Referer, 500),
		PageURL:        truncate(p.PageURL, 500),
		PageTitle:      truncate(p.PageTitle, 200),
		ScreenWidth:    p.ScreenWidth,
		ScreenHeight:   p.ScreenHeight,
		Timezone:       truncate(p.Timezone, 60),
		Source:         source,
	}

	// transaction_id:空值存 NULL,非空存指针;由 DB UNIQUE 索引保证幂等
	// 任务未启用去重 → 永远存 NULL,任何次数都能入库
	if task.DedupEnabled && p.TransactionID != "" {
		tid := p.TransactionID
		conv.TransactionID = &tid
	}

	// 3. GeoIP (cache-only) + 设备分类
	//    命中缓存 → 快速填充;未命中 → 留空,异步 warmup 让下次同 IP 命中
	if gm := geoip.Default(); gm != nil {
		if info, ok := gm.LookupCacheOnly(ip); ok && info != nil {
			conv.Country = geoip.TruncateRunes(info.Country, 50)
			conv.Region = geoip.TruncateRunes(info.Region, 80)
			conv.City = geoip.TruncateRunes(info.City, 80)
			conv.ISP = geoip.TruncateRunes(info.ISP, 160)
			conv.ASN = geoip.NormalizeASN(info.ASN)
			conv.IPType = geoip.TruncateRunes(info.IPType, 20)

			if cls := classifier.Default(); cls != nil && conv.ASN != "" {
				if r := cls.Lookup(conv.ASN); r.Found {
					conv.IPType = geoip.TruncateRunes(r.Category, 20)
				}
				cls.RecordHit(classifier.LookupInput{
					ASN: conv.ASN, ISP: conv.ISP, Org: info.Org, Country: conv.Country,
				})
			}
		} else {
			// 缓存 miss → 启动 goroutine 去查,结果自动沉淀到 L1/L2
			// 本次转化记录的地理字段保持空值
			go warmupGeoIP(ip)
		}
	}

	conv.Device = detectDevice(ua)
	conv.Browser = detectBrowser(ua)
	conv.OS = detectOS(ua)

	// 汇总 HTTP Sec-CH-UA-* 与前端 JS userAgentData / 屏幕分辨率信号，突破 UA 冻结精准识别厂商与型号
	hints := deviceclassifier.ParseHeaderHints(c.GetHeader)
	hints.ScreenWidth = p.ScreenWidth
	hints.ScreenHeight = p.ScreenHeight
	if len(p.Meta) > 0 {
		if m := metaStr(p.Meta, "model"); m != "" {
			hints.Model = m
		}
		if b := firstNonEmpty(metaStr(p.Meta, "brand"), metaStr(p.Meta, "manufacturer")); b != "" {
			hints.BrandHint = b
		}
		if pv := metaStr(p.Meta, "os_version"); pv != "" {
			hints.PlatformVersion = pv
		}
		if pl := metaStr(p.Meta, "platform"); pl != "" {
			hints.Platform = pl
		}
		if dpr := metaFloatPtr(p.Meta, "dpr"); dpr != nil && *dpr > 0 {
			hints.DPR = *dpr
		}
	}
	applyPixelDevice := func(r deviceclassifier.LookupResult) {
		if !r.Found {
			return
		}
		if r.Category != "" {
			if r.Category == model.DeviceCategoryPhone {
				conv.Device = "mobile"
			} else {
				conv.Device = geoip.TruncateRunes(r.Category, 20)
			}
		}
		if r.OS != "" {
			conv.OS = geoip.TruncateRunes(r.OS, 50)
		}
		if r.OSVersion != "" {
			conv.OSVersion = geoip.TruncateRunes(r.OSVersion, 30)
		}
		if r.Brand != "" {
			conv.DeviceBrand = geoip.TruncateRunes(r.Brand, 60)
		}
		if r.DeviceName != "" {
			conv.DeviceModel = geoip.TruncateRunes(r.DeviceName, 160)
		} else if r.Model != "" {
			conv.DeviceModel = geoip.TruncateRunes(r.Model, 160)
		}
		if r.PriceTier != "" {
			conv.DevicePriceTier = geoip.TruncateRunes(r.PriceTier, 20)
		}
		if r.ReleaseYear > 0 {
			conv.DeviceReleaseYear = r.ReleaseYear
		}
	}
	if dc := deviceclassifier.Default(); dc != nil && (ua != "" || hints.Model != "") {
		applyPixelDevice(dc.LookupWithHints(ua, hints))
		dc.RecordHitWithHints(ua, hints)
	} else if ua != "" || hints.Model != "" {
		applyPixelDevice(deviceclassifier.Resolve(ua, hints))
	}

	// 若客户端(如安卓安装器)在 meta 中上报了标准非敏感设备属性,补全未命中的品牌/型号/系统版本
	applyMetaDeviceFields(&conv, p.Meta)

	// 4. 归因:优先由 click_id 反查短链与 link_id(linkcache 优先,DB 兜底);
	// 若客户端未透传 nx_cid，则按 30 分钟时间窗内同 IP + 绑定该像素任务的最近点击自动缝合归因链
	if conv.ClickID != "" {
		conv.ShortCode = parseShortCodeFromClickID(conv.ClickID)
		if conv.ShortCode != "" {
			if lc := linkcache.Default(); lc != nil {
				if cached := lc.GetByCode(c.Request.Context(), conv.ShortCode); cached != nil {
					id := cached.Link.ID
					conv.LinkID = &id
				}
			}
			if conv.LinkID == nil {
				var lk model.Link
				if ctl.DB.Select("id").Where("short_code = ?", conv.ShortCode).First(&lk).Error == nil {
					id := lk.ID
					conv.LinkID = &id
				}
			}
		}
	} else if conv.IP != "" && task.ID > 0 {
		var recentClick struct {
			LinkID    uint
			ShortCode string
			ClickID   string
		}
		since := time.Now().Add(-30 * time.Minute)
		// 必须要求 click_logs.click_id <> ''：排除 show_safe/block/redirect 被斗篷拦截未放行到落地页的点击
		if err := ctl.DB.Table("click_logs").
			Select("click_logs.link_id, click_logs.short_code, click_logs.click_id").
			Joins("INNER JOIN links ON links.id = click_logs.link_id").
			Where("links.pixel_task_id = ? AND click_logs.ip = ? AND click_logs.click_id <> '' AND click_logs.created_at >= ?", task.ID, conv.IP, since).
			Order("click_logs.id DESC").
			Limit(1).
			Scan(&recentClick).Error; err == nil && recentClick.LinkID > 0 {
			id := recentClick.LinkID
			conv.LinkID = &id
			conv.ShortCode = recentClick.ShortCode
			if recentClick.ClickID != "" {
				conv.ClickID = recentClick.ClickID
			}
		}
	}

	// 5. meta 序列化(若有)
	if len(p.Meta) > 0 {
		if b, err := json.Marshal(p.Meta); err == nil {
			conv.Meta = string(b)
		}
	}

	// 6. 入库:DB 级 UNIQUE(pixel_task_id, transaction_id) + ON CONFLICT DO NOTHING
	//    并发安全,不需要应用层 check-then-insert
	result := ctl.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&conv)
	if result.Error != nil {
		return nil, errPixel("store failed: " + result.Error.Error())
	}
	if result.RowsAffected == 0 {
		// UNIQUE 冲突 → 静默去重(同一 pixel + 同一 transaction_id 已存在)
		return nil, nil
	}

	// 异步更新 pixel_task 汇总与 link.conversions(不阻塞响应)
	go ctl.updateRollups(task.ID, conv.LinkID)

	// 异步 postback(若配置)
	if task.PostbackURL != "" {
		go sendPostback(task.PostbackURL, conv)
	}

	return &conv, nil
}

// warmupGeoIP 后台执行一次完整的 GeoIP 查询,结果会自动缓存到 L1/L2,
// 让下一次同 IP 的像素采集能直接走 cache-only 快路径。
func warmupGeoIP(ip string) {
	defer func() {
		// 不让后台 panic 连累主进程
		if r := recover(); r != nil {
			log.Printf("[pixel] warmupGeoIP panic: %v", r)
		}
	}()
	gm := geoip.Default()
	if gm == nil {
		return
	}
	// 带超时的后台查询,最长 3 秒
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = gm.LookupOrEmptyWithPrecision(ip, true)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

// updateRollups 刷新 pixel_task 和绑定 link 的累计统计
func (ctl *PixelCollectController) updateRollups(pixelTaskID uint, linkID *uint) {
	now := time.Now()
	ctl.DB.Model(&model.PixelTask{}).Where("id = ?", pixelTaskID).
		Updates(map[string]interface{}{
			"total_conversions": gorm.Expr("total_conversions + 1"),
			"last_converted_at": &now,
		})

	if linkID == nil {
		return
	}
	// 更新 link 的 conversions 并重算 conversion_rate
	// 这里是像素回传的后置统计,失败不改变回传结果,但必须留日志 ——
	// 否则转化数对不上时完全无从查起。
	logDB("累加链接转化数", ctl.DB.Model(&model.Link{}).
		Where("id = ? AND pixel_task_id = ?", *linkID, pixelTaskID).
		UpdateColumn("conversions", gorm.Expr("conversions + 1")).Error)

	// 重算 conversion_rate = conversions / total_clicks * 100
	// 只更新点击数 > 0 的链接,避免除 0
	logDB("重算链接转化率", ctl.DB.Exec(
		"UPDATE links SET conversion_rate = ROUND(conversions / total_clicks * 100, 2) WHERE id = ? AND total_clicks > 0",
		*linkID,
	).Error)
}

// === 辅助 ===

func errPixel(msg string) error {
	return &pixelError{msg: msg}
}

type pixelError struct{ msg string }

func (e *pixelError) Error() string { return e.msg }

// parseShortCodeFromClickID click_id 格式 "{short_code}_{random8}" → short_code
func parseShortCodeFromClickID(cid string) string {
	if cid == "" {
		return ""
	}
	if idx := strings.LastIndex(cid, "_"); idx > 0 {
		return cid[:idx]
	}
	return ""
}

// extractClickIDFromURL 从 URL 查询串中提取 nx_cid
func extractClickIDFromURL(rawURL string) string {
	if rawURL == "" {
		return ""
	}
	// 简单解析:只需要 nx_cid=xxx
	idx := strings.Index(rawURL, "nx_cid=")
	if idx < 0 {
		return ""
	}
	v := rawURL[idx+len("nx_cid="):]
	if end := strings.IndexAny(v, "&#"); end >= 0 {
		v = v[:end]
	}
	return v
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func applyMetaDeviceFields(conv *model.Conversion, meta map[string]interface{}) {
	if conv == nil || len(meta) == 0 {
		return
	}
	strMeta := func(key string) string {
		v, ok := meta[key]
		if !ok || v == nil {
			return ""
		}
		s, ok := v.(string)
		if !ok {
			return ""
		}
		return strings.TrimSpace(s)
	}
	if conv.DeviceBrand == "" {
		if b := firstNonEmpty(strMeta("brand"), strMeta("manufacturer")); b != "" {
			conv.DeviceBrand = geoip.TruncateRunes(b, 60)
		}
	}
	if conv.DeviceModel == "" {
		if m := strMeta("model"); m != "" {
			conv.DeviceModel = geoip.TruncateRunes(m, 160)
		}
	}
	if conv.OSVersion == "" {
		if v := strMeta("os_version"); v != "" {
			conv.OSVersion = geoip.TruncateRunes(v, 30)
		}
	}
	if conv.OS == "" && strMeta("installer_pkg") != "" {
		conv.OS = "Android"
	}
	if conv.Device == "" && strMeta("installer_pkg") != "" {
		conv.Device = "Mobile"
	}
}

// sendPostback 异步通知客户的 postback URL
//
// 可靠性:
//   - 最多重试 3 次,指数退避(0s → 2s → 6s)
//   - 任何 2xx 视为成功,4xx 视为永久失败不重试,5xx / 网络错误重试
//   - 失败最终落日志 [postback] ,后续可接监控告警
func sendPostback(postbackURL string, c model.Conversion) {
	if postbackURL == "" {
		return
	}
	sep := "?"
	if strings.Contains(postbackURL, "?") {
		sep = "&"
	}
	tid := ""
	if c.TransactionID != nil {
		tid = *c.TransactionID
	}
	url := postbackURL + sep +
		"event=" + c.EventType +
		"&currency=" + c.Currency +
		"&tid=" + tid +
		"&cid=" + c.ClickID +
		"&country=" + c.Country

	client := &http.Client{Timeout: 5 * time.Second}
	backoffs := []time.Duration{0, 2 * time.Second, 6 * time.Second}
	for i, wait := range backoffs {
		if wait > 0 {
			time.Sleep(wait)
		}
		req, err := http.NewRequest("GET", url, nil)
		if err != nil {
			log.Printf("[postback] req build failed conv=%d url=%s: %v", c.ID, postbackURL, err)
			return
		}
		req.Header.Set("User-Agent", "WebhookClient/1.0")
		resp, err := client.Do(req)
		if err != nil {
			if i == len(backoffs)-1 {
				log.Printf("[postback] giving up conv=%d url=%s after %d retries: %v",
					c.ID, postbackURL, len(backoffs), err)
				return
			}
			continue
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return // 成功
		}
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			log.Printf("[postback] 4xx permanent failure conv=%d url=%s status=%d",
				c.ID, postbackURL, resp.StatusCode)
			return
		}
		// 5xx → 继续重试
		if i == len(backoffs)-1 {
			log.Printf("[postback] giving up conv=%d url=%s after %d retries, last status=%d",
				c.ID, postbackURL, len(backoffs), resp.StatusCode)
		}
	}
}
