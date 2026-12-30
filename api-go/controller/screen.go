package controller

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/clientip"
	"demosite-api/pkg/cnblock"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ScreenController struct {
	DB *gorm.DB
}

func generateScreenToken() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "scr_" + hex.EncodeToString(b), nil
}

func maskPublicIP(ip string) string {
	ip = strings.TrimSpace(ip)
	if ip == "" {
		return "-"
	}
	if strings.Contains(ip, ".") {
		parts := strings.Split(ip, ".")
		if len(parts) == 4 {
			return parts[0] + "." + parts[1] + ".*.*"
		}
	}
	if strings.Contains(ip, ":") {
		parts := strings.Split(ip, ":")
		if len(parts) >= 2 {
			return parts[0] + ":" + parts[1] + ":*::"
		}
	}
	return "***"
}

func localStartOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func parseScreenRange(raw string) (string, time.Time, string) {
	now := time.Now()
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "24h":
		return "24h", now.Add(-24 * time.Hour), "%Y-%m-%d %H:00"
	case "30d":
		return "30d", localStartOfDay(now).AddDate(0, 0, -29), "%Y-%m-%d"
	default:
		return "7d", localStartOfDay(now).AddDate(0, 0, -6), "%Y-%m-%d"
	}
}

func maskPublicFingerprint(fp string) string {
	fp = strings.TrimSpace(fp)
	if fp == "" {
		return ""
	}
	if len(fp) <= 10 {
		return fp[:3] + "***"
	}
	return fp[:7] + "..." + fp[len(fp)-4:]
}

func (ctl *ScreenController) buildAnalyticsPayload(rangeKey string, showLinks, showPackages, showPixels bool, isPublic bool) (gin.H, error) {
	rng, since, dateFmt := parseScreenRange(rangeKey)
	todayStart := localStartOfDay(time.Now())

	var (
		totalLinks       int64
		activeLinks      int64
		totalClicks      int64
		todayClicks      int64
		uniqueVisitors   int64
		totalConversions int64
		todayConversions int64
		totalApps        int64
		totalAppViews    int64
		totalAppDls      int64
		totalInstDls     int64
		directEvents     int64
		installerEvents  int64
		uniqueInstDev    int64
		uniqueInstIPs    int64
		instSuccessCnt   int64
		avgInstDurMs     float64
	)

	if showLinks {
		if err := ctl.DB.Model(&model.Link{}).Count(&totalLinks).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.Link{}).Where("status = ?", "active").Count(&activeLinks).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.Link{}).Select("COALESCE(SUM(total_clicks), 0)").Scan(&totalClicks).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.ClickLog{}).Where("created_at >= ?", todayStart).Count(&todayClicks).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.ClickLog{}).Where("created_at >= ?", since).Distinct("ip").Count(&uniqueVisitors).Error; err != nil {
			return nil, err
		}
	}
	if showPixels {
		if err := ctl.DB.Model(&model.Conversion{}).Count(&totalConversions).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.Conversion{}).Where("created_at >= ?", todayStart).Count(&todayConversions).Error; err != nil {
			return nil, err
		}
	}
	if showPackages {
		if err := ctl.DB.Model(&model.AppDistribution{}).Count(&totalApps).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.AppDistribution{}).Select("COALESCE(SUM(total_views), 0)").Scan(&totalAppViews).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.AppDistribution{}).Select("COALESCE(SUM(total_downloads), 0)").Scan(&totalAppDls).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.AppDistribution{}).Select("COALESCE(SUM(installer_downloads), 0)").Scan(&totalInstDls).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.PackageInstallLog{}).Where("created_at >= ? AND mode = ?", since, "direct").Count(&directEvents).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.PackageInstallLog{}).Where("created_at >= ? AND mode = ?", since, "installer").Count(&installerEvents).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.PackageInstallLog{}).Where("created_at >= ? AND device_fingerprint <> ''", since).Distinct("device_fingerprint").Count(&uniqueInstDev).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.PackageInstallLog{}).Where("created_at >= ? AND ip <> ''", since).Distinct("ip").Count(&uniqueInstIPs).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.PackageInstallLog{}).Where("created_at >= ? AND event_type = ?", since, "InstallerInstallSuccess").Count(&instSuccessCnt).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.PackageInstallLog{}).Where("created_at >= ? AND install_duration_ms > 0", since).Select("COALESCE(AVG(install_duration_ms), 0)").Scan(&avgInstDurMs).Error; err != nil {
			return nil, err
		}
	}

	convRate := 0.0
	if totalClicks > 0 && totalConversions > 0 {
		convRate = math.Round(float64(totalConversions)/float64(totalClicks)*10000) / 100
	}

	// 1. 趋势数据 (点击 + 转化)
	type bucketRow struct {
		Bucket string
		Count  int64
	}
	clickMap := map[string]int64{}
	convMap := map[string]int64{}
	if showLinks {
		var rows []bucketRow
		if err := ctl.DB.Raw(
			"SELECT DATE_FORMAT(created_at, ?) AS bucket, COUNT(*) AS count FROM click_logs WHERE created_at >= ? GROUP BY bucket ORDER BY bucket ASC",
			dateFmt, since,
		).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			clickMap[r.Bucket] = r.Count
		}
	}
	if showPixels {
		var rows []bucketRow
		if err := ctl.DB.Raw(
			"SELECT DATE_FORMAT(created_at, ?) AS bucket, COUNT(*) AS count FROM conversions WHERE created_at >= ? GROUP BY bucket ORDER BY bucket ASC",
			dateFmt, since,
		).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			convMap[r.Bucket] = r.Count
		}
	}

	trend := make([]gin.H, 0, 32)
	if rng == "24h" {
		base := time.Now().Truncate(time.Hour).Add(-23 * time.Hour)
		for i := 0; i < 24; i++ {
			ts := base.Add(time.Duration(i) * time.Hour)
			key := ts.Format("2006-01-02 15:00")
			trend = append(trend, gin.H{
				"label":       ts.Format("15:00"),
				"clicks":      clickMap[key],
				"conversions": convMap[key],
			})
		}
	} else {
		days := 7
		if rng == "30d" {
			days = 30
		}
		base := localStartOfDay(time.Now()).AddDate(0, 0, -(days - 1))
		for i := 0; i < days; i++ {
			ts := base.AddDate(0, 0, i)
			key := ts.Format("2006-01-02")
			trend = append(trend, gin.H{
				"label":       ts.Format("01-02"),
				"clicks":      clickMap[key],
				"conversions": convMap[key],
			})
		}
	}

	// 2. 国家/地区分布(剔除 CN，聚焦海外真实流量；同时汇总短链点击与应用安装日志)
	type kvCount struct {
		Name  string `json:"name"`
		Count int64  `json:"count"`
	}
	countries := []kvCount{}
	countryTotals := map[string]int64{}
	if showLinks {
		var rows []kvCount
		if err := ctl.DB.Raw(
			"SELECT COALESCE(NULLIF(country, ''), 'Unknown') AS name, COUNT(*) AS count FROM click_logs WHERE created_at >= ? AND country <> 'CN' GROUP BY name",
			since,
		).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			countryTotals[r.Name] += r.Count
		}
	}
	if showPackages {
		var rows []kvCount
		if err := ctl.DB.Raw(
			"SELECT COALESCE(NULLIF(country, ''), 'Unknown') AS name, COUNT(*) AS count FROM package_install_logs WHERE created_at >= ? AND country <> 'CN' GROUP BY name",
			since,
		).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			countryTotals[r.Name] += r.Count
		}
	}
	for k, v := range countryTotals {
		countries = append(countries, kvCount{Name: k, Count: v})
	}
	for i := 0; i < len(countries); i++ {
		for j := i + 1; j < len(countries); j++ {
			if countries[j].Count > countries[i].Count {
				countries[i], countries[j] = countries[j], countries[i]
			}
		}
	}
	if len(countries) > 12 {
		countries = countries[:12]
	}

	// 3. 设备类型与操作系统分布(合并短链点击与应用下载/安装日志)
	devices := []kvCount{}
	osDist := []kvCount{}
	devTotals := map[string]int64{}
	osTotals := map[string]int64{}
	if showLinks {
		var drows, orows []kvCount
		if err := ctl.DB.Raw(
			"SELECT COALESCE(NULLIF(device, ''), 'Other') AS name, COUNT(*) AS count FROM click_logs WHERE created_at >= ? GROUP BY name",
			since,
		).Scan(&drows).Error; err != nil {
			return nil, err
		}
		for _, r := range drows {
			devTotals[r.Name] += r.Count
		}
		if err := ctl.DB.Raw(
			"SELECT COALESCE(NULLIF(os, ''), 'Other') AS name, COUNT(*) AS count FROM click_logs WHERE created_at >= ? GROUP BY name",
			since,
		).Scan(&orows).Error; err != nil {
			return nil, err
		}
		for _, r := range orows {
			osTotals[r.Name] += r.Count
		}
	}
	if showPackages {
		var drows, orows []kvCount
		if err := ctl.DB.Raw(
			"SELECT COALESCE(NULLIF(device, ''), 'Other') AS name, COUNT(*) AS count FROM package_install_logs WHERE created_at >= ? GROUP BY name",
			since,
		).Scan(&drows).Error; err != nil {
			return nil, err
		}
		for _, r := range drows {
			devTotals[r.Name] += r.Count
		}
		if err := ctl.DB.Raw(
			"SELECT COALESCE(NULLIF(os, ''), 'Other') AS name, COUNT(*) AS count FROM package_install_logs WHERE created_at >= ? GROUP BY name",
			since,
		).Scan(&orows).Error; err != nil {
			return nil, err
		}
		for _, r := range orows {
			osTotals[r.Name] += r.Count
		}
	}
	for k, v := range devTotals {
		devices = append(devices, kvCount{Name: k, Count: v})
	}
	for i := 0; i < len(devices); i++ {
		for j := i + 1; j < len(devices); j++ {
			if devices[j].Count > devices[i].Count {
				devices[i], devices[j] = devices[j], devices[i]
			}
		}
	}
	if len(devices) > 8 {
		devices = devices[:8]
	}
	for k, v := range osTotals {
		osDist = append(osDist, kvCount{Name: k, Count: v})
	}
	for i := 0; i < len(osDist); i++ {
		for j := i + 1; j < len(osDist); j++ {
			if osDist[j].Count > osDist[i].Count {
				osDist[i], osDist[j] = osDist[j], osDist[i]
			}
		}
	}
	if len(osDist) > 8 {
		osDist = osDist[:8]
	}

	// 3.5 设备厂商 Top 10 与热门机型 Top 10(合并点击日志与安装包日志)
	topBrands := []kvCount{}
	topModels := []kvCount{}
	brandTotals := map[string]int64{}
	modelTotals := map[string]int64{}
	if showLinks {
		var brows, mrows []kvCount
		if err := ctl.DB.Raw(
			"SELECT device_brand AS name, COUNT(*) AS count FROM click_logs WHERE created_at >= ? AND device_brand <> '' GROUP BY device_brand",
			since,
		).Scan(&brows).Error; err != nil {
			return nil, err
		}
		for _, r := range brows {
			brandTotals[r.Name] += r.Count
		}
		if err := ctl.DB.Raw(
			"SELECT device_model AS name, COUNT(*) AS count FROM click_logs WHERE created_at >= ? AND device_model <> '' GROUP BY device_model",
			since,
		).Scan(&mrows).Error; err != nil {
			return nil, err
		}
		for _, r := range mrows {
			modelTotals[r.Name] += r.Count
		}
	}
	if showPackages {
		var brows, mrows []kvCount
		if err := ctl.DB.Raw(
			"SELECT device_brand AS name, COUNT(*) AS count FROM package_install_logs WHERE created_at >= ? AND device_brand <> '' GROUP BY device_brand",
			since,
		).Scan(&brows).Error; err != nil {
			return nil, err
		}
		for _, r := range brows {
			brandTotals[r.Name] += r.Count
		}
		if err := ctl.DB.Raw(
			"SELECT device_model AS name, COUNT(*) AS count FROM package_install_logs WHERE created_at >= ? AND device_model <> '' GROUP BY device_model",
			since,
		).Scan(&mrows).Error; err != nil {
			return nil, err
		}
		for _, r := range mrows {
			modelTotals[r.Name] += r.Count
		}
	}
	for k, v := range brandTotals {
		topBrands = append(topBrands, kvCount{Name: k, Count: v})
	}
	for i := 0; i < len(topBrands); i++ {
		for j := i + 1; j < len(topBrands); j++ {
			if topBrands[j].Count > topBrands[i].Count {
				topBrands[i], topBrands[j] = topBrands[j], topBrands[i]
			}
		}
	}
	if len(topBrands) > 10 {
		topBrands = topBrands[:10]
	}
	for k, v := range modelTotals {
		topModels = append(topModels, kvCount{Name: k, Count: v})
	}
	for i := 0; i < len(topModels); i++ {
		for j := i + 1; j < len(topModels); j++ {
			if topModels[j].Count > topModels[i].Count {
				topModels[i], topModels[j] = topModels[j], topModels[i]
			}
		}
	}
	if len(topModels) > 10 {
		topModels = topModels[:10]
	}

	// 4. 热门短链排行
	topLinks := []gin.H{}
	if showLinks {
		var links []model.Link
		if err := ctl.DB.Order("total_clicks DESC, id DESC").Limit(8).Find(&links).Error; err != nil {
			return nil, err
		}
		for _, l := range links {
			topLinks = append(topLinks, gin.H{
				"id":              l.ID,
				"short_code":      l.ShortCode,
				"title":           l.Title,
				"total_clicks":    l.TotalClicks,
				"conversions":     l.Conversions,
				"conversion_rate": l.ConversionRate,
				"status":          l.Status,
			})
		}
	}

	// 5. 热门分发应用与安装器排行
	topApps := []gin.H{}
	if showPackages {
		var apps []model.AppDistribution
		if err := ctl.DB.Order("total_downloads DESC, total_views DESC, id DESC").Limit(8).Find(&apps).Error; err != nil {
			return nil, err
		}
		for _, a := range apps {
			topApps = append(topApps, gin.H{
				"id":                  a.ID,
				"name":                a.Name,
				"slug":                a.Slug,
				"status":              a.Status,
				"total_views":         a.TotalViews,
				"total_downloads":     a.TotalDownloads,
				"installer_enabled":   a.InstallerEnabled,
				"installer_downloads": a.InstallerDownloads,
			})
		}
	}

	// 6. 安卓安装器与直连下载全链路漏斗(优先使用 package_install_logs，兼容历史 conversions)
	installerFunnel := []gin.H{}
	eventCounts := []kvCount{}
	evMap := map[string]int64{}
	if showPixels {
		if err := ctl.DB.Raw(
			"SELECT event_type AS name, COUNT(*) AS count FROM conversions WHERE created_at >= ? GROUP BY event_type ORDER BY count DESC LIMIT 12",
			since,
		).Scan(&eventCounts).Error; err != nil {
			return nil, err
		}
		for _, e := range eventCounts {
			evMap[e.Name] = e.Count
		}
	}
	if showPackages {
		var pkgEv []kvCount
		if err := ctl.DB.Raw(
			"SELECT event_type AS name, COUNT(*) AS count FROM package_install_logs WHERE created_at >= ? GROUP BY event_type",
			since,
		).Scan(&pkgEv).Error; err != nil {
			return nil, err
		}
		for _, e := range pkgEv {
			if e.Count > evMap[e.Name] {
				evMap[e.Name] = e.Count
			}
		}
	}
	if showPixels || showPackages {
		funnelKeys := []struct {
			Key   string
			Label string
		}{
			{"InstallerOpen", "打开安装器"},
			{"InstallerUpdateFound", "检出更新"},
			{"InstallerDownloadStart", "开始下载"},
			{"InstallerDownloadComplete", "下载完成"},
			{"InstallerInstallPrompt", "调起安装"},
			{"InstallerInstallSuccess", "安装成功"},
			{"InstallerLaunchOfficial", "拉起正式版"},
		}
		for _, fk := range funnelKeys {
			installerFunnel = append(installerFunnel, gin.H{
				"event": fk.Key,
				"label": fk.Label,
				"count": evMap[fk.Key],
			})
		}
	}

	// 6.5 应用安装/下载明细流水（覆盖直连下载与安装器；公开大屏强制脱敏 IP/指纹且不暴露手机号与精确坐标）
	recentInstalls := []gin.H{}
	if showPackages {
		appNameMap := map[uint]string{}
		var allApps []model.AppDistribution
		if err := ctl.DB.Select("id, name").Find(&allApps).Error; err != nil {
			return nil, err
		}
		for _, a := range allApps {
			appNameMap[a.ID] = a.Name
		}

		var ilogs []model.PackageInstallLog
		if err := ctl.DB.Order("id DESC").Limit(20).Find(&ilogs).Error; err != nil {
			return nil, err
		}
		for _, r := range ilogs {
			dev := strings.TrimSpace(strings.TrimSpace(r.DeviceBrand+" "+r.DeviceModel) + " " + strings.TrimSpace(r.OS+" "+r.OSVersion))
			if dev == "" {
				dev = firstNonEmpty(r.Device, r.Platform)
			}
			ipVal := r.IP
			fpVal := r.DeviceFingerprint
			if isPublic {
				ipVal = maskPublicIP(r.IP)
				fpVal = maskPublicFingerprint(r.DeviceFingerprint)
			}
			row := gin.H{
				"id":                    r.ID,
				"app_id":                r.AppID,
				"app_name":              appNameMap[r.AppID],
				"mode":                  r.Mode,
				"event_type":            r.EventType,
				"ip":                    ipVal,
				"country":               r.Country,
				"city":                  r.City,
				"isp":                   r.ISP,
				"platform":              r.Platform,
				"version":               r.Version,
				"device":                dev,
				"network_type":          r.NetworkType,
				"device_fingerprint":    fpVal,
				"install_duration_ms":   r.InstallDurationMs,
				"total_funnel_ms":       r.TotalFunnelMs,
				"first_install_time_ms": r.FirstInstallTimeMs,
				"has_location":          r.Latitude != nil && r.Longitude != nil,
				"has_phone":             r.PhoneNumber != "",
				"created_at":            r.CreatedAt,
			}
			if !isPublic {
				row["latitude"] = r.Latitude
				row["longitude"] = r.Longitude
				row["phone_number"] = r.PhoneNumber
				row["total_ram_mb"] = r.TotalRAMMB
				row["free_storage_mb"] = r.FreeStorageMB
				row["battery_pct"] = r.BatteryPct
			}
			recentInstalls = append(recentInstalls, row)
		}
	}

	// 7. 实时脱敏事件流(大屏公开可见，IP 自动打码保护隐私)
	recentFeed := []gin.H{}
	if showPixels {
		var convs []model.Conversion
		if err := ctl.DB.Order("id DESC").Limit(15).Find(&convs).Error; err != nil {
			return nil, err
		}
		for _, cv := range convs {
			dev := strings.TrimSpace(strings.TrimSpace(cv.DeviceBrand+" "+cv.DeviceModel) + " " + strings.TrimSpace(cv.OS+" "+cv.OSVersion))
			if dev == "" {
				dev = cv.Device
			}
			recentFeed = append(recentFeed, gin.H{
				"id":         cv.ID,
				"event_type": cv.EventType,
				"ip_masked":  maskPublicIP(cv.IP),
				"country":    cv.Country,
				"device":     dev,
				"source":     cv.Source,
				"created_at": cv.CreatedAt,
			})
		}
	}

	v4n, v6n := cnblock.Stats()
	return gin.H{
		"scope":        "global",
		"range":        rng,
		"generated_at": time.Now().UTC().Format(time.RFC3339),
		"cn_block": gin.H{
			"enabled":    true,
			"ipv4_cidrs": v4n,
			"ipv6_cidrs": v6n,
		},
		"kpis": gin.H{
			"total_links":             totalLinks,
			"active_links":            activeLinks,
			"total_clicks":            totalClicks,
			"today_clicks":            todayClicks,
			"unique_visitors":         uniqueVisitors,
			"total_conversions":       totalConversions,
			"today_conversions":       todayConversions,
			"conversion_rate":         convRate,
			"total_apps":              totalApps,
			"total_app_views":         totalAppViews,
			"total_app_downloads":     totalAppDls,
			"installer_downloads":     totalInstDls,
			"direct_install_events":   directEvents,
			"installer_detail_events": installerEvents,
			"unique_install_devices":  uniqueInstDev,
			"unique_install_ips":      uniqueInstIPs,
			"installer_success_count": instSuccessCnt,
			"avg_install_duration_ms": int64(avgInstDurMs),
		},
		"install_mode_breakdown": gin.H{
			"direct":         directEvents,
			"installer":      installerEvents,
			"unique_ips":     uniqueInstIPs,
			"unique_devices": uniqueInstDev,
		},
		"trend":            trend,
		"countries":        countries,
		"devices":          devices,
		"os_dist":          osDist,
		"top_brands":       topBrands,
		"top_models":       topModels,
		"top_links":        topLinks,
		"top_apps":         topApps,
		"event_breakdown":  eventCounts,
		"installer_funnel": installerFunnel,
		"recent_installs":  recentInstalls,
		"recent_feed":      recentFeed,
	}, nil
}

// buildAppAnalyticsPayload 构建单个应用专属的实时数据大屏聚合负载(严格隔离 app_id 与模块开关，绝不混入其他应用或关闭模块的数据)
func (ctl *ScreenController) buildAppAnalyticsPayload(app model.AppDistribution, rangeKey string, showLinks, showPackages, showPixels bool, isPublic bool) (gin.H, error) {
	rng, since, dateFmt := parseScreenRange(rangeKey)
	todayStart := localStartOfDay(time.Now())

	var (
		directEvents    int64
		installerEvents int64
		todayDirect     int64
		todayInstaller  int64
		uniqueInstIPs   int64
		uniqueInstDev   int64
		instSuccessCnt  int64
		instLaunchCnt   int64
		authLocations   int64
		authPhones      int64
		avgInstDurMs    float64
		avgFunnelMs     float64
		totalLinks      int64
		activeLinks     int64
		totalClicks     int64
		todayClicks     int64
		totalConvs      int64
		todayConvs      int64
	)

	baseLog := func() *gorm.DB {
		return ctl.DB.Model(&model.PackageInstallLog{}).Where("app_id = ? AND created_at >= ?", app.ID, since)
	}

	if showPackages {
		if err := baseLog().Where("mode = ?", "direct").Count(&directEvents).Error; err != nil {
			return nil, err
		}
		if err := baseLog().Where("mode = ?", "installer").Count(&installerEvents).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.PackageInstallLog{}).Where("app_id = ? AND mode = ? AND created_at >= ?", app.ID, "direct", todayStart).Count(&todayDirect).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.PackageInstallLog{}).Where("app_id = ? AND mode = ? AND created_at >= ?", app.ID, "installer", todayStart).Count(&todayInstaller).Error; err != nil {
			return nil, err
		}
		if err := baseLog().Where("ip <> ''").Distinct("ip").Count(&uniqueInstIPs).Error; err != nil {
			return nil, err
		}
		if err := baseLog().Where("device_fingerprint <> ''").Distinct("device_fingerprint").Count(&uniqueInstDev).Error; err != nil {
			return nil, err
		}
		if err := baseLog().Where("event_type = ?", "InstallerInstallSuccess").Count(&instSuccessCnt).Error; err != nil {
			return nil, err
		}
		if err := baseLog().Where("event_type = ?", "InstallerLaunchOfficial").Count(&instLaunchCnt).Error; err != nil {
			return nil, err
		}
		if err := baseLog().Where("latitude IS NOT NULL AND longitude IS NOT NULL").Count(&authLocations).Error; err != nil {
			return nil, err
		}
		if err := baseLog().Where("phone_number <> ''").Count(&authPhones).Error; err != nil {
			return nil, err
		}
		if err := baseLog().Where("install_duration_ms > 0").Select("COALESCE(AVG(install_duration_ms), 0)").Scan(&avgInstDurMs).Error; err != nil {
			return nil, err
		}
		if err := baseLog().Where("total_funnel_ms > 0").Select("COALESCE(AVG(total_funnel_ms), 0)").Scan(&avgFunnelMs).Error; err != nil {
			return nil, err
		}
	}

	// 关联该应用的推广短链(匹配 links.original_url 或 routing_rules.target_url 的精确 /d/<slug> 路径边界)
	topLinks := []gin.H{}
	var appLinks []model.Link
	if showLinks {
		origClause, origArgs := slugURLMatchSQL("original_url", app.Slug)
		ruleClause, ruleArgs := slugURLMatchSQL("routing_rules.target_url", app.Slug)
		linkArgs := append(origArgs, ruleArgs...)
		linkWhere := "(" + origClause + ") OR EXISTS (SELECT 1 FROM routing_rules WHERE routing_rules.link_id = links.id AND (" + ruleClause + "))"

		// 全量关联短链 KPI 聚合(不带 Limit，避免超 8 条短链时 KPI 被截断)
		var linkAgg struct {
			TotalLinks  int64
			ActiveLinks int64
			TotalClicks int64
		}
		if err := ctl.DB.Model(&model.Link{}).
			Select("COUNT(*) AS total_links, COALESCE(SUM(CASE WHEN status = 'active' THEN 1 ELSE 0 END), 0) AS active_links, COALESCE(SUM(total_clicks), 0) AS total_clicks").
			Where(linkWhere, linkArgs...).
			Scan(&linkAgg).Error; err != nil {
			return nil, err
		}
		totalLinks = linkAgg.TotalLinks
		activeLinks = linkAgg.ActiveLinks
		totalClicks = linkAgg.TotalClicks

		if totalLinks > 0 {
			todayArgs := make([]interface{}, 0, 1+len(linkArgs))
			todayArgs = append(todayArgs, todayStart)
			todayArgs = append(todayArgs, linkArgs...)
			if err := ctl.DB.Model(&model.ClickLog{}).
				Where("created_at >= ? AND link_id IN (SELECT id FROM links WHERE "+linkWhere+")", todayArgs...).
				Count(&todayClicks).Error; err != nil {
				return nil, err
			}
		}

		// Top 8 推广短链榜单单独查询
		if err := ctl.DB.Where(linkWhere, linkArgs...).
			Order("total_clicks DESC, id DESC").
			Limit(8).
			Find(&appLinks).Error; err != nil {
			return nil, err
		}
		for _, l := range appLinks {
			topLinks = append(topLinks, gin.H{
				"id":              l.ID,
				"short_code":      l.ShortCode,
				"title":           l.Title,
				"total_clicks":    l.TotalClicks,
				"conversions":     l.Conversions,
				"conversion_rate": l.ConversionRate,
				"status":          l.Status,
			})
		}
	}

	if showPixels && app.PixelTaskID != nil && *app.PixelTaskID > 0 {
		if err := ctl.DB.Model(&model.Conversion{}).Where("pixel_task_id = ?", *app.PixelTaskID).Count(&totalConvs).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Model(&model.Conversion{}).Where("pixel_task_id = ? AND created_at >= ?", *app.PixelTaskID, todayStart).Count(&todayConvs).Error; err != nil {
			return nil, err
		}
	}

	var appTotalViews, appTotalDownloads, appInstallerDownloads int64
	if showPackages {
		appTotalViews = app.TotalViews
		appTotalDownloads = app.TotalDownloads
		appInstallerDownloads = app.InstallerDownloads
	}
	convRate := 0.0
	if showPackages && appTotalViews > 0 {
		convRate = math.Round(float64(appTotalDownloads)/float64(appTotalViews)*10000) / 100
	}

	// 1. 趋势图：直连下载/访问 vs 安装器全链路事件
	type bucketRow struct {
		Bucket string
		Count  int64
	}
	directMap := map[string]int64{}
	instMap := map[string]int64{}
	successMap := map[string]int64{}
	if showPackages {
		var rows []bucketRow
		if err := ctl.DB.Raw(
			"SELECT DATE_FORMAT(created_at, ?) AS bucket, COUNT(*) AS count FROM package_install_logs WHERE app_id = ? AND mode = 'direct' AND created_at >= ? GROUP BY bucket ORDER BY bucket ASC",
			dateFmt, app.ID, since,
		).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			directMap[r.Bucket] = r.Count
		}
		rows = nil
		if err := ctl.DB.Raw(
			"SELECT DATE_FORMAT(created_at, ?) AS bucket, COUNT(*) AS count FROM package_install_logs WHERE app_id = ? AND mode = 'installer' AND created_at >= ? GROUP BY bucket ORDER BY bucket ASC",
			dateFmt, app.ID, since,
		).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			instMap[r.Bucket] = r.Count
		}
		rows = nil
		if err := ctl.DB.Raw(
			"SELECT DATE_FORMAT(created_at, ?) AS bucket, COUNT(*) AS count FROM package_install_logs WHERE app_id = ? AND event_type = 'InstallerInstallSuccess' AND created_at >= ? GROUP BY bucket ORDER BY bucket ASC",
			dateFmt, app.ID, since,
		).Scan(&rows).Error; err != nil {
			return nil, err
		}
		for _, r := range rows {
			successMap[r.Bucket] = r.Count
		}
	}

	trend := make([]gin.H, 0, 32)
	if rng == "24h" {
		base := time.Now().Truncate(time.Hour).Add(-23 * time.Hour)
		for i := 0; i < 24; i++ {
			ts := base.Add(time.Duration(i) * time.Hour)
			key := ts.Format("2006-01-02 15:00")
			dVal, iVal := directMap[key], instMap[key]
			trend = append(trend, gin.H{
				"label":           ts.Format("15:00"),
				"direct":          dVal,
				"installer":       iVal,
				"install_success": successMap[key],
				"clicks":          dVal,
				"conversions":     iVal,
			})
		}
	} else {
		days := 7
		if rng == "30d" {
			days = 30
		}
		base := localStartOfDay(time.Now()).AddDate(0, 0, -(days - 1))
		for i := 0; i < days; i++ {
			ts := base.AddDate(0, 0, i)
			key := ts.Format("2006-01-02")
			dVal, iVal := directMap[key], instMap[key]
			trend = append(trend, gin.H{
				"label":           ts.Format("01-02"),
				"direct":          dVal,
				"installer":       iVal,
				"install_success": successMap[key],
				"clicks":          dVal,
				"conversions":     iVal,
			})
		}
	}

	type kvCount struct {
		Name  string `json:"name"`
		Count int64  `json:"count"`
	}
	countries := []kvCount{}
	devices := []kvCount{}
	osDist := []kvCount{}
	topBrands := []kvCount{}
	topModels := []kvCount{}
	if showPackages {
		if err := ctl.DB.Raw(
			"SELECT COALESCE(NULLIF(country, ''), 'Unknown') AS name, COUNT(*) AS count FROM package_install_logs WHERE app_id = ? AND created_at >= ? AND country <> 'CN' GROUP BY name ORDER BY count DESC LIMIT 12",
			app.ID, since,
		).Scan(&countries).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Raw(
			"SELECT COALESCE(NULLIF(TRIM(CONCAT(device_brand, ' ', device_model)), ''), NULLIF(device, ''), 'Other') AS name, COUNT(*) AS count FROM package_install_logs WHERE app_id = ? AND created_at >= ? GROUP BY name ORDER BY count DESC LIMIT 8",
			app.ID, since,
		).Scan(&devices).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Raw(
			"SELECT COALESCE(NULLIF(os, ''), NULLIF(platform, ''), 'Other') AS name, COUNT(*) AS count FROM package_install_logs WHERE app_id = ? AND created_at >= ? GROUP BY name ORDER BY count DESC LIMIT 8",
			app.ID, since,
		).Scan(&osDist).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Raw(
			"SELECT device_brand AS name, COUNT(*) AS count FROM package_install_logs WHERE app_id = ? AND created_at >= ? AND device_brand <> '' GROUP BY device_brand ORDER BY count DESC LIMIT 10",
			app.ID, since,
		).Scan(&topBrands).Error; err != nil {
			return nil, err
		}
		if err := ctl.DB.Raw(
			"SELECT device_model AS name, COUNT(*) AS count FROM package_install_logs WHERE app_id = ? AND created_at >= ? AND device_model <> '' GROUP BY device_model ORDER BY count DESC LIMIT 10",
			app.ID, since,
		).Scan(&topModels).Error; err != nil {
			return nil, err
		}
	}

	// 版本产物排行（受 showPackages 开关严格管控）
	appVersions := []gin.H{}
	if showPackages {
		var assets []model.AppPackageAsset
		if err := ctl.DB.Where("app_id = ?", app.ID).Order("downloads DESC, version_code DESC, id DESC").Limit(12).Find(&assets).Error; err != nil {
			return nil, err
		}
		for _, a := range assets {
			appVersions = append(appVersions, gin.H{
				"id":           a.ID,
				"platform":     a.Platform,
				"arch":         a.Arch,
				"channel":      normalizeChannel(a.Channel),
				"version":      a.Version,
				"version_code": a.VersionCode,
				"downloads":    a.Downloads,
				"file_size":    a.FileSize,
				"is_active":    a.IsActive,
			})
		}
	}

	// 10 阶段全链路漏斗（受 showPackages 开关严格管控）
	evCounts := []kvCount{}
	evMap := map[string]int64{}
	installerFunnel := []gin.H{}
	if showPackages {
		if err := ctl.DB.Raw(
			"SELECT event_type AS name, COUNT(*) AS count FROM package_install_logs WHERE app_id = ? AND created_at >= ? GROUP BY event_type ORDER BY count DESC",
			app.ID, since,
		).Scan(&evCounts).Error; err != nil {
			return nil, err
		}
		for _, e := range evCounts {
			evMap[e.Name] = e.Count
		}
		funnelDefs := []struct {
			Key   string
			Label string
			Mode  string
		}{
			{"LandingView", "落地页访问", "direct"},
			{"DirectDownload", "直连安装包下载", "direct"},
			{"InstallerDownload", "安装器 APK 下载", "installer"},
			{"InstallerOpen", "打开安装器", "installer"},
			{"InstallerUpdateFound", "检出正式版更新", "installer"},
			{"InstallerDownloadStart", "开始下载正式版", "installer"},
			{"InstallerDownloadComplete", "下载完成校验", "installer"},
			{"InstallerInstallPrompt", "调起系统安装", "installer"},
			{"InstallerInstallSuccess", "正式版安装成功", "installer"},
			{"InstallerLaunchOfficial", "拉起正式版 App", "installer"},
		}
		installerFunnel = make([]gin.H, 0, len(funnelDefs))
		for _, fk := range funnelDefs {
			installerFunnel = append(installerFunnel, gin.H{
				"event": fk.Key,
				"label": fk.Label,
				"mode":  fk.Mode,
				"count": evMap[fk.Key],
			})
		}
	}

	// 仅该应用的最近安装/下载明细（受 showPackages 开关严格管控，公开大屏强制脱敏）
	recentInstalls := []gin.H{}
	if showPackages {
		var ilogs []model.PackageInstallLog
		if err := ctl.DB.Where("app_id = ?", app.ID).Order("id DESC").Limit(20).Find(&ilogs).Error; err != nil {
			return nil, err
		}
		for _, r := range ilogs {
			dev := strings.TrimSpace(strings.TrimSpace(r.DeviceBrand+" "+r.DeviceModel) + " " + strings.TrimSpace(r.OS+" "+r.OSVersion))
			if dev == "" {
				dev = firstNonEmpty(r.Device, r.Platform)
			}
			ipVal := r.IP
			fpVal := r.DeviceFingerprint
			if isPublic {
				ipVal = maskPublicIP(r.IP)
				fpVal = maskPublicFingerprint(r.DeviceFingerprint)
			}
			row := gin.H{
				"id":                    r.ID,
				"app_id":                r.AppID,
				"app_name":              app.Name,
				"mode":                  r.Mode,
				"event_type":            r.EventType,
				"ip":                    ipVal,
				"country":               r.Country,
				"city":                  r.City,
				"isp":                   r.ISP,
				"platform":              r.Platform,
				"version":               r.Version,
				"device":                dev,
				"network_type":          r.NetworkType,
				"device_fingerprint":    fpVal,
				"install_duration_ms":   r.InstallDurationMs,
				"total_funnel_ms":       r.TotalFunnelMs,
				"first_install_time_ms": r.FirstInstallTimeMs,
				"has_location":          r.Latitude != nil && r.Longitude != nil,
				"has_phone":             r.PhoneNumber != "",
				"created_at":            r.CreatedAt,
			}
			if !isPublic {
				row["latitude"] = r.Latitude
				row["longitude"] = r.Longitude
				row["phone_number"] = r.PhoneNumber
				row["total_ram_mb"] = r.TotalRAMMB
				row["free_storage_mb"] = r.FreeStorageMB
				row["battery_pct"] = r.BatteryPct
			}
			recentInstalls = append(recentInstalls, row)
		}
	}

	v4n, v6n := cnblock.Stats()
	totalAppsVal := int64(0)
	if showPackages {
		totalAppsVal = 1
	}
	return gin.H{
		"scope":        "app",
		"range":        rng,
		"generated_at": time.Now().UTC().Format(time.RFC3339),
		"app": gin.H{
			"id":                  app.ID,
			"name":                app.Name,
			"slug":                app.Slug,
			"bundle_id":           app.BundleID,
			"icon_url":            app.IconURL,
			"status":              app.Status,
			"installer_enabled":   app.InstallerEnabled,
			"total_views":         appTotalViews,
			"total_downloads":     appTotalDownloads,
			"installer_downloads": appInstallerDownloads,
		},
		"cn_block": gin.H{
			"enabled":    true,
			"ipv4_cidrs": v4n,
			"ipv6_cidrs": v6n,
		},
		"kpis": gin.H{
			"total_links":             totalLinks,
			"active_links":            activeLinks,
			"total_clicks":            totalClicks,
			"today_clicks":            todayClicks,
			"unique_visitors":         uniqueInstIPs,
			"total_conversions":       totalConvs,
			"today_conversions":       todayConvs,
			"conversion_rate":         convRate,
			"total_apps":              totalAppsVal,
			"total_app_views":         appTotalViews,
			"total_app_downloads":     appTotalDownloads,
			"installer_downloads":     appInstallerDownloads,
			"direct_install_events":   directEvents,
			"installer_detail_events": installerEvents,
			"today_direct_events":     todayDirect,
			"today_installer_events":  todayInstaller,
			"unique_install_devices":  uniqueInstDev,
			"unique_install_ips":      uniqueInstIPs,
			"installer_success_count": instSuccessCnt,
			"installer_launch_count":  instLaunchCnt,
			"authorized_locations":    authLocations,
			"authorized_phones":       authPhones,
			"avg_install_duration_ms": int64(avgInstDurMs),
			"avg_total_funnel_ms":     int64(avgFunnelMs),
		},
		"install_mode_breakdown": gin.H{
			"direct":         directEvents,
			"installer":      installerEvents,
			"unique_ips":     uniqueInstIPs,
			"unique_devices": uniqueInstDev,
		},
		"trend":            trend,
		"countries":        countries,
		"devices":          devices,
		"os_dist":          osDist,
		"top_brands":       topBrands,
		"top_models":       topModels,
		"top_links":        topLinks,
		"top_apps":         []gin.H{},
		"app_versions":     appVersions,
		"event_breakdown":  evCounts,
		"installer_funnel": installerFunnel,
		"recent_installs":  recentInstalls,
		"recent_feed":      []gin.H{},
	}, nil
}

// GetAdminOverview 控制台数据大屏聚合（支持全站或 ?app_id=<id> 单应用视角）
// GET /api/admin/screen/overview?range=24h|7d|30d&app_id=<optional>
func (ctl *ScreenController) GetAdminOverview(c *gin.Context) {
	if rawAppID := strings.TrimSpace(c.Query("app_id")); rawAppID != "" && rawAppID != "0" {
		aid, err := strconv.ParseUint(rawAppID, 10, 64)
		if err != nil || aid == 0 {
			response.BadRequest(c, "无效的应用 ID")
			return
		}
		var app model.AppDistribution
		if err := ctl.DB.First(&app, uint(aid)).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				response.Fail(c, 404, "应用不存在")
				return
			}
			failDB(c, "查询应用分发项目", err)
			return
		}
		data, err := ctl.buildAppAnalyticsPayload(app, c.Query("range"), true, true, true, false)
		if failDB(c, "聚合应用数据大屏", err) {
			return
		}
		response.Success(c, data)
		return
	}
	data, err := ctl.buildAnalyticsPayload(c.Query("range"), true, true, true, false)
	if failDB(c, "聚合全站数据大屏", err) {
		return
	}
	response.Success(c, data)
}

// ListShares 列出数据大屏分享链接(支持可选 ?app_id=<id> 筛选某应用专属大屏)
// GET /api/admin/screen/shares?app_id=<optional>
func (ctl *ScreenController) ListShares(c *gin.Context) {
	q := ctl.DB.Model(&model.ScreenShare{})
	if rawAppID := strings.TrimSpace(c.Query("app_id")); rawAppID != "" {
		if rawAppID == "0" || strings.EqualFold(rawAppID, "global") {
			q = q.Where("app_id IS NULL")
		} else {
			aid, err := strconv.ParseUint(rawAppID, 10, 64)
			if err != nil {
				response.BadRequest(c, "无效的应用 ID")
				return
			}
			q = q.Where("app_id = ?", uint(aid))
		}
	}
	var list []model.ScreenShare
	if failDB(c, "查询大屏分享列表", q.Order("id DESC").Find(&list).Error) {
		return
	}

	appMap := map[uint]model.AppDistribution{}
	var apps []model.AppDistribution
	if failDB(c, "查询大屏关联应用信息", ctl.DB.Select("id, name, slug").Find(&apps).Error) {
		return
	}
	for _, a := range apps {
		appMap[a.ID] = a
	}

	out := make([]gin.H, 0, len(list))
	for _, s := range list {
		appName, appSlug := "", ""
		if s.AppID != nil {
			if a, ok := appMap[*s.AppID]; ok {
				appName = a.Name
				appSlug = a.Slug
			}
		}
		out = append(out, gin.H{
			"id":               s.ID,
			"app_id":           s.AppID,
			"app_name":         appName,
			"app_slug":         appSlug,
			"name":             s.Name,
			"token":            s.Token,
			"access_code":      s.AccessCode,
			"is_active":        s.IsActive,
			"expires_at":       s.ExpiresAt,
			"refresh_interval": s.RefreshInterval,
			"show_links":       s.ShowLinks,
			"show_packages":    s.ShowPackages,
			"show_pixels":      s.ShowPixels,
			"views":            s.Views,
			"created_at":       s.CreatedAt,
			"updated_at":       s.UpdatedAt,
		})
	}
	response.Success(c, out)
}

// CreateShare 新建公开或密码访问的数据大屏链接(支持全站或指定 app_id 单应用专属大屏)
// POST /api/admin/screen/shares
func (ctl *ScreenController) CreateShare(c *gin.Context) {
	var req struct {
		AppID           *uint      `json:"app_id"`
		Name            string     `json:"name"`
		AccessCode      string     `json:"access_code"`
		ExpiresAt       *time.Time `json:"expires_at"`
		RefreshInterval int        `json:"refresh_interval"`
		ShowLinks       *bool      `json:"show_links"`
		ShowPackages    *bool      `json:"show_packages"`
		ShowPixels      *bool      `json:"show_pixels"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	var validAppID *uint
	var appName string
	if req.AppID != nil && *req.AppID > 0 {
		var app model.AppDistribution
		if err := ctl.DB.Select("id, name").First(&app, *req.AppID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				response.Fail(c, 404, "指定的应用不存在")
				return
			}
			failDB(c, "校验关联应用", err)
			return
		}
		aid := app.ID
		validAppID = &aid
		appName = app.Name
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		if appName != "" {
			name = appName + " · 实时数据大屏"
		} else {
			name = "实时运营数据大屏"
		}
	}
	interval := req.RefreshInterval
	if interval < 5 {
		interval = 30
	}
	if interval > 300 {
		interval = 300
	}
	tok, err := generateScreenToken()
	if err != nil {
		response.Fail(c, 500, "生成大屏令牌失败")
		return
	}
	showLinks, showPkgs, showPixels := true, true, true
	if req.ShowLinks != nil {
		showLinks = *req.ShowLinks
	}
	if req.ShowPackages != nil {
		showPkgs = *req.ShowPackages
	}
	if req.ShowPixels != nil {
		showPixels = *req.ShowPixels
	}

	item := model.ScreenShare{
		AppID:           validAppID,
		Name:            name,
		Token:           tok,
		AccessCode:      strings.TrimSpace(req.AccessCode),
		IsActive:        true,
		ExpiresAt:       req.ExpiresAt,
		RefreshInterval: interval,
		ShowLinks:       showLinks,
		ShowPackages:    showPkgs,
		ShowPixels:      showPixels,
	}
	if failDB(c, "创建数据大屏分享", ctl.DB.Create(&item).Error) {
		return
	}
	response.Success(c, item)
}

// UpdateShare 更新大屏分享配置(开关、密码、刷新间隔、展示模块)
// PUT /api/admin/screen/shares/:id
func (ctl *ScreenController) UpdateShare(c *gin.Context) {
	var item model.ScreenShare
	if err := ctl.DB.First(&item, c.Param("id")).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "大屏分享不存在")
			return
		}
		failDB(c, "查询大屏分享", err)
		return
	}
	var req struct {
		AppID           *uint      `json:"app_id"`
		ClearAppID      bool       `json:"clear_app_id"`
		Name            *string    `json:"name"`
		AccessCode      *string    `json:"access_code"`
		IsActive        *bool      `json:"is_active"`
		ExpiresAt       *time.Time `json:"expires_at"`
		ClearExpiry     bool       `json:"clear_expiry"`
		RefreshInterval *int       `json:"refresh_interval"`
		ShowLinks       *bool      `json:"show_links"`
		ShowPackages    *bool      `json:"show_packages"`
		ShowPixels      *bool      `json:"show_pixels"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}
	updates := map[string]any{}
	if req.ClearAppID {
		updates["app_id"] = nil
	} else if req.AppID != nil && *req.AppID > 0 {
		var app model.AppDistribution
		if err := ctl.DB.Select("id").First(&app, *req.AppID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				response.Fail(c, 404, "指定的应用不存在")
				return
			}
			failDB(c, "校验关联应用", err)
			return
		}
		updates["app_id"] = app.ID
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.AccessCode != nil {
		updates["access_code"] = strings.TrimSpace(*req.AccessCode)
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
	}
	if req.ClearExpiry {
		updates["expires_at"] = nil
	} else if req.ExpiresAt != nil {
		updates["expires_at"] = req.ExpiresAt
	}
	if req.RefreshInterval != nil {
		v := *req.RefreshInterval
		if v < 5 {
			v = 5
		}
		if v > 300 {
			v = 300
		}
		updates["refresh_interval"] = v
	}
	if req.ShowLinks != nil {
		updates["show_links"] = *req.ShowLinks
	}
	if req.ShowPackages != nil {
		updates["show_packages"] = *req.ShowPackages
	}
	if req.ShowPixels != nil {
		updates["show_pixels"] = *req.ShowPixels
	}
	if len(updates) > 0 {
		if failDB(c, "更新大屏分享", ctl.DB.Model(&model.ScreenShare{}).Where("id = ?", item.ID).Updates(updates).Error) {
			return
		}
	}
	_ = ctl.DB.First(&item, item.ID).Error
	response.Success(c, item)
}

// DeleteShare 删除大屏分享
// DELETE /api/admin/screen/shares/:id
func (ctl *ScreenController) DeleteShare(c *gin.Context) {
	res := ctl.DB.Delete(&model.ScreenShare{}, c.Param("id"))
	if failDB(c, "删除大屏分享", res.Error) {
		return
	}
	response.SuccessMsg(c, "已删除")
}

func (ctl *ScreenController) loadPublicShare(c *gin.Context) (*model.ScreenShare, bool) {
	if cnblock.IsMainlandChinaRequest(clientip.Get(c), clientip.TrustedCFCountry(c)) {
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "Service unavailable in your region"})
		return nil, false
	}
	tok := strings.TrimSpace(c.Param("token"))
	if tok == "" {
		c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "大屏不存在"})
		return nil, false
	}
	var item model.ScreenShare
	if err := ctl.DB.Where("token = ?", tok).First(&item).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "大屏分享链接不存在或已删除"})
			return nil, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "服务暂时不可用"})
		return nil, false
	}
	if !item.IsActive {
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "该数据大屏已暂停分享"})
		return nil, false
	}
	if item.ExpiresAt != nil && time.Now().After(*item.ExpiresAt) {
		c.JSON(http.StatusGone, gin.H{"code": 410, "message": "该数据大屏分享已过期"})
		return nil, false
	}
	return &item, true
}

func verifyScreenPassword(expected, provided string) bool {
	if expected == "" {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(strings.TrimSpace(provided))) == 1
}

// PublicMeta 返回公开大屏基础元信息(绝不泄露密码明文；若绑定应用且应用已删除则 Fail-Closed 返回 404)
// GET /api/screen/:token/meta
func (ctl *ScreenController) PublicMeta(c *gin.Context) {
	item, ok := ctl.loadPublicShare(c)
	if !ok {
		return
	}
	scope := "global"
	var appMeta gin.H
	if item.AppID != nil && *item.AppID > 0 {
		var app model.AppDistribution
		if err := ctl.DB.Select("id, name, slug, icon_url").First(&app, *item.AppID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "大屏关联的应用不存在或已删除"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "服务暂时不可用"})
			return
		}
		scope = "app"
		appMeta = gin.H{
			"id":       app.ID,
			"name":     app.Name,
			"slug":     app.Slug,
			"icon_url": app.IconURL,
		}
	}
	response.Success(c, gin.H{
		"name":              item.Name,
		"scope":             scope,
		"app":               appMeta,
		"requires_password": item.AccessCode != "",
		"refresh_interval":  item.RefreshInterval,
		"show_links":        item.ShowLinks,
		"show_packages":     item.ShowPackages,
		"show_pixels":       item.ShowPixels,
	})
}

// PublicUnlock 校验密码访问大屏的口令
// POST /api/screen/:token/unlock
func (ctl *ScreenController) PublicUnlock(c *gin.Context) {
	item, ok := ctl.loadPublicShare(c)
	if !ok {
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	_ = c.ShouldBindJSON(&req)
	if !verifyScreenPassword(item.AccessCode, req.Password) {
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "访问密码不正确"})
		return
	}
	response.Success(c, gin.H{"unlocked": true})
}

// PublicData 获取公开或已验证密码的大屏实时聚合数据(单应用大屏严格隔离该应用数据)
// GET /api/screen/:token/data?range=24h|7d|30d
func (ctl *ScreenController) PublicData(c *gin.Context) {
	item, ok := ctl.loadPublicShare(c)
	if !ok {
		return
	}
	provided := c.GetHeader("X-Screen-Code")
	if provided == "" {
		provided = c.Query("code")
	}
	if !verifyScreenPassword(item.AccessCode, provided) {
		c.JSON(http.StatusForbidden, gin.H{"code": 403, "message": "需要访问密码或密码错误"})
		return
	}

	var data gin.H
	var aggErr error
	if item.AppID != nil && *item.AppID > 0 {
		var app model.AppDistribution
		if err := ctl.DB.First(&app, *item.AppID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusNotFound, gin.H{"code": 404, "message": "大屏关联的应用不存在或已删除"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "服务暂时不可用"})
			return
		}
		data, aggErr = ctl.buildAppAnalyticsPayload(app, c.Query("range"), item.ShowLinks, item.ShowPackages, item.ShowPixels, true)
	} else {
		data, aggErr = ctl.buildAnalyticsPayload(c.Query("range"), item.ShowLinks, item.ShowPackages, item.ShowPixels, true)
	}
	if aggErr != nil {
		logDB("聚合公开数据大屏", aggErr)
		c.JSON(http.StatusInternalServerError, gin.H{"code": 500, "message": "服务暂时不可用"})
		return
	}

	if c.Query("poll") != "1" {
		_ = ctl.DB.Model(&model.ScreenShare{}).Where("id = ?", item.ID).
			UpdateColumn("views", gorm.Expr("views + 1")).Error
	}
	data["screen"] = gin.H{
		"name":             item.Name,
		"app_id":           item.AppID,
		"refresh_interval": item.RefreshInterval,
		"show_links":       item.ShowLinks,
		"show_packages":    item.ShowPackages,
		"show_pixels":      item.ShowPixels,
	}
	c.Header("Cache-Control", "no-store")
	response.Success(c, data)
}
