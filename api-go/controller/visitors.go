package controller

import (
	"encoding/csv"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/geoip"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// VisitorsController 访客日志(按 ip + short_code 聚合)
//
// 完全从 click_logs 直接读 —— 写入时已经持久化了所有 GeoIP/设备字段,
// 这里 0 缓存依赖、0 二次查询。
type VisitorsController struct {
	DB *gorm.DB
}

// visitorRow 一行展示数据
type visitorRow struct {
	IP                 string    `json:"ip"`
	ShortCode          string    `json:"short_code"`
	LinkID             uint      `json:"link_id"`
	LinkTitle          string    `json:"link_title"`
	TargetURL          string    `json:"target_url"`   // 实际跳转地址
	OutcomeKind        string    `json:"outcome_kind"` // normal / cloak_safe / cloak_offer / cloak_redirect / cloak_block
	OutcomeName        string    `json:"outcome_name"` // cloak rule 名称(如有)
	CloakRuleID        *uint     `json:"cloak_rule_id,omitempty"`
	LatestClickID      string    `json:"latest_click_id"`
	Visits             int64     `json:"visits"`
	ConversionsCount   int64     `json:"conversions_count"`
	InstallEventsCount int64     `json:"install_events_count"`
	FirstSeen          time.Time `json:"first_seen"`
	LastSeen           time.Time `json:"last_seen"`
	// 全部从 click_logs 直接读
	Country           string `json:"country"`
	Region            string `json:"region"`
	City              string `json:"city"`
	ISP               string `json:"isp"`
	ASN               string `json:"asn"`
	IPType            string `json:"ip_type"`
	Device            string `json:"device"`
	DeviceBrand       string `json:"device_brand"`
	DeviceModel       string `json:"device_model"`
	DevicePriceTier   string `json:"device_price_tier"`
	DeviceReleaseYear int    `json:"device_release_year"`
	Browser           string `json:"browser"`
	OS                string `json:"os"`
	OSVersion         string `json:"os_version"`
	Referrer          string `json:"referrer"`
	UserAgent         string `json:"user_agent"`
	AcceptLanguage    string `json:"accept_language"`
}

type visitorFilter struct {
	Keyword   string
	Country   string
	ShortCode string
	Brand     string
	PriceTier string
	IPType    string
	ASN       string
	Converted string
	Outcome   string
	Since     *time.Time
}

func parseVisitorFilter(c *gin.Context) visitorFilter {
	f := visitorFilter{
		Keyword:   strings.TrimSpace(c.Query("keyword")),
		Country:   strings.ToUpper(strings.TrimSpace(c.Query("country"))),
		ShortCode: strings.TrimSpace(c.Query("short_code")),
		Brand:     strings.TrimSpace(c.Query("brand")),
		PriceTier: strings.ToLower(strings.TrimSpace(c.Query("price_tier"))),
		IPType:    strings.ToLower(strings.TrimSpace(c.Query("ip_type"))),
		ASN:       geoip.NormalizeASN(strings.TrimSpace(c.Query("asn"))),
		Converted: strings.ToLower(strings.TrimSpace(c.Query("converted"))),
		Outcome:   strings.TrimSpace(c.Query("outcome")),
	}
	if since, ok := parseOptionalRangeSince(strings.TrimSpace(c.Query("range"))); ok {
		f.Since = &since
	}
	return f
}

// applyVisitorFilters 把搜索 / 国家 / 短码 / 品牌 / 消费档次 / IP类型 / ASN / 转化态 / 时间窗 / 处理结果套到聚合查询上。
// 列表查询、总数统计与 CSV 导出共用唯一实现,保证所见即所导。
func applyVisitorFilters(q *gorm.DB, f visitorFilter) *gorm.DB {
	if f.Keyword != "" {
		kw := "%" + f.Keyword + "%"
		q = q.Where("ip LIKE ? OR short_code LIKE ? OR city LIKE ? OR isp LIKE ? OR asn LIKE ? OR device_brand LIKE ? OR device_model LIKE ?", kw, kw, kw, kw, kw, kw, kw)
	}
	if f.Country != "" && f.Country != "ALL" {
		q = q.Where("country = ?", f.Country)
	}
	if f.ShortCode != "" && f.ShortCode != "all" {
		q = q.Where("short_code = ?", f.ShortCode)
	}
	if f.Brand != "" && f.Brand != "all" {
		q = q.Where("device_brand = ?", f.Brand)
	}
	if f.PriceTier != "" && f.PriceTier != "all" {
		q = q.Where("device_price_tier = ?", f.PriceTier)
	}
	if f.IPType != "" && f.IPType != "all" {
		if f.IPType == "hosting" || f.IPType == "datacenter" {
			q = q.Where("ip_type IN ?", []string{"hosting", "datacenter"})
		} else {
			q = q.Where("ip_type = ?", f.IPType)
		}
	}
	if f.ASN != "" {
		q = q.Where("asn = ?", f.ASN)
	}
	if f.Converted == "yes" {
		if f.Since != nil {
			q = q.Where("EXISTS (SELECT 1 FROM conversions WHERE conversions.ip = click_logs.ip AND conversions.created_at >= ? AND (conversions.short_code = click_logs.short_code OR conversions.link_id = click_logs.link_id))", *f.Since)
		} else {
			q = q.Where("EXISTS (SELECT 1 FROM conversions WHERE conversions.ip = click_logs.ip AND (conversions.short_code = click_logs.short_code OR conversions.link_id = click_logs.link_id))")
		}
	} else if f.Converted == "no" {
		if f.Since != nil {
			q = q.Where("NOT EXISTS (SELECT 1 FROM conversions WHERE conversions.ip = click_logs.ip AND conversions.created_at >= ? AND (conversions.short_code = click_logs.short_code OR conversions.link_id = click_logs.link_id))", *f.Since)
		} else {
			q = q.Where("NOT EXISTS (SELECT 1 FROM conversions WHERE conversions.ip = click_logs.ip AND (conversions.short_code = click_logs.short_code OR conversions.link_id = click_logs.link_id))")
		}
	}
	if f.Since != nil {
		q = q.Where("created_at >= ?", *f.Since)
	}
	switch f.Outcome {
	case "cloak":
		q = q.Having("MAX(cloak_rule_id) IS NOT NULL")
	case "normal":
		q = q.Having("MAX(cloak_rule_id) IS NULL")
	}
	return q
}

type visitorAggRow struct {
	IP                string
	ShortCode         string
	LinkID            uint
	Visits            int64
	FirstSeen         time.Time
	LastSeen          time.Time
	Country           string
	Region            string
	City              string
	ISP               string
	ASN               string
	IPType            string
	Device            string
	DeviceBrand       string
	DeviceModel       string
	DevicePriceTier   string
	DeviceReleaseYear int
	Browser           string
	OS                string
	OSVersion         string
	Referrer          string
	UserAgent         string
	AcceptLanguage    string
	LatestClickID     string
	RuleID            *uint
	CloakRuleID       *uint
}

func (ctl *VisitorsController) queryVisitorRows(f visitorFilter, offset, limit int) ([]visitorRow, error) {
	q := ctl.DB.Table("click_logs").
		Select(`
			ip,
			short_code,
			MAX(link_id) as link_id,
			COUNT(*) as visits,
			MIN(created_at) as first_seen,
			MAX(created_at) as last_seen,
			MAX(country) as country,
			MAX(region) as region,
			MAX(city) as city,
			MAX(isp) as isp,
			MAX(asn) as asn,
			MAX(ip_type) as ip_type,
			MAX(device) as device,
			MAX(device_brand) as device_brand,
			MAX(device_model) as device_model,
			MAX(device_price_tier) as device_price_tier,
			MAX(device_release_year) as device_release_year,
			MAX(browser) as browser,
			MAX(os) as os,
			MAX(os_version) as os_version,
			MAX(referrer) as referrer,
			MAX(user_agent) as user_agent,
			MAX(accept_language) as accept_language,
			MAX(rule_id) as rule_id,
			MAX(cloak_rule_id) as cloak_rule_id
		`).
		Group("ip, short_code")

	q = applyVisitorFilters(q, f)

	var rows []visitorAggRow
	if err := q.Order("last_seen DESC").Offset(offset).Limit(limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	return ctl.hydrateVisitorRows(rows, f.Since)
}

func (ctl *VisitorsController) hydrateVisitorRows(rows []visitorAggRow, since *time.Time) ([]visitorRow, error) {
	linkIDs := make(map[uint]struct{})
	ruleIDs := make(map[uint]struct{})
	cloakRuleIDs := make(map[uint]struct{})
	for _, r := range rows {
		if r.LinkID > 0 {
			linkIDs[r.LinkID] = struct{}{}
		}
		if r.RuleID != nil && *r.RuleID > 0 {
			ruleIDs[*r.RuleID] = struct{}{}
		}
		if r.CloakRuleID != nil && *r.CloakRuleID > 0 {
			cloakRuleIDs[*r.CloakRuleID] = struct{}{}
		}
	}

	linkMap := make(map[uint]model.Link)
	if len(linkIDs) > 0 {
		var links []model.Link
		if err := ctl.DB.Where("id IN ?", keysToSlice(linkIDs)).Find(&links).Error; err != nil {
			return nil, err
		}
		for _, l := range links {
			linkMap[l.ID] = l
		}
	}

	ruleMap := make(map[uint]model.RoutingRule)
	if len(ruleIDs) > 0 {
		var rules []model.RoutingRule
		if err := ctl.DB.Where("id IN ?", keysToSlice(ruleIDs)).Find(&rules).Error; err != nil {
			return nil, err
		}
		for _, r := range rules {
			ruleMap[r.ID] = r
		}
	}

	cloakMap := make(map[uint]model.CloakRule)
	if len(cloakRuleIDs) > 0 {
		var cs []model.CloakRule
		if err := ctl.DB.Where("id IN ?", keysToSlice(cloakRuleIDs)).Find(&cs).Error; err != nil {
			return nil, err
		}
		for _, cr := range cs {
			cloakMap[cr.ID] = cr
		}
	}

	// 批量聚合当前页访客关联的像素转化数与安装事件数（0 次 N+1 查询）
	ipSet := make(map[string]struct{}, len(rows))
	for _, r := range rows {
		if r.IP != "" {
			ipSet[r.IP] = struct{}{}
		}
	}
	ips := make([]string, 0, len(ipSet))
	for ip := range ipSet {
		ips = append(ips, ip)
	}
	convByIPCode := make(map[string]int64)
	convByIPLink := make(map[string]int64)
	convByIPTotal := make(map[string]int64)
	installByIP := make(map[string]int64)
	latestClickIDByIPCode := make(map[string]string)
	if len(ips) > 0 {
		// 精确取每个 (ip, short_code) 按时间/ID 最新的非空 click_id，禁止用 MAX(click_id) 按随机十六进制字典序错取
		type clickLatestRow struct {
			IP        string
			ShortCode string
			ClickID   string
		}
		clQ := ctl.DB.Model(&model.ClickLog{}).
			Select("ip, short_code, click_id").
			Where("ip IN ? AND click_id <> ''", ips)
		if since != nil {
			clQ = clQ.Where("created_at >= ?", *since)
		}
		var clRows []clickLatestRow
		if err := clQ.Order("created_at DESC, id DESC").Limit(len(rows) * 10).Scan(&clRows).Error; err != nil {
			return nil, err
		}
		for _, cr := range clRows {
			k := cr.IP + "|" + cr.ShortCode
			if _, exists := latestClickIDByIPCode[k]; !exists {
				latestClickIDByIPCode[k] = cr.ClickID
			}
		}

		// 下推时间窗并同时按 (ip, short_code) 与 (ip, link_id) 统计转化数
		type convCntRow struct {
			IP        string
			ShortCode string
			LinkID    *uint
			Cnt       int64
		}
		cQ := ctl.DB.Model(&model.Conversion{}).
			Select("ip, short_code, link_id, COUNT(*) AS cnt").
			Where("ip IN ?", ips)
		if since != nil {
			cQ = cQ.Where("created_at >= ?", *since)
		}
		var cRows []convCntRow
		if err := cQ.Group("ip, short_code, link_id").Scan(&cRows).Error; err != nil {
			return nil, err
		}
		for _, cr := range cRows {
			if cr.ShortCode != "" {
				convByIPCode[cr.IP+"|"+cr.ShortCode] += cr.Cnt
			}
			if cr.LinkID != nil && *cr.LinkID > 0 {
				convByIPLink[fmt.Sprintf("%s|%d", cr.IP, *cr.LinkID)] += cr.Cnt
			}
			convByIPTotal[cr.IP] += cr.Cnt
		}

		type instCntRow struct {
			IP  string
			Cnt int64
		}
		iQ := ctl.DB.Model(&model.PackageInstallLog{}).
			Select("ip, COUNT(*) AS cnt").
			Where("ip IN ?", ips)
		if since != nil {
			iQ = iQ.Where("created_at >= ?", *since)
		}
		var iRows []instCntRow
		if err := iQ.Group("ip").Scan(&iRows).Error; err != nil {
			return nil, err
		}
		for _, ir := range iRows {
			installByIP[ir.IP] = ir.Cnt
		}
	}

	out := make([]visitorRow, 0, len(rows))
	for _, r := range rows {
		convs := convByIPCode[r.IP+"|"+r.ShortCode]
		if r.LinkID > 0 {
			if byLink := convByIPLink[fmt.Sprintf("%s|%d", r.IP, r.LinkID)]; byLink > convs {
				convs = byLink
			}
		}
		if convs == 0 && r.ShortCode == "" {
			convs = convByIPTotal[r.IP]
		}
		row := visitorRow{
			IP:                 r.IP,
			ShortCode:          r.ShortCode,
			LinkID:             r.LinkID,
			CloakRuleID:        r.CloakRuleID,
			LatestClickID:      latestClickIDByIPCode[r.IP+"|"+r.ShortCode],
			Visits:             r.Visits,
			ConversionsCount:   convs,
			InstallEventsCount: installByIP[r.IP],
			FirstSeen:          r.FirstSeen,
			LastSeen:           r.LastSeen,
			Country:            r.Country,
			Region:             r.Region,
			City:               r.City,
			ISP:                r.ISP,
			ASN:                r.ASN,
			IPType:             r.IPType,
			Device:             r.Device,
			DeviceBrand:        r.DeviceBrand,
			DeviceModel:        r.DeviceModel,
			DevicePriceTier:    r.DevicePriceTier,
			DeviceReleaseYear:  r.DeviceReleaseYear,
			Browser:            r.Browser,
			OS:                 r.OS,
			OSVersion:          r.OSVersion,
			Referrer:           r.Referrer,
			UserAgent:          r.UserAgent,
			AcceptLanguage:     r.AcceptLanguage,
		}

		if link, ok := linkMap[r.LinkID]; ok {
			row.LinkTitle = link.Title
			row.TargetURL = link.OriginalUrl
		}

		if r.CloakRuleID != nil {
			if cr, ok := cloakMap[*r.CloakRuleID]; ok {
				row.OutcomeName = cr.Name
				switch cr.Action {
				case "show_safe":
					row.OutcomeKind = "cloak_safe"
					row.TargetURL = cr.SafePageUrl
				case "show_offer":
					row.OutcomeKind = "cloak_offer"
				case "redirect":
					row.OutcomeKind = "cloak_redirect"
					row.TargetURL = cr.OfferPageUrl
				case "block":
					row.OutcomeKind = "cloak_block"
					row.TargetURL = ""
				}
			}
		}
		if r.RuleID != nil && row.OutcomeKind != "cloak_safe" && row.OutcomeKind != "cloak_redirect" && row.OutcomeKind != "cloak_block" {
			if rule, ok := ruleMap[*r.RuleID]; ok {
				row.TargetURL = rule.TargetUrl
			}
		}
		if row.OutcomeKind == "" {
			row.OutcomeKind = "normal"
		}

		out = append(out, row)
	}
	return out, nil
}

// GetVisitors 访客日志列表
func (ctl *VisitorsController) GetVisitors(c *gin.Context) {
	page, pageSize, offset := pageParams(c, 30)
	f := parseVisitorFilter(c)

	countSub := applyVisitorFilters(
		ctl.DB.Table("click_logs").Select("ip, short_code").Group("ip, short_code"),
		f,
	)
	var total int64
	if failDB(c, "统计访客总数", ctl.DB.
		Raw("SELECT COUNT(*) FROM (?) t", countSub).
		Scan(&total).Error) {
		return
	}

	out, err := ctl.queryVisitorRows(f, offset, pageSize)
	if failDB(c, "查询访客日志", err) {
		return
	}

	response.Success(c, gin.H{
		"list":      out,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

func csvSafeCell(s string) string {
	if s == "" {
		return ""
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

// ExportVisitors 导出当前筛选条件下的访客日志为 UTF-8 CSV(最多 10,000 行)
// GET /api/admin/analytics/visitors/export
func (ctl *VisitorsController) ExportVisitors(c *gin.Context) {
	const maxExportRows = 10000
	f := parseVisitorFilter(c)

	rows, err := ctl.queryVisitorRows(f, 0, maxExportRows)
	if failDB(c, "导出访客日志", err) {
		return
	}

	filename := fmt.Sprintf("visitors_%s.csv", time.Now().Format("20060102_150405"))
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Header("Cache-Control", "no-store")
	// UTF-8 BOM, 确保 Excel 打开中文不乱码
	_, _ = c.Writer.Write([]byte{0xEF, 0xBB, 0xBF})

	w := csv.NewWriter(c.Writer)
	_ = w.Write([]string{
		"IP", "ShortCode", "Country", "Region", "City", "ISP", "ASN", "IPType",
		"Device", "DeviceBrand", "DeviceModel", "PriceTier", "OS", "OSVersion", "Browser",
		"Outcome", "RuleName", "TargetURL", "Visits", "Conversions", "InstallEvents",
		"FirstSeen", "LastSeen", "Referrer",
	})
	for _, r := range rows {
		_ = w.Write([]string{
			csvSafeCell(r.IP),
			csvSafeCell(r.ShortCode),
			csvSafeCell(r.Country),
			csvSafeCell(r.Region),
			csvSafeCell(r.City),
			csvSafeCell(r.ISP),
			csvSafeCell(r.ASN),
			csvSafeCell(r.IPType),
			csvSafeCell(r.Device),
			csvSafeCell(r.DeviceBrand),
			csvSafeCell(r.DeviceModel),
			csvSafeCell(r.DevicePriceTier),
			csvSafeCell(r.OS),
			csvSafeCell(r.OSVersion),
			csvSafeCell(r.Browser),
			csvSafeCell(r.OutcomeKind),
			csvSafeCell(r.OutcomeName),
			csvSafeCell(r.TargetURL),
			strconv.FormatInt(r.Visits, 10),
			strconv.FormatInt(r.ConversionsCount, 10),
			strconv.FormatInt(r.InstallEventsCount, 10),
			r.FirstSeen.Format("2006-01-02 15:04:05"),
			r.LastSeen.Format("2006-01-02 15:04:05"),
			csvSafeCell(r.Referrer),
		})
	}
	w.Flush()
}

type journeyEvent struct {
	Stage           string    `json:"stage"` // click / cloak / install / conversion
	EventType       string    `json:"event_type"`
	Title           string    `json:"title"`
	Detail          string    `json:"detail"`
	ShortCode       string    `json:"short_code,omitempty"`
	AppName         string    `json:"app_name,omitempty"`
	PixelName       string    `json:"pixel_name,omitempty"`
	ClickID         string    `json:"click_id,omitempty"`
	IP              string    `json:"ip"`
	Country         string    `json:"country,omitempty"`
	DeviceModel     string    `json:"device_model,omitempty"`
	DevicePriceTier string    `json:"device_price_tier,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

// GetVisitorJourney 全链路访客归因时间轴（串联 短链点击/斗篷判定 -> 落地页/下载 -> 安装器 7 阶段 -> 像素转化）
// GET /api/admin/analytics/visitors/journey?ip=...&click_id=...&short_code=...
func (ctl *VisitorsController) GetVisitorJourney(c *gin.Context) {
	ip := strings.TrimSpace(c.Query("ip"))
	clickID := strings.TrimSpace(c.Query("click_id"))
	shortCode := strings.TrimSpace(c.Query("short_code"))
	if ip == "" && clickID == "" {
		response.BadRequest(c, "请至少提供 ip 或 click_id 参数")
		return
	}

	const perTableLimit = 100

	// 1. 查询点击日志（含斗篷命中）
	var clicks []model.ClickLog
	cq := ctl.DB.Model(&model.ClickLog{})
	switch {
	case clickID != "" && ip != "":
		cq = cq.Where("click_id = ? OR ip = ?", clickID, ip)
	case clickID != "":
		cq = cq.Where("click_id = ?", clickID)
	default:
		cq = cq.Where("ip = ?", ip)
	}
	if shortCode != "" {
		cq = cq.Where("short_code = ?", shortCode)
	}
	if failDB(c, "查询访客点击轨迹", cq.Order("created_at DESC").Limit(perTableLimit).Find(&clicks).Error) {
		return
	}

	// 若仅传 click_id 且命中点击，反推出访客 IP 便于串联无 click_id 的安装日志
	if ip == "" && len(clicks) > 0 {
		ip = clicks[0].IP
	}

	// 2. 查询安装包下载与安装器全链路明细
	var installs []model.PackageInstallLog
	iq := ctl.DB.Model(&model.PackageInstallLog{})
	switch {
	case clickID != "" && ip != "":
		iq = iq.Where("click_id = ? OR ip = ?", clickID, ip)
	case clickID != "":
		iq = iq.Where("click_id = ?", clickID)
	default:
		iq = iq.Where("ip = ?", ip)
	}
	if failDB(c, "查询访客安装轨迹", iq.Order("created_at DESC").Limit(perTableLimit).Find(&installs).Error) {
		return
	}

	// 3. 查询像素转化事件（传 short_code 时同步按 short_code 或对应 link_id 过滤）
	var convs []model.Conversion
	vq := ctl.DB.Model(&model.Conversion{})
	switch {
	case clickID != "" && ip != "":
		vq = vq.Where("click_id = ? OR ip = ?", clickID, ip)
	case clickID != "":
		vq = vq.Where("click_id = ?", clickID)
	default:
		vq = vq.Where("ip = ?", ip)
	}
	if shortCode != "" {
		var linkIDsForCode []uint
		for _, cl := range clicks {
			if cl.LinkID > 0 {
				linkIDsForCode = append(linkIDsForCode, cl.LinkID)
			}
		}
		if len(linkIDsForCode) > 0 {
			vq = vq.Where("(short_code = ? OR link_id IN ?)", shortCode, linkIDsForCode)
		} else {
			vq = vq.Where("short_code = ?", shortCode)
		}
	}
	if failDB(c, "查询访客转化轨迹", vq.Order("created_at DESC").Limit(perTableLimit).Find(&convs).Error) {
		return
	}

	// 4. 批量补全关联元信息（短链标题 / 斗篷规则名 / 应用名 / 像素任务名）
	cloakIDs := map[uint]struct{}{}
	appIDs := map[uint]struct{}{}
	pixelIDs := map[uint]struct{}{}
	for _, cl := range clicks {
		if cl.CloakRuleID != nil && *cl.CloakRuleID > 0 {
			cloakIDs[*cl.CloakRuleID] = struct{}{}
		}
	}
	for _, in := range installs {
		if in.AppID > 0 {
			appIDs[in.AppID] = struct{}{}
		}
	}
	for _, cv := range convs {
		if cv.PixelTaskID > 0 {
			pixelIDs[cv.PixelTaskID] = struct{}{}
		}
	}

	cloakMap := map[uint]model.CloakRule{}
	if len(cloakIDs) > 0 {
		var crs []model.CloakRule
		if failDB(c, "查询轨迹斗篷规则", ctl.DB.Where("id IN ?", keysToSlice(cloakIDs)).Find(&crs).Error) {
			return
		}
		for _, cr := range crs {
			cloakMap[cr.ID] = cr
		}
	}
	appMap := map[uint]model.AppDistribution{}
	if len(appIDs) > 0 {
		var apps []model.AppDistribution
		if failDB(c, "查询轨迹关联应用", ctl.DB.Select("id, name, slug").Where("id IN ?", keysToSlice(appIDs)).Find(&apps).Error) {
			return
		}
		for _, a := range apps {
			appMap[a.ID] = a
		}
	}
	pixelMap := map[uint]model.PixelTask{}
	if len(pixelIDs) > 0 {
		var pts []model.PixelTask
		if failDB(c, "查询轨迹像素任务", ctl.DB.Select("id, name, token").Where("id IN ?", keysToSlice(pixelIDs)).Find(&pts).Error) {
			return
		}
		for _, pt := range pts {
			pixelMap[pt.ID] = pt
		}
	}

	events := make([]journeyEvent, 0, len(clicks)+len(installs)+len(convs))
	var cloakHits, landingViews, downloads, installSuccess int64
	profile := gin.H{}
	setProfile := func(country, region, city, isp, asn, ipType, device, brand, devModel, priceTier string, releaseYear int, osName, osVer, browser string) {
		if profile["country"] == nil && country != "" {
			profile["country"] = country
		}
		if profile["region"] == nil && region != "" {
			profile["region"] = region
		}
		if profile["city"] == nil && city != "" {
			profile["city"] = city
		}
		if profile["isp"] == nil && isp != "" {
			profile["isp"] = isp
		}
		if profile["asn"] == nil && asn != "" {
			profile["asn"] = asn
		}
		if profile["ip_type"] == nil && ipType != "" {
			profile["ip_type"] = ipType
		}
		if profile["device"] == nil && device != "" {
			profile["device"] = device
		}
		if profile["device_brand"] == nil && brand != "" {
			profile["device_brand"] = brand
		}
		if profile["device_model"] == nil && devModel != "" {
			profile["device_model"] = devModel
		}
		if profile["device_price_tier"] == nil && priceTier != "" {
			profile["device_price_tier"] = priceTier
		}
		if profile["device_release_year"] == nil && releaseYear > 0 {
			profile["device_release_year"] = releaseYear
		}
		if profile["os"] == nil && osName != "" {
			profile["os"] = osName
		}
		if profile["os_version"] == nil && osVer != "" {
			profile["os_version"] = osVer
		}
		if profile["browser"] == nil && browser != "" {
			profile["browser"] = browser
		}
	}

	for _, cl := range clicks {
		setProfile(cl.Country, cl.Region, cl.City, cl.ISP, cl.ASN, cl.IPType, cl.Device, cl.DeviceBrand, cl.DeviceModel, cl.DevicePriceTier, cl.DeviceReleaseYear, cl.OS, cl.OSVersion, cl.Browser)
		stage := "click"
		evType := "LinkClick"
		title := "短链访问 /" + cl.ShortCode
		detail := cl.Referrer
		if cl.CloakRuleID != nil && *cl.CloakRuleID > 0 {
			cloakHits++
			stage = "cloak"
			if cr, ok := cloakMap[*cl.CloakRuleID]; ok {
				evType = "Cloak:" + cr.Action
				title = fmt.Sprintf("斗篷命中 · %s (%s)", cr.Name, cr.Action)
				if cr.Action == "show_safe" && cr.SafePageUrl != "" {
					detail = cr.SafePageUrl
				} else if cr.OfferPageUrl != "" {
					detail = cr.OfferPageUrl
				}
			} else {
				evType = "CloakHit"
				title = fmt.Sprintf("斗篷命中 #%d", *cl.CloakRuleID)
			}
		}
		events = append(events, journeyEvent{
			Stage:           stage,
			EventType:       evType,
			Title:           title,
			Detail:          detail,
			ShortCode:       cl.ShortCode,
			ClickID:         cl.ClickID,
			IP:              cl.IP,
			Country:         cl.Country,
			DeviceModel:     cl.DeviceModel,
			DevicePriceTier: cl.DevicePriceTier,
			CreatedAt:       cl.CreatedAt,
		})
	}

	for _, in := range installs {
		setProfile(in.Country, in.Region, in.City, in.ISP, in.ASN, in.IPType, in.Device, in.DeviceBrand, in.DeviceModel, in.DevicePriceTier, in.DeviceReleaseYear, in.OS, in.OSVersion, in.Browser)
		switch in.EventType {
		case "LandingView":
			landingViews++
		case "DirectDownload", "InstallerDownload", "IOSManifest":
			downloads++
		case "InstallerInstallSuccess":
			installSuccess++
		}
		appName := fmt.Sprintf("App #%d", in.AppID)
		if a, ok := appMap[in.AppID]; ok && a.Name != "" {
			appName = a.Name
		}
		detailParts := []string{}
		if in.Version != "" {
			detailParts = append(detailParts, "v"+in.Version)
		}
		if in.Mode != "" {
			detailParts = append(detailParts, in.Mode)
		}
		if in.InstallDurationMs > 0 {
			detailParts = append(detailParts, fmt.Sprintf("安装 %.1fs", float64(in.InstallDurationMs)/1000))
		}
		events = append(events, journeyEvent{
			Stage:           "install",
			EventType:       in.EventType,
			Title:           fmt.Sprintf("%s · %s", appName, in.EventType),
			Detail:          strings.Join(detailParts, " · "),
			AppName:         appName,
			ClickID:         in.ClickID,
			IP:              in.IP,
			Country:         in.Country,
			DeviceModel:     in.DeviceModel,
			DevicePriceTier: in.DevicePriceTier,
			CreatedAt:       in.CreatedAt,
		})
	}

	for _, cv := range convs {
		setProfile(cv.Country, cv.Region, cv.City, cv.ISP, cv.ASN, cv.IPType, cv.Device, cv.DeviceBrand, cv.DeviceModel, cv.DevicePriceTier, cv.DeviceReleaseYear, cv.OS, cv.OSVersion, cv.Browser)
		pxName := fmt.Sprintf("Pixel #%d", cv.PixelTaskID)
		if pt, ok := pixelMap[cv.PixelTaskID]; ok && pt.Name != "" {
			pxName = pt.Name
		}
		events = append(events, journeyEvent{
			Stage:           "conversion",
			EventType:       cv.EventType,
			Title:           fmt.Sprintf("像素转化 · %s (%s)", cv.EventType, pxName),
			Detail:          firstNonEmpty(cv.PageURL, cv.Source),
			ShortCode:       cv.ShortCode,
			PixelName:       pxName,
			ClickID:         cv.ClickID,
			IP:              cv.IP,
			Country:         cv.Country,
			DeviceModel:     cv.DeviceModel,
			DevicePriceTier: cv.DevicePriceTier,
			CreatedAt:       cv.CreatedAt,
		})
	}

	// 按时间升序排列形成完整转化旅程
	sort.Slice(events, func(i, j int) bool {
		return events[i].CreatedAt.Before(events[j].CreatedAt)
	})

	var firstSeen, lastSeen *time.Time
	if len(events) > 0 {
		fs := events[0].CreatedAt
		ls := events[len(events)-1].CreatedAt
		firstSeen = &fs
		lastSeen = &ls
	}

	truncated := len(clicks) == perTableLimit || len(installs) == perTableLimit || len(convs) == perTableLimit

	response.Success(c, gin.H{
		"ip":        ip,
		"click_id":  clickID,
		"truncated": truncated,
		"profile":   profile,
		"summary": gin.H{
			"clicks":          len(clicks),
			"cloak_hits":      cloakHits,
			"landing_views":   landingViews,
			"downloads":       downloads,
			"install_success": installSuccess,
			"conversions":     len(convs),
			"total_events":    len(events),
			"first_seen":      firstSeen,
			"last_seen":       lastSeen,
		},
		"events": events,
	})
}

// keysToSlice 把 map[uint]struct{} 转成 []uint
func keysToSlice(m map[uint]struct{}) []uint {
	out := make([]uint, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
