package deviceclassifier

import (
	"context"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/aiclient"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Classifier 设备分类服务(架构与 isp classifier 完全镜像)
//
//   - Lookup 同步:L1 cache → DB,几十微秒,redirect 路径用
//   - RecordHit 异步:fire-and-forget upsert,触发达阈值入待分类
//   - Worker 后台:定时 + 阈值双触发,批量调 AI 分类
type Classifier struct {
	db    *gorm.DB
	cache *lookupCache

	stopCh chan struct{}
	once   sync.Once

	hitThreshold     int64
	batchSize        int
	workerInterval   time.Duration
	pendingThreshold int64

	pendingCounter atomic.Int64
	triggerCh      chan struct{}
}

type Options struct {
	HitThreshold     int64
	BatchSize        int
	WorkerInterval   time.Duration
	PendingThreshold int64
	CacheTTL         time.Duration
	CacheSize        int
}

func New(db *gorm.DB, opts Options) *Classifier {
	if opts.HitThreshold <= 0 {
		opts.HitThreshold = 3 // 设备指纹比 ISP 多样,降低阈值
	}
	if opts.BatchSize <= 0 {
		opts.BatchSize = 25
	}
	if opts.WorkerInterval <= 0 {
		opts.WorkerInterval = 5 * time.Minute
	}
	if opts.PendingThreshold <= 0 {
		opts.PendingThreshold = 30
	}
	return &Classifier{
		db:               db,
		cache:            newCache(opts.CacheTTL, opts.CacheSize),
		stopCh:           make(chan struct{}),
		hitThreshold:     opts.HitThreshold,
		batchSize:        opts.BatchSize,
		workerInterval:   opts.WorkerInterval,
		pendingThreshold: opts.PendingThreshold,
		triggerCh:        make(chan struct{}, 1),
	}
}

// === 同步快路径 ===

// Lookup 由旧调用方使用,根据 UA 提取指纹后查表(同步回落离线型号词典)
func (c *Classifier) Lookup(ua string) LookupResult {
	return c.LookupWithHints(ua, ClientHints{})
}

// LookupWithHints 结合 UA 与 Client Hints (Sec-CH-UA-Model / JS userAgentData / iOS 屏幕参数) 同步识别厂商与机型。
// 优先级: 1. 数据库已人工修正或 AI 识别结果 -> 2. 内置 444 款离线机型词典与前缀规则 (0ms, 零外调)。
func (c *Classifier) LookupWithHints(ua string, hints ClientHints) LookupResult {
	fp := ExtractFingerprintWithHints(ua, hints)
	if fp != "" {
		if r, ok := c.cache.Get(fp); ok {
			if r.Found {
				return r
			}
			// 缓存中为未分类时尝试用离线词典兜底（带 hints 时结果可能更丰富）
			if offline := Resolve(ua, hints); offline.Found {
				return offline
			}
			return r
		}
		var rec model.DeviceFingerprint
		if err := c.db.Where("fingerprint = ?", fp).First(&rec).Error; err == nil {
			result := LookupResult{
				Found:       rec.Category != "" && rec.Category != model.DeviceCategoryUnknown,
				Fingerprint: fp,
				Category:    rec.Category,
				OS:          rec.OS,
				OSVersion:   rec.OSVersion,
				Brand:       rec.Brand,
				Model:       rec.Model,
				DeviceName:  rec.DeviceName,
				ReleaseYear: rec.ReleaseYear,
				LaunchPrice: rec.LaunchPrice,
				PriceTier:   rec.PriceTier,
				Confidence:  rec.Confidence,
			}
			if result.Found {
				c.cache.Set(fp, result)
				return result
			}
		}
	}

	offline := Resolve(ua, hints)
	if fp != "" {
		c.cache.Set(fp, offline)
	}
	return offline
}

// === 异步慢路径 ===

// RecordHit 写一次命中(异步,绝不阻塞)
func (c *Classifier) RecordHit(ua string) {
	c.RecordHitWithHints(ua, ClientHints{})
}

// RecordHitWithHints 结合 Client Hints 写入设备指纹命中；若离线词典命中，立即补全厂商/型号/分类，无需等待 AI。
func (c *Classifier) RecordHitWithHints(ua string, hints ClientHints) {
	fp := ExtractFingerprintWithHints(ua, hints)
	if fp == "" {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[deviceclassifier] RecordHit panic: %v", r)
			}
		}()
		rec, err := upsertHit(c.db, fp, ua)
		if err != nil || rec == nil {
			return
		}

		// 若尚未人工覆盖且处于未分类/缺品牌型号/缺售价区间状态，优先用内置词典即时落库
		if !rec.ManualOverride && (rec.Category == model.DeviceCategoryUnknown || rec.Brand == "" || rec.Model == "" || rec.LaunchPrice == "") {
			if resolved := Resolve(ua, hints); resolved.Found && (resolved.Brand != "" || resolved.Model != "") {
				now := time.Now()
				updates := map[string]interface{}{
					"category":      resolved.Category,
					"os":            resolved.OS,
					"os_version":    resolved.OSVersion,
					"brand":         resolved.Brand,
					"model":         resolved.Model,
					"device_name":   resolved.DeviceName,
					"release_year":  resolved.ReleaseYear,
					"launch_price":  resolved.LaunchPrice,
					"price_tier":    resolved.PriceTier,
					"confidence":    resolved.Confidence,
					"ai_reasoning":  "Google Play 官方设备库 + 444 款离线词典自动识别",
					"ai_model":      "builtin-catalog",
					"classified_at": now,
				}
				if uErr := c.db.Model(&model.DeviceFingerprint{}).
					Where("id = ? AND manual_override = ?", rec.ID, false).
					Updates(updates).Error; uErr == nil {
					rec.Category = resolved.Category
				}
			}
		}

		c.cache.Invalidate(rec.Fingerprint)

		if rec.Category == model.DeviceCategoryUnknown && rec.HitCount >= c.hitThreshold {
			c.pendingCounter.Add(1)
			if c.pendingCounter.Load() >= c.pendingThreshold {
				c.tryTrigger()
			}
		}
	}()
}

func (c *Classifier) tryTrigger() {
	select {
	case c.triggerCh <- struct{}{}:
	default:
	}
}

// === Worker ===

func (c *Classifier) Start() {
	c.once.Do(func() {
		go c.workerLoop()
		log.Printf("[deviceclassifier] worker started: hitThreshold=%d batchSize=%d interval=%v",
			c.hitThreshold, c.batchSize, c.workerInterval)
	})
}

func (c *Classifier) Stop() {
	close(c.stopCh)
}

// InvalidateCache 清除单条指纹的 L1 缓存（人工编辑或重分类后调用）
func (c *Classifier) InvalidateCache(fp string) {
	if c == nil || c.cache == nil || fp == "" {
		return
	}
	c.cache.Invalidate(fp)
}

// BackfillCatalog 扫描数据库中所有未分类或缺少品牌/型号的存量设备指纹（跳过人工修正记录），
// 使用单调主键游标 (id > lastID) 分批用内置 444 款离线机型词典与规则即时补全，无需等待外部 AI。
func (c *Classifier) BackfillCatalog() (int, int, error) {
	if c == nil || c.db == nil {
		return 0, 0, nil
	}
	return BackfillCatalogDB(c.db, c.cache)
}

// BackfillCatalogDB 独立于单例运行离线词典全量补全（便于单测与手动管理接口调用）。
func BackfillCatalogDB(db *gorm.DB, cache *lookupCache) (scanned int, updated int, err error) {
	if db == nil {
		return 0, 0, nil
	}
	const batchSize = 500
	var lastID uint
	now := time.Now()
	for {
		var list []model.DeviceFingerprint
		// 仅扫描真正待补全的记录：排除人工校正、无需售价档位的 bot，以及字段已完整填充的词典行，确保连续运行幂等（scanned=0, updated=0）
		qErr := db.Where(
			"id > ? AND manual_override = ? AND (category = ? OR (category NOT IN (?, ?) AND (brand = '' OR model = '' OR device_name = '' OR launch_price = '' OR price_tier = '')) OR (category = ? AND (model = '' OR device_name = '' OR launch_price = '' OR price_tier = '')))",
			lastID, false, model.DeviceCategoryUnknown,
			model.DeviceCategoryBot, model.DeviceCategoryDesktop,
			model.DeviceCategoryDesktop,
		).
			Order("id ASC").
			Limit(batchSize).
			Find(&list).Error
		if qErr != nil {
			return scanned, updated, qErr
		}
		if len(list) == 0 {
			break
		}
		for _, rec := range list {
			lastID = rec.ID
			scanned++
			resolved := Resolve(rec.UserAgent, ClientHints{
				Model:     rec.Model,
				BrandHint: rec.Brand,
			})
			if !resolved.Found || (resolved.Brand == "" && resolved.Model == "" && resolved.Category == "") {
				continue
			}
			// 仅在字段确实发生变化或缺失时写库，避免无效重复更新
			if rec.Category == resolved.Category &&
				rec.Brand == resolved.Brand &&
				rec.Model == resolved.Model &&
				rec.DeviceName == resolved.DeviceName &&
				rec.LaunchPrice == resolved.LaunchPrice &&
				rec.PriceTier == resolved.PriceTier &&
				(resolved.ReleaseYear == 0 || rec.ReleaseYear == resolved.ReleaseYear) {
				continue
			}
			updates := map[string]interface{}{
				"category":      resolved.Category,
				"os":            resolved.OS,
				"os_version":    resolved.OSVersion,
				"brand":         resolved.Brand,
				"model":         resolved.Model,
				"device_name":   resolved.DeviceName,
				"release_year":  resolved.ReleaseYear,
				"launch_price":  resolved.LaunchPrice,
				"price_tier":    resolved.PriceTier,
				"confidence":    resolved.Confidence,
				"ai_reasoning":  "Google Play 官方设备库 + 444 款离线词典自动识别",
				"ai_model":      "builtin-catalog",
				"classified_at": now,
			}
			if rec.AIModel == "excel-catalog" {
				updates["ai_model"] = "excel-catalog"
				updates["ai_reasoning"] = "源自设备明细 Excel 预置词典 + Google Play 商业机型"
			}
			if uErr := db.Model(&model.DeviceFingerprint{}).
				Where("id = ? AND manual_override = ?", rec.ID, false).
				Updates(updates).Error; uErr != nil {
				return scanned, updated, uErr
			}
			if cache != nil {
				cache.Invalidate(rec.Fingerprint)
			}
			updated++
		}
		if len(list) < batchSize {
			break
		}
	}
	if updated > 0 {
		log.Printf("[deviceclassifier] 内置设备型号词典已自动补全 %d / %d 条存量设备指纹", updated, scanned)
	}
	return scanned, updated, nil
}

// SeedCatalogModels 将内置 444 款真实海外设备词典（源自设备明细 Excel）补全到 device_fingerprints 表中：
// 仅对库中尚无对应型号记录的机型插入预置条目（hit_count=0），绝不覆盖或重复已有流量指纹。
func SeedCatalogModels(db *gorm.DB) (inserted int, err error) {
	if db == nil || len(exactModelCatalog) == 0 {
		return 0, nil
	}
	// 先扫描库里已存在的 model（大小写不敏感）避免重复写入
	existingModels := make(map[string]struct{}, 2048)
	var lastID uint
	for {
		var rows []struct {
			ID    uint
			Model string
		}
		if qErr := db.Model(&model.DeviceFingerprint{}).
			Select("id, model").
			Where("id > ? AND model <> ''", lastID).
			Order("id ASC").
			Limit(2000).
			Find(&rows).Error; qErr != nil {
			return 0, qErr
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			lastID = r.ID
			existingModels[strings.ToUpper(strings.TrimSpace(r.Model))] = struct{}{}
		}
		if len(rows) < 2000 {
			break
		}
	}

	now := time.Now()
	for upperModel, item := range exactModelCatalog {
		if _, exists := existingModels[upperModel]; exists {
			continue
		}
		resolved := Resolve("", ClientHints{Model: item.Model, BrandHint: item.Brand})
		devName := resolved.DeviceName
		if devName == "" {
			devName = formatDeviceName(item.Brand, item.Model)
		}
		fp := "Linux; Android; " + item.Model
		rec := model.DeviceFingerprint{
			Fingerprint:    fp,
			UserAgent:      "Mozilla/5.0 (" + fp + ") AppleWebKit/537.36 (KHTML, like Gecko) Mobile Safari/537.36",
			Category:       item.Category,
			OS:             "Android",
			Brand:          item.Brand,
			Model:          item.Model,
			DeviceName:     devName,
			ReleaseYear:    resolved.ReleaseYear,
			LaunchPrice:    resolved.LaunchPrice,
			PriceTier:      resolved.PriceTier,
			Confidence:     95,
			AIReasoning:    "源自设备明细 Excel 预置词典",
			AIModel:        "excel-catalog",
			HitCount:       0,
			ManualOverride: false,
			FirstSeenAt:    now,
			LastSeenAt:     now,
			ClassifiedAt:   &now,
		}
		res := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&rec)
		if res.Error == nil && res.RowsAffected > 0 {
			inserted++
		}
	}
	if inserted > 0 {
		log.Printf("[deviceclassifier] 已从 Excel 词典预置补全 %d 款海外设备型号", inserted)
	}
	return inserted, nil
}

func isGenericDeviceName(name, brand string) bool {
	s := strings.TrimSpace(name)
	if s == "" {
		return true
	}
	low := strings.ToLower(s)
	switch low {
	case "iphone", "ipad", "android", "mac", "windows pc", "linux pc",
		"mobile", "phone", "desktop", "tablet", "unknown", "bot":
		return true
	}
	if b := strings.TrimSpace(brand); b != "" && strings.EqualFold(s, b) {
		return true
	}
	return false
}

func isExactCatalogOrPlayModel(code string) bool {
	k := strings.ToUpper(strings.TrimSpace(code))
	if k == "" || k == "K" {
		return false
	}
	if _, ok := exactModelCatalog[k]; ok {
		return true
	}
	if _, _, _, _, ok := lookupPlayCatalog(k); ok {
		return true
	}
	if _, ok := lookupMarketingInfo(k); ok {
		return true
	}
	return false
}

// extractExistingRawModelCode 从历史日志的已有 device_model 字段提取裸硬件代号线索
// （例如 "V2437" 或 "vivo V2437" -> "V2437"），便于对冻结 UA 历史行直接升级为商业销售名。
func extractExistingRawModelCode(existingBrand, existingModel string) string {
	m := strings.TrimSpace(existingModel)
	if m == "" {
		return ""
	}
	if isExactCatalogOrPlayModel(m) {
		return m
	}
	if b := strings.TrimSpace(existingBrand); b != "" {
		if strings.HasPrefix(strings.ToLower(m), strings.ToLower(b)+" ") {
			cand := strings.TrimSpace(m[len(b)+1:])
			if cand != "" && isExactCatalogOrPlayModel(cand) {
				return cand
			}
		}
	}
	// 兜底：尝试剥离首段品牌词（如 "vivo V2437" 但 existingBrand 为空）
	if idx := strings.IndexByte(m, ' '); idx > 0 && idx < len(m)-1 {
		cand := strings.TrimSpace(m[idx+1:])
		if cand != "" && isExactCatalogOrPlayModel(cand) {
			return cand
		}
	}
	return ""
}

// shouldUpgradeDeviceModel 判断历史日志的 device_model 是否允许更新为 res.DeviceName：
// 1. 严禁拿泛化名（如 "iPhone"、"Windows PC"）覆盖已有的精确机型（如屏幕推断的 "iPhone 16 Pro Max"）；
// 2. 空值允许填充；
// 3. 非空值仅在原值是泛化名，或原值是原始硬件代号（如 "V2437" / "vivo V2437"）且新值是真实商业销售名时严格升级。
func shouldUpgradeDeviceModel(existingBrand, existingModel string, res LookupResult) bool {
	newName := strings.TrimSpace(res.DeviceName)
	if newName == "" {
		return false
	}
	cur := strings.TrimSpace(existingModel)
	if cur == "" {
		return true
	}
	if strings.EqualFold(cur, newName) {
		return false
	}
	// 新值本身是泛化名，绝不覆盖任何非空已有值
	if isGenericDeviceName(newName, res.Brand) {
		return false
	}
	// 原值是泛化名（如 "iPhone"），且新值是精确型号（如 "iPhone 16 Pro"），允许升级
	if isGenericDeviceName(cur, existingBrand) || isGenericDeviceName(cur, res.Brand) {
		return true
	}
	// 原值是原始硬件代号（或 "品牌 硬件代号"），且新值是不同的真实商业销售名，允许升级
	rawCode := strings.TrimSpace(res.Model)
	if rawCode == "" {
		return false
	}
	if strings.EqualFold(cur, rawCode) ||
		(existingBrand != "" && strings.EqualFold(cur, strings.TrimSpace(existingBrand)+" "+rawCode)) ||
		(res.Brand != "" && strings.EqualFold(cur, strings.TrimSpace(res.Brand)+" "+rawCode)) {
		// 确认新商业名不是再次退回裸代号
		if !strings.EqualFold(newName, rawCode) &&
			!(res.Brand != "" && strings.EqualFold(newName, strings.TrimSpace(res.Brand)+" "+rawCode)) {
			return true
		}
	}
	return false
}

// BackfillHistoricalLogs 使用已识别的设备指纹库 + 内置离线词典，分批回填历史 click_logs 与 package_install_logs 中
// 缺失或可严格升级（硬件代号 -> 商业销售名）的 device_brand / device_model / os_version（单调游标 id > lastID）。
// 严禁拿泛化名覆盖历史已识别精确机型，双表对称且任一写库失败立即返回错误。
func BackfillHistoricalLogs(db *gorm.DB) (clickUpdated int, installUpdated int, err error) {
	if db == nil {
		return 0, 0, nil
	}
	// 先把已分类的设备指纹加载到内存映射，避免回填时逐条查表
	fpMap := make(map[string]LookupResult, 2048)
	var fpLastID uint
	for {
		var fps []model.DeviceFingerprint
		if qErr := db.Where("id > ? AND category <> ? AND (brand <> '' OR device_name <> '' OR model <> '')",
			fpLastID, model.DeviceCategoryUnknown).
			Order("id ASC").
			Limit(1000).
			Find(&fps).Error; qErr != nil {
			return 0, 0, qErr
		}
		if len(fps) == 0 {
			break
		}
		for _, rec := range fps {
			fpLastID = rec.ID
			fpMap[rec.Fingerprint] = LookupResult{
				Found:       true,
				Fingerprint: rec.Fingerprint,
				Category:    rec.Category,
				OS:          rec.OS,
				OSVersion:   rec.OSVersion,
				Brand:       rec.Brand,
				Model:       rec.Model,
				DeviceName:  rec.DeviceName,
				ReleaseYear: rec.ReleaseYear,
				LaunchPrice: rec.LaunchPrice,
				PriceTier:   rec.PriceTier,
			}
		}
		if len(fps) < 1000 {
			break
		}
	}

	resolveRow := func(ua, existingBrand, existingModel string) LookupResult {
		// 若已有原始硬件型号代号（如冻结 UA 曾通过 Client Hints 写入 V2437），传入已有品牌/型号线索升级商业名
		if rawCode := extractExistingRawModelCode(existingBrand, existingModel); rawCode != "" {
			if r := Resolve(ua, ClientHints{Model: rawCode, BrandHint: existingBrand}); r.Found {
				return r
			}
		}
		if fp := ExtractFingerprint(ua); fp != "" {
			if hit, ok := fpMap[fp]; ok && hit.Found {
				return hit
			}
		}
		return Resolve(ua, ClientHints{BrandHint: existingBrand})
	}

	buildLogUpdates := func(existingBrand, existingModel, existingOSVer, existingTier string, existingYear int, res LookupResult) map[string]interface{} {
		updates := map[string]interface{}{}
		if strings.TrimSpace(existingBrand) == "" && res.Brand != "" {
			updates["device_brand"] = truncStr(res.Brand, 60)
		}
		if shouldUpgradeDeviceModel(existingBrand, existingModel, res) {
			updates["device_model"] = truncStr(res.DeviceName, 160)
		}
		if strings.TrimSpace(existingOSVer) == "" && res.OSVersion != "" {
			updates["os_version"] = truncStr(res.OSVersion, 30)
		}
		if strings.TrimSpace(existingTier) == "" && res.PriceTier != "" {
			updates["device_price_tier"] = truncStr(res.PriceTier, 20)
		}
		if existingYear == 0 && res.ReleaseYear > 0 {
			updates["device_release_year"] = res.ReleaseYear
		}
		return updates
	}

	// 1. 回填 click_logs（仅填补空字段或将原始硬件代号严格升级为真实商业销售名，绝不降级已有精确机型）
	const batchSize = 500
	var clickLastID uint
	for {
		var rows []model.ClickLog
		if qErr := db.Select("id, user_agent, device_brand, device_model, os, os_version, device_price_tier, device_release_year").
			Where("id > ? AND (user_agent <> '' OR device_model <> '')", clickLastID).
			Order("id ASC").
			Limit(batchSize).
			Find(&rows).Error; qErr != nil {
			return clickUpdated, installUpdated, qErr
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			clickLastID = row.ID
			res := resolveRow(row.UserAgent, row.DeviceBrand, row.DeviceModel)
			if !res.Found {
				continue
			}
			updates := buildLogUpdates(row.DeviceBrand, row.DeviceModel, row.OSVersion, row.DevicePriceTier, row.DeviceReleaseYear, res)
			if len(updates) == 0 {
				continue
			}
			if uErr := db.Model(&model.ClickLog{}).Where("id = ?", row.ID).Updates(updates).Error; uErr != nil {
				return clickUpdated, installUpdated, uErr
			}
			clickUpdated++
		}
		if len(rows) < batchSize {
			break
		}
	}

	// 2. 对称回填 package_install_logs（同样支持空值填充与硬件代号严格升级为商业销售名）
	var instLastID uint
	for {
		var rows []model.PackageInstallLog
		if qErr := db.Select("id, user_agent, device_brand, device_model, os, os_version, device_price_tier, device_release_year").
			Where("id > ? AND (user_agent <> '' OR device_model <> '')", instLastID).
			Order("id ASC").
			Limit(batchSize).
			Find(&rows).Error; qErr != nil {
			return clickUpdated, installUpdated, qErr
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			instLastID = row.ID
			res := resolveRow(row.UserAgent, row.DeviceBrand, row.DeviceModel)
			if !res.Found {
				continue
			}
			updates := buildLogUpdates(row.DeviceBrand, row.DeviceModel, row.OSVersion, row.DevicePriceTier, row.DeviceReleaseYear, res)
			if len(updates) == 0 {
				continue
			}
			if uErr := db.Model(&model.PackageInstallLog{}).Where("id = ?", row.ID).Updates(updates).Error; uErr != nil {
				return clickUpdated, installUpdated, uErr
			}
			installUpdated++
		}
		if len(rows) < batchSize {
			break
		}
	}

	// 3. 对称回填 conversions 的设备品牌/商业机型/售价档次与发布年份（保证三表设备画像完全一致）
	var convLastID uint
	var convUpdated int
	for {
		var rows []model.Conversion
		if qErr := db.Select("id, user_agent, device_brand, device_model, os, os_version, device_price_tier, device_release_year").
			Where("id > ? AND (user_agent <> '' OR device_model <> '')", convLastID).
			Order("id ASC").
			Limit(batchSize).
			Find(&rows).Error; qErr != nil {
			return clickUpdated, installUpdated, qErr
		}
		if len(rows) == 0 {
			break
		}
		for _, row := range rows {
			convLastID = row.ID
			res := resolveRow(row.UserAgent, row.DeviceBrand, row.DeviceModel)
			if !res.Found {
				continue
			}
			updates := buildLogUpdates(row.DeviceBrand, row.DeviceModel, row.OSVersion, row.DevicePriceTier, row.DeviceReleaseYear, res)
			if len(updates) == 0 {
				continue
			}
			if uErr := db.Model(&model.Conversion{}).Where("id = ?", row.ID).Updates(updates).Error; uErr != nil {
				return clickUpdated, installUpdated, uErr
			}
			convUpdated++
		}
		if len(rows) < batchSize {
			break
		}
	}

	if clickUpdated > 0 || installUpdated > 0 || convUpdated > 0 {
		log.Printf("[deviceclassifier] 历史日志回填完成: click_logs=%d, package_install_logs=%d, conversions=%d", clickUpdated, installUpdated, convUpdated)
	}
	return clickUpdated, installUpdated, nil
}

func (c *Classifier) workerLoop() {
	ticker := time.NewTicker(c.workerInterval)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			c.runOnce("interval")
		case <-c.triggerCh:
			c.runOnce("threshold")
		}
	}
}

func (c *Classifier) runOnce(trigger string) {
	client := aiclient.Default()
	if client == nil {
		return
	}

	var batch []model.DeviceFingerprint
	c.db.Where("category = ? AND hit_count >= ? AND manual_override = ?",
		model.DeviceCategoryUnknown, c.hitThreshold, false).
		Order("hit_count DESC").
		Limit(c.batchSize).
		Find(&batch)

	if len(batch) == 0 {
		return
	}

	log.Printf("[deviceclassifier] worker run trigger=%s batch=%d", trigger, len(batch))

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	prompt := buildUserPrompt(batch)
	temp := 0.1
	maxTok := 6000
	reply, err := client.Chat(ctx, []aiclient.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: prompt},
	}, &aiclient.ChatOptions{
		Temperature: &temp,
		MaxTokens:   &maxTok,
		JSONMode:    true,
	})
	if err != nil {
		log.Printf("[deviceclassifier] AI call failed: %v", err)
		return
	}

	results, err := parseAIResponse(reply)
	if err != nil {
		log.Printf("[deviceclassifier] parse AI response failed: %v\n--raw--\n%s", err, reply)
		return
	}

	now := time.Now()
	modelName := client.Model()
	for _, r := range results {
		fp := r.Fingerprint
		if fp == "" {
			continue
		}
		c.db.Model(&model.DeviceFingerprint{}).
			Where("fingerprint = ? AND manual_override = ?", fp, false).
			Updates(map[string]interface{}{
				"category":      r.Category,
				"os":            r.OS,
				"os_version":    r.OSVersion,
				"brand":         r.Brand,
				"model":         r.Model,
				"device_name":   r.DeviceName,
				"release_year":  r.ReleaseYear,
				"confidence":    r.Confidence,
				"ai_reasoning":  r.Reasoning,
				"ai_model":      modelName,
				"classified_at": now,
			})
		c.cache.Invalidate(fp)
	}

	c.pendingCounter.Add(-int64(len(batch)))
	if c.pendingCounter.Load() < 0 {
		c.pendingCounter.Store(0)
	}
}

// === 包级单例 ===

var (
	defaultInstance *Classifier
	defaultMu       sync.RWMutex
)

func SetDefault(c *Classifier) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultInstance = c
}

func Default() *Classifier {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultInstance
}
