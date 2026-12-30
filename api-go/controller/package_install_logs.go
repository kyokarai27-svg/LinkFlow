package controller

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/classifier"
	"demosite-api/pkg/clientip"
	"demosite-api/pkg/cnblock"
	"demosite-api/pkg/deviceclassifier"
	"demosite-api/pkg/geoip"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type packageTelemetryPayload struct {
	Event         string                 `json:"event"`
	TransactionID string                 `json:"transaction_id"`
	ClickID       string                 `json:"click_id"`
	PageURL       string                 `json:"page_url"`
	PageTitle     string                 `json:"page_title"`
	Referer       string                 `json:"referer"`
	ScreenWidth   int                    `json:"screen_width"`
	ScreenHeight  int                    `json:"screen_height"`
	Language      string                 `json:"language"`
	Timezone      string                 `json:"timezone"`
	Meta          map[string]interface{} `json:"meta"`
}

func extractInstallClickID(c *gin.Context, explicit string) string {
	if s := strings.TrimSpace(explicit); s != "" {
		return truncate(s, 120)
	}
	if q := strings.TrimSpace(c.Query("nx_cid")); q != "" {
		return truncate(q, 120)
	}
	if ck, err := c.Cookie("nx_cid"); err == nil && strings.TrimSpace(ck) != "" {
		return truncate(strings.TrimSpace(ck), 120)
	}
	if ref := c.GetHeader("Referer"); ref != "" {
		if cid := extractClickIDFromURL(ref); cid != "" {
			return truncate(cid, 120)
		}
	}
	return ""
}

func metaStr(m map[string]interface{}, key string) string {
	if len(m) == 0 {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		if t {
			return "true"
		}
		return "false"
	default:
		return ""
	}
}

func metaInt64(m map[string]interface{}, key string) int64 {
	if len(m) == 0 {
		return 0
	}
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	switch t := v.(type) {
	case float64:
		return int64(t)
	case int64:
		return t
	case int:
		return int64(t)
	case json.Number:
		if n, err := t.Int64(); err == nil {
			return n
		}
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64); err == nil {
			return n
		}
	}
	return 0
}

func metaFloatPtr(m map[string]interface{}, key string) *float64 {
	if len(m) == 0 {
		return nil
	}
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	switch t := v.(type) {
	case float64:
		val := t
		return &val
	case int:
		val := float64(t)
		return &val
	case int64:
		val := float64(t)
		return &val
	case string:
		if f, err := strconv.ParseFloat(strings.TrimSpace(t), 64); err == nil {
			return &f
		}
	}
	return nil
}

func enrichInstallLogNetworkAndDevice(c *gin.Context, entry *model.PackageInstallLog, ua string, extraHints ...deviceclassifier.ClientHints) {
	ip := clientip.Get(c)
	entry.IP = truncate(ip, 64)
	entry.UserAgent = truncate(ua, 500)
	if entry.Referer == "" {
		entry.Referer = truncate(c.GetHeader("Referer"), 500)
	}
	if entry.Language == "" {
		entry.Language = truncate(c.GetHeader("Accept-Language"), 64)
	}

	if gm := geoip.Default(); gm != nil && ip != "" {
		if info, ok := gm.LookupCacheOnly(ip); ok && info != nil {
			entry.Country = geoip.TruncateRunes(info.Country, 50)
			entry.Region = geoip.TruncateRunes(info.Region, 80)
			entry.City = geoip.TruncateRunes(info.City, 80)
			entry.ISP = geoip.TruncateRunes(info.ISP, 160)
			entry.ASN = geoip.NormalizeASN(info.ASN)
			entry.IPType = geoip.TruncateRunes(info.IPType, 20)

			if cls := classifier.Default(); cls != nil && entry.ASN != "" {
				if r := cls.Lookup(entry.ASN); r.Found {
					entry.IPType = geoip.TruncateRunes(r.Category, 20)
				}
				cls.RecordHit(classifier.LookupInput{
					ASN: entry.ASN, ISP: entry.ISP, Org: info.Org, Country: entry.Country,
				})
			}
		} else {
			go warmupGeoIP(ip)
		}
	}

	hints := deviceclassifier.ParseHeaderHints(c.GetHeader)
	for _, eh := range extraHints {
		if hints.Model == "" && eh.Model != "" {
			hints.Model = eh.Model
		}
		if hints.Platform == "" && eh.Platform != "" {
			hints.Platform = eh.Platform
		}
		if hints.PlatformVersion == "" && eh.PlatformVersion != "" {
			hints.PlatformVersion = eh.PlatformVersion
		}
		if hints.Arch == "" && eh.Arch != "" {
			hints.Arch = eh.Arch
		}
		if hints.BrandHint == "" && eh.BrandHint != "" {
			hints.BrandHint = eh.BrandHint
		}
		if hints.ScreenWidth == 0 && eh.ScreenWidth > 0 {
			hints.ScreenWidth = eh.ScreenWidth
		}
		if hints.ScreenHeight == 0 && eh.ScreenHeight > 0 {
			hints.ScreenHeight = eh.ScreenHeight
		}
		if hints.DPR == 0 && eh.DPR > 0 {
			hints.DPR = eh.DPR
		}
	}

	entry.Device = detectDevice(ua)
	entry.Browser = detectBrowser(ua)
	entry.OS = detectOS(ua)
	applyResolvedDevice := func(r deviceclassifier.LookupResult) {
		if !r.Found {
			return
		}
		if r.Category != "" {
			cat := strings.ToLower(strings.TrimSpace(r.Category))
			if cat == "phone" {
				cat = "mobile"
			}
			entry.Device = geoip.TruncateRunes(cat, 32)
		}
		if r.OS != "" {
			entry.OS = geoip.TruncateRunes(r.OS, 40)
		}
		if r.OSVersion != "" {
			entry.OSVersion = geoip.TruncateRunes(r.OSVersion, 30)
		}
		if r.Brand != "" {
			entry.DeviceBrand = geoip.TruncateRunes(r.Brand, 60)
		}
		if r.DeviceName != "" {
			entry.DeviceModel = geoip.TruncateRunes(r.DeviceName, 160)
		}
		if r.PriceTier != "" {
			entry.DevicePriceTier = geoip.TruncateRunes(r.PriceTier, 20)
		}
		if r.ReleaseYear > 0 {
			entry.DeviceReleaseYear = r.ReleaseYear
		}
	}
	if dc := deviceclassifier.Default(); dc != nil && (ua != "" || hints.Model != "") {
		applyResolvedDevice(dc.LookupWithHints(ua, hints))
		dc.RecordHitWithHints(ua, hints)
	} else if ua != "" || hints.Model != "" {
		applyResolvedDevice(deviceclassifier.Resolve(ua, hints))
	}
}

// recordDirectPackageEvent 记录直连/落地页/安装器包下载事件（无论是否使用安装器、无论是否绑定像素都会入库）
func (ctl *PackageDistController) recordDirectPackageEvent(
	c *gin.Context,
	app model.AppDistribution,
	asset *model.AppPackageAsset,
	mode string,
	eventType string,
	lang string,
	overrideFileName string,
	overrideFileSize int64,
	transactionID string,
) {
	if ctl == nil || ctl.DB == nil || app.ID == 0 {
		return
	}
	if mode != "installer" {
		mode = "direct"
	}
	ua := c.GetHeader("User-Agent")
	entry := model.PackageInstallLog{
		AppID:      app.ID,
		Mode:       mode,
		EventType:  eventType,
		Platform:   detectVisitorPlatform(ua),
		Language:   truncate(firstNonEmpty(lang, c.GetHeader("Accept-Language")), 64),
		ClickID:    extractInstallClickID(c, ""),
		BatteryPct: -1,
	}
	if tid := strings.TrimSpace(transactionID); tid != "" {
		t := truncate(tid, 160)
		entry.TransactionID = &t
	}
	if asset != nil {
		aid := asset.ID
		entry.AssetID = &aid
		entry.Platform = asset.Platform
		entry.Arch = asset.Arch
		entry.Channel = normalizeChannel(asset.Channel)
		entry.Version = asset.Version
		entry.VersionCode = asset.VersionCode
		entry.FileName = truncate(asset.FileName, 255)
		entry.FileSize = asset.FileSize
	} else if mode == "installer" {
		entry.Platform = "android"
		entry.Channel = normalizeChannel(app.InstallerChannel)
		entry.FileName = truncate(overrideFileName, 255)
		entry.FileSize = overrideFileSize
		entry.InstallerPkg = truncate(app.InstallerPackage, 160)
		entry.TargetPkg = truncate(app.InstallerTargetPkg, 160)
	}

	enrichInstallLogNetworkAndDevice(c, &entry, ua)

	if err := ctl.DB.Create(&entry).Error; err != nil {
		logDB("记录应用下载安装明细", err)
	}
}

// PublicTelemetry 应用内置公开安装器遥测端点(无需绑定像素即可采集完整安装漏斗与真机硬件/安装耗时数据)
// POST /d/:slug/telemetry
func (ctl *PackageDistController) PublicTelemetry(c *gin.Context) {
	c.Header("Access-Control-Allow-Origin", "*")
	c.Header("Access-Control-Allow-Methods", "POST, OPTIONS")
	c.Header("Access-Control-Allow-Headers", "Content-Type, Accept")

	if c.Request.Method == http.MethodOptions {
		c.AbortWithStatus(http.StatusNoContent)
		return
	}

	slug := strings.TrimSpace(c.Param("slug"))
	app, status, msg := ctl.loadPublicApp(slug)
	if app == nil {
		c.JSON(status, gin.H{"ok": false, "error": msg})
		return
	}
	ip := clientip.Get(c)
	if cnblock.IsMainlandChinaRequest(ip, clientip.TrustedCFCountry(c)) {
		c.JSON(http.StatusForbidden, gin.H{"ok": false, "error": "region restricted"})
		return
	}

	var p packageTelemetryPayload
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 256<<10))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "read body failed"})
		return
	}
	if len(strings.TrimSpace(string(body))) > 0 {
		if err := json.Unmarshal(body, &p); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"ok": false, "error": "invalid json"})
			return
		}
	}
	ev := strings.TrimSpace(p.Event)
	if ev == "" {
		ev = "InstallerOpen"
	}

	ua := c.GetHeader("User-Agent")
	// 从请求头 + JSON meta 提取高熵设备信号（用于突破 Chrome Android 10; K 冻结与 iOS 机型推断）
	extraHints := deviceclassifier.ClientHints{
		Model:           metaStr(p.Meta, "model"),
		Platform:        metaStr(p.Meta, "platform"),
		PlatformVersion: metaStr(p.Meta, "os_version"),
		Arch:            metaStr(p.Meta, "arch"),
		BrandHint:       firstNonEmpty(metaStr(p.Meta, "brand"), metaStr(p.Meta, "manufacturer")),
		ScreenWidth:     p.ScreenWidth,
		ScreenHeight:    p.ScreenHeight,
	}
	if dpr := metaFloatPtr(p.Meta, "dpr"); dpr != nil && *dpr > 0 {
		extraHints.DPR = *dpr
	}

	// 落地页异步高熵设备补全：原地回填刚创建的 LandingView 记录，绝不制造重复行
	if ev == "LandingDeviceEnrich" {
		tid := strings.TrimSpace(p.TransactionID)
		if !strings.HasPrefix(tid, "lv_") || len(tid) < 8 {
			c.JSON(http.StatusOK, gin.H{"ok": true, "enriched": false})
			return
		}
		merged := deviceclassifier.ParseHeaderHints(c.GetHeader)
		if extraHints.Model != "" {
			merged.Model = extraHints.Model
		}
		if extraHints.Platform != "" {
			merged.Platform = extraHints.Platform
		}
		if extraHints.PlatformVersion != "" {
			merged.PlatformVersion = extraHints.PlatformVersion
		}
		if extraHints.Arch != "" {
			merged.Arch = extraHints.Arch
		}
		if extraHints.BrandHint != "" {
			merged.BrandHint = extraHints.BrandHint
		}
		if extraHints.ScreenWidth > 0 {
			merged.ScreenWidth = extraHints.ScreenWidth
		}
		if extraHints.ScreenHeight > 0 {
			merged.ScreenHeight = extraHints.ScreenHeight
		}
		if extraHints.DPR > 0 {
			merged.DPR = extraHints.DPR
		}

		var r deviceclassifier.LookupResult
		dc := deviceclassifier.Default()
		if dc != nil {
			r = dc.LookupWithHints(ua, merged)
		} else {
			r = deviceclassifier.Resolve(ua, merged)
		}

		updates := map[string]interface{}{}
		if r.Found {
			if r.Category != "" {
				cat := strings.ToLower(strings.TrimSpace(r.Category))
				if cat == "phone" {
					cat = "mobile"
				}
				updates["device"] = geoip.TruncateRunes(cat, 32)
			}
			if r.OS != "" {
				updates["os"] = geoip.TruncateRunes(r.OS, 40)
			}
			if r.OSVersion != "" {
				updates["os_version"] = geoip.TruncateRunes(r.OSVersion, 30)
			}
			if r.Brand != "" {
				updates["device_brand"] = geoip.TruncateRunes(r.Brand, 60)
			}
			if r.DeviceName != "" {
				updates["device_model"] = geoip.TruncateRunes(r.DeviceName, 160)
			}
			if r.PriceTier != "" {
				updates["device_price_tier"] = geoip.TruncateRunes(r.PriceTier, 20)
			}
			if r.ReleaseYear > 0 {
				updates["device_release_year"] = r.ReleaseYear
			}
		}
		if p.ScreenWidth > 0 {
			updates["screen_width"] = p.ScreenWidth
		}
		if p.ScreenHeight > 0 {
			updates["screen_height"] = p.ScreenHeight
		}
		if tz := strings.TrimSpace(p.Timezone); tz != "" {
			updates["timezone"] = truncate(tz, 64)
		}
		if len(updates) == 0 {
			c.JSON(http.StatusOK, gin.H{"ok": true, "enriched": false})
			return
		}
		res := ctl.DB.Model(&model.PackageInstallLog{}).
			Where("app_id = ? AND transaction_id = ? AND event_type = ?", app.ID, tid, "LandingView").
			Updates(updates)
		if res.Error != nil {
			logDB("补全落地页设备明细", res.Error)
			c.JSON(http.StatusInternalServerError, gin.H{"ok": false, "error": "enrich failed"})
			return
		}
		// 仅在真实命中既有 LandingView 记录时才计入指纹库，防止伪造 lv_* 污染 device_fingerprints
		if res.RowsAffected > 0 && dc != nil {
			dc.RecordHitWithHints(ua, merged)
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "enriched": res.RowsAffected > 0})
		return
	}

	// 拒绝不可信公开请求伪造内部直连事件，防止借 mode="direct" 绕过遥测总开关与隐私字段剥离
	if ev == "LandingView" || ev == "DirectDownload" || ev == "IOSManifest" {
		c.JSON(http.StatusForbidden, gin.H{"ok": false, "error": "reserved internal event"})
		return
	}

	mode := "installer"

	// 服务端严格执行遥测总开关(Fail-Closed):关闭后拒绝落库与外发像素,不依赖客户端自觉遵守
	if !app.InstallerTelemetryEnabled {
		c.JSON(http.StatusOK, gin.H{"ok": true, "ignored": true})
		return
	}

	entry := model.PackageInstallLog{
		AppID:        app.ID,
		Mode:         mode,
		EventType:    truncate(ev, 48),
		Platform:     "android",
		Channel:      normalizeChannel(app.InstallerChannel),
		ScreenWidth:  p.ScreenWidth,
		ScreenHeight: p.ScreenHeight,
		Language:     truncate(firstNonEmpty(p.Language, c.GetHeader("Accept-Language")), 64),
		Timezone:     truncate(p.Timezone, 64),
		Referer:      truncate(firstNonEmpty(p.Referer, c.GetHeader("Referer")), 500),
		ClickID:      extractInstallClickID(c, p.ClickID),
		BatteryPct:   -1,
	}
	if mode == "direct" {
		entry.Platform = detectVisitorPlatform(ua)
	}
	if tid := strings.TrimSpace(p.TransactionID); tid != "" {
		t := truncate(tid, 160)
		entry.TransactionID = &t
	}

	enrichInstallLogNetworkAndDevice(c, &entry, ua, extraHints)

	// 从 meta 提取结构化真机字段（品牌、型号、OS、SDK、ABI、内存、存储、电量、网络、指纹、安装时间、耗时、授权定位/号码）
	if len(p.Meta) > 0 {
		// 服务端强校验隐私开关：未开启采集的敏感字段强制剥离(同时清除列值与原始 Meta JSON)
		if mode == "installer" {
			if !app.InstallerCollectFingerprint {
				delete(p.Meta, "device_fingerprint")
				delete(p.Meta, "fingerprint_source")
			}
			if !app.InstallerCollectLocation {
				delete(p.Meta, "latitude")
				delete(p.Meta, "longitude")
				delete(p.Meta, "accuracy_m")
				delete(p.Meta, "location_provider")
			}
			if !app.InstallerCollectPhone {
				delete(p.Meta, "phone_number")
			}
		}

		if b := firstNonEmpty(metaStr(p.Meta, "brand"), metaStr(p.Meta, "manufacturer")); b != "" {
			entry.DeviceBrand = geoip.TruncateRunes(deviceclassifier.NormalizeBrand(b), 60)
		}
		if m := metaStr(p.Meta, "model"); m != "" {
			// 若未带品牌或型号为纯代号，自动用 444 款离线词典补全厂商与规范机型
			if resolved := deviceclassifier.Resolve(ua, deviceclassifier.ClientHints{
				Model:     m,
				BrandHint: entry.DeviceBrand,
			}); resolved.Found {
				if entry.DeviceBrand == "" && resolved.Brand != "" {
					entry.DeviceBrand = geoip.TruncateRunes(resolved.Brand, 60)
				}
				entry.DeviceModel = geoip.TruncateRunes(resolved.DeviceName, 160)
				if resolved.PriceTier != "" {
					entry.DevicePriceTier = geoip.TruncateRunes(resolved.PriceTier, 20)
				}
				if resolved.ReleaseYear > 0 {
					entry.DeviceReleaseYear = resolved.ReleaseYear
				}
			} else {
				entry.DeviceModel = geoip.TruncateRunes(m, 160)
			}
		}
		if ov := metaStr(p.Meta, "os_version"); ov != "" {
			entry.OSVersion = geoip.TruncateRunes(ov, 30)
		}
		if mode == "installer" {
			if entry.OS == "" {
				entry.OS = "Android"
			}
			if entry.Device == "" {
				entry.Device = "mobile"
			}
		}
		entry.SDKInt = int(metaInt64(p.Meta, "sdk_int"))
		entry.ABI = truncate(metaStr(p.Meta, "abi"), 48)
		if entry.ABI != "" && entry.Arch == "" {
			entry.Arch = entry.ABI
		}
		entry.DensityDPI = int(metaInt64(p.Meta, "density_dpi"))
		entry.TotalRAMMB = metaInt64(p.Meta, "total_ram_mb")
		entry.FreeStorageMB = metaInt64(p.Meta, "free_storage_mb")
		entry.TotalStorageMB = metaInt64(p.Meta, "total_storage_mb")
		if _, hasBat := p.Meta["battery_pct"]; hasBat {
			entry.BatteryPct = int(metaInt64(p.Meta, "battery_pct"))
		}
		entry.NetworkType = truncate(metaStr(p.Meta, "network_type"), 32)
		if mode != "installer" || app.InstallerCollectFingerprint {
			entry.DeviceFingerprint = truncate(metaStr(p.Meta, "device_fingerprint"), 120)
			entry.FingerprintSource = truncate(metaStr(p.Meta, "fingerprint_source"), 32)
		}
		entry.InstallID = truncate(metaStr(p.Meta, "install_id"), 80)
		entry.InstallerPkg = truncate(firstNonEmpty(metaStr(p.Meta, "installer_pkg"), app.InstallerPackage), 160)
		entry.TargetPkg = truncate(firstNonEmpty(metaStr(p.Meta, "target_pkg"), app.InstallerTargetPkg), 160)
		entry.Version = truncate(metaStr(p.Meta, "version"), 64)
		entry.VersionCode = int(metaInt64(p.Meta, "version_code"))
		entry.InstalledVersionName = truncate(metaStr(p.Meta, "installed_version_name"), 64)
		entry.InstalledVersionCode = int(metaInt64(p.Meta, "installed_version_code"))
		entry.FirstInstallTimeMs = metaInt64(p.Meta, "first_install_time_ms")
		entry.LastUpdateTimeMs = metaInt64(p.Meta, "last_update_time_ms")
		entry.DownloadDurationMs = metaInt64(p.Meta, "download_duration_ms")
		entry.DownloadSpeedKBps = metaInt64(p.Meta, "download_speed_kbps")
		entry.InstallDurationMs = metaInt64(p.Meta, "install_duration_ms")
		entry.TotalFunnelMs = metaInt64(p.Meta, "total_funnel_ms")
		entry.FileSize = metaInt64(p.Meta, "file_size")
		if mode != "installer" || app.InstallerCollectLocation {
			if lat := metaFloatPtr(p.Meta, "latitude"); lat != nil {
				entry.Latitude = lat
			}
			if lng := metaFloatPtr(p.Meta, "longitude"); lng != nil {
				entry.Longitude = lng
			}
			entry.AccuracyM = int(metaInt64(p.Meta, "accuracy_m"))
			entry.LocationProvider = truncate(metaStr(p.Meta, "location_provider"), 32)
		}
		if mode != "installer" || app.InstallerCollectPhone {
			entry.PhoneNumber = truncate(metaStr(p.Meta, "phone_number"), 48)
		}
		if mb, err := json.Marshal(p.Meta); err == nil {
			entry.Meta = string(mb)
		}
	}

	res := ctl.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&entry)
	if res.Error != nil {
		logDB("写入安装器遥测日志", res.Error)
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": "store failed"})
		return
	}
	dedup := res.RowsAffected == 0

	// 若该应用绑定了活跃像素任务，同步写入转化归因与 Postback（共用同一套底层像素体系）
	if !dedup && app.PixelTaskID != nil && *app.PixelTaskID > 0 {
		var pt model.PixelTask
		if err := ctl.DB.Select("token, status").First(&pt, *app.PixelTaskID).Error; err == nil && pt.Status == "active" && pt.Token != "" {
			px := &PixelCollectController{DB: ctl.DB}
			_, _ = px.record(c, pt.Token, collectPayload{
				Event:         ev,
				TransactionID: p.TransactionID,
				ClickID:       entry.ClickID,
				PageURL:       firstNonEmpty(p.PageURL, "android://"+entry.InstallerPkg),
				PageTitle:     firstNonEmpty(p.PageTitle, app.Name),
				Referer:       entry.Referer,
				ScreenWidth:   p.ScreenWidth,
				ScreenHeight:  p.ScreenHeight,
				Language:      p.Language,
				Timezone:      p.Timezone,
				Meta:          p.Meta,
			}, "js")
		}
	}

	c.JSON(http.StatusOK, gin.H{"ok": true, "id": entry.ID, "dedup": dedup})
}

func parseInstallRangeSince(raw string) (string, *time.Time) {
	now := time.Now()
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "24h":
		t := now.Add(-24 * time.Hour)
		return "24h", &t
	case "7d":
		t := now.AddDate(0, 0, -6).Truncate(24 * time.Hour)
		return "7d", &t
	case "30d":
		t := now.AddDate(0, 0, -29).Truncate(24 * time.Hour)
		return "30d", &t
	default:
		return "all", nil
	}
}

func (ctl *PackageDistController) buildInstallLogsQuery(appID uint, mode, eventType, keyword string, since *time.Time) *gorm.DB {
	q := ctl.DB.Model(&model.PackageInstallLog{}).Where("app_id = ?", appID)
	if mode == "direct" || mode == "installer" {
		q = q.Where("mode = ?", mode)
	}
	if eventType != "" && eventType != "all" {
		q = q.Where("event_type = ?", eventType)
	}
	if since != nil {
		q = q.Where("created_at >= ?", *since)
	}
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where(
			"ip LIKE ? OR country LIKE ? OR city LIKE ? OR isp LIKE ? OR device_brand LIKE ? OR device_model LIKE ? OR device_fingerprint LIKE ? OR install_id LIKE ? OR phone_number LIKE ? OR version LIKE ?",
			kw, kw, kw, kw, kw, kw, kw, kw, kw, kw,
		)
	}
	return q
}

// GetInstallLogs 查询单个应用的详细下载与安装统计明细(同时覆盖非安装器直连下载与安装器全量遥测)
// GET /api/admin/packages/:id/install-logs?mode=all|direct|installer&event_type=&keyword=&range=24h|7d|30d|all&page=1&page_size=20
func (ctl *PackageDistController) GetInstallLogs(c *gin.Context) {
	var app model.AppDistribution
	if err := ctl.DB.First(&app, c.Param("id")).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "应用不存在")
			return
		}
		failDB(c, "查询应用分发项目", err)
		return
	}

	mode := strings.ToLower(strings.TrimSpace(c.Query("mode")))
	eventType := strings.TrimSpace(c.Query("event_type"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	rangeKey, since := parseInstallRangeSince(c.Query("range"))

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	// 1. 列表与总数（严格下推 SQL WHERE 在 LIMIT 之前）
	listQ := ctl.buildInstallLogsQuery(app.ID, mode, eventType, keyword, since)
	var total int64
	if failDB(c, "统计安装明细总数", listQ.Count(&total).Error) {
		return
	}
	var rows []model.PackageInstallLog
	if failDB(c, "查询安装明细列表", listQ.Order("id DESC").Offset((page-1)*pageSize).Limit(pageSize).Find(&rows).Error) {
		return
	}

	// 2. 周期汇总统计（按时间范围统计该应用全貌，便于直观对比直连 vs 安装器）
	baseScope := func() *gorm.DB {
		q := ctl.DB.Model(&model.PackageInstallLog{}).Where("app_id = ?", app.ID)
		if since != nil {
			q = q.Where("created_at >= ?", *since)
		}
		return q
	}

	var (
		totalEvents        int64
		uniqueIPs          int64
		uniqueDevices      int64
		directCount        int64
		installerCount     int64
		directViews        int64
		directDownloads    int64
		installerDownloads int64
		installerOpens     int64
		installerSuccess   int64
		installerLaunched  int64
		authLocations      int64
		authPhones         int64
		avgInstallDur      float64
		avgTotalFunnel     float64
	)

	baseScope().Count(&totalEvents)
	baseScope().Where("ip <> ''").Distinct("ip").Count(&uniqueIPs)
	baseScope().Where("device_fingerprint <> ''").Distinct("device_fingerprint").Count(&uniqueDevices)
	baseScope().Where("mode = ?", "direct").Count(&directCount)
	baseScope().Where("mode = ?", "installer").Count(&installerCount)
	baseScope().Where("event_type = ?", "LandingView").Count(&directViews)
	baseScope().Where("event_type = ?", "DirectDownload").Count(&directDownloads)
	baseScope().Where("event_type = ?", "InstallerDownload").Count(&installerDownloads)
	baseScope().Where("event_type = ?", "InstallerOpen").Count(&installerOpens)
	baseScope().Where("event_type = ?", "InstallerInstallSuccess").Count(&installerSuccess)
	baseScope().Where("event_type = ?", "InstallerLaunchOfficial").Count(&installerLaunched)
	baseScope().Where("latitude IS NOT NULL AND longitude IS NOT NULL").Count(&authLocations)
	baseScope().Where("phone_number <> ''").Count(&authPhones)
	baseScope().Where("install_duration_ms > 0").Select("COALESCE(AVG(install_duration_ms), 0)").Scan(&avgInstallDur)
	baseScope().Where("total_funnel_ms > 0").Select("COALESCE(AVG(total_funnel_ms), 0)").Scan(&avgTotalFunnel)

	type kvRow struct {
		Name  string `json:"name"`
		Count int64  `json:"count"`
	}
	countries := []kvRow{}
	baseScope().
		Select("COALESCE(NULLIF(country, ''), 'Unknown') AS name, COUNT(*) AS count").
		Where("country <> 'CN'").
		Group("name").Order("count DESC").Limit(10).Scan(&countries)

	devices := []kvRow{}
	baseScope().
		Select("COALESCE(NULLIF(TRIM(CONCAT(device_brand, ' ', device_model)), ''), NULLIF(os, ''), 'Unknown') AS name, COUNT(*) AS count").
		Group("name").Order("count DESC").Limit(10).Scan(&devices)

	platforms := []kvRow{}
	baseScope().
		Select("COALESCE(NULLIF(platform, ''), 'other') AS name, COUNT(*) AS count").
		Group("name").Order("count DESC").Limit(8).Scan(&platforms)

	evCounts := []kvRow{}
	baseScope().
		Select("event_type AS name, COUNT(*) AS count").
		Group("event_type").Scan(&evCounts)
	evMap := make(map[string]int64, len(evCounts))
	for _, e := range evCounts {
		evMap[e.Name] = e.Count
	}

	funnelSteps := []struct {
		Event string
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
	funnel := make([]gin.H, 0, len(funnelSteps))
	for _, fs := range funnelSteps {
		funnel = append(funnel, gin.H{
			"event": fs.Event,
			"label": fs.Label,
			"mode":  fs.Mode,
			"count": evMap[fs.Event],
		})
	}

	response.Success(c, gin.H{
		"range": rangeKey,
		"summary": gin.H{
			"total_events":            totalEvents,
			"unique_ips":              uniqueIPs,
			"unique_devices":          uniqueDevices,
			"direct_events":           directCount,
			"installer_events":        installerCount,
			"direct_views":            directViews,
			"direct_downloads":        directDownloads,
			"installer_downloads":     installerDownloads,
			"installer_opens":         installerOpens,
			"installer_success":       installerSuccess,
			"installer_launched":      installerLaunched,
			"authorized_locations":    authLocations,
			"authorized_phones":       authPhones,
			"avg_install_duration_ms": int64(avgInstallDur),
			"avg_total_funnel_ms":     int64(avgTotalFunnel),
		},
		"countries": countries,
		"devices":   devices,
		"platforms": platforms,
		"funnel":    funnel,
		"list":      rows,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// ExportInstallLogs 导出当前筛选条件下的安装/下载详细 CSV 报表
// GET /api/admin/packages/:id/install-logs/export
func (ctl *PackageDistController) ExportInstallLogs(c *gin.Context) {
	var app model.AppDistribution
	if err := ctl.DB.First(&app, c.Param("id")).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "应用不存在")
			return
		}
		failDB(c, "查询应用分发项目", err)
		return
	}

	mode := strings.ToLower(strings.TrimSpace(c.Query("mode")))
	eventType := strings.TrimSpace(c.Query("event_type"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	_, since := parseInstallRangeSince(c.Query("range"))

	var rows []model.PackageInstallLog
	if failDB(c, "导出安装明细", ctl.buildInstallLogsQuery(app.ID, mode, eventType, keyword, since).
		Order("id DESC").Limit(10000).Find(&rows).Error) {
		return
	}

	var buf bytes.Buffer
	// UTF-8 BOM 让 Excel 直接打开不乱码
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{
		"ID", "时间", "采集模式", "事件阶段", "IP", "国家", "地区", "城市", "运营商(ISP)", "ASN", "IP类型",
		"平台", "架构/ABI", "通道", "目标版本", "版本码", "文件名", "文件大小(B)",
		"设备类型", "品牌", "型号", "系统", "系统版本", "SDK", "浏览器", "分辨率", "DPI",
		"总内存(MB)", "可用存储(MB)", "总存储(MB)", "电量(%)", "网络", "语言", "时区",
		"稳定硬件指纹", "指纹来源", "匿名安装ID", "正式版首次安装时间", "正式版更新时间",
		"下载耗时(ms)", "下载速度(KB/s)", "安装耗时(ms)", "全链路耗时(ms)",
		"定位纬度", "定位经度", "定位精度(m)", "定位来源", "授权手机号", "归因ClickID", "来源Referer",
	})

	fmtMs := func(ms int64) string {
		if ms <= 0 {
			return ""
		}
		return time.UnixMilli(ms).Format("2006-01-02 15:04:05")
	}

	for _, r := range rows {
		resStr := ""
		if r.ScreenWidth > 0 && r.ScreenHeight > 0 {
			resStr = fmt.Sprintf("%dx%d", r.ScreenWidth, r.ScreenHeight)
		}
		latStr, lngStr := "", ""
		if r.Latitude != nil {
			latStr = strconv.FormatFloat(*r.Latitude, 'f', 6, 64)
		}
		if r.Longitude != nil {
			lngStr = strconv.FormatFloat(*r.Longitude, 'f', 6, 64)
		}
		batStr := ""
		if r.BatteryPct >= 0 {
			batStr = strconv.Itoa(r.BatteryPct)
		}
		_ = w.Write([]string{
			strconv.FormatUint(uint64(r.ID), 10),
			r.CreatedAt.Format("2006-01-02 15:04:05"),
			r.Mode,
			r.EventType,
			csvSafeCell(r.IP),
			csvSafeCell(r.Country),
			csvSafeCell(r.Region),
			csvSafeCell(r.City),
			csvSafeCell(r.ISP),
			csvSafeCell(r.ASN),
			csvSafeCell(r.IPType),
			csvSafeCell(r.Platform),
			csvSafeCell(firstNonEmpty(r.ABI, r.Arch)),
			csvSafeCell(r.Channel),
			csvSafeCell(r.Version),
			strconv.Itoa(r.VersionCode),
			csvSafeCell(r.FileName),
			strconv.FormatInt(r.FileSize, 10),
			csvSafeCell(r.Device),
			csvSafeCell(r.DeviceBrand),
			csvSafeCell(r.DeviceModel),
			csvSafeCell(r.OS),
			csvSafeCell(r.OSVersion),
			strconv.Itoa(r.SDKInt),
			csvSafeCell(r.Browser),
			resStr,
			strconv.Itoa(r.DensityDPI),
			strconv.FormatInt(r.TotalRAMMB, 10),
			strconv.FormatInt(r.FreeStorageMB, 10),
			strconv.FormatInt(r.TotalStorageMB, 10),
			batStr,
			csvSafeCell(r.NetworkType),
			csvSafeCell(r.Language),
			csvSafeCell(r.Timezone),
			csvSafeCell(r.DeviceFingerprint),
			csvSafeCell(r.FingerprintSource),
			csvSafeCell(r.InstallID),
			fmtMs(r.FirstInstallTimeMs),
			fmtMs(r.LastUpdateTimeMs),
			strconv.FormatInt(r.DownloadDurationMs, 10),
			strconv.FormatInt(r.DownloadSpeedKBps, 10),
			strconv.FormatInt(r.InstallDurationMs, 10),
			strconv.FormatInt(r.TotalFunnelMs, 10),
			latStr,
			lngStr,
			strconv.Itoa(r.AccuracyM),
			csvSafeCell(r.LocationProvider),
			csvSafeCell(r.PhoneNumber),
			csvSafeCell(r.ClickID),
			csvSafeCell(r.Referer),
		})
	}
	w.Flush()

	fname := fmt.Sprintf("install-logs-%s-%s.csv", app.Slug, time.Now().Format("20060102-150405"))
	c.Header("Content-Type", "text/csv; charset=utf-8")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, fname))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", buf.Bytes())
}
