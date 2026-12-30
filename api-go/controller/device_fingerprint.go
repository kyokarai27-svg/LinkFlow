package controller

import (
	"time"

	"demosite-api/model"
	"demosite-api/pkg/deviceclassifier"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type DeviceFingerprintController struct {
	DB *gorm.DB
}

// GetList 列表(支持 category / os / brand / price_tier / source / traffic / sort / 关键词全维度筛选)
func (ctl *DeviceFingerprintController) GetList(c *gin.Context) {
	page, pageSize, offset := pageParams(c, 30)
	category := c.Query("category")
	osName := c.Query("os")
	brand := c.Query("brand")
	priceTier := c.Query("price_tier")
	source := c.Query("source")
	traffic := c.Query("traffic")
	sortBy := c.Query("sort")
	keyword := c.Query("keyword")

	q := ctl.DB.Model(&model.DeviceFingerprint{})
	if category != "" && category != "all" {
		q = q.Where("category = ?", category)
	}
	if osName != "" && osName != "all" {
		q = q.Where("os = ?", osName)
	}
	if brand != "" && brand != "all" {
		q = q.Where("brand = ?", brand)
	}
	if priceTier != "" && priceTier != "all" {
		q = q.Where("price_tier = ?", priceTier)
	}
	switch source {
	case "manual":
		q = q.Where("manual_override = ?", true)
	case "excel":
		q = q.Where("ai_model = ?", "excel-catalog")
	case "catalog":
		q = q.Where("ai_model = ?", "builtin-catalog")
	case "ai":
		q = q.Where("ai_model <> '' AND ai_model NOT IN ('builtin-catalog', 'excel-catalog') AND manual_override = ?", false)
	case "unclassified":
		q = q.Where("category = ?", model.DeviceCategoryUnknown)
	}
	switch traffic {
	case "real":
		q = q.Where("hit_count > 0")
	case "hot":
		q = q.Where("hit_count >= 100")
	case "preset":
		q = q.Where("hit_count = 0")
	}
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("fingerprint LIKE ? OR device_name LIKE ? OR brand LIKE ? OR model LIKE ? OR os LIKE ?", kw, kw, kw, kw, kw)
	}

	var total int64
	if failDB(c, "统计设备指纹总数", q.Count(&total).Error) {
		return
	}

	orderExpr := "hit_count DESC, id DESC"
	switch sortBy {
	case "latest":
		orderExpr = "last_seen_at DESC, id DESC"
	case "year_desc":
		orderExpr = "release_year DESC, hit_count DESC"
	case "price_desc":
		orderExpr = "CASE price_tier WHEN 'ultra' THEN 5 WHEN 'flagship' THEN 4 WHEN 'upper_mid' THEN 3 WHEN 'mid' THEN 2 WHEN 'entry' THEN 1 ELSE 0 END DESC, hit_count DESC"
	}

	var list []model.DeviceFingerprint
	if failDB(c, "查询设备指纹列表", q.Order(orderExpr).
		Offset(offset).
		Limit(pageSize).
		Find(&list).Error) {
		return
	}

	response.Success(c, gin.H{
		"list":      list,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetStats 各分类数量 + 待分类
func (ctl *DeviceFingerprintController) GetStats(c *gin.Context) {
	type row struct {
		Category string
		Cnt      int64
	}
	var rows []row
	var e dbErrs
	e.add("按类别统计设备指纹", ctl.DB.Model(&model.DeviceFingerprint{}).
		Select("category, COUNT(*) as cnt").
		Group("category").Scan(&rows).Error)

	stats := map[string]int64{
		model.DeviceCategoryUnknown:  0,
		model.DeviceCategoryPhone:    0,
		model.DeviceCategoryDesktop:  0,
		model.DeviceCategoryTablet:   0,
		model.DeviceCategoryTV:       0,
		model.DeviceCategoryWearable: 0,
		model.DeviceCategoryBot:      0,
	}
	for _, r := range rows {
		stats[r.Category] = r.Cnt
	}

	var total int64
	e.add("统计设备指纹总数", ctl.DB.Model(&model.DeviceFingerprint{}).Count(&total).Error)

	var pending int64
	e.add("统计待分类设备指纹", ctl.DB.Model(&model.DeviceFingerprint{}).
		Where("category = ? AND hit_count >= ? AND manual_override = ?",
			model.DeviceCategoryUnknown, 3, false).Count(&pending).Error)

	// 操作系统分布
	type osRow struct {
		OS  string
		Cnt int64
	}
	var osRows []osRow
	e.add("统计操作系统分布", ctl.DB.Model(&model.DeviceFingerprint{}).
		Select("os, COUNT(*) as cnt").
		Where("os <> ''").
		Group("os").Scan(&osRows).Error)
	osStats := make(map[string]int64)
	for _, r := range osRows {
		osStats[r.OS] = r.Cnt
	}

	// 品牌分布(Top 30 供筛选下拉与分布卡复用)
	type brandRow struct {
		Brand string
		Cnt   int64
	}
	var brandRows []brandRow
	e.add("统计品牌分布", ctl.DB.Model(&model.DeviceFingerprint{}).
		Select("brand, COUNT(*) as cnt").
		Where("brand <> ''").
		Group("brand").
		Order("cnt DESC").
		Limit(30).Scan(&brandRows).Error)

	// 售价消费档位分布
	type tierRow struct {
		PriceTier string
		Cnt       int64
		Hits      int64
	}
	var tierRows []tierRow
	e.add("统计售价档位分布", ctl.DB.Model(&model.DeviceFingerprint{}).
		Select("price_tier, COUNT(*) as cnt, COALESCE(SUM(hit_count), 0) as hits").
		Where("price_tier <> ''").
		Group("price_tier").Scan(&tierRows).Error)
	if e.fail(c) {
		return
	}
	brandStats := make([]gin.H, 0, len(brandRows))
	for _, r := range brandRows {
		brandStats = append(brandStats, gin.H{"brand": r.Brand, "count": r.Cnt})
	}
	tierStats := map[string]gin.H{
		"entry":     {"count": int64(0), "hits": int64(0)},
		"mid":       {"count": int64(0), "hits": int64(0)},
		"upper_mid": {"count": int64(0), "hits": int64(0)},
		"flagship":  {"count": int64(0), "hits": int64(0)},
		"ultra":     {"count": int64(0), "hits": int64(0)},
	}
	for _, r := range tierRows {
		tierStats[r.PriceTier] = gin.H{"count": r.Cnt, "hits": r.Hits}
	}

	response.Success(c, gin.H{
		"total":         total,
		"by_category":   stats,
		"pending":       pending,
		"by_os":         osStats,
		"top_brands":    brandStats,
		"by_price_tier": tierStats,
	})
}

// Update 手动校正
func (ctl *DeviceFingerprintController) Update(c *gin.Context) {
	id := c.Param("id")
	var rec model.DeviceFingerprint
	if ctl.DB.First(&rec, id).Error != nil {
		response.Fail(c, 404, "记录不存在")
		return
	}
	var req struct {
		Category       *string `json:"category"`
		OS             *string `json:"os"`
		OSVersion      *string `json:"os_version"`
		Brand          *string `json:"brand"`
		Model          *string `json:"model"`
		DeviceName     *string `json:"device_name"`
		ReleaseYear    *int    `json:"release_year"`
		LaunchPrice    *string `json:"launch_price"`
		PriceTier      *string `json:"price_tier"`
		ManualOverride *bool   `json:"manual_override"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}

	updates := map[string]interface{}{}
	classificationTouched := false
	if req.Category != nil {
		updates["category"] = *req.Category
		classificationTouched = true
	}
	if req.OS != nil {
		updates["os"] = *req.OS
		classificationTouched = true
	}
	if req.OSVersion != nil {
		updates["os_version"] = *req.OSVersion
		classificationTouched = true
	}
	if req.Brand != nil {
		updates["brand"] = *req.Brand
		classificationTouched = true
	}
	if req.Model != nil {
		updates["model"] = *req.Model
		classificationTouched = true
	}
	if req.DeviceName != nil {
		updates["device_name"] = *req.DeviceName
		classificationTouched = true
	}
	if req.ReleaseYear != nil {
		updates["release_year"] = *req.ReleaseYear
		classificationTouched = true
	}
	if req.LaunchPrice != nil {
		updates["launch_price"] = *req.LaunchPrice
		classificationTouched = true
	}
	if req.PriceTier != nil {
		updates["price_tier"] = *req.PriceTier
		classificationTouched = true
	}
	// 修改任意分类属性时默认锁定 manual_override=true 防止被后台词典/worker 覆写，除非请求显式关闭
	if classificationTouched {
		updates["manual_override"] = true
		now := time.Now()
		updates["classified_at"] = now
	}
	if req.ManualOverride != nil {
		updates["manual_override"] = *req.ManualOverride
	}

	if len(updates) > 0 {
		if err := ctl.DB.Model(&rec).Updates(updates).Error; err != nil {
			response.Fail(c, 500, "更新失败: "+err.Error())
			return
		}
		if dc := deviceclassifier.Default(); dc != nil {
			dc.InvalidateCache(rec.Fingerprint)
		}
	}
	if failDB(c, "回读设备指纹", ctl.DB.First(&rec, id).Error) {
		return
	}
	response.Success(c, rec)
}

// Reclassify 重置等待 worker 重新分类
func (ctl *DeviceFingerprintController) Reclassify(c *gin.Context) {
	id := c.Param("id")
	var rec model.DeviceFingerprint
	if ctl.DB.First(&rec, id).Error != nil {
		response.Fail(c, 404, "记录不存在")
		return
	}
	if failDB(c, "重置设备指纹分类", ctl.DB.Model(&rec).Updates(map[string]interface{}{
		"category":        model.DeviceCategoryUnknown,
		"os":              "",
		"os_version":      "",
		"brand":           "",
		"model":           "",
		"device_name":     "",
		"release_year":    0,
		"launch_price":    "",
		"price_tier":      "",
		"confidence":      0,
		"ai_model":        "",
		"ai_reasoning":    "",
		"manual_override": false,
		"classified_at":   nil,
	}).Error) {
		return
	}
	if dc := deviceclassifier.Default(); dc != nil {
		dc.InvalidateCache(rec.Fingerprint)
	}
	response.SuccessMsg(c, "已重置为待分类")
}

// CatalogClassify 免 AI 一键使用内置 444 款设备词典与品牌规则批量识别全部存量未分类指纹，并补全词典缺失机型
// POST /api/admin/devices/fingerprints/catalog-classify
func (ctl *DeviceFingerprintController) CatalogClassify(c *gin.Context) {
	var (
		scanned, updated int
		err              error
	)
	if dc := deviceclassifier.Default(); dc != nil {
		scanned, updated, err = dc.BackfillCatalog()
	} else {
		scanned, updated, err = deviceclassifier.BackfillCatalogDB(ctl.DB, nil)
	}
	if failDB(c, "离线词典批量识别设备指纹", err) {
		return
	}
	seeded, seedErr := deviceclassifier.SeedCatalogModels(ctl.DB)
	if failDB(c, "补全内置设备词典机型", seedErr) {
		return
	}
	response.Success(c, gin.H{
		"scanned": scanned,
		"updated": updated,
		"seeded":  seeded,
	})
}

// BackfillLogs 使用已识别的设备指纹库与离线词典批量回填历史点击日志与安装日志的品牌/型号/系统版本
// POST /api/admin/devices/fingerprints/backfill-logs
func (ctl *DeviceFingerprintController) BackfillLogs(c *gin.Context) {
	clickUpdated, installUpdated, err := deviceclassifier.BackfillHistoricalLogs(ctl.DB)
	if failDB(c, "回填历史访客与安装日志设备信息", err) {
		return
	}
	response.Success(c, gin.H{
		"click_logs_updated":   clickUpdated,
		"install_logs_updated": installUpdated,
	})
}

// Delete 删除单条
func (ctl *DeviceFingerprintController) Delete(c *gin.Context) {
	id := c.Param("id")
	var rec model.DeviceFingerprint
	if ctl.DB.First(&rec, id).Error != nil {
		response.Fail(c, 404, "记录不存在")
		return
	}
	if failDB(c, "删除设备指纹", ctl.DB.Delete(&rec).Error) {
		return
	}
	if dc := deviceclassifier.Default(); dc != nil {
		dc.InvalidateCache(rec.Fingerprint)
	}
	response.SuccessMsg(c, "已删除")
}
