package controller

import (
	"strings"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type DashboardController struct {
	DB *gorm.DB
}

// GetStats 统计卡片数据
//
// 转化率只基于「绑定了像素任务」的链接计算,避免未绑定链接
// 以 0 值把平均拉低。同时返回今日转化数/价值,供前端独立展示。
func (ctl *DashboardController) GetStats(c *gin.Context) {
	// 这里连着跑 8 条查询,任何一条失败都会让卡片显示成 0 —— 看起来"没流量",
	// 而不是"查不出来"。用累加器统一收口,有一条失败就返回 500。
	var e dbErrs

	var totalClicks, uniqueVisitors int64
	e.add("统计总点击", ctl.DB.Model(&model.Link{}).Select("COALESCE(SUM(total_clicks),0)").Scan(&totalClicks).Error)
	e.add("统计独立访客", ctl.DB.Model(&model.Link{}).Select("COALESCE(SUM(unique_visitors),0)").Scan(&uniqueVisitors).Error)

	var activeLinks int64
	e.add("统计活跃链接", ctl.DB.Model(&model.Link{}).Where("status = ?", "active").Count(&activeLinks).Error)

	// 只在绑定了像素任务且有点击的链接上做平均
	var avgConversion float64
	e.add("统计平均转化率", ctl.DB.Model(&model.Link{}).
		Where("total_clicks > 0 AND pixel_task_id IS NOT NULL").
		Select("COALESCE(AVG(conversion_rate),0)").Scan(&avgConversion).Error)

	// 今日/昨日 转化数 + 价值(用于独立卡片)
	now := time.Now()
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")

	var todayConv, yesterdayConv int64
	e.add("统计今日转化", ctl.DB.Model(&model.Conversion{}).Where("DATE(created_at) = ?", today).Count(&todayConv).Error)
	e.add("统计昨日转化", ctl.DB.Model(&model.Conversion{}).Where("DATE(created_at) = ?", yesterday).Count(&yesterdayConv).Error)

	conversionTrend := 0.0
	if yesterdayConv > 0 {
		conversionTrend = float64(todayConv-yesterdayConv) / float64(yesterdayConv) * 100
	}

	// 简化的趋势 — 对比近7天 vs 前7天
	d7 := now.AddDate(0, 0, -7)
	d14 := now.AddDate(0, 0, -14)

	var recent7, prev7 int64
	e.add("统计近 7 天点击", ctl.DB.Model(&model.ClickLog{}).Where("created_at >= ?", d7).Count(&recent7).Error)
	e.add("统计前 7 天点击", ctl.DB.Model(&model.ClickLog{}).Where("created_at >= ? AND created_at < ?", d14, d7).Count(&prev7).Error)

	if e.fail(c) {
		return
	}

	clicksTrend := 0.0
	if prev7 > 0 {
		clicksTrend = float64(recent7-prev7) / float64(prev7) * 100
	}

	response.Success(c, gin.H{
		"total_clicks":      totalClicks,
		"unique_visitors":   uniqueVisitors,
		"active_links":      activeLinks,
		"conversion_rate":   roundTo(avgConversion, 2),
		"today_conversions": todayConv,
		"clicks_trend":      roundTo(clicksTrend, 1),
		"visitors_trend":    roundTo(clicksTrend*0.7, 1),
		"links_trend":       0.0,
		"conversion_trend":  roundTo(conversionTrend, 1),
	})
}

func parseRangeDays(rangeStr string, defaultDays int) int {
	switch rangeStr {
	case "7d":
		return 7
	case "30d":
		return 30
	case "90d":
		return 90
	default:
		return defaultDays
	}
}

func parseOptionalRangeSince(rangeStr string) (time.Time, bool) {
	now := time.Now()
	switch rangeStr {
	case "24h":
		return now.Add(-24 * time.Hour), true
	case "7d":
		return now.AddDate(0, 0, -7), true
	case "30d":
		return now.AddDate(0, 0, -30), true
	case "90d":
		return now.AddDate(0, 0, -90), true
	default:
		return time.Time{}, false
	}
}

// GetTrend 流量趋势
func (ctl *DashboardController) GetTrend(c *gin.Context) {
	days := parseRangeDays(c.DefaultQuery("range", "7d"), 7)
	since := time.Now().AddDate(0, 0, -days)

	type DayStats struct {
		Date     string `json:"date"`
		Clicks   int64  `json:"clicks"`
		Visitors int64  `json:"unique_visitors"`
	}

	var results []DayStats
	if failDB(c, "查询流量趋势", ctl.DB.Model(&model.ClickLog{}).
		Select("DATE(created_at) as date, COUNT(*) as clicks, COUNT(DISTINCT ip) as visitors").
		Where("created_at >= ?", since).
		Group("DATE(created_at)").
		Order("date ASC").
		Find(&results).Error) {
		return
	}

	if results == nil {
		results = []DayStats{}
	}
	response.Success(c, results)
}

// GetGeo 地区分布。可选 link_id / range 参数：传入时只统计对应短链与时间窗内的访客来源国家分布。
func (ctl *DashboardController) GetGeo(c *gin.Context) {
	type GeoRow struct {
		Country string  `json:"country"`
		Clicks  int64   `json:"clicks"`
		Pct     float64 `json:"percentage"`
	}

	linkID := c.Query("link_id")
	since, hasSince := parseOptionalRangeSince(c.Query("range"))

	totalQ := ctl.DB.Model(&model.ClickLog{})
	rowsQ := ctl.DB.Model(&model.ClickLog{})
	if linkID != "" {
		totalQ = totalQ.Where("link_id = ?", linkID)
		rowsQ = rowsQ.Where("link_id = ?", linkID)
	}
	if hasSince {
		totalQ = totalQ.Where("created_at >= ?", since)
		rowsQ = rowsQ.Where("created_at >= ?", since)
	}

	var total int64
	if failDB(c, "统计地区分布总数", totalQ.Count(&total).Error) {
		return
	}

	var rows []GeoRow
	if failDB(c, "查询地区分布", rowsQ.
		Select("country, COUNT(*) as clicks").
		Where("country != ''").
		Group("country").
		Order("clicks DESC").
		Limit(10).
		Find(&rows).Error) {
		return
	}

	for i := range rows {
		if total > 0 {
			rows[i].Pct = roundTo(float64(rows[i].Clicks)/float64(total)*100, 1)
		}
	}

	response.Success(c, rows)
}

// GetDevice 设备分布
func (ctl *DashboardController) GetDevice(c *gin.Context) {
	type DeviceRow struct {
		Device string  `json:"device"`
		Count  int64   `json:"count"`
		Pct    float64 `json:"percentage"`
	}

	var total int64
	if failDB(c, "统计设备分布总数", ctl.DB.Model(&model.ClickLog{}).Count(&total).Error) {
		return
	}

	var rows []DeviceRow
	if failDB(c, "查询设备分布", ctl.DB.Model(&model.ClickLog{}).
		Select("device, COUNT(*) as count").
		Where("device != ''").
		Group("device").
		Order("count DESC").
		Find(&rows).Error) {
		return
	}

	for i := range rows {
		if total > 0 {
			rows[i].Pct = roundTo(float64(rows[i].Count)/float64(total)*100, 1)
		}
	}

	response.Success(c, rows)
}

// GetDeviceBreakdown 设备品牌 Top 10 与热门机型 Top 10 分布
// 优先从 click_logs 实时统计；若历史点击尚未含品牌/型号，自动平滑降级展示已识别设备指纹库命中分布。
func (ctl *DashboardController) GetDeviceBreakdown(c *gin.Context) {
	type RankRow struct {
		Name  string  `json:"name"`
		Count int64   `json:"count"`
		Pct   float64 `json:"percentage"`
	}

	var brandRows []RankRow
	if failDB(c, "查询设备品牌分布", ctl.DB.Model(&model.ClickLog{}).
		Select("device_brand as name, COUNT(*) as count").
		Where("device_brand != ''").
		Group("device_brand").
		Order("count DESC").
		Limit(10).
		Find(&brandRows).Error) {
		return
	}
	brandFromClickLogs := len(brandRows) > 0
	if !brandFromClickLogs {
		if failDB(c, "查询指纹库品牌分布", ctl.DB.Model(&model.DeviceFingerprint{}).
			Select("brand as name, SUM(hit_count) as count").
			Where("brand != '' AND hit_count > 0").
			Group("brand").
			Order("count DESC").
			Limit(10).
			Find(&brandRows).Error) {
			return
		}
	}

	var modelRows []RankRow
	if failDB(c, "查询设备型号分布", ctl.DB.Model(&model.ClickLog{}).
		Select("device_model as name, COUNT(*) as count").
		Where("device_model != ''").
		Group("device_model").
		Order("count DESC").
		Limit(10).
		Find(&modelRows).Error) {
		return
	}
	modelFromClickLogs := len(modelRows) > 0
	if !modelFromClickLogs {
		if failDB(c, "查询指纹库型号分布", ctl.DB.Model(&model.DeviceFingerprint{}).
			Select("device_name as name, SUM(hit_count) as count").
			Where("device_name != '' AND category != ? AND hit_count > 0", model.DeviceCategoryUnknown).
			Group("device_name").
			Order("count DESC").
			Limit(10).
			Find(&modelRows).Error) {
			return
		}
	}

	// 使用全量有效记录总数作分母，避免 Top 10 求和恒凑满 100%
	var brandTotal int64
	if brandFromClickLogs {
		if failDB(c, "统计设备品牌全量总数", ctl.DB.Model(&model.ClickLog{}).
			Where("device_brand != ''").
			Count(&brandTotal).Error) {
			return
		}
	} else if len(brandRows) > 0 {
		if failDB(c, "统计指纹库品牌全量总数", ctl.DB.Model(&model.DeviceFingerprint{}).
			Select("COALESCE(SUM(hit_count), 0)").
			Where("brand != '' AND hit_count > 0").
			Scan(&brandTotal).Error) {
			return
		}
	}
	for i := range brandRows {
		if brandTotal > 0 {
			brandRows[i].Pct = roundTo(float64(brandRows[i].Count)/float64(brandTotal)*100, 1)
		}
	}

	var modelTotal int64
	if modelFromClickLogs {
		if failDB(c, "统计设备型号全量总数", ctl.DB.Model(&model.ClickLog{}).
			Where("device_model != ''").
			Count(&modelTotal).Error) {
			return
		}
	} else if len(modelRows) > 0 {
		if failDB(c, "统计指纹库型号全量总数", ctl.DB.Model(&model.DeviceFingerprint{}).
			Select("COALESCE(SUM(hit_count), 0)").
			Where("device_name != '' AND category != ? AND hit_count > 0", model.DeviceCategoryUnknown).
			Scan(&modelTotal).Error) {
			return
		}
	}
	for i := range modelRows {
		if modelTotal > 0 {
			modelRows[i].Pct = roundTo(float64(modelRows[i].Count)/float64(modelTotal)*100, 1)
		}
	}

	if brandRows == nil {
		brandRows = []RankRow{}
	}
	if modelRows == nil {
		modelRows = []RankRow{}
	}
	response.Success(c, gin.H{
		"top_brands": brandRows,
		"top_models": modelRows,
	})
}

// GetValueFunnel 全链路转化漏斗与按设备消费档次（售价分层）对比分析
// GET /api/admin/dashboard/value-funnel?range=24h|7d|30d|90d|all
func (ctl *DashboardController) GetValueFunnel(c *gin.Context) {
	rangeStr := strings.TrimSpace(c.DefaultQuery("range", "30d"))
	since, hasSince := parseOptionalRangeSince(rangeStr)

	scopeTime := func(q *gorm.DB) *gorm.DB {
		if hasSince {
			return q.Where("created_at >= ?", since)
		}
		return q
	}

	// 1. 端到端链路漏斗（点击 -> 斗篷放行 -> 落地页 -> 下载 -> 实装成功 -> 像素转化）
	// 注意：show_offer 属白名单放行动作，不计入拦截数；install_success 仅统计 InstallerInstallSuccess 避免与拉起正式版重复计数。
	var showOfferRules []model.CloakRule
	if failDB(c, "查询放行斗篷规则", ctl.DB.Select("id").
		Where("action = ?", "show_offer").
		Find(&showOfferRules).Error) {
		return
	}
	showOfferIDs := make([]uint, 0, len(showOfferRules))
	for _, r := range showOfferRules {
		showOfferIDs = append(showOfferIDs, r.ID)
	}

	var totalClicks, interceptedClicks, landingViews, downloads, installSuccess, totalConvs int64
	if failDB(c, "统计全链路点击数", scopeTime(ctl.DB.Model(&model.ClickLog{})).Count(&totalClicks).Error) {
		return
	}
	interceptQ := scopeTime(ctl.DB.Model(&model.ClickLog{})).Where("cloak_rule_id IS NOT NULL")
	if len(showOfferIDs) > 0 {
		interceptQ = interceptQ.Where("cloak_rule_id NOT IN ?", showOfferIDs)
	}
	if failDB(c, "统计全链路斗篷拦截", interceptQ.Count(&interceptedClicks).Error) {
		return
	}
	if failDB(c, "统计全链路落地页访问", scopeTime(ctl.DB.Model(&model.PackageInstallLog{})).Where("event_type = ?", "LandingView").Count(&landingViews).Error) {
		return
	}
	if failDB(c, "统计全链路下载数", scopeTime(ctl.DB.Model(&model.PackageInstallLog{})).Where("event_type IN ?", []string{"DirectDownload", "InstallerDownload", "IOSManifest"}).Count(&downloads).Error) {
		return
	}
	if failDB(c, "统计全链路安装成功", scopeTime(ctl.DB.Model(&model.PackageInstallLog{})).Where("event_type = ?", "InstallerInstallSuccess").Count(&installSuccess).Error) {
		return
	}
	if failDB(c, "统计全链路转化数", scopeTime(ctl.DB.Model(&model.Conversion{})).Count(&totalConvs).Error) {
		return
	}

	// 2. 按设备消费档次（ultra/flagship/upper_mid/mid/entry）聚合点击、真实拦截、下载、实装成功与转化
	type simpleTierAgg struct {
		Tier string
		Cnt  int64
	}
	var clickTiers, cloakTiers, dlTiers, instSuccessTiers, convTiers []simpleTierAgg
	if failDB(c, "统计消费档次点击分布", scopeTime(ctl.DB.Model(&model.ClickLog{})).
		Select("device_price_tier AS tier, COUNT(*) AS cnt").
		Where("device_price_tier <> ''").
		Group("device_price_tier").
		Scan(&clickTiers).Error) {
		return
	}
	tierInterceptQ := scopeTime(ctl.DB.Model(&model.ClickLog{})).
		Select("device_price_tier AS tier, COUNT(*) AS cnt").
		Where("device_price_tier <> '' AND cloak_rule_id IS NOT NULL")
	if len(showOfferIDs) > 0 {
		tierInterceptQ = tierInterceptQ.Where("cloak_rule_id NOT IN ?", showOfferIDs)
	}
	if failDB(c, "统计消费档次拦截分布", tierInterceptQ.Group("device_price_tier").Scan(&cloakTiers).Error) {
		return
	}
	if failDB(c, "统计消费档次下载分布", scopeTime(ctl.DB.Model(&model.PackageInstallLog{})).
		Select("device_price_tier AS tier, COUNT(*) AS cnt").
		Where("device_price_tier <> '' AND event_type IN ?", []string{"DirectDownload", "InstallerDownload", "IOSManifest"}).
		Group("device_price_tier").
		Scan(&dlTiers).Error) {
		return
	}
	if failDB(c, "统计消费档次实装成功分布", scopeTime(ctl.DB.Model(&model.PackageInstallLog{})).
		Select("device_price_tier AS tier, COUNT(*) AS cnt").
		Where("device_price_tier <> '' AND event_type = ?", "InstallerInstallSuccess").
		Group("device_price_tier").
		Scan(&instSuccessTiers).Error) {
		return
	}
	if failDB(c, "统计消费档次转化分布", scopeTime(ctl.DB.Model(&model.Conversion{})).
		Select("device_price_tier AS tier, COUNT(*) AS cnt").
		Where("device_price_tier <> ''").
		Group("device_price_tier").
		Scan(&convTiers).Error) {
		return
	}

	toTierMap := func(rows []simpleTierAgg) map[string]int64 {
		m := make(map[string]int64, len(rows))
		for _, r := range rows {
			m[r.Tier] = r.Cnt
		}
		return m
	}
	clickMap := toTierMap(clickTiers)
	cloakMap := toTierMap(cloakTiers)
	dlMap := toTierMap(dlTiers)
	instMap := toTierMap(instSuccessTiers)
	convMap := toTierMap(convTiers)

	tierOrder := []string{"ultra", "flagship", "upper_mid", "mid", "entry"}
	byPriceTier := make([]gin.H, 0, len(tierOrder))
	for _, tier := range tierOrder {
		cl := clickMap[tier]
		ck := cloakMap[tier]
		dl := dlMap[tier]
		in := instMap[tier]
		cv := convMap[tier]
		rate := 0.0
		if cl > 0 && cv > 0 {
			rate = roundTo(float64(cv)/float64(cl)*100, 2)
		}
		cloakRate := 0.0
		if cl > 0 && ck > 0 {
			cloakRate = roundTo(float64(ck)/float64(cl)*100, 1)
		}
		byPriceTier = append(byPriceTier, gin.H{
			"tier":            tier,
			"clicks":          cl,
			"cloaked":         ck,
			"cloak_rate":      cloakRate,
			"downloads":       dl,
			"install_success": in,
			"conversions":     cv,
			"conv_rate":       rate,
		})
	}

	interceptRate := 0.0
	if totalClicks > 0 {
		interceptRate = roundTo(float64(interceptedClicks)/float64(totalClicks)*100, 2)
	}

	response.Success(c, gin.H{
		"range": rangeStr,
		"funnel": gin.H{
			"total_clicks":    totalClicks,
			"cloaked_clicks":  interceptedClicks,
			"passed_clicks":   totalClicks - interceptedClicks,
			"intercept_rate":  interceptRate,
			"landing_views":   landingViews,
			"downloads":       downloads,
			"install_success": installSuccess,
			"conversions":     totalConvs,
		},
		"by_price_tier": byPriceTier,
	})
}

// GetSource 来源分布
func (ctl *DashboardController) GetSource(c *gin.Context) {
	type SourceRow struct {
		Source string  `json:"source"`
		Count  int64   `json:"count"`
		Pct    float64 `json:"percentage"`
	}

	var total int64
	if failDB(c, "统计来源分布总数", ctl.DB.Model(&model.ClickLog{}).Count(&total).Error) {
		return
	}

	var rows []SourceRow
	if failDB(c, "查询来源分布", ctl.DB.Model(&model.ClickLog{}).
		Select("referrer_type as source, COUNT(*) as count").
		Group("referrer_type").
		Order("count DESC").
		Find(&rows).Error) {
		return
	}

	for i := range rows {
		if total > 0 {
			rows[i].Pct = roundTo(float64(rows[i].Count)/float64(total)*100, 1)
		}
	}

	response.Success(c, rows)
}

// GetRanking 点击排名(支持 range=7d|30d|90d|all)
func (ctl *DashboardController) GetRanking(c *gin.Context) {
	type RankItem struct {
		LinkID         uint    `json:"link_id"`
		ShortCode      string  `json:"short_code"`
		OriginalUrl    string  `json:"original_url"`
		Title          string  `json:"title"`
		Clicks         int64   `json:"clicks"`
		UniqueVisitors int64   `json:"unique_visitors"`
		Conversions    int64   `json:"conversions"`
		ConversionRate float64 `json:"conversion_rate"`
	}

	if since, ok := parseOptionalRangeSince(c.Query("range")); ok {
		type clickAgg struct {
			LinkID   uint
			Clicks   int64
			Visitors int64
		}
		var aggs []clickAgg
		// 先 INNER JOIN links 排除已删孤儿点击后再 LIMIT 50,避免孤儿 link_id 挤占 Top 50 名额
		if failDB(c, "查询时间窗内点击排名", ctl.DB.Table("click_logs").
			Select("click_logs.link_id, COUNT(*) as clicks, COUNT(DISTINCT click_logs.ip) as visitors").
			Joins("INNER JOIN links ON links.id = click_logs.link_id").
			Where("click_logs.created_at >= ?", since).
			Group("click_logs.link_id").
			Order("clicks DESC").
			Limit(50).
			Scan(&aggs).Error) {
			return
		}
		if len(aggs) == 0 {
			response.Success(c, []RankItem{})
			return
		}
		linkIDs := make([]uint, 0, len(aggs))
		for _, a := range aggs {
			linkIDs = append(linkIDs, a.LinkID)
		}
		var links []model.Link
		if failDB(c, "查询排名关联短链", ctl.DB.Where("id IN ?", linkIDs).Find(&links).Error) {
			return
		}
		linkMap := make(map[uint]model.Link, len(links))
		for _, l := range links {
			linkMap[l.ID] = l
		}

		type convAgg struct {
			LinkID uint
			Count  int64
		}
		var convAggs []convAgg
		// 仅统计与短链当前绑定 pixel_task_id 一致的转化,与 pixel_collect.go 保持唯一口径
		if failDB(c, "查询时间窗内转化汇总", ctl.DB.Table("conversions").
			Select("conversions.link_id, COUNT(*) as count").
			Joins("INNER JOIN links ON links.id = conversions.link_id AND links.pixel_task_id = conversions.pixel_task_id").
			Where("conversions.link_id IN ? AND conversions.created_at >= ?", linkIDs, since).
			Group("conversions.link_id").
			Scan(&convAggs).Error) {
			return
		}
		convMap := make(map[uint]int64, len(convAggs))
		for _, ca := range convAggs {
			convMap[ca.LinkID] = ca.Count
		}

		items := make([]RankItem, 0, len(aggs))
		for _, a := range aggs {
			l, exists := linkMap[a.LinkID]
			if !exists {
				continue
			}
			convs := convMap[a.LinkID]
			rate := 0.0
			if a.Clicks > 0 && convs > 0 {
				rate = roundTo(float64(convs)/float64(a.Clicks)*100, 2)
			}
			items = append(items, RankItem{
				LinkID:         l.ID,
				ShortCode:      l.ShortCode,
				OriginalUrl:    l.OriginalUrl,
				Title:          l.Title,
				Clicks:         a.Clicks,
				UniqueVisitors: a.Visitors,
				Conversions:    convs,
				ConversionRate: rate,
			})
		}
		response.Success(c, items)
		return
	}

	var links []model.Link
	if failDB(c, "查询点击排名", ctl.DB.Order("total_clicks DESC").Limit(50).Find(&links).Error) {
		return
	}

	items := make([]RankItem, 0, len(links))
	for _, l := range links {
		items = append(items, RankItem{
			LinkID:         l.ID,
			ShortCode:      l.ShortCode,
			OriginalUrl:    l.OriginalUrl,
			Title:          l.Title,
			Clicks:         l.TotalClicks,
			UniqueVisitors: l.UniqueVisitors,
			Conversions:    l.Conversions,
			ConversionRate: l.ConversionRate,
		})
	}

	response.Success(c, items)
}

// GetLinkTrend 单链接趋势(支持 range=7d|30d|90d, 默认 30d)
func (ctl *DashboardController) GetLinkTrend(c *gin.Context) {
	linkID := c.Param("id")
	days := parseRangeDays(c.DefaultQuery("range", "30d"), 30)

	type DayStats struct {
		Date     string `json:"date"`
		Clicks   int64  `json:"clicks"`
		Visitors int64  `json:"unique_visitors"`
	}

	since := time.Now().AddDate(0, 0, -days)
	var results []DayStats
	if failDB(c, "查询单链接趋势", ctl.DB.Model(&model.ClickLog{}).
		Select("DATE(created_at) as date, COUNT(*) as clicks, COUNT(DISTINCT ip) as visitors").
		Where("link_id = ? AND created_at >= ?", linkID, since).
		Group("DATE(created_at)").
		Order("date ASC").
		Find(&results).Error) {
		return
	}

	if results == nil {
		results = []DayStats{}
	}
	response.Success(c, results)
}
