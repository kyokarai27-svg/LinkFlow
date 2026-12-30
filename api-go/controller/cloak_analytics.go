package controller

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/classifier"
	"demosite-api/pkg/cloakcache"
	"demosite-api/pkg/deviceclassifier"
	"demosite-api/pkg/geoip"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Simulate 斗篷 2.0 实时调试沙箱（100% 只读无副作用，复用 cloakcache.MatchDetailed 唯一真源）
// POST /api/admin/cloak/simulate
func (ctl *CloakController) Simulate(c *gin.Context) {
	var req struct {
		ShortCode       string `json:"short_code"`
		CloakGroupID    *uint  `json:"cloak_group_id"`
		IP              string `json:"ip"`
		Country         string `json:"country"`
		Region          string `json:"region"`
		City            string `json:"city"`
		ISP             string `json:"isp"`
		ASN             string `json:"asn"`
		IPType          string `json:"ip_type"`
		UserAgent       string `json:"user_agent"`
		AcceptLanguage  string `json:"accept_language"`
		Referer         string `json:"referer"`
		QueryString     string `json:"query_string"`
		UTCHour         *int   `json:"utc_hour"`
		DeviceBrand     string `json:"device_brand"`
		DeviceModel     string `json:"device_model"`
		DevicePriceTier string `json:"device_price_tier"`
		ClientModelHint string `json:"client_model_hint"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数格式错误")
		return
	}

	groupID := req.CloakGroupID
	var linkInfo gin.H
	var shortCodeFound *bool
	if sc := strings.TrimSpace(req.ShortCode); sc != "" {
		var link model.Link
		err := ctl.DB.Where("short_code = ?", sc).First(&link).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				f := false
				shortCodeFound = &f
			} else {
				failDB(c, "查询调试短码", err)
				return
			}
		} else {
			t := true
			shortCodeFound = &t
			if groupID == nil {
				groupID = link.CloakGroupID
			}
			linkInfo = gin.H{
				"id":             link.ID,
				"short_code":     link.ShortCode,
				"title":          link.Title,
				"original_url":   link.OriginalUrl,
				"cloak_group_id": link.CloakGroupID,
			}
		}
	}

	// 准备斗篷规则快照（先拿快照以便准确评估 GeoIP 需求级别）
	cache := cloakcache.Default()
	if cache == nil {
		var groups []model.CloakGroup
		if failDB(c, "加载斗篷分组", ctl.DB.Where("is_active = ?", true).Order("priority ASC, id ASC").Find(&groups).Error) {
			return
		}
		var rules []model.CloakRule
		if len(groups) > 0 {
			if failDB(c, "加载斗篷规则", ctl.DB.Preload("Conditions").Where("is_active = ?", true).Order("group_id ASC, priority ASC, id ASC").Find(&rules).Error) {
				return
			}
		}
		cache = cloakcache.NewFromMemory(groups, rules)
	}

	// 只读补全 GeoIP / ISP / ASN（绝不写点击、不记命中；缓存未命中且规则需要地理字段时执行只读预算查询）
	ip := strings.TrimSpace(req.IP)
	country := strings.ToUpper(strings.TrimSpace(req.Country))
	region := strings.TrimSpace(req.Region)
	city := strings.TrimSpace(req.City)
	isp := strings.TrimSpace(req.ISP)
	asn := geoip.NormalizeASN(req.ASN)
	ipType := strings.ToLower(strings.TrimSpace(req.IPType))

	if ip != "" && (country == "" || asn == "" || ipType == "") {
		if gm := geoip.Default(); gm != nil {
			info, ok := gm.LookupCacheOnly(ip)
			if (!ok || info == nil) && cache.GeoIPRequirement(groupID) != cloakcache.GeoIPNone {
				if looked, lErr := gm.LookupWithBudget(ip, true, redirectGeoBudget); lErr == nil && looked != nil {
					info = looked
					ok = true
				}
			}
			if ok && info != nil {
				if country == "" {
					country = info.Country
				}
				if region == "" {
					region = info.Region
				}
				if city == "" {
					city = info.City
				}
				if isp == "" {
					isp = info.ISP
				}
				if asn == "" {
					asn = geoip.NormalizeASN(info.ASN)
				}
				if ipType == "" {
					ipType = info.IPType
				}
			}
		}
	}
	if asn != "" && ipType == "" {
		if cls := classifier.Default(); cls != nil {
			if r := cls.Lookup(asn); r.Found {
				ipType = r.Category
			}
		}
	}

	// 只读补全设备指纹与新机消费档次（优先走 dc.LookupWithHints 兼容人工与 AI 覆盖，绝不调用 RecordHit）
	ua := strings.TrimSpace(req.UserAgent)
	device := detectDevice(ua)
	browser := detectBrowser(ua)
	osName := detectOS(ua)
	osVer := ""
	brand := strings.TrimSpace(req.DeviceBrand)
	devModel := strings.TrimSpace(req.DeviceModel)
	priceTier := strings.ToLower(strings.TrimSpace(req.DevicePriceTier))
	if ua != "" || req.ClientModelHint != "" || devModel != "" {
		hints := deviceclassifier.ClientHints{
			Model:     firstNonEmpty(req.ClientModelHint, devModel),
			BrandHint: brand,
		}
		var dr deviceclassifier.LookupResult
		if dc := deviceclassifier.Default(); dc != nil {
			dr = dc.LookupWithHints(ua, hints)
		} else {
			dr = deviceclassifier.Resolve(ua, hints)
		}
		if dr.Found {
			if dr.Category == model.DeviceCategoryPhone {
				device = "mobile"
			} else if dr.Category != "" {
				device = dr.Category
			}
			if dr.OS != "" {
				osName = dr.OS
			}
			if dr.OSVersion != "" {
				osVer = dr.OSVersion
			}
			if brand == "" {
				brand = dr.Brand
			}
			if devModel == "" {
				devModel = dr.DeviceName
			}
			if priceTier == "" {
				priceTier = dr.PriceTier
			}
		}
	}

	// 解析模拟 URL 查询参数（完整保留同名多值参数）
	qParams := map[string][]string{}
	if qs := strings.TrimSpace(req.QueryString); qs != "" {
		rawQuery := qs
		if idx := strings.IndexByte(qs, '?'); idx >= 0 {
			rawQuery = qs[idx+1:]
		}
		if parsed, err := url.ParseQuery(rawQuery); err == nil {
			for k, vals := range parsed {
				lk := strings.ToLower(strings.TrimSpace(k))
				if lk == "" || len(vals) == 0 {
					continue
				}
				qParams[lk] = append(qParams[lk], vals...)
			}
		}
	}

	now := time.Now().UTC()
	if req.UTCHour != nil && *req.UTCHour >= 0 && *req.UTCHour <= 23 {
		now = time.Date(now.Year(), now.Month(), now.Day(), *req.UTCHour, 0, 0, 0, time.UTC)
	}

	cv := cloakcache.Visitor{
		IP:              ip,
		Country:         country,
		Region:          region,
		City:            city,
		ISP:             isp,
		ASN:             asn,
		IPType:          ipType,
		Device:          device,
		DeviceBrand:     brand,
		DeviceModel:     devModel,
		DevicePriceTier: priceTier,
		Browser:         browser,
		OS:              osName,
		OSVersion:       osVer,
		Language:        parseLanguage(req.AcceptLanguage),
		Referrer:        strings.TrimSpace(req.Referer),
		UserAgent:       ua,
		Crawler:         detectCrawler(ua),
		QueryParams:     qParams,
		Now:             now,
	}

	result := cache.MatchDetailed(groupID, &cv)
	resp := gin.H{
		"link": linkInfo,
		"visitor": gin.H{
			"ip":                cv.IP,
			"country":           cv.Country,
			"region":            cv.Region,
			"city":              cv.City,
			"isp":               cv.ISP,
			"asn":               cv.ASN,
			"ip_type":           cv.IPType,
			"device":            cv.Device,
			"device_brand":      cv.DeviceBrand,
			"device_model":      cv.DeviceModel,
			"device_price_tier": cv.DevicePriceTier,
			"browser":           cv.Browser,
			"os":                cv.OS,
			"os_version":        cv.OSVersion,
			"language":          cv.Language,
			"crawler":           cv.Crawler,
			"query_params":      cv.QueryParams,
			"utc_hour":          now.Hour(),
		},
		"result": result,
	}
	if shortCodeFound != nil {
		resp["short_code_found"] = *shortCodeFound
	}
	response.Success(c, resp)
}

// GetAnalytics 斗篷命中拦截统计看板（按时间窗统计真实拦截率、动作分布、Top 触发规则、Top 拦截国家/ASN/IP 类型）
// 注意：show_offer 属白名单放行动作，不计入拦截数/拦截率，归入放行口径。
// GET /api/admin/cloak/analytics?range=24h|7d|30d|all
func (ctl *CloakController) GetAnalytics(c *gin.Context) {
	rangeStr := strings.TrimSpace(c.DefaultQuery("range", "7d"))
	since, hasSince := parseOptionalRangeSince(rangeStr)

	base := func() *gorm.DB {
		q := ctl.DB.Model(&model.ClickLog{})
		if hasSince {
			q = q.Where("created_at >= ?", since)
		}
		return q
	}

	var totalClicks, cloakMatchedClicks int64
	if failDB(c, "统计总点击数", base().Count(&totalClicks).Error) {
		return
	}
	if failDB(c, "统计斗篷命中数", base().Where("cloak_rule_id IS NOT NULL").Count(&cloakMatchedClicks).Error) {
		return
	}

	type ruleHitRow struct {
		RuleID uint  `json:"rule_id"`
		Hits   int64 `json:"hits"`
	}
	var allRuleHits []ruleHitRow
	if failDB(c, "统计全量规则命中分布", base().
		Select("cloak_rule_id AS rule_id, COUNT(*) AS hits").
		Where("cloak_rule_id IS NOT NULL").
		Group("cloak_rule_id").
		Order("hits DESC").
		Scan(&allRuleHits).Error) {
		return
	}

	// 加载所有规则与分组元信息
	var allRules []model.CloakRule
	if failDB(c, "加载斗篷规则元信息", ctl.DB.Find(&allRules).Error) {
		return
	}
	ruleMap := make(map[uint]model.CloakRule, len(allRules))
	showOfferRuleIDs := make([]uint, 0)
	for _, r := range allRules {
		ruleMap[r.ID] = r
		if r.Action == "show_offer" {
			showOfferRuleIDs = append(showOfferRuleIDs, r.ID)
		}
	}
	var allGroups []model.CloakGroup
	if failDB(c, "加载斗篷分组元信息", ctl.DB.Find(&allGroups).Error) {
		return
	}
	groupMap := make(map[uint]string, len(allGroups))
	for _, g := range allGroups {
		groupMap[g.ID] = g.Name
	}

	// 动作分布：保证 sum(by_action) == totalClicks 严格守恒（已删规则归入 deleted 桶）
	actionCounts := map[string]int64{
		"normal":     totalClicks - cloakMatchedClicks,
		"show_safe":  0,
		"show_offer": 0,
		"redirect":   0,
		"block":      0,
		"deleted":    0,
	}
	for _, rh := range allRuleHits {
		if r, ok := ruleMap[rh.RuleID]; ok {
			if _, exists := actionCounts[r.Action]; exists {
				actionCounts[r.Action] += rh.Hits
			} else {
				actionCounts["deleted"] += rh.Hits
			}
		} else {
			actionCounts["deleted"] += rh.Hits
		}
	}

	// show_offer 属白名单放行动作，不计入拦截数/拦截率
	interceptedClicks := actionCounts["show_safe"] + actionCounts["redirect"] + actionCounts["block"] + actionCounts["deleted"]
	passedClicks := totalClicks - interceptedClicks

	limitRules := allRuleHits
	if len(limitRules) > 20 {
		limitRules = limitRules[:20]
	}
	topRules := make([]gin.H, 0, len(limitRules))
	for _, rh := range limitRules {
		r, exists := ruleMap[rh.RuleID]
		ruleName := r.Name
		action := r.Action
		if !exists {
			ruleName = fmt.Sprintf("#%d (已删除)", rh.RuleID)
			action = "deleted"
		} else if ruleName == "" {
			ruleName = fmt.Sprintf("#%d", rh.RuleID)
		}
		topRules = append(topRules, gin.H{
			"rule_id":      rh.RuleID,
			"rule_name":    ruleName,
			"group_id":     r.GroupID,
			"group_name":   groupMap[r.GroupID],
			"action":       action,
			"is_intercept": action != "show_offer",
			"hits":         rh.Hits,
			"total_hits":   r.MatchCount,
			"is_active":    r.IsActive,
		})
	}

	interceptBase := func() *gorm.DB {
		q := base().Where("cloak_rule_id IS NOT NULL")
		if len(showOfferRuleIDs) > 0 {
			q = q.Where("cloak_rule_id NOT IN ?", showOfferRuleIDs)
		}
		return q
	}

	type dimRow struct {
		Name  string `json:"name"`
		Count int64  `json:"count"`
	}
	var topCountries, topIPTypes []dimRow
	if failDB(c, "统计拦截国家分布", interceptBase().
		Select("country AS name, COUNT(*) AS count").
		Where("country <> ''").
		Group("country").Order("count DESC").Limit(10).
		Scan(&topCountries).Error) {
		return
	}
	if failDB(c, "统计拦截IP类型分布", interceptBase().
		Select("ip_type AS name, COUNT(*) AS count").
		Where("ip_type <> ''").
		Group("ip_type").Order("count DESC").Limit(10).
		Scan(&topIPTypes).Error) {
		return
	}

	// ASN + ISP 改用标准 SQL 分组后在 Go 侧拼接展示名，避免 CONCAT 方言耦合
	type asnAggRow struct {
		ASN   string
		ISP   string
		Count int64
	}
	var asnRows []asnAggRow
	if failDB(c, "统计拦截ASN分布", interceptBase().
		Select("asn, isp, COUNT(*) AS count").
		Where("asn <> ''").
		Group("asn, isp").Order("count DESC").Limit(10).
		Scan(&asnRows).Error) {
		return
	}
	topASNs := make([]dimRow, 0, len(asnRows))
	for _, ar := range asnRows {
		label := ar.ASN
		if ar.ISP != "" {
			label = ar.ASN + " · " + ar.ISP
		}
		topASNs = append(topASNs, dimRow{Name: label, Count: ar.Count})
	}

	interceptRate := 0.0
	if totalClicks > 0 {
		interceptRate = roundTo(float64(interceptedClicks)/float64(totalClicks)*100, 2)
	}

	response.Success(c, gin.H{
		"range":           rangeStr,
		"total_clicks":    totalClicks,
		"cloaked_clicks":  interceptedClicks,
		"cloak_rule_hits": cloakMatchedClicks,
		"passed_clicks":   passedClicks,
		"intercept_rate":  interceptRate,
		"by_action":       actionCounts,
		"top_rules":       topRules,
		"top_countries":   topCountries,
		"top_ip_types":    topIPTypes,
		"top_asns":        topASNs,
	})
}
