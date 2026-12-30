package controller

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"hash/fnv"
	"html"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"demosite-api/middleware"
	"demosite-api/model"
	"demosite-api/pkg/apkmeta"
	"demosite-api/pkg/blocklist"
	"demosite-api/pkg/clientip"
	"demosite-api/pkg/cnblock"
	"demosite-api/pkg/response"
	"demosite-api/pkg/s3client"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const (
	maxPackageUploadBytes int64 = 512 << 20 // 单包上传上限 512 MB
)

var (
	validSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,62}$`)

	allowedPackageExts = map[string]string{
		".apk":      "application/vnd.android.package-archive",
		".ipa":      "application/octet-stream",
		".exe":      "application/vnd.microsoft.portable-executable",
		".msi":      "application/x-msi",
		".dmg":      "application/x-apple-diskimage",
		".pkg":      "application/octet-stream",
		".zip":      "application/zip",
		".gz":       "application/gzip",
		".deb":      "application/vnd.debian.binary-package",
		".rpm":      "application/x-rpm",
		".appimage": "application/octet-stream",
		".plist":    "application/xml",
	}

	validPlatforms = map[string]bool{
		"android": true,
		"ios":     true,
		"windows": true,
		"macos":   true,
		"linux":   true,
		"other":   true,
	}

	validArches = map[string]bool{
		"universal": true,
		"arm64":     true,
		"x64":       true,
		"x86":       true,
	}

	validChannels = map[string]bool{
		"stable": true,
		"beta":   true,
		"canary": true,
	}
)

type downloadLeaseKey struct {
	appID   uint
	assetID uint
	ip      string
}

const (
	defaultResumeLeaseTTL = 15 * time.Minute
	maxResumeLeaseEntries = 50000
)

// PackageDistController 安装包分发控制器(应用/版本/产物管理 + 公开落地页/智能下载/iOS OTA plist)
type PackageDistController struct {
	DB          *gorm.DB
	StorageDir  string           // 可选覆盖(用于单测隔离)
	StaleTmpAge time.Duration    // .tmp 临时上传文件保护期(默认 2 小时,防止清理误删在途上传)
	nowFn       func() time.Time // 可选时钟注入(供单测确定性推进租约过期)

	leaseMu sync.Mutex
	leases  map[downloadLeaseKey]time.Time
}

func (ctl *PackageDistController) now() time.Time {
	if ctl.nowFn != nil {
		return ctl.nowFn()
	}
	return time.Now()
}

func (ctl *PackageDistController) grantResumeLease(appID, assetID uint, ip string) {
	if appID == 0 || assetID == 0 || ip == "" {
		return
	}
	now := ctl.now()
	ctl.leaseMu.Lock()
	defer ctl.leaseMu.Unlock()
	if ctl.leases == nil {
		ctl.leases = make(map[downloadLeaseKey]time.Time)
	}
	if len(ctl.leases) >= maxResumeLeaseEntries {
		for k, exp := range ctl.leases {
			if !now.Before(exp) {
				delete(ctl.leases, k)
			}
		}
		if len(ctl.leases) >= maxResumeLeaseEntries {
			// 有界驱逐防内存无限增长
			for k := range ctl.leases {
				delete(ctl.leases, k)
				if len(ctl.leases) < maxResumeLeaseEntries/2 {
					break
				}
			}
		}
	}
	ctl.leases[downloadLeaseKey{appID: appID, assetID: assetID, ip: ip}] = now.Add(defaultResumeLeaseTTL)
}

func (ctl *PackageDistController) hasActiveResumeLease(appID, assetID uint, ip string) bool {
	if appID == 0 || assetID == 0 || ip == "" {
		return false
	}
	now := ctl.now()
	key := downloadLeaseKey{appID: appID, assetID: assetID, ip: ip}
	ctl.leaseMu.Lock()
	defer ctl.leaseMu.Unlock()
	if ctl.leases == nil {
		return false
	}
	exp, ok := ctl.leases[key]
	if !ok {
		return false
	}
	if !now.Before(exp) {
		delete(ctl.leases, key)
		return false
	}
	return true
}

func (ctl *PackageDistController) staleTmpThreshold() time.Duration {
	if ctl.StaleTmpAge > 0 {
		return ctl.StaleTmpAge
	}
	return 2 * time.Hour
}

func (ctl *PackageDistController) storageRoot() (string, error) {
	dir := strings.TrimSpace(ctl.StorageDir)
	if dir == "" {
		dir = strings.TrimSpace(os.Getenv("DEMOSITE_PACKAGE_DIR"))
	}
	if dir == "" {
		exe, err := os.Executable()
		if err == nil {
			dir = filepath.Join(filepath.Dir(exe), "data", "packages")
		} else {
			dir = filepath.Join(".", "data", "packages")
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(abs, 0755); err != nil {
		return "", err
	}
	return abs, nil
}

// resolveSafeStoragePath 严格校验相对路径位于 storageRoot 内部,杜绝路径穿越。
func (ctl *PackageDistController) resolveSafeStoragePath(rel string) (string, error) {
	if rel == "" || filepath.IsAbs(rel) || strings.Contains(rel, "..") {
		return "", fmt.Errorf("invalid storage path")
	}
	root, err := ctl.storageRoot()
	if err != nil {
		return "", err
	}
	full, err := filepath.Abs(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return "", err
	}
	if full != root && !strings.HasPrefix(full, root+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes storage root")
	}
	return full, nil
}

func (ctl *PackageDistController) removeLocalFileQuiet(rel string) {
	if rel == "" {
		return
	}
	full, err := ctl.resolveSafeStoragePath(rel)
	if err != nil {
		return
	}
	if err := os.Remove(full); err != nil && !os.IsNotExist(err) {
		log.Printf("[package] remove file failed path=%s err=%v", rel, err)
	}
}

type appDistributionResp struct {
	model.AppDistribution
	Assets          []model.AppPackageAsset `json:"assets"`
	TotalLocalBytes int64                   `json:"total_local_bytes"`
}

// === 管理端 API ===

// GetList 获取所有应用分发项目(含下属安装包列表)
// GET /api/admin/packages
func (ctl *PackageDistController) GetList(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("keyword"))
	status := strings.TrimSpace(c.Query("status"))

	q := ctl.DB.Model(&model.AppDistribution{})
	if keyword != "" {
		kw := "%" + keyword + "%"
		q = q.Where("name LIKE ? OR slug LIKE ? OR bundle_id LIKE ? OR summary LIKE ?", kw, kw, kw, kw)
	}
	if status != "" && status != "all" {
		q = q.Where("status = ?", status)
	}

	var apps []model.AppDistribution
	if failDB(c, "查询应用分发列表", q.Order("id DESC").Find(&apps).Error) {
		return
	}

	out := make([]appDistributionResp, 0, len(apps))
	if len(apps) > 0 {
		ids := make([]uint, 0, len(apps))
		for _, a := range apps {
			ids = append(ids, a.ID)
		}
		var assets []model.AppPackageAsset
		if failDB(c, "查询应用安装包列表", ctl.DB.Where("app_id IN ?", ids).Order("id DESC").Find(&assets).Error) {
			return
		}
		byApp := make(map[uint][]model.AppPackageAsset, len(ids))
		localBytesByApp := make(map[uint]int64, len(ids))
		for _, as := range assets {
			byApp[as.AppID] = append(byApp[as.AppID], as)
			if as.StorageType == "local" {
				localBytesByApp[as.AppID] += as.FileSize
			}
		}
		for _, a := range apps {
			list := byApp[a.ID]
			if list == nil {
				list = []model.AppPackageAsset{}
			}
			out = append(out, appDistributionResp{
				AppDistribution: a,
				Assets:          list,
				TotalLocalBytes: localBytesByApp[a.ID],
			})
		}
	}

	response.Success(c, gin.H{"list": out})
}

type packageAppInput struct {
	Name            string `json:"name" binding:"required"`
	Slug            string `json:"slug"`
	BundleID        string `json:"bundle_id"`
	Summary         string `json:"summary"`
	SummaryI18n     string `json:"summary_i18n"`
	Description     string `json:"description"`
	DescriptionI18n string `json:"description_i18n"`
	IconURL         string `json:"icon_url"`
	DownloadMode    string `json:"download_mode"`
	LandingTemplate string `json:"landing_template"`
	Status          string `json:"status"`
	AccessCode      string `json:"access_code"`
	MaxDownloads    int64  `json:"max_downloads"`
	ExpiresAt       string `json:"expires_at"`
	CloakGroupID    *uint  `json:"cloak_group_id"`
	PixelTaskID     *uint  `json:"pixel_task_id"`
}

func normalizeUITemplate(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "obsidian", "editorial", "store":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return "minimal"
	}
}

func parseI18nMap(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil || len(m) == 0 {
		return nil
	}
	cleaned := make(map[string]string, len(m))
	for k, v := range m {
		val := strings.TrimSpace(v)
		if val == "" {
			continue
		}
		norm := normalizeLandingLangTag(k)
		if norm == "" {
			norm = strings.TrimSpace(k)
		}
		if norm != "" {
			cleaned[norm] = val
		}
	}
	if len(cleaned) == 0 {
		return nil
	}
	return cleaned
}

func sanitizeI18nMapJSON(raw string) string {
	cleaned := parseI18nMap(raw)
	if len(cleaned) == 0 {
		return ""
	}
	b, err := json.Marshal(cleaned)
	if err != nil {
		return ""
	}
	return string(b)
}

func resolveLocalizedText(fallback, mapJSON, lang string) string {
	m := parseI18nMap(mapJSON)
	if len(m) == 0 {
		return fallback
	}
	norm := normalizeLandingLangTag(lang)
	if norm != "" {
		if v, ok := m[norm]; ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	if raw := strings.TrimSpace(lang); raw != "" {
		if v, ok := m[raw]; ok && strings.TrimSpace(v) != "" {
			return v
		}
		if idx := strings.IndexAny(raw, "-_"); idx > 0 {
			base := strings.ToLower(raw[:idx])
			if v, ok := m[base]; ok && strings.TrimSpace(v) != "" {
				return v
			}
		}
	}
	return fallback
}

func normalizeDownloadMode(m string) string {
	if m == "direct" {
		return "direct"
	}
	return "page"
}

func normalizeAppStatus(s string) string {
	if s == "paused" {
		return "paused"
	}
	return "active"
}

func generateRandomSlug() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return "app-" + hex.EncodeToString(b)
}

func parseOptionalTime(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return &t, nil
		}
	}
	return nil, fmt.Errorf("无效的时间格式: %s", raw)
}

// Create 创建应用分发项目
// POST /api/admin/packages
func (ctl *PackageDistController) Create(c *gin.Context) {
	var req packageAppInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请输入应用名称")
		return
	}

	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if slug == "" {
		slug = generateRandomSlug()
	}
	if !validSlugRe.MatchString(slug) {
		response.BadRequest(c, "分发标识仅支持小写字母、数字、连字符和下划线(2-63位)")
		return
	}

	var exists int64
	if failDB(c, "校验分发标识唯一性", ctl.DB.Model(&model.AppDistribution{}).Where("slug = ?", slug).Count(&exists).Error) {
		return
	}
	if exists > 0 {
		response.Fail(c, 400, "分发标识已存在")
		return
	}

	exp, err := parseOptionalTime(req.ExpiresAt)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if req.MaxDownloads < 0 {
		req.MaxDownloads = 0
	}

	app := model.AppDistribution{
		Name:            strings.TrimSpace(req.Name),
		Slug:            slug,
		BundleID:        strings.TrimSpace(req.BundleID),
		Summary:         strings.TrimSpace(req.Summary),
		SummaryI18n:     sanitizeI18nMapJSON(req.SummaryI18n),
		Description:     strings.TrimSpace(req.Description),
		DescriptionI18n: sanitizeI18nMapJSON(req.DescriptionI18n),
		IconURL:         strings.TrimSpace(req.IconURL),
		DownloadMode:    normalizeDownloadMode(req.DownloadMode),
		LandingTemplate: normalizeUITemplate(req.LandingTemplate),
		Status:          normalizeAppStatus(req.Status),
		AccessCode:      strings.TrimSpace(req.AccessCode),
		MaxDownloads:    req.MaxDownloads,
		ExpiresAt:       exp,
		CloakGroupID:    req.CloakGroupID,
		PixelTaskID:     req.PixelTaskID,
	}
	if failDB(c, "创建应用分发项目", ctl.DB.Create(&app).Error) {
		return
	}
	response.Success(c, appDistributionResp{AppDistribution: app, Assets: []model.AppPackageAsset{}})
}

// Update 更新应用分发项目
// PUT /api/admin/packages/:id
func (ctl *PackageDistController) Update(c *gin.Context) {
	var app model.AppDistribution
	if err := ctl.DB.First(&app, c.Param("id")).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			response.Fail(c, 404, "应用不存在")
			return
		}
		failDB(c, "查询应用分发项目", err)
		return
	}

	var req packageAppInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}

	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if slug != "" && slug != app.Slug {
		if !validSlugRe.MatchString(slug) {
			response.BadRequest(c, "分发标识仅支持小写字母、数字、连字符和下划线(2-63位)")
			return
		}
		var exists int64
		if failDB(c, "校验分发标识唯一性", ctl.DB.Model(&model.AppDistribution{}).Where("slug = ? AND id <> ?", slug, app.ID).Count(&exists).Error) {
			return
		}
		if exists > 0 {
			response.Fail(c, 400, "分发标识已存在")
			return
		}
		app.Slug = slug
	}

	exp, err := parseOptionalTime(req.ExpiresAt)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if req.MaxDownloads < 0 {
		req.MaxDownloads = 0
	}

	app.Name = strings.TrimSpace(req.Name)
	app.BundleID = strings.TrimSpace(req.BundleID)
	app.Summary = strings.TrimSpace(req.Summary)
	app.SummaryI18n = sanitizeI18nMapJSON(req.SummaryI18n)
	app.Description = strings.TrimSpace(req.Description)
	app.DescriptionI18n = sanitizeI18nMapJSON(req.DescriptionI18n)
	app.IconURL = strings.TrimSpace(req.IconURL)
	app.DownloadMode = normalizeDownloadMode(req.DownloadMode)
	if strings.TrimSpace(req.LandingTemplate) != "" {
		app.LandingTemplate = normalizeUITemplate(req.LandingTemplate)
	}
	app.Status = normalizeAppStatus(req.Status)
	app.AccessCode = strings.TrimSpace(req.AccessCode)
	app.MaxDownloads = req.MaxDownloads
	app.ExpiresAt = exp
	app.CloakGroupID = req.CloakGroupID
	app.PixelTaskID = req.PixelTaskID

	if failDB(c, "更新应用分发项目", ctl.DB.Save(&app).Error) {
		return
	}
	response.Success(c, app)
}

// GetWorkspace 一站式聚合单个 App 的全部工作台数据(版本产物 + 绑定像素转化明细/代码片段 + 追踪短链)
// GET /api/admin/packages/:id/workspace
func (ctl *PackageDistController) GetWorkspace(c *gin.Context) {
	var app model.AppDistribution
	if err := ctl.DB.First(&app, c.Param("id")).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "应用不存在")
			return
		}
		failDB(c, "查询应用分发项目", err)
		return
	}

	var assets []model.AppPackageAsset
	if failDB(c, "查询应用安装包列表", ctl.DB.Where("app_id = ?", app.ID).Order("version_code DESC, id DESC").Find(&assets).Error) {
		return
	}
	var totalLocalBytes int64
	for _, a := range assets {
		if a.StorageType == "local" {
			totalLocalBytes += a.FileSize
		}
	}

	// 可选的活跃像素任务列表(供原地切换绑定)
	var availablePixels []model.PixelTask
	if failDB(c, "查询可用像素任务列表", ctl.DB.Where("status != ?", "archived").Order("id DESC").Limit(100).Find(&availablePixels).Error) {
		return
	}

	base := buildIntegrationBase(c)
	var pixelPayload gin.H
	if app.PixelTaskID != nil && *app.PixelTaskID > 0 {
		var task model.PixelTask
		err := ctl.DB.First(&task, *app.PixelTaskID).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			failDB(c, "查询应用绑定像素任务", err)
			return
		}
		if err == nil {
			var recent []model.Conversion
			if failDB(c, "查询像素近期转化明细", ctl.DB.Where("pixel_task_id = ?", task.ID).Order("id DESC").Limit(20).Find(&recent).Error) {
				return
			}

			type eventCount struct {
				EventType string `json:"event_type"`
				Count     int64  `json:"count"`
			}
			var byEvent []eventCount
			if failDB(c, "查询像素事件分布", ctl.DB.Model(&model.Conversion{}).
				Select("event_type, COUNT(*) as count").
				Where("pixel_task_id = ?", task.ID).
				Group("event_type").
				Order("count DESC").
				Find(&byEvent).Error) {
				return
			}

			pixelPayload = gin.H{
				"task":     PixelTaskResponse{PixelTask: task, IntegrationURL: base},
				"recent":   recent,
				"by_event": byEvent,
				"snippets": buildAllSnippets(base, task),
			}
		}
	}

	// 查询所有精确指向 /d/:slug 的追踪短链(避免 app 前缀误命中 app-2)
	origClause, origArgs := slugURLMatchSQL("original_url", app.Slug)
	ruleClause, ruleArgs := slugURLMatchSQL("routing_rules.target_url", app.Slug)
	linkArgs := append(origArgs, ruleArgs...)
	var links []model.Link
	if failDB(c, "查询应用关联推广短链", ctl.DB.Where(
		"("+origClause+") OR EXISTS (SELECT 1 FROM routing_rules WHERE routing_rules.link_id = links.id AND ("+ruleClause+"))",
		linkArgs...,
	).Order("id DESC").Limit(50).Find(&links).Error) {
		return
	}

	response.Success(c, gin.H{
		"app": appDistributionResp{
			AppDistribution: app,
			Assets:          assets,
			TotalLocalBytes: totalLocalBytes,
		},
		"pixel":            pixelPayload,
		"available_pixels": availablePixels,
		"links":            links,
		"integration_base": base,
		"installer_url":    fmt.Sprintf("%s/d/%s/installer.apk", base, url.PathEscape(app.Slug)),
		"s3_ready":         s3client.Default() != nil,
	})
}

// BindOrCreatePixel 在 App 模块原地创建专属像素任务、绑定已有像素任务或解绑
// POST /api/admin/packages/:id/pixel
func (ctl *PackageDistController) BindOrCreatePixel(c *gin.Context) {
	var app model.AppDistribution
	if err := ctl.DB.First(&app, c.Param("id")).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "应用不存在")
			return
		}
		failDB(c, "查询应用分发项目", err)
		return
	}

	var req struct {
		Mode        string `json:"mode"` // create | bind | unbind
		PixelTaskID *uint  `json:"pixel_task_id"`
		Name        string `json:"name"`
		PostbackURL string `json:"postback_url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		if req.PixelTaskID != nil && *req.PixelTaskID > 0 {
			mode = "bind"
		} else {
			mode = "create"
		}
	}

	switch mode {
	case "unbind":
		if failDB(c, "解绑像素任务", ctl.DB.Model(&model.AppDistribution{}).Where("id = ?", app.ID).Update("pixel_task_id", nil).Error) {
			return
		}
		app.PixelTaskID = nil
		response.Success(c, gin.H{"app": app, "pixel_task": nil})
		return

	case "bind":
		if req.PixelTaskID == nil || *req.PixelTaskID == 0 {
			response.BadRequest(c, "请选择要绑定的像素任务")
			return
		}
		var task model.PixelTask
		if err := ctl.DB.First(&task, *req.PixelTaskID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				response.Fail(c, 404, "像素任务不存在")
				return
			}
			failDB(c, "查询像素任务", err)
			return
		}
		if failDB(c, "绑定像素任务", ctl.DB.Model(&model.AppDistribution{}).Where("id = ?", app.ID).Update("pixel_task_id", task.ID).Error) {
			return
		}
		app.PixelTaskID = &task.ID
		response.Success(c, gin.H{"app": app, "pixel_task": PixelTaskResponse{PixelTask: task, IntegrationURL: buildIntegrationBase(c)}})
		return

	case "create":
		taskName := strings.TrimSpace(req.Name)
		if taskName == "" {
			taskName = "[App] " + app.Name
		}
		task := model.PixelTask{
			Token:        generatePixelToken(),
			Name:         taskName,
			Description:  "应用分发自动埋点像素 (/d/" + app.Slug + ")",
			Status:       "active",
			Color:        "#6366f1",
			Currency:     "USD",
			PostbackURL:  strings.TrimSpace(req.PostbackURL),
			DedupEnabled: true,
		}
		err := ctl.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&task).Error; err != nil {
				return err
			}
			return tx.Model(&model.AppDistribution{}).Where("id = ?", app.ID).Update("pixel_task_id", task.ID).Error
		})
		if failDB(c, "创建并绑定像素任务", err) {
			return
		}
		app.PixelTaskID = &task.ID
		response.Success(c, gin.H{"app": app, "pixel_task": PixelTaskResponse{PixelTask: task, IntegrationURL: buildIntegrationBase(c)}})
		return

	default:
		response.BadRequest(c, "mode 仅支持 create / bind / unbind")
		return
	}
}

// CreateAppShortLink 在 App 模块原地创建指向当前应用分发页的追踪短链(自动继承像素与斗篷组)
// POST /api/admin/packages/:id/short-link
func (ctl *PackageDistController) CreateAppShortLink(c *gin.Context) {
	var app model.AppDistribution
	if err := ctl.DB.First(&app, c.Param("id")).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "应用不存在")
			return
		}
		failDB(c, "查询应用分发项目", err)
		return
	}

	var req struct {
		Title      string `json:"title"`
		CustomCode string `json:"custom_code"`
		Channel    string `json:"channel"`
		Origin     string `json:"origin"`
	}
	_ = c.ShouldBindJSON(&req)

	base := strings.TrimRight(strings.TrimSpace(req.Origin), "/")
	if base == "" || (!strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://")) {
		base = buildIntegrationBase(c)
	}
	targetURL := fmt.Sprintf("%s/d/%s", base, url.PathEscape(app.Slug))
	if ch, ok := parseOptionalChannelQuery(req.Channel); ok && ch != "" {
		targetURL += "?channel=" + url.QueryEscape(ch)
	}

	shortCode := strings.TrimSpace(req.CustomCode)
	if shortCode == "" {
		shortCode = generateShortCode()
	}
	if middleware.IsReservedShortCode(shortCode) {
		response.BadRequest(c, "短码与系统保留路径冲突，请更换其他短码")
		return
	}
	var exists int64
	if failDB(c, "检查短码唯一性", ctl.DB.Model(&model.Link{}).Where("short_code = ?", shortCode).Count(&exists).Error) {
		return
	}
	if exists > 0 {
		response.Fail(c, 400, "短码已存在")
		return
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "[App] " + app.Name
	}

	link := model.Link{
		ShortCode:       shortCode,
		OriginalUrl:     targetURL,
		Title:           title,
		Status:          "active",
		SplitMode:       "weighted",
		CloakGroupID:    app.CloakGroupID,
		PixelTaskID:     app.PixelTaskID,
		IPHighPrecision: true,
	}
	targets := []TargetInput{{TargetUrl: targetURL, Weight: 100, Label: app.Slug}}
	var rules []model.RoutingRule
	err := ctl.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&link).Error; err != nil {
			return err
		}
		rules = buildRoutingRules(link.ID, targets, "weighted")
		return tx.Create(&rules).Error
	})
	if failDB(c, "创建应用追踪短链", err) {
		return
	}
	response.Success(c, LinkResponse{Link: link, Targets: rules})
}

// Delete 删除应用分发项目(级联删除下属产物记录与本地文件)
// DELETE /api/admin/packages/:id
func (ctl *PackageDistController) Delete(c *gin.Context) {
	var app model.AppDistribution
	if err := ctl.DB.First(&app, c.Param("id")).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			response.Fail(c, 404, "应用不存在")
			return
		}
		failDB(c, "查询应用分发项目", err)
		return
	}

	var assets []model.AppPackageAsset
	if failDB(c, "查询待清理安装包", ctl.DB.Where("app_id = ?", app.ID).Find(&assets).Error) {
		return
	}

	err := ctl.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("app_id = ?", app.ID).Delete(&model.AppPackageAsset{}).Error; err != nil {
			return err
		}
		return tx.Delete(&app).Error
	})
	if failDB(c, "删除应用分发项目", err) {
		return
	}

	for _, as := range assets {
		if as.StorageType == "local" && as.StoragePath != "" {
			ctl.removeLocalFileQuiet(as.StoragePath)
		} else if as.StorageType == "s3" && as.StoragePath != "" {
			ctl.removeS3ObjectQuiet(as.StoragePath)
		}
	}
	if app.InstallerStoragePath != "" {
		ctl.removeLocalFileQuiet(app.InstallerStoragePath)
	}
	response.SuccessMsg(c, "已删除")
}

func (ctl *PackageDistController) removeS3ObjectQuiet(objectKey string) {
	cli := s3client.Default()
	if cli == nil || objectKey == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := cli.DeleteObject(ctx, objectKey); err != nil {
		log.Printf("[package] remove s3 object failed key=%s err=%v", objectKey, err)
	}
}

func normalizeRolloutWeight(w int) int {
	if w <= 0 {
		return 100
	}
	if w > 100 {
		return 100
	}
	return w
}

// ParseAPK 解析上传的 .apk 文件并返回包名、版本号、版本码(不落库,供前端自动回填表单)
// POST /api/admin/packages/parse-apk
func (ctl *PackageDistController) ParseAPK(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPackageUploadBytes+10<<20)
	fileHeader, err := c.FormFile("file")
	if err != nil {
		response.BadRequest(c, "请选择 .apk 文件")
		return
	}
	f, err := fileHeader.Open()
	if err != nil {
		response.Fail(c, 500, "读取文件失败")
		return
	}
	defer f.Close()

	// 若底层已支持 ReaderAt(multipart 落盘或 bytes.Reader)直接零拷贝解析;否则写临时文件
	if ra, ok := f.(io.ReaderAt); ok {
		meta, parseErr := apkmeta.ParseReaderAt(ra, fileHeader.Size)
		if parseErr != nil {
			response.Fail(c, 422, "APK 解析失败: "+parseErr.Error())
			return
		}
		response.Success(c, meta)
		return
	}

	tmp, err := os.CreateTemp("", "demosite-apk-*.apk")
	if err != nil {
		response.Fail(c, 500, "创建临时文件失败")
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	_, copyErr := io.Copy(tmp, io.LimitReader(f, maxPackageUploadBytes))
	_ = tmp.Close()
	if copyErr != nil {
		response.Fail(c, 500, "读取 APK 失败")
		return
	}

	meta, parseErr := apkmeta.ParseFile(tmpPath)
	if parseErr != nil {
		response.Fail(c, 422, "APK 解析失败: "+parseErr.Error())
		return
	}
	response.Success(c, meta)
}

// CreateAsset 上传本地安装包 或 添加外部直链镜像产物
// POST /api/admin/packages/:id/assets
func (ctl *PackageDistController) CreateAsset(c *gin.Context) {
	var app model.AppDistribution
	if err := ctl.DB.First(&app, c.Param("id")).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			response.Fail(c, 404, "应用不存在")
			return
		}
		failDB(c, "查询应用", err)
		return
	}

	ct := c.ContentType()
	if strings.HasPrefix(ct, "multipart/form-data") {
		ctl.createLocalAsset(c, app)
		return
	}
	ctl.createExternalAsset(c, app)
}

func validateExternalPackageURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	return strings.HasPrefix(raw, "https://") ||
		strings.HasPrefix(raw, "http://") ||
		strings.HasPrefix(raw, "itms-services://")
}

func normalizePlatform(p string) string {
	p = strings.ToLower(strings.TrimSpace(p))
	if validPlatforms[p] {
		return p
	}
	return "other"
}

func normalizeArch(a string) string {
	a = strings.ToLower(strings.TrimSpace(a))
	if validArches[a] {
		return a
	}
	return "universal"
}

func normalizeChannel(ch string) string {
	ch = strings.ToLower(strings.TrimSpace(ch))
	if validChannels[ch] {
		return ch
	}
	return "stable"
}

func parseOptionalChannelQuery(raw string) (string, bool) {
	ch := strings.ToLower(strings.TrimSpace(raw))
	if ch == "" {
		return "", true
	}
	if validChannels[ch] {
		return ch, true
	}
	return "", false
}

// deactivateSiblingAssets 将同应用/平台/架构/通道下其他启用版本置为停用(必须在事务内调用)。
func deactivateSiblingAssets(tx *gorm.DB, appID uint, platform, arch, channel string, excludeID uint) error {
	ch := normalizeChannel(channel)
	q := tx.Model(&model.AppPackageAsset{}).
		Where("app_id = ? AND platform = ? AND arch = ? AND is_active = ?", appID, platform, arch, true)
	if ch == "stable" {
		q = q.Where("channel = ? OR channel = ''", "stable")
	} else {
		q = q.Where("channel = ?", ch)
	}
	if excludeID > 0 {
		q = q.Where("id <> ?", excludeID)
	}
	return q.Update("is_active", false).Error
}

func (ctl *PackageDistController) createExternalAsset(c *gin.Context, app model.AppDistribution) {
	var req struct {
		Platform         string `json:"platform" binding:"required"`
		Arch             string `json:"arch"`
		Channel          string `json:"channel"`
		Version          string `json:"version" binding:"required"`
		VersionCode      int    `json:"version_code"`
		MinSupportedCode int    `json:"min_supported_code"`
		Changelog        string `json:"changelog"`
		ChangelogI18n    string `json:"changelog_i18n"`
		ExternalURL      string `json:"external_url" binding:"required"`
		FileName         string `json:"file_name"`
		FileSize         int64  `json:"file_size"`
		SHA256           string `json:"sha256"`
		RolloutWeight    int    `json:"rollout_weight"`
		IsActive         *bool  `json:"is_active"`
		IsForced         bool   `json:"is_forced"`
		ReplaceExisting  bool   `json:"replace_existing"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请填写平台、版本号与外部下载地址")
		return
	}
	if !validateExternalPackageURL(req.ExternalURL) {
		response.BadRequest(c, "外部地址必须以 https://、http:// 或 itms-services:// 开头")
		return
	}

	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	fileName := strings.TrimSpace(req.FileName)
	if fileName == "" {
		if u, err := url.Parse(req.ExternalURL); err == nil {
			base := filepath.Base(u.Path)
			if base != "" && base != "/" && base != "." {
				fileName = base
			}
		}
	}

	minSupported := req.MinSupportedCode
	if minSupported < 0 {
		minSupported = 0
	}
	rollout := normalizeRolloutWeight(req.RolloutWeight)
	if req.ReplaceExisting && active {
		rollout = 100
	}

	asset := model.AppPackageAsset{
		AppID:            app.ID,
		Platform:         normalizePlatform(req.Platform),
		Arch:             normalizeArch(req.Arch),
		Version:          strings.TrimSpace(req.Version),
		VersionCode:      req.VersionCode,
		Changelog:        strings.TrimSpace(req.Changelog),
		ChangelogI18n:    sanitizeI18nMapJSON(req.ChangelogI18n),
		StorageType:      "external",
		FileName:         fileName,
		ExternalURL:      strings.TrimSpace(req.ExternalURL),
		FileSize:         req.FileSize,
		SHA256:           strings.ToLower(strings.TrimSpace(req.SHA256)),
		RolloutWeight:    rollout,
		IsActive:         active,
		IsForced:         req.IsForced,
		Channel:          normalizeChannel(req.Channel),
		MinSupportedCode: minSupported,
	}

	var saveErr error
	if req.ReplaceExisting && active {
		saveErr = ctl.DB.Transaction(func(tx *gorm.DB) error {
			if err := deactivateSiblingAssets(tx, asset.AppID, asset.Platform, asset.Arch, asset.Channel, 0); err != nil {
				return err
			}
			return tx.Create(&asset).Error
		})
	} else {
		saveErr = ctl.DB.Create(&asset).Error
	}
	if failDB(c, "创建外部镜像安装包", saveErr) {
		return
	}
	response.Success(c, asset)
}

func (ctl *PackageDistController) createLocalAsset(c *gin.Context, app model.AppDistribution) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPackageUploadBytes+10<<20)

	fileHeader, err := c.FormFile("file")
	if err != nil {
		response.BadRequest(c, "请上传安装包文件")
		return
	}
	if fileHeader.Size > maxPackageUploadBytes {
		response.BadRequest(c, fmt.Sprintf("单个安装包不能超过 %d MB", maxPackageUploadBytes>>20))
		return
	}

	storageTarget := strings.ToLower(strings.TrimSpace(c.PostForm("storage_type")))
	if storageTarget == "" {
		if s3client.Default() != nil {
			storageTarget = "s3"
		} else {
			storageTarget = "local"
		}
	}
	if storageTarget != "local" && storageTarget != "s3" {
		response.BadRequest(c, "无效的存储类型")
		return
	}
	if storageTarget == "s3" && s3client.Default() == nil {
		response.BadRequest(c, "对象存储 S3/R2/OSS 尚未配置或未启用,请先在「系统设置 → 对象存储」完成配置")
		return
	}

	origName := filepath.Base(strings.TrimSpace(fileHeader.Filename))
	ext := strings.ToLower(filepath.Ext(origName))
	mimeType, allowed := allowedPackageExts[ext]
	if !allowed {
		response.BadRequest(c, "不支持的文件扩展名: "+ext+" (支持 .apk/.ipa/.exe/.msi/.dmg/.pkg/.zip/.gz/.deb/.rpm/.appimage)")
		return
	}

	platform := strings.ToLower(strings.TrimSpace(c.PostForm("platform")))
	if !validPlatforms[platform] {
		platform = inferPlatformFromExt(ext)
	}
	arch := normalizeArch(c.PostForm("arch"))
	channel := normalizeChannel(c.PostForm("channel"))
	version := strings.TrimSpace(c.PostForm("version"))
	versionCode, _ := strconv.Atoi(strings.TrimSpace(c.PostForm("version_code")))
	minSupportedCode, _ := strconv.Atoi(strings.TrimSpace(c.PostForm("min_supported_code")))
	if minSupportedCode < 0 {
		minSupportedCode = 0
	}
	rolloutWeight, _ := strconv.Atoi(strings.TrimSpace(c.PostForm("rollout_weight")))
	rolloutWeight = normalizeRolloutWeight(rolloutWeight)
	changelog := strings.TrimSpace(c.PostForm("changelog"))
	changelogI18n := sanitizeI18nMapJSON(c.PostForm("changelog_i18n"))
	isForced := c.PostForm("is_forced") == "true" || c.PostForm("is_forced") == "1"
	isActive := c.PostForm("is_active") != "false" && c.PostForm("is_active") != "0"
	replaceExisting := c.PostForm("replace_existing") == "true" || c.PostForm("replace_existing") == "1"
	if replaceExisting && isActive {
		rolloutWeight = 100
	}

	subDir := strconv.FormatUint(uint64(app.ID), 10)
	randBytes := make([]byte, 8)
	_, _ = rand.Read(randBytes)
	storedName := fmt.Sprintf("%d_%s%s", time.Now().Unix(), hex.EncodeToString(randBytes), ext)
	relPath := filepath.ToSlash(filepath.Join(subDir, storedName))

	var finalPath, tmpPath string
	if storageTarget == "local" {
		root, err := ctl.storageRoot()
		if err != nil {
			response.Fail(c, 500, "初始化存储目录失败: "+err.Error())
			return
		}
		if err := os.MkdirAll(filepath.Join(root, subDir), 0755); err != nil {
			response.Fail(c, 500, "创建应用存储目录失败: "+err.Error())
			return
		}
		finalPath, err = ctl.resolveSafeStoragePath(relPath)
		if err != nil {
			response.Fail(c, 500, "非法存储路径")
			return
		}
		tmpPath = finalPath + ".tmp"
	} else {
		tmpFile, err := os.CreateTemp("", "demosite-s3up-*"+ext)
		if err != nil {
			response.Fail(c, 500, "创建临时上传文件失败")
			return
		}
		tmpPath = tmpFile.Name()
		_ = tmpFile.Close()
	}

	src, err := fileHeader.Open()
	if err != nil {
		_ = os.Remove(tmpPath)
		response.Fail(c, 500, "读取上传文件失败")
		return
	}
	defer src.Close()

	dst, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		response.Fail(c, 500, "创建临时文件失败")
		return
	}

	hasher := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(dst, hasher), io.LimitReader(src, maxPackageUploadBytes+1))
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil || written > maxPackageUploadBytes {
		_ = os.Remove(tmpPath)
		if written > maxPackageUploadBytes {
			response.BadRequest(c, fmt.Sprintf("单个安装包不能超过 %d MB", maxPackageUploadBytes>>20))
			return
		}
		response.Fail(c, 500, "保存安装包文件失败")
		return
	}
	shaHex := hex.EncodeToString(hasher.Sum(nil))

	// 若上传的是 .apk,自动解析 AndroidManifest.xml 补齐版本号/版本码及应用包名
	if ext == ".apk" {
		if meta, parseErr := apkmeta.ParseFile(tmpPath); parseErr == nil && meta != nil {
			if version == "" && meta.VersionName != "" {
				version = meta.VersionName
			}
			if versionCode <= 0 && meta.VersionCode > 0 {
				versionCode = meta.VersionCode
			}
			if app.BundleID == "" && meta.PackageName != "" {
				_ = ctl.DB.Model(&model.AppDistribution{}).Where("id = ?", app.ID).
					Update("bundle_id", meta.PackageName).Error
			}
		}
	}

	if version == "" {
		_ = os.Remove(tmpPath)
		response.BadRequest(c, "请填写版本号")
		return
	}

	storagePathToSave := relPath
	if storageTarget == "s3" {
		cli := s3client.Default()
		objKey := cli.BuildObjectKey(relPath)
		f, openErr := os.Open(tmpPath)
		if openErr != nil {
			_ = os.Remove(tmpPath)
			response.Fail(c, 500, "读取临时上传文件失败")
			return
		}
		putErr := cli.PutObject(c.Request.Context(), objKey, f, written, mimeType, shaHex)
		_ = f.Close()
		_ = os.Remove(tmpPath)
		if putErr != nil {
			response.Fail(c, 500, "上传到对象存储失败: "+putErr.Error())
			return
		}
		storagePathToSave = objKey
	} else {
		if err := os.Rename(tmpPath, finalPath); err != nil {
			_ = os.Remove(tmpPath)
			response.Fail(c, 500, "落盘重命名失败")
			return
		}
	}

	asset := model.AppPackageAsset{
		AppID:            app.ID,
		Platform:         platform,
		Arch:             arch,
		Version:          version,
		VersionCode:      versionCode,
		Changelog:        changelog,
		ChangelogI18n:    changelogI18n,
		StorageType:      storageTarget,
		FileName:         origName,
		StoragePath:      storagePathToSave,
		FileSize:         written,
		SHA256:           shaHex,
		MimeType:         mimeType,
		RolloutWeight:    rolloutWeight,
		IsActive:         isActive,
		IsForced:         isForced,
		Channel:          channel,
		MinSupportedCode: minSupportedCode,
	}
	var saveErr error
	if replaceExisting && isActive {
		saveErr = ctl.DB.Transaction(func(tx *gorm.DB) error {
			if err := deactivateSiblingAssets(tx, asset.AppID, asset.Platform, asset.Arch, asset.Channel, 0); err != nil {
				return err
			}
			return tx.Create(&asset).Error
		})
	} else {
		saveErr = ctl.DB.Create(&asset).Error
	}
	if saveErr != nil {
		if storageTarget == "s3" {
			ctl.removeS3ObjectQuiet(storagePathToSave)
		} else {
			ctl.removeLocalFileQuiet(relPath)
		}
		failDB(c, "保存安装包记录", saveErr)
		return
	}
	response.Success(c, asset)
}

func inferPlatformFromExt(ext string) string {
	switch ext {
	case ".apk":
		return "android"
	case ".ipa":
		return "ios"
	case ".exe", ".msi":
		return "windows"
	case ".dmg", ".pkg":
		return "macos"
	case ".deb", ".rpm", ".appimage":
		return "linux"
	default:
		return "other"
	}
}

// UpdateAsset 更新安装包产物元信息(启用状态、版本、更新日志、外链等)
// PUT /api/admin/packages/assets/:assetId
func (ctl *PackageDistController) UpdateAsset(c *gin.Context) {
	var asset model.AppPackageAsset
	if err := ctl.DB.First(&asset, c.Param("assetId")).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			response.Fail(c, 404, "安装包不存在")
			return
		}
		failDB(c, "查询安装包", err)
		return
	}

	var req struct {
		Platform         *string `json:"platform"`
		Arch             *string `json:"arch"`
		Channel          *string `json:"channel"`
		Version          *string `json:"version"`
		VersionCode      *int    `json:"version_code"`
		MinSupportedCode *int    `json:"min_supported_code"`
		Changelog        *string `json:"changelog"`
		ChangelogI18n    *string `json:"changelog_i18n"`
		ExternalURL      *string `json:"external_url"`
		RolloutWeight    *int    `json:"rollout_weight"`
		IsActive         *bool   `json:"is_active"`
		IsForced         *bool   `json:"is_forced"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}

	if req.Platform != nil {
		asset.Platform = normalizePlatform(*req.Platform)
	}
	if req.Arch != nil {
		asset.Arch = normalizeArch(*req.Arch)
	}
	if req.Channel != nil {
		asset.Channel = normalizeChannel(*req.Channel)
	}
	if req.Version != nil && strings.TrimSpace(*req.Version) != "" {
		asset.Version = strings.TrimSpace(*req.Version)
	}
	if req.VersionCode != nil {
		asset.VersionCode = *req.VersionCode
	}
	if req.MinSupportedCode != nil {
		v := *req.MinSupportedCode
		if v < 0 {
			v = 0
		}
		asset.MinSupportedCode = v
	}
	if req.Changelog != nil {
		asset.Changelog = strings.TrimSpace(*req.Changelog)
	}
	if req.ChangelogI18n != nil {
		asset.ChangelogI18n = sanitizeI18nMapJSON(*req.ChangelogI18n)
	}
	if req.ExternalURL != nil && asset.StorageType == "external" {
		if !validateExternalPackageURL(*req.ExternalURL) {
			response.BadRequest(c, "外部地址必须以 https://、http:// 或 itms-services:// 开头")
			return
		}
		asset.ExternalURL = strings.TrimSpace(*req.ExternalURL)
	}
	if req.RolloutWeight != nil {
		asset.RolloutWeight = normalizeRolloutWeight(*req.RolloutWeight)
	}
	if req.IsActive != nil {
		asset.IsActive = *req.IsActive
	}
	if req.IsForced != nil {
		asset.IsForced = *req.IsForced
	}

	if failDB(c, "更新安装包", ctl.DB.Save(&asset).Error) {
		return
	}
	response.Success(c, asset)
}

// PromoteAsset 将指定安装包一键设为同平台/架构/通道的唯一主推版本(支持灰度全量放量与版本一键回滚)
// POST /api/admin/packages/assets/:assetId/promote
func (ctl *PackageDistController) PromoteAsset(c *gin.Context) {
	var asset model.AppPackageAsset
	if err := ctl.DB.First(&asset, c.Param("assetId")).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "安装包不存在")
			return
		}
		failDB(c, "查询安装包", err)
		return
	}

	ch := normalizeChannel(asset.Channel)
	err := ctl.DB.Transaction(func(tx *gorm.DB) error {
		if err := deactivateSiblingAssets(tx, asset.AppID, asset.Platform, asset.Arch, ch, asset.ID); err != nil {
			return err
		}
		asset.Channel = ch
		asset.IsActive = true
		asset.RolloutWeight = 100
		return tx.Model(&model.AppPackageAsset{}).Where("id = ?", asset.ID).Updates(map[string]any{
			"channel":        ch,
			"is_active":      true,
			"rollout_weight": 100,
		}).Error
	})
	if failDB(c, "切换主推/回滚版本", err) {
		return
	}
	response.Success(c, asset)
}

// DeleteAsset 删除单个安装包产物及其本地磁盘/S3 文件
// DELETE /api/admin/packages/assets/:assetId
func (ctl *PackageDistController) DeleteAsset(c *gin.Context) {
	var asset model.AppPackageAsset
	if err := ctl.DB.First(&asset, c.Param("assetId")).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			response.Fail(c, 404, "安装包不存在")
			return
		}
		failDB(c, "查询安装包", err)
		return
	}

	if failDB(c, "删除安装包记录", ctl.DB.Delete(&asset).Error) {
		return
	}
	if asset.StorageType == "local" && asset.StoragePath != "" {
		ctl.removeLocalFileQuiet(asset.StoragePath)
	} else if asset.StorageType == "s3" && asset.StoragePath != "" {
		ctl.removeS3ObjectQuiet(asset.StoragePath)
	}
	response.SuccessMsg(c, "已删除")
}

// === 安装包磁盘清理联动(供系统设置 → 数据清理调用)===

type packageDiskScan struct {
	TotalLocalFiles int64
	TotalLocalBytes int64
	OrphanFiles     []string
	OrphanBytes     int64
}

func (ctl *PackageDistController) scanPackageDisk(referenced map[string]struct{}) (*packageDiskScan, error) {
	root, err := ctl.storageRoot()
	if err != nil {
		return nil, err
	}
	res := &packageDiskScan{}
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		// 跳过签名密钥目录
		if strings.HasPrefix(relSlash, "_keys/") {
			return nil
		}
		// 跳过在途上传临时文件(仅将超过保护期的陈旧崩溃残留 .tmp 视作孤儿)
		if strings.HasSuffix(relSlash, ".tmp") && time.Since(info.ModTime()) < ctl.staleTmpThreshold() {
			return nil
		}
		res.TotalLocalFiles++
		res.TotalLocalBytes += info.Size()
		if _, ok := referenced[relSlash]; !ok {
			res.OrphanFiles = append(res.OrphanFiles, relSlash)
			res.OrphanBytes += info.Size()
		}
		return nil
	})
	return res, err
}

// GetPackageCleanupStats 扫描本地安装包存储目录的孤儿文件与已停用历史安装包占用
// GET /api/admin/system/cleanup/packages/stats
func (ctl *PackageDistController) GetPackageCleanupStats(c *gin.Context) {
	var localAssets []model.AppPackageAsset
	if failDB(c, "查询本地安装包记录", ctl.DB.Where("storage_type = ?", "local").Find(&localAssets).Error) {
		return
	}
	ref := make(map[string]struct{}, len(localAssets))
	var inactiveCount, inactiveBytes int64
	for _, a := range localAssets {
		if a.StoragePath != "" {
			ref[a.StoragePath] = struct{}{}
		}
		if !a.IsActive {
			inactiveCount++
			inactiveBytes += a.FileSize
		}
	}
	var installerApps []model.AppDistribution
	if failDB(c, "查询在用安装器路径", ctl.DB.Select("installer_storage_path").
		Where("installer_storage_path <> ''").
		Find(&installerApps).Error) {
		return
	}
	for _, ia := range installerApps {
		if ia.InstallerStoragePath != "" {
			ref[ia.InstallerStoragePath] = struct{}{}
		}
	}

	scan, err := ctl.scanPackageDisk(ref)
	if err != nil {
		response.Fail(c, 500, "扫描安装包目录失败: "+err.Error())
		return
	}
	response.Success(c, gin.H{
		"total_local_files": scan.TotalLocalFiles,
		"total_local_bytes": scan.TotalLocalBytes,
		"orphan_files":      len(scan.OrphanFiles),
		"orphan_bytes":      scan.OrphanBytes,
		"inactive_assets":   inactiveCount,
		"inactive_bytes":    inactiveBytes,
	})
}

// CleanPackageStorage 清理孤儿磁盘安装包文件与/或已停用的历史本地包
// POST /api/admin/system/cleanup/packages  {"mode": "orphans" | "inactive" | "all_unused"}
func (ctl *PackageDistController) CleanPackageStorage(c *gin.Context) {
	var req struct {
		Mode string `json:"mode"`
	}
	_ = c.ShouldBindJSON(&req)
	if req.Mode == "" {
		req.Mode = "orphans"
	}
	if req.Mode != "orphans" && req.Mode != "inactive" && req.Mode != "all_unused" {
		response.BadRequest(c, "mode 仅支持 orphans / inactive / all_unused")
		return
	}

	var deletedOrphans, deletedInactive, failedFiles int
	var freedBytes int64

	removeWithSize := func(rel string) (int64, bool, error) {
		if rel == "" {
			return 0, false, nil
		}
		full, pErr := ctl.resolveSafeStoragePath(rel)
		if pErr != nil {
			return 0, false, pErr
		}
		st, sErr := os.Stat(full)
		if sErr != nil {
			if os.IsNotExist(sErr) {
				return 0, false, nil
			}
			return 0, false, sErr
		}
		if rErr := os.Remove(full); rErr != nil {
			if os.IsNotExist(rErr) {
				return 0, false, nil
			}
			return 0, false, rErr
		}
		return st.Size(), true, nil
	}

	if req.Mode == "inactive" || req.Mode == "all_unused" {
		var inactive []model.AppPackageAsset
		if failDB(c, "查询已停用本地安装包", ctl.DB.Where("storage_type = ? AND is_active = ?", "local", false).Find(&inactive).Error) {
			return
		}
		for _, a := range inactive {
			if err := ctl.DB.Delete(&a).Error; err != nil {
				failDB(c, "删除已停用安装包记录", err)
				return
			}
			deletedInactive++
			sz, removed, rErr := removeWithSize(a.StoragePath)
			if rErr != nil {
				failedFiles++
				log.Printf("[package] clean inactive file failed path=%s err=%v", a.StoragePath, rErr)
			} else if removed {
				freedBytes += sz
			}
		}
	}

	if req.Mode == "orphans" || req.Mode == "all_unused" {
		var localAssets []model.AppPackageAsset
		if failDB(c, "查询在用本地安装包", ctl.DB.Where("storage_type = ?", "local").Find(&localAssets).Error) {
			return
		}
		ref := make(map[string]struct{}, len(localAssets))
		for _, a := range localAssets {
			if a.StoragePath != "" {
				ref[a.StoragePath] = struct{}{}
			}
		}
		var installerApps []model.AppDistribution
		if failDB(c, "查询在用安装器路径", ctl.DB.Select("installer_storage_path").
			Where("installer_storage_path <> ''").
			Find(&installerApps).Error) {
			return
		}
		for _, ia := range installerApps {
			if ia.InstallerStoragePath != "" {
				ref[ia.InstallerStoragePath] = struct{}{}
			}
		}
		scan, err := ctl.scanPackageDisk(ref)
		if err != nil {
			response.Fail(c, 500, "扫描孤儿安装包失败: "+err.Error())
			return
		}
		for _, rel := range scan.OrphanFiles {
			sz, removed, rErr := removeWithSize(rel)
			if rErr != nil {
				failedFiles++
				log.Printf("[package] clean orphan file failed path=%s err=%v", rel, rErr)
			} else if removed {
				deletedOrphans++
				freedBytes += sz
			}
		}
	}

	response.Success(c, gin.H{
		"deleted_orphans":  deletedOrphans,
		"deleted_inactive": deletedInactive,
		"failed_files":     failedFiles,
		"freed_bytes":      freedBytes,
	})
}

// === 公开分发端点 ===

func verifyAccessCode(expected, provided string) bool {
	if expected == "" {
		return true
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(strings.TrimSpace(provided))) == 1
}

func detectVisitorPlatform(ua string) string {
	low := strings.ToLower(ua)
	switch {
	case strings.Contains(low, "android"):
		return "android"
	case strings.Contains(low, "iphone") || strings.Contains(low, "ipad") || strings.Contains(low, "ipod"):
		return "ios"
	case strings.Contains(low, "windows") || strings.Contains(low, "win64") || strings.Contains(low, "wow64"):
		return "windows"
	case strings.Contains(low, "macintosh") || strings.Contains(low, "mac os x"):
		return "macos"
	case strings.Contains(low, "linux"):
		return "linux"
	default:
		return "other"
	}
}

func isInAppBrowser(ua string) bool {
	low := strings.ToLower(ua)
	for _, sig := range []string{"micromessenger", "qq/", "mqqbrowser", "weibo", "aweme", "douyin", "alipayclient"} {
		if strings.Contains(low, sig) {
			return true
		}
	}
	return false
}

// compareSemver 对比语义化版本号(支持 v 前缀、多段数字及预发布标签如 2.5.0-beta.1 < 2.5.0)。
// 返回 1 表示 a > b, -1 表示 a < b, 0 表示相等。
func compareSemver(a, b string) int {
	parse := func(raw string) ([]int, string) {
		s := strings.TrimSpace(raw)
		s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
		if plus := strings.IndexByte(s, '+'); plus >= 0 {
			s = s[:plus]
		}
		pre := ""
		if dash := strings.IndexByte(s, '-'); dash >= 0 {
			pre = s[dash+1:]
			s = s[:dash]
		}
		parts := strings.Split(s, ".")
		nums := make([]int, 0, len(parts))
		for _, p := range parts {
			n, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil {
				n = 0
			}
			nums = append(nums, n)
		}
		return nums, pre
	}

	na, pa := parse(a)
	nb, pb := parse(b)
	maxLen := len(na)
	if len(nb) > maxLen {
		maxLen = len(nb)
	}
	for i := 0; i < maxLen; i++ {
		va, vb := 0, 0
		if i < len(na) {
			va = na[i]
		}
		if i < len(nb) {
			vb = nb[i]
		}
		if va > vb {
			return 1
		}
		if va < vb {
			return -1
		}
	}
	if pa == pb {
		return 0
	}
	// 无预发布标签的正式版 > 带预发布标签的版本
	if pa == "" {
		return 1
	}
	if pb == "" {
		return -1
	}
	// 逐段比较预发布标识(纯数字按数值,否则按字典序)
	spa, spb := strings.Split(pa, "."), strings.Split(pb, ".")
	preLen := len(spa)
	if len(spb) > preLen {
		preLen = len(spb)
	}
	for i := 0; i < preLen; i++ {
		if i >= len(spa) {
			return -1
		}
		if i >= len(spb) {
			return 1
		}
		ia, ea := strconv.Atoi(spa[i])
		ib, eb := strconv.Atoi(spb[i])
		if ea == nil && eb == nil {
			if ia > ib {
				return 1
			}
			if ia < ib {
				return -1
			}
		} else if spa[i] != spb[i] {
			if spa[i] > spb[i] {
				return 1
			}
			return -1
		}
	}
	return 0
}

// filterByChannel 按发布通道筛选安装包:
//   - 显式指定 channel 时严格匹配(Fail-Closed,无匹配返回空切片)
//   - 未指定 channel 时优先返回 stable 通道(若存在),否则保留全部活跃包
func filterByChannel(assets []model.AppPackageAsset, explicitChannel string) []model.AppPackageAsset {
	if len(assets) == 0 {
		return nil
	}
	if explicitChannel != "" {
		out := make([]model.AppPackageAsset, 0, len(assets))
		for _, a := range assets {
			if normalizeChannel(a.Channel) == explicitChannel {
				out = append(out, a)
			}
		}
		return out
	}
	stable := make([]model.AppPackageAsset, 0, len(assets))
	for _, a := range assets {
		if normalizeChannel(a.Channel) == "stable" {
			stable = append(stable, a)
		}
	}
	if len(stable) > 0 {
		return stable
	}
	return assets
}

// evaluateUpdateState 统一评估客户端是否存在可用更新及是否必须强制更新:
//  1. hasUpdate: 优先对比 version_code,其次按 semver 比较 version(杜绝旧版反向误报)
//  2. isForced: 仅在 hasUpdate=true 时可能为 true;若目标版强更、或低于最低支持版本码、
//     或从 curCode 到 target.VersionCode 之间跨过了任意强制更新版本,均提升为强制更新。
func evaluateUpdateState(allChannelAssets []model.AppPackageAsset, target *model.AppPackageAsset, curCode int, curVer string) (hasUpdate bool, isForced bool, effectiveMinCode int) {
	if target == nil {
		return false, false, 0
	}
	effectiveMinCode = target.MinSupportedCode
	for _, a := range allChannelAssets {
		if a.MinSupportedCode > effectiveMinCode && (target.VersionCode == 0 || a.VersionCode <= target.VersionCode) {
			effectiveMinCode = a.MinSupportedCode
		}
	}

	hasUpdate = true
	if curCode > 0 && target.VersionCode > 0 {
		hasUpdate = target.VersionCode > curCode
	} else if curVer != "" {
		hasUpdate = compareSemver(target.Version, curVer) > 0
	}
	if !hasUpdate {
		return false, false, effectiveMinCode
	}

	if target.IsForced {
		return true, true, effectiveMinCode
	}
	if curCode > 0 && effectiveMinCode > 0 && curCode < effectiveMinCode {
		return true, true, effectiveMinCode
	}
	if curCode > 0 {
		for _, a := range allChannelAssets {
			if a.IsForced && a.VersionCode > curCode && (target.VersionCode == 0 || a.VersionCode <= target.VersionCode) {
				return true, true, effectiveMinCode
			}
		}
	}
	return true, false, effectiveMinCode
}

// pickBestAsset 兼容无访客上下文的简单选择
func pickBestAsset(assets []model.AppPackageAsset, preferredPlatform string) *model.AppPackageAsset {
	return pickAssetForVisitor(assets, preferredPlatform, "", "", "")
}

// pickAssetForVisitor 按平台与架构过滤,同平台多版本时基于 FNV-1a(slug|platform|visitorIP)
// 做同 IP 粘性灰度权重放量(零 Redis 依赖,同一 IP 始终命中同一灰度版本)。
func pickAssetForVisitor(assets []model.AppPackageAsset, preferredPlatform, preferredArch, appSlug, visitorIP string) *model.AppPackageAsset {
	if len(assets) == 0 {
		return nil
	}

	candidates := make([]*model.AppPackageAsset, 0, len(assets))
	if preferredPlatform != "" {
		for i := range assets {
			if assets[i].Platform == preferredPlatform {
				candidates = append(candidates, &assets[i])
			}
		}
	}
	if len(candidates) == 0 {
		for i := range assets {
			candidates = append(candidates, &assets[i])
		}
	}

	if preferredArch != "" && preferredArch != "universal" {
		archMatched := make([]*model.AppPackageAsset, 0, len(candidates))
		for _, a := range candidates {
			if a.Arch == preferredArch || a.Arch == "universal" {
				archMatched = append(archMatched, a)
			}
		}
		if len(archMatched) > 0 {
			candidates = archMatched
		}
	}

	if len(candidates) == 1 || visitorIP == "" {
		return candidates[0]
	}

	totalWeight := 0
	for _, a := range candidates {
		w := a.RolloutWeight
		if w <= 0 {
			w = 100
		}
		totalWeight += w
	}
	if totalWeight <= 0 {
		return candidates[0]
	}

	h := fnv.New32a()
	_, _ = h.Write([]byte(appSlug + "|" + preferredPlatform + "|" + visitorIP))
	slot := int(h.Sum32() % uint32(totalWeight))
	acc := 0
	for _, a := range candidates {
		w := a.RolloutWeight
		if w <= 0 {
			w = 100
		}
		acc += w
		if slot < acc {
			return a
		}
	}
	return candidates[0]
}

// enforcePackageGuards 在公开分发入口执行 IP 黑名单门禁与斗篷规则评估(复用 RedirectController 唯一实现)。
// 返回 true 表示已拦截/重定向,调用方应立即 return。
func (ctl *PackageDistController) enforcePackageGuards(c *gin.Context, app *model.AppDistribution) bool {
	ip := clientip.Get(c)
	if cnblock.IsMainlandChinaRequest(ip, clientip.TrustedCFCountry(c)) {
		c.String(http.StatusForbidden, "Service unavailable in your region")
		return true
	}
	if bl := blocklist.Default(); bl != nil {
		if hit := bl.Check(ip); hit.Blocked {
			bl.RecordHit(hit.Entry.ID)
			c.String(http.StatusForbidden, "Access Denied")
			return true
		}
	}

	// 评估绑定斗篷组及全局斗篷组
	rc := &RedirectController{DB: ctl.DB}
	syntheticLink := model.Link{
		ShortCode:       app.Slug,
		CloakGroupID:    app.CloakGroupID,
		IPHighPrecision: true,
	}
	visitor, _ := rc.collectVisitorInfo(c, &syntheticLink)
	action, targetURL, _ := rc.evaluateCloakRules(visitor, &syntheticLink)
	switch action {
	case "block":
		c.String(http.StatusForbidden, "Access Denied")
		return true
	case "show_safe", "redirect":
		// Fail-Closed: 命中斗篷但未配置跳转地址时必须拦截 403,绝不允许放行真实安装包
		if strings.TrimSpace(targetURL) != "" {
			c.Redirect(http.StatusFound, targetURL)
			return true
		}
		c.String(http.StatusForbidden, "Access Denied")
		return true
	}
	return false
}

func (ctl *PackageDistController) loadPublicApp(slug string) (*model.AppDistribution, int, string) {
	var app model.AppDistribution
	if err := ctl.DB.Where("slug = ?", slug).First(&app).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, http.StatusNotFound, "应用分发页不存在"
		}
		return nil, http.StatusInternalServerError, "服务暂时不可用"
	}
	if app.Status != "active" {
		return nil, http.StatusForbidden, "该应用分发已暂停"
	}
	if app.ExpiresAt != nil && time.Now().After(*app.ExpiresAt) {
		return nil, http.StatusGone, "该应用分发链接已过期"
	}
	return &app, http.StatusOK, ""
}

// PublicLanding 公开下载落地页(若为 direct 模式且无需提取码则直接触发智能下载)
// GET /d/:slug
func (ctl *PackageDistController) PublicLanding(c *gin.Context) {
	lang := resolveLandingLang(c.Query("lang"), c.GetHeader("Accept-Language"))
	str := getLandingStrings(lang)
	slug := strings.TrimSpace(c.Param("slug"))
	app, status, _ := ctl.loadPublicApp(slug)
	if app == nil {
		c.Data(status, "text/html; charset=utf-8", []byte(renderStatusHTML(status, localizedPublicAppError(status, lang), lang)))
		return
	}
	if ctl.enforcePackageGuards(c, app) {
		return
	}

	code := strings.TrimSpace(c.Query("code"))
	unlocked := verifyAccessCode(app.AccessCode, code)
	isPreview := c.Query("preview") == "1"
	explicitChannel, okCh := parseOptionalChannelQuery(c.Query("channel"))
	if !okCh {
		c.Data(http.StatusBadRequest, "text/html; charset=utf-8", []byte(renderStatusHTML(http.StatusBadRequest, str.ErrInvalidChannel, lang)))
		return
	}

	// 直下模式:仅在非后台预览、无需提取码(或已携带正确提取码)且非内置浏览器时直接下发
	if !isPreview && app.DownloadMode == "direct" && unlocked && !isInAppBrowser(c.Request.UserAgent()) {
		ctl.serveAssetDownload(c, *app, 0, code)
		return
	}

	// 记录落地页访问(后台预览模式不污染真实访问计数)
	if !isPreview {
		_ = ctl.DB.Model(&model.AppDistribution{}).Where("id = ?", app.ID).
			UpdateColumn("total_views", gorm.Expr("total_views + 1")).Error
	}

	var assets []model.AppPackageAsset
	if unlocked {
		if err := ctl.DB.Where("app_id = ? AND is_active = ?", app.ID, true).
			Order("version_code DESC, id DESC").Find(&assets).Error; err != nil {
			logDB("查询应用公开安装包列表", err)
			c.Data(http.StatusInternalServerError, "text/html; charset=utf-8", []byte(renderStatusHTML(http.StatusInternalServerError, str.ErrUnavailable, lang)))
			return
		}
		if explicitChannel != "" {
			assets = filterByChannel(assets, explicitChannel)
		}
	}

	scheme := "http"
	if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	origin := scheme + "://" + c.Request.Host
	visitorPlatform := detectVisitorPlatform(c.Request.UserAgent())
	primaryPool := filterByChannel(assets, explicitChannel)
	if len(primaryPool) == 0 {
		primaryPool = assets
	}
	primary := pickAssetForVisitor(primaryPool, visitorPlatform, "", app.Slug, clientip.Get(c))

	landingTID := ""
	if !isPreview {
		rb := make([]byte, 8)
		_, _ = rand.Read(rb)
		landingTID = "lv_" + hex.EncodeToString(rb)
		ctl.recordDirectPackageEvent(c, *app, primary, "direct", "LandingView", lang, "", 0, landingTID)
	}

	pixelToken := ""
	if app.PixelTaskID != nil && *app.PixelTaskID > 0 {
		var pt model.PixelTask
		if err := ctl.DB.Select("token, status").First(&pt, *app.PixelTaskID).Error; err == nil && pt.Status == "active" {
			pixelToken = pt.Token
		}
	}

	tpl := normalizeUITemplate(app.LandingTemplate)
	if qTpl := strings.TrimSpace(c.Query("tpl")); qTpl != "" {
		tpl = normalizeUITemplate(qTpl)
	}
	htmlDoc := renderPackageLandingHTML(*app, assets, primary, isInAppBrowser(c.Request.UserAgent()), unlocked, code != "" && !unlocked, code, origin, pixelToken, lang, explicitChannel, isPreview, tpl)
	if !isPreview && landingTID != "" {
		htmlDoc = injectLandingDeviceEnrichScript(htmlDoc, app.Slug, landingTID)
	}
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(htmlDoc))
}

// PublicDownload 智能匹配平台下载或指定 assetId 下载
// GET /d/:slug/download
// GET /d/:slug/download/:assetId
func (ctl *PackageDistController) PublicDownload(c *gin.Context) {
	slug := strings.TrimSpace(c.Param("slug"))
	app, status, msg := ctl.loadPublicApp(slug)
	if app == nil {
		c.String(status, msg)
		return
	}
	if ctl.enforcePackageGuards(c, app) {
		return
	}

	code := strings.TrimSpace(c.Query("code"))
	if !verifyAccessCode(app.AccessCode, code) {
		c.String(http.StatusForbidden, "提取码错误或缺失")
		return
	}

	var assetID uint
	if rawID := c.Param("assetId"); rawID != "" {
		parsed, err := strconv.ParseUint(rawID, 10, 64)
		if err != nil || parsed == 0 {
			c.String(http.StatusBadRequest, "无效的安装包 ID")
			return
		}
		assetID = uint(parsed)
	}

	ctl.serveAssetDownload(c, *app, assetID, code)
}

func setPublicUpdateCORS(c *gin.Context) {
	c.Header("Access-Control-Allow-Origin", "*")
	c.Header("Access-Control-Allow-Methods", "GET, OPTIONS")
	c.Header("Access-Control-Allow-Headers", "Content-Type, Accept")
}

// PublicCORSOptions 公开版本检测接口的 CORS 预检响应(供 WebView / Electron / Tauri / H5 客户端跨域调用)
func (ctl *PackageDistController) PublicCORSOptions(c *gin.Context) {
	setPublicUpdateCORS(c)
	c.AbortWithStatus(http.StatusNoContent)
}

func packageServerOrigin(c *gin.Context) string {
	scheme := "http"
	if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	return scheme + "://" + c.Request.Host
}

// PublicLatestJSON 客户端自动更新检测接口(支持 ?platform=...&arch=...&channel=stable|beta|canary&current_code=...&current_version=...&code=...)
// GET /d/:slug/latest.json
func (ctl *PackageDistController) PublicLatestJSON(c *gin.Context) {
	setPublicUpdateCORS(c)
	slug := strings.TrimSpace(c.Param("slug"))
	app, status, msg := ctl.loadPublicApp(slug)
	if app == nil {
		c.JSON(status, gin.H{"code": status, "message": msg})
		return
	}
	if ctl.enforcePackageGuards(c, app) {
		return
	}
	code := strings.TrimSpace(c.Query("code"))
	if !verifyAccessCode(app.AccessCode, code) {
		c.JSON(http.StatusForbidden, gin.H{"code": http.StatusForbidden, "message": "提取码错误或缺失"})
		return
	}
	explicitChannel, okCh := parseOptionalChannelQuery(c.Query("channel"))
	if !okCh {
		c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "message": "无效的发布通道(仅支持 stable / beta / canary)"})
		return
	}

	// 读取该应用全部版本(含历史已停用版本),以便跨版本强更检测不漏掉中间安全强更版
	var allAssets []model.AppPackageAsset
	if err := ctl.DB.Where("app_id = ?", app.ID).
		Order("version_code DESC, id DESC").Find(&allAssets).Error; err != nil {
		logDB("查询最新安装包版本", err)
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "message": "服务暂时不可用"})
		return
	}

	activeAssets := make([]model.AppPackageAsset, 0, len(allAssets))
	for _, a := range allAssets {
		if a.IsActive {
			activeAssets = append(activeAssets, a)
		}
	}
	if len(activeAssets) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "message": "暂无可用安装包"})
		return
	}

	prefPlatform := strings.ToLower(strings.TrimSpace(c.Query("platform")))
	if prefPlatform == "" {
		prefPlatform = detectVisitorPlatform(c.Request.UserAgent())
	}
	prefArch := strings.ToLower(strings.TrimSpace(c.Query("arch")))

	// 按平台初筛后再应用通道规则,避免某平台只有 beta 时被其他平台的 stable 挤掉
	platformActive := make([]model.AppPackageAsset, 0, len(activeAssets))
	if prefPlatform != "" {
		for _, a := range activeAssets {
			if a.Platform == prefPlatform {
				platformActive = append(platformActive, a)
			}
		}
	}
	if len(platformActive) == 0 && strings.TrimSpace(c.Query("platform")) == "" {
		platformActive = activeAssets
	}
	channelFiltered := filterByChannel(platformActive, explicitChannel)
	if len(channelFiltered) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "message": "暂无匹配平台或通道的安装包"})
		return
	}

	target := pickAssetForVisitor(channelFiltered, prefPlatform, prefArch, app.Slug, clientip.Get(c))
	if target == nil {
		c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "message": "暂无匹配平台安装包"})
		return
	}

	targetChannel := normalizeChannel(target.Channel)
	sameChannelHistory := make([]model.AppPackageAsset, 0, len(allAssets))
	for _, a := range allAssets {
		if a.Platform == target.Platform && normalizeChannel(a.Channel) == targetChannel {
			sameChannelHistory = append(sameChannelHistory, a)
		}
	}

	origin := packageServerOrigin(c)
	codeQuery := ""
	if code != "" {
		codeQuery = "?code=" + url.QueryEscape(code)
	}
	dlURL := fmt.Sprintf("%s/d/%s/download/%d%s", origin, url.PathEscape(app.Slug), target.ID, codeQuery)
	releasesURL := fmt.Sprintf("%s/d/%s/releases.json%s", origin, url.PathEscape(app.Slug), codeQuery)
	manifestURL := ""
	if target.Platform == "ios" {
		manifestURL = fmt.Sprintf("%s/d/%s/manifest.plist%s", origin, url.PathEscape(app.Slug), codeQuery)
	}

	curCode := 0
	if rawCurCode := strings.TrimSpace(c.Query("current_code")); rawCurCode != "" {
		if parsed, err := strconv.Atoi(rawCurCode); err == nil && parsed > 0 {
			curCode = parsed
		}
	}
	curVer := strings.TrimSpace(c.Query("current_version"))
	hasUpdate, isForced, effectiveMinCode := evaluateUpdateState(sameChannelHistory, target, curCode, curVer)

	defaultLang := strings.TrimSpace(app.InstallerDefaultLang)
	if defaultLang == "" {
		defaultLang = "auto"
	}
	locMode := strings.ToLower(strings.TrimSpace(app.InstallerLocationMode))
	if locMode != "coarse" {
		locMode = "fine"
	}
	reqLang := resolveLandingLang(c.Query("lang"), c.GetHeader("Accept-Language"))
	localizedChangelog := resolveLocalizedText(target.Changelog, target.ChangelogI18n, reqLang)
	changelogI18nMap := parseI18nMap(target.ChangelogI18n)
	dialogTitleI18nMap := parseI18nMap(app.InstallerDialogTitleI18n)
	dialogDescI18nMap := parseI18nMap(app.InstallerDialogDescI18n)

	installerPolicy := gin.H{
		"auto_popup":          app.InstallerAutoPopup,
		"force_update":        app.InstallerForceUpdate,
		"auto_launch":         app.InstallerAutoLaunch,
		"allow_lang_switch":   app.InstallerAllowLangSwitch,
		"default_lang":        defaultLang,
		"verify_sha256":       app.InstallerVerifySHA256,
		"telemetry_enabled":   app.InstallerTelemetryEnabled,
		"telemetry_url":       fmt.Sprintf("%s/d/%s/telemetry", origin, url.PathEscape(app.Slug)),
		"collect_fingerprint": app.InstallerCollectFingerprint,
		"collect_location":    app.InstallerCollectLocation,
		"location_mode":       locMode,
		"collect_phone":       app.InstallerCollectPhone,
		// 保持原始默认文案不被 Accept-Language 覆写,确保客户端切换语言后兜底文案不卡死在初始语言
		"dialog_title":      app.InstallerDialogTitle,
		"dialog_desc":       app.InstallerDialogDesc,
		"dialog_template":   normalizeUITemplate(app.InstallerDialogTemplate),
		"dialog_title_i18n": dialogTitleI18nMap,
		"dialog_desc_i18n":  dialogDescI18nMap,
	}

	c.Header("Cache-Control", "no-store")
	response.Success(c, gin.H{
		"app_name":           app.Name,
		"slug":               app.Slug,
		"bundle_id":          app.BundleID,
		"asset_id":           target.ID,
		"platform":           target.Platform,
		"arch":               target.Arch,
		"channel":            targetChannel,
		"version":            target.Version,
		"version_code":       target.VersionCode,
		"min_supported_code": effectiveMinCode,
		"is_forced":          isForced,
		"has_update":         hasUpdate,
		"changelog":          localizedChangelog,
		"default_changelog":  target.Changelog,
		"changelog_i18n":     changelogI18nMap,
		"file_name":          target.FileName,
		"file_size":          target.FileSize,
		"sha256":             target.SHA256,
		"download_url":       dlURL,
		"manifest_url":       manifestURL,
		"releases_url":       releasesURL,
		"installer_policy":   installerPolicy,
		"updated_at":         target.UpdatedAt,
	})
}

// PublicReleasesJSON 客户端历史版本与更新日志列表接口(支持 ?platform=...&channel=...&limit=20&code=...)
// GET /d/:slug/releases.json
func (ctl *PackageDistController) PublicReleasesJSON(c *gin.Context) {
	setPublicUpdateCORS(c)
	slug := strings.TrimSpace(c.Param("slug"))
	app, status, msg := ctl.loadPublicApp(slug)
	if app == nil {
		c.JSON(status, gin.H{"code": status, "message": msg})
		return
	}
	if ctl.enforcePackageGuards(c, app) {
		return
	}
	code := strings.TrimSpace(c.Query("code"))
	if !verifyAccessCode(app.AccessCode, code) {
		c.JSON(http.StatusForbidden, gin.H{"code": http.StatusForbidden, "message": "提取码错误或缺失"})
		return
	}
	explicitChannel, okCh := parseOptionalChannelQuery(c.Query("channel"))
	if !okCh {
		c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "message": "无效的发布通道(仅支持 stable / beta / canary)"})
		return
	}

	limit := 20
	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		if n, err := strconv.Atoi(rawLimit); err == nil && n > 0 {
			if n > 100 {
				n = 100
			}
			limit = n
		}
	}
	prefPlatform := strings.ToLower(strings.TrimSpace(c.Query("platform")))

	q := ctl.DB.Where("app_id = ? AND is_active = ?", app.ID, true)
	if prefPlatform != "" && validPlatforms[prefPlatform] {
		q = q.Where("platform = ?", prefPlatform)
	}
	if explicitChannel != "" {
		if explicitChannel == "stable" {
			q = q.Where("channel = ? OR channel = ''", "stable")
		} else {
			q = q.Where("channel = ?", explicitChannel)
		}
	}

	var assets []model.AppPackageAsset
	if err := q.Order("version_code DESC, id DESC").Limit(limit).Find(&assets).Error; err != nil {
		logDB("查询版本历史列表", err)
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "message": "服务暂时不可用"})
		return
	}

	origin := packageServerOrigin(c)
	reqLang := resolveLandingLang(c.Query("lang"), c.GetHeader("Accept-Language"))
	codeQuery := ""
	if code != "" {
		codeQuery = "?code=" + url.QueryEscape(code)
	}
	list := make([]gin.H, 0, len(assets))
	for _, a := range assets {
		dlURL := fmt.Sprintf("%s/d/%s/download/%d%s", origin, url.PathEscape(app.Slug), a.ID, codeQuery)
		manifestURL := ""
		if a.Platform == "ios" {
			manifestURL = fmt.Sprintf("%s/d/%s/manifest.plist%s", origin, url.PathEscape(app.Slug), codeQuery)
		}
		list = append(list, gin.H{
			"asset_id":           a.ID,
			"platform":           a.Platform,
			"arch":               a.Arch,
			"channel":            normalizeChannel(a.Channel),
			"version":            a.Version,
			"version_code":       a.VersionCode,
			"min_supported_code": a.MinSupportedCode,
			"is_forced":          a.IsForced,
			"changelog":          resolveLocalizedText(a.Changelog, a.ChangelogI18n, reqLang),
			"changelog_i18n":     parseI18nMap(a.ChangelogI18n),
			"file_name":          a.FileName,
			"file_size":          a.FileSize,
			"sha256":             a.SHA256,
			"download_url":       dlURL,
			"manifest_url":       manifestURL,
			"updated_at":         a.UpdatedAt,
		})
	}

	c.Header("Cache-Control", "no-store")
	response.Success(c, gin.H{
		"app_name":  app.Name,
		"slug":      app.Slug,
		"bundle_id": app.BundleID,
		"total":     len(list),
		"releases":  list,
	})
}

func tauriTargetKeys(platform, arch string) []string {
	switch platform {
	case "macos":
		switch arch {
		case "arm64":
			return []string{"darwin-aarch64"}
		case "x64":
			return []string{"darwin-x86_64"}
		default:
			return []string{"darwin-aarch64", "darwin-x86_64"}
		}
	case "windows":
		switch arch {
		case "arm64":
			return []string{"windows-aarch64"}
		case "x86":
			return []string{"windows-i686"}
		default:
			return []string{"windows-x86_64"}
		}
	case "linux":
		switch arch {
		case "arm64":
			return []string{"linux-aarch64"}
		default:
			return []string{"linux-x86_64"}
		}
	default:
		return nil
	}
}

// PublicTauriJSON 兼容 Tauri Updater 标准格式的更新清单接口(GET /d/:slug/tauri.json?channel=stable&code=...)
func (ctl *PackageDistController) PublicTauriJSON(c *gin.Context) {
	setPublicUpdateCORS(c)
	slug := strings.TrimSpace(c.Param("slug"))
	app, status, msg := ctl.loadPublicApp(slug)
	if app == nil {
		c.JSON(status, gin.H{"code": status, "message": msg})
		return
	}
	if ctl.enforcePackageGuards(c, app) {
		return
	}
	code := strings.TrimSpace(c.Query("code"))
	if !verifyAccessCode(app.AccessCode, code) {
		c.JSON(http.StatusForbidden, gin.H{"code": http.StatusForbidden, "message": "提取码错误或缺失"})
		return
	}
	explicitChannel, okCh := parseOptionalChannelQuery(c.Query("channel"))
	if !okCh {
		c.JSON(http.StatusBadRequest, gin.H{"code": http.StatusBadRequest, "message": "无效的发布通道(仅支持 stable / beta / canary)"})
		return
	}

	var assets []model.AppPackageAsset
	if err := ctl.DB.Where("app_id = ? AND is_active = ?", app.ID, true).
		Order("version_code DESC, id DESC").Find(&assets).Error; err != nil {
		logDB("查询桌面端更新清单", err)
		c.JSON(http.StatusInternalServerError, gin.H{"code": http.StatusInternalServerError, "message": "服务暂时不可用"})
		return
	}
	filtered := filterByChannel(assets, explicitChannel)

	origin := packageServerOrigin(c)
	codeQuery := ""
	if code != "" {
		codeQuery = "?code=" + url.QueryEscape(code)
	}

	platforms := make(map[string]gin.H)
	var latest *model.AppPackageAsset
	for i := range filtered {
		a := &filtered[i]
		keys := tauriTargetKeys(a.Platform, a.Arch)
		if len(keys) == 0 {
			continue
		}
		if latest == nil {
			latest = a
		}
		dlURL := fmt.Sprintf("%s/d/%s/download/%d%s", origin, url.PathEscape(app.Slug), a.ID, codeQuery)
		for _, k := range keys {
			if _, exists := platforms[k]; !exists {
				platforms[k] = gin.H{
					"url":    dlURL,
					"sha256": a.SHA256,
				}
			}
		}
	}

	if latest == nil || len(platforms) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"code": http.StatusNotFound, "message": "暂无可用的桌面端安装包"})
		return
	}

	reqLang := resolveLandingLang(c.Query("lang"), c.GetHeader("Accept-Language"))
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{
		"version":   strings.TrimPrefix(latest.Version, "v"),
		"notes":     resolveLocalizedText(latest.Changelog, latest.ChangelogI18n, reqLang),
		"pub_date":  latest.UpdatedAt.UTC().Format(time.RFC3339),
		"platforms": platforms,
	})
}

// isContinuationRange 判断是否为断点续传/多线程分片后续块(Range: bytes=N-..., N > 0)。
// 首块(无 Range 或 bytes=0-...)计为 1 次下载,后续分片不重复扣减下载配额。
func isContinuationRange(rangeHeader string) bool {
	h := strings.TrimSpace(rangeHeader)
	if !strings.HasPrefix(strings.ToLower(h), "bytes=") {
		return false
	}
	spec := strings.TrimSpace(h[len("bytes="):])
	if comma := strings.IndexByte(spec, ','); comma >= 0 {
		spec = strings.TrimSpace(spec[:comma])
	}
	dash := strings.IndexByte(spec, '-')
	if dash <= 0 {
		// suffix-byte-range (e.g. bytes=-500) 或非法格式按普通请求处理
		return false
	}
	start, err := strconv.ParseInt(strings.TrimSpace(spec[:dash]), 10, 64)
	return err == nil && start > 0
}

func (ctl *PackageDistController) chargeDownloadQuota(c *gin.Context, app model.AppDistribution, target *model.AppPackageAsset) bool {
	// HEAD 探测不消耗下载配额
	if c.Request.Method == http.MethodHead {
		if app.MaxDownloads > 0 && app.TotalDownloads >= app.MaxDownloads {
			c.String(http.StatusTooManyRequests, "已达到该应用的下载次数上限")
			return false
		}
		return true
	}

	visitorIP := clientip.Get(c)

	// 仅对本地 Range 断点续传/多线程后续分片(start > 0),且必须持有同 IP 在有效租约期内的首块下载租约时才跳过重复扣次;
	// S3 与外链为 302 跳转,绝不允许借 Range 头跳过配额;不同 IP 或无租约的 Range: bytes=1- 一律走下方原子配额扣减(杜绝绕过 max_downloads)。
	if target.StorageType == "local" && isContinuationRange(c.GetHeader("Range")) {
		if ctl.hasActiveResumeLease(app.ID, target.ID, visitorIP) {
			return true
		}
	}

	res := ctl.DB.Model(&model.AppDistribution{}).
		Where("id = ? AND (max_downloads = 0 OR total_downloads < max_downloads)", app.ID).
		UpdateColumn("total_downloads", gorm.Expr("total_downloads + 1"))
	if res.Error != nil {
		c.String(http.StatusInternalServerError, "服务暂时不可用")
		return false
	}
	if res.RowsAffected == 0 {
		c.String(http.StatusTooManyRequests, "已达到该应用的下载次数上限")
		return false
	}

	_ = ctl.DB.Model(&model.AppPackageAsset{}).Where("id = ?", target.ID).
		UpdateColumn("downloads", gorm.Expr("downloads + 1")).Error

	if target.StorageType == "local" {
		ctl.grantResumeLease(app.ID, target.ID, visitorIP)
	}
	if strings.TrimSpace(c.GetHeader("X-Installer-Mode")) != "1" {
		ctl.recordDirectPackageEvent(c, app, target, "direct", "DirectDownload", "", "", 0, "")
	}
	return true
}

const installerLeaseAssetID uint = ^uint(0)

// chargeInstallerDownloadQuota 对安卓安装器 APK 下载施加与正式包一致的 max_downloads 原子配额 + 同 IP Range 断点续传租约校验
func (ctl *PackageDistController) chargeInstallerDownloadQuota(c *gin.Context, app model.AppDistribution, dlName string) bool {
	if c.Request.Method == http.MethodHead {
		if app.MaxDownloads > 0 && app.TotalDownloads >= app.MaxDownloads {
			c.String(http.StatusTooManyRequests, "已达到该应用的下载次数上限")
			return false
		}
		return true
	}

	visitorIP := clientip.Get(c)
	if isContinuationRange(c.GetHeader("Range")) {
		if ctl.hasActiveResumeLease(app.ID, installerLeaseAssetID, visitorIP) {
			return true
		}
	}

	res := ctl.DB.Model(&model.AppDistribution{}).
		Where("id = ? AND (max_downloads = 0 OR total_downloads < max_downloads)", app.ID).
		Updates(map[string]any{
			"total_downloads":     gorm.Expr("total_downloads + 1"),
			"installer_downloads": gorm.Expr("installer_downloads + 1"),
		})
	if res.Error != nil {
		c.String(http.StatusInternalServerError, "服务暂时不可用")
		return false
	}
	if res.RowsAffected == 0 {
		c.String(http.StatusTooManyRequests, "已达到该应用的下载次数上限")
		return false
	}

	ctl.grantResumeLease(app.ID, installerLeaseAssetID, visitorIP)
	ctl.recordDirectPackageEvent(c, app, nil, "installer", "InstallerDownload", "", dlName, app.InstallerFileSize, "")
	return true
}

// slugURLMatchSQL 生成精确匹配 /d/<slug> 路径边界的 SQL LIKE 子句,避免 slug 前缀冲突(如 app 误命中 app-2)
func slugURLMatchSQL(column, slug string) (string, []any) {
	esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(slug)
	clause := column + " LIKE ? OR " + column + " LIKE ? OR " + column + " LIKE ? OR " + column + " LIKE ?"
	args := []any{
		"%/d/" + esc,
		"%/d/" + esc + "?%",
		"%/d/" + esc + "/%",
		"%/d/" + esc + "#%",
	}
	return clause, args
}

func (ctl *PackageDistController) serveAssetDownload(c *gin.Context, app model.AppDistribution, assetID uint, _ string) {
	var target *model.AppPackageAsset
	if assetID > 0 {
		var a model.AppPackageAsset
		if err := ctl.DB.Where("id = ? AND app_id = ? AND is_active = ?", assetID, app.ID, true).First(&a).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.String(http.StatusNotFound, "安装包不存在或已停用")
			} else {
				logDB("查询指定安装包", err)
				c.String(http.StatusInternalServerError, "服务暂时不可用")
			}
			return
		}
		target = &a
	} else {
		explicitChannel, okCh := parseOptionalChannelQuery(c.Query("channel"))
		if !okCh {
			c.String(http.StatusBadRequest, "无效的发布通道(仅支持 stable / beta / canary)")
			return
		}
		var assets []model.AppPackageAsset
		if err := ctl.DB.Where("app_id = ? AND is_active = ?", app.ID, true).
			Order("version_code DESC, id DESC").Find(&assets).Error; err != nil {
			logDB("查询应用可用安装包", err)
			c.String(http.StatusInternalServerError, "服务暂时不可用")
			return
		}
		if len(assets) == 0 {
			c.String(http.StatusNotFound, "暂无可用安装包")
			return
		}
		pref := strings.ToLower(strings.TrimSpace(c.Query("platform")))
		if pref == "" {
			pref = detectVisitorPlatform(c.Request.UserAgent())
		}
		prefArch := strings.ToLower(strings.TrimSpace(c.Query("arch")))
		platformAssets := make([]model.AppPackageAsset, 0, len(assets))
		if pref != "" {
			for _, a := range assets {
				if a.Platform == pref {
					platformAssets = append(platformAssets, a)
				}
			}
		}
		if len(platformAssets) == 0 && strings.TrimSpace(c.Query("platform")) == "" {
			platformAssets = assets
		}
		channelAssets := filterByChannel(platformAssets, explicitChannel)
		if len(channelAssets) == 0 {
			c.String(http.StatusNotFound, "暂无匹配平台或通道的安装包")
			return
		}
		target = pickAssetForVisitor(channelAssets, pref, prefArch, app.Slug, clientip.Get(c))
	}
	if target == nil {
		c.String(http.StatusNotFound, "暂无可用安装包")
		return
	}

	// 严格遵循「先校验资源可用,再扣下载配额」:文件缺失或 S3 未就绪绝不白扣用户下载次数
	switch target.StorageType {
	case "external":
		if strings.TrimSpace(target.ExternalURL) == "" {
			c.String(http.StatusNotFound, "外部下载地址未配置")
			return
		}
		if !ctl.chargeDownloadQuota(c, app, target) {
			return
		}
		c.Redirect(http.StatusFound, target.ExternalURL)
		return

	case "s3":
		cli := s3client.Default()
		if cli == nil {
			c.String(http.StatusServiceUnavailable, "对象存储未就绪")
			return
		}
		signedURL, err := cli.PresignGetURL(target.StoragePath, target.FileName, 0)
		if err != nil {
			c.String(http.StatusInternalServerError, "生成下载链接失败")
			return
		}
		if !ctl.chargeDownloadQuota(c, app, target) {
			return
		}
		c.Header("Cache-Control", "no-store")
		c.Redirect(http.StatusFound, signedURL)
		return

	default: // local
		fullPath, err := ctl.resolveSafeStoragePath(target.StoragePath)
		if err != nil {
			c.String(http.StatusNotFound, "安装包文件不存在")
			return
		}
		f, err := os.Open(fullPath)
		if err != nil {
			c.String(http.StatusNotFound, "安装包文件不存在")
			return
		}
		defer f.Close()

		st, err := f.Stat()
		if err != nil || st.IsDir() {
			c.String(http.StatusNotFound, "安装包文件不可用")
			return
		}

		if !ctl.chargeDownloadQuota(c, app, target) {
			return
		}

		dlName := target.FileName
		if dlName == "" {
			dlName = filepath.Base(fullPath)
		}
		c.Header("Content-Disposition", s3client.BuildContentDisposition(dlName))
		c.Header("X-Content-Type-Options", "nosniff")
		if target.SHA256 != "" {
			c.Header("ETag", `"`+target.SHA256+`"`)
		}
		if target.MimeType != "" {
			c.Header("Content-Type", target.MimeType)
		}
		http.ServeContent(c.Writer, c.Request, dlName, st.ModTime(), f)
	}
}

// PublicIOSManifest 为 iOS .ipa 自动生成标准 itms-services OTA manifest.plist
// GET /d/:slug/manifest.plist
func (ctl *PackageDistController) PublicIOSManifest(c *gin.Context) {
	slug := strings.TrimSpace(c.Param("slug"))
	app, status, msg := ctl.loadPublicApp(slug)
	if app == nil {
		c.String(status, msg)
		return
	}
	if ctl.enforcePackageGuards(c, app) {
		return
	}
	code := strings.TrimSpace(c.Query("code"))
	if !verifyAccessCode(app.AccessCode, code) {
		c.String(http.StatusForbidden, "提取码错误或缺失")
		return
	}

	var asset model.AppPackageAsset
	if err := ctl.DB.Where("app_id = ? AND platform = ? AND is_active = ?", app.ID, "ios", true).
		Order("version_code DESC, id DESC").First(&asset).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.String(http.StatusNotFound, "未找到可用的 iOS 安装包")
		} else {
			logDB("查询 iOS 安装包", err)
			c.String(http.StatusInternalServerError, "服务暂时不可用")
		}
		return
	}
	ctl.recordDirectPackageEvent(c, *app, &asset, "direct", "IOSManifest", "", "", 0, "")

	scheme := "https"
	if c.Request.TLS == nil && strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "http") {
		scheme = "http"
	}
	dlURL := fmt.Sprintf("%s://%s/d/%s/download/%d", scheme, c.Request.Host, url.PathEscape(app.Slug), asset.ID)
	if code != "" {
		dlURL += "?code=" + url.QueryEscape(code)
	}
	bundleID := app.BundleID
	if bundleID == "" {
		bundleID = "com.app." + app.Slug
	}

	var b strings.Builder
	xmlEsc := func(s string) string {
		var buf strings.Builder
		_ = xml.EscapeText(&buf, []byte(s))
		return buf.String()
	}

	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>items</key>
  <array>
    <dict>
      <key>assets</key>
      <array>
        <dict>
          <key>kind</key>
          <string>software-package</string>
          <key>url</key>
          <string>` + xmlEsc(dlURL) + `</string>
        </dict>
      </array>
      <key>metadata</key>
      <dict>
        <key>bundle-identifier</key>
        <string>` + xmlEsc(bundleID) + `</string>
        <key>bundle-version</key>
        <string>` + xmlEsc(asset.Version) + `</string>
        <key>kind</key>
        <string>software</string>
        <key>title</key>
        <string>` + xmlEsc(app.Name) + `</string>
      </dict>
    </dict>
  </array>
</dict>
</plist>`)

	c.Header("Content-Type", "application/xml; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	c.String(http.StatusOK, b.String())
}

func formatBytesHuman(n int64) string {
	if n <= 0 {
		return "-"
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit && exp < 3; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}

func platformDisplayLabel(p string) string {
	switch p {
	case "android":
		return "Android"
	case "ios":
		return "iOS"
	case "windows":
		return "Windows"
	case "macos":
		return "macOS"
	case "linux":
		return "Linux"
	default:
		return "Universal"
	}
}

func renderStatusHTML(code int, msg string, lang string) string {
	str := getLandingStrings(lang)
	dirAttr := ""
	if str.IsRTL {
		dirAttr = ` dir="rtl"`
	}
	return fmt.Sprintf(`<!doctype html><html lang="%s"%s><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%d</title><style>body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;background:#f8fafc;color:#0f172a}.box{text-align:center;padding:36px 28px;background:#fff;border:1px solid #e2e8f0;border-radius:16px;max-width:380px;width:90%%;box-shadow:0 12px 32px rgba(15,23,42,.06)}h1{font-size:40px;margin:0 0 8px;color:#3b82f6}p{margin:0;color:#64748b;font-size:15px}</style></head><body><div class="box"><h1>%d</h1><p>%s</p></div></body></html>`, html.EscapeString(str.HTMLLang), dirAttr, code, code, html.EscapeString(msg))
}

func platformBadgeSVG(p string) string {
	switch p {
	case "android":
		return `<svg class="plat-svg" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M17.6 9.48l1.84-3.18a.49.49 0 0 0-.18-.67.49.49 0 0 0-.67.18l-1.88 3.24a11.43 11.43 0 0 0-9.42 0L5.41 5.81a.49.49 0 0 0-.67-.18.49.49 0 0 0-.18.67L6.4 9.48A10.78 10.78 0 0 0 1 18h22a10.78 10.78 0 0 0-5.4-8.52zM7 15.25a1.25 1.25 0 1 1 0-2.5 1.25 1.25 0 0 1 0 2.5zm10 0a1.25 1.25 0 1 1 0-2.5 1.25 1.25 0 0 1 0 2.5z"/></svg>`
	case "ios", "macos":
		return `<svg class="plat-svg" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M18.71 19.5c-.83 1.24-1.71 2.45-3.05 2.47-1.34.03-1.77-.79-3.29-.79-1.53 0-2 .77-3.27.82-1.31.05-2.3-1.32-3.14-2.53C4.25 17 2.94 12.45 4.7 9.39c.87-1.52 2.43-2.48 4.12-2.51 1.28-.02 2.5.87 3.29.87.78 0 2.26-1.07 3.81-.91.65.03 2.47.26 3.64 1.98-.09.06-2.17 1.28-2.15 3.81.03 3.02 2.65 4.03 2.68 4.04-.03.07-.42 1.44-1.38 2.83M15.97 6.33c.64-.78 1.08-1.86.96-2.94-.93.04-2.06.62-2.72 1.4-.58.68-1.1 1.78-.96 2.84 1.04.08 2.09-.52 2.72-1.3z"/></svg>`
	case "windows":
		return `<svg class="plat-svg" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M3 5.55L10.58 4.5v7.08H3V5.55zm8.42-1.18L21 3v8.58h-9.58V4.37zM3 12.42h7.58v7.08L3 18.45v-6.03zm8.42 0H21V21l-9.58-1.37v-7.21z"/></svg>`
	default:
		return `<svg class="plat-svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 16V8a2 2 0 0 0-1-1.73l-7-4a2 2 0 0 0-2 0l-7 4A2 2 0 0 0 3 8v8a2 2 0 0 0 1 1.73l7 4a2 2 0 0 0 2 0l7-4A2 2 0 0 0 21 16z"/><polyline points="3.27 6.96 12 12.01 20.73 6.96"/><line x1="12" y1="22.08" x2="12" y2="12"/></svg>`
	}
}

func renderPackageLandingHTML(app model.AppDistribution, assets []model.AppPackageAsset, primary *model.AppPackageAsset, inApp bool, unlocked bool, wrongCode bool, code string, origin string, pixelToken string, lang string, explicitChannel string, isPreview bool, templateName string) string {
	str := getLandingStrings(lang)
	tpl := normalizeUITemplate(templateName)
	localizedSummary := resolveLocalizedText(app.Summary, app.SummaryI18n, lang)
	localizedDescription := resolveLocalizedText(app.Description, app.DescriptionI18n, lang)
	var body strings.Builder

	initial := "A"
	if runes := []rune(strings.TrimSpace(app.Name)); len(runes) > 0 {
		initial = strings.ToUpper(string(runes[:1]))
	}
	iconHTML := `<div class="app-icon-fallback">` + html.EscapeString(initial) + `</div>`
	if app.IconURL != "" && (strings.HasPrefix(app.IconURL, "http://") || strings.HasPrefix(app.IconURL, "https://") || strings.HasPrefix(app.IconURL, "/")) {
		iconHTML = fmt.Sprintf(`<img class="app-icon" src="%s" alt="%s">`, html.EscapeString(app.IconURL), html.EscapeString(app.Name))
	}

	codeQuery := ""
	if code != "" {
		codeQuery = "?code=" + url.QueryEscape(code)
	}

	var langOptions strings.Builder
	for _, opt := range supportedLandingLocales {
		sel := ""
		if opt.Code == lang {
			sel = " selected"
		}
		langOptions.WriteString(fmt.Sprintf(`<option value="%s"%s>%s</option>`, html.EscapeString(opt.Code), sel, html.EscapeString(opt.Label)))
	}

	heroBadgeHTML := ""
	if unlocked && primary != nil {
		badgeParts := []string{platformDisplayLabel(primary.Platform), "v" + primary.Version}
		if ch := normalizeChannel(primary.Channel); ch != "stable" {
			badgeParts = append(badgeParts, strings.ToUpper(ch))
		}
		heroBadgeHTML = `<span class="hero-pill">` + html.EscapeString(strings.Join(badgeParts, " · ")) + `</span>`
		if primary.IsForced {
			heroBadgeHTML += `<span class="hero-pill accent">` + html.EscapeString(str.RecommendedPill) + `</span>`
		}
	}

	var mainSection strings.Builder
	if !unlocked {
		errBanner := ""
		if wrongCode {
			errBanner = `<div class="err-tip">` + html.EscapeString(str.WrongCode) + `</div>`
		}
		hiddenInputs := `<input type="hidden" name="lang" value="` + html.EscapeString(lang) + `">`
		if explicitChannel != "" {
			hiddenInputs += `<input type="hidden" name="channel" value="` + html.EscapeString(explicitChannel) + `">`
		}
		if isPreview {
			hiddenInputs += `<input type="hidden" name="preview" value="1">`
		}
		mainSection.WriteString(`<form class="code-form" method="GET" action="/d/` + url.PathEscape(app.Slug) + `">` + hiddenInputs + `
			<div class="lock-badge" aria-hidden="true"><svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="2"><rect x="3" y="11" width="18" height="11" rx="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/></svg></div>
			<div class="lock-title">` + html.EscapeString(str.LockTitle) + `</div>
			<p class="code-label">` + html.EscapeString(str.LockPrompt) + `</p>` + errBanner + `
			<div class="code-row">
				<input class="code-input" type="text" name="code" placeholder="` + html.EscapeString(str.CodePlaceholder) + `" required autocomplete="off">
				<button class="btn-primary" type="submit">` + html.EscapeString(str.UnlockBtn) + `</button>
			</div>
		</form>`)
	} else if len(assets) == 0 || primary == nil {
		mainSection.WriteString(`<div class="empty-box">` + html.EscapeString(str.EmptyAssets) + `</div>`)
	} else {
		dlHref := fmt.Sprintf("/d/%s/download/%d%s", url.PathEscape(app.Slug), primary.ID, codeQuery)
		btnLabel := fmt.Sprintf(str.DownloadBtnFmt, platformDisplayLabel(primary.Platform), primary.Version)
		if primary.Platform == "ios" && strings.HasSuffix(strings.ToLower(primary.FileName), ".ipa") && app.BundleID != "" && strings.HasPrefix(origin, "https://") {
			manifestURL := fmt.Sprintf("%s/d/%s/manifest.plist%s", origin, url.PathEscape(app.Slug), codeQuery)
			dlHref = "itms-services://?action=download-manifest&url=" + url.QueryEscape(manifestURL)
			btnLabel = fmt.Sprintf(str.InstallIOSBtnFmt, primary.Version)
		}

		platSpec := platformDisplayLabel(primary.Platform)
		if primary.Arch != "" && primary.Arch != "universal" {
			platSpec += " · " + primary.Arch
		}
		sizeSpec := formatBytesHuman(primary.FileSize)

		mainSection.WriteString(`<div class="primary-box">`)
		mainSection.WriteString(fmt.Sprintf(
			`<a class="btn-download" data-dl-track="1" data-asset-id="%d" data-platform="%s" data-version="%s" data-channel="%s" href="%s"><svg class="dl-svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.3" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><polyline points="7 10 12 15 17 10"/><line x1="12" y1="15" x2="12" y2="3"/></svg><span>%s</span></a>`,
			primary.ID,
			html.EscapeString(primary.Platform),
			html.EscapeString(primary.Version),
			html.EscapeString(normalizeChannel(primary.Channel)),
			html.EscapeString(dlHref),
			html.EscapeString(btnLabel),
		))

		mainSection.WriteString(`<div class="spec-strip">
			<div class="spec-item"><span class="spec-k">` + html.EscapeString(str.VersionLabel) + `</span><strong class="spec-v mono">v` + html.EscapeString(primary.Version) + `</strong></div>
			<div class="spec-div"></div>
			<div class="spec-item"><span class="spec-k">` + html.EscapeString(str.SizeLabel) + `</span><strong class="spec-v">` + html.EscapeString(sizeSpec) + `</strong></div>
			<div class="spec-div"></div>
			<div class="spec-item"><span class="spec-k">` + html.EscapeString(str.PlatformLabel) + `</span><strong class="spec-v">` + html.EscapeString(platSpec) + `</strong></div>
		</div>`)

		if primary.SHA256 != "" {
			mainSection.WriteString(`<div class="sha-line"><svg class="sha-ic" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/><path d="M9 12l2 2 4-4"/></svg><span class="sha-k">SHA-256</span><code id="shaCode">` + html.EscapeString(primary.SHA256) + `</code><button type="button" class="sha-copy" onclick="copySha()">` + html.EscapeString(str.CopyBtn) + `</button></div>`)
		}
		primaryChangelog := resolveLocalizedText(primary.Changelog, primary.ChangelogI18n, lang)
		if primaryChangelog != "" {
			mainSection.WriteString(`<div class="changelog"><div class="section-title">` + html.EscapeString(str.ChangelogHeading) + `</div><div class="notes-wrap"><div class="notes-accent"></div><pre>` + html.EscapeString(primaryChangelog) + `</pre></div></div>`)
		}
		mainSection.WriteString(`</div>`)

		if len(assets) > 1 {
			mainSection.WriteString(`<div class="other-list"><div class="section-title">` + html.EscapeString(fmt.Sprintf(str.AllVersionsFmt, len(assets))) + `</div><div class="asset-grid">`)
			for _, a := range assets {
				href := fmt.Sprintf("/d/%s/download/%d%s", url.PathEscape(app.Slug), a.ID, codeQuery)
				ch := normalizeChannel(a.Channel)
				chTag := ""
				if ch != "stable" {
					chTag = ` <span class="mini-pill warn">` + html.EscapeString(strings.ToUpper(ch)) + `</span>`
				}
				forcedTag := ""
				if a.IsForced {
					forcedTag = ` <span class="mini-pill danger">` + html.EscapeString(str.ForcedMiniPill) + `</span>`
				}
				mainSection.WriteString(fmt.Sprintf(
					`<a class="asset-row" data-dl-track="1" data-asset-id="%d" data-platform="%s" data-version="%s" data-channel="%s" href="%s"><div class="ar-left"><span class="ar-ic">%s</span><div class="ar-meta"><div class="ar-top"><span class="ar-plat">%s</span><span class="ver">v%s</span>%s%s</div><div class="ar-sub">%s · %s</div></div></div><span class="ar-dl" aria-hidden="true"><svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2.2"><path d="M12 5v14"/><path d="M19 12l-7 7-7-7"/></svg></span></a>`,
					a.ID,
					html.EscapeString(a.Platform),
					html.EscapeString(a.Version),
					html.EscapeString(ch),
					html.EscapeString(href),
					platformBadgeSVG(a.Platform),
					html.EscapeString(platformDisplayLabel(a.Platform)),
					html.EscapeString(a.Version),
					chTag,
					forcedTag,
					html.EscapeString(a.Arch),
					html.EscapeString(formatBytesHuman(a.FileSize)),
				))
			}
			mainSection.WriteString(`</div></div>`)
		}
	}

	inAppBanner := ""
	if inApp {
		inAppBanner = `<div class="inapp-overlay"><div class="inapp-tip">` + html.EscapeString(str.InAppTip) + `</div></div>`
	}

	descHTML := ""
	if localizedDescription != "" {
		descHTML = `<div class="desc-box"><div class="section-title">` + html.EscapeString(str.InstallGuideTitle) + `</div><p>` + strings.ReplaceAll(html.EscapeString(localizedDescription), "\n", "<br>") + `</p></div>`
	}

	pixelScript := ""
	if pixelToken != "" {
		pvMeta := map[string]any{
			"app_slug": app.Slug,
			"app_name": app.Name,
			"lang":     lang,
		}
		if primary != nil {
			pvMeta["platform"] = primary.Platform
			pvMeta["version"] = primary.Version
			pvMeta["channel"] = normalizeChannel(primary.Channel)
		}
		tokJSON, _ := json.Marshal(pixelToken)
		slugJSON, _ := json.Marshal(app.Slug)
		nameJSON, _ := json.Marshal(app.Name)
		pvMetaJSON, _ := json.Marshal(pvMeta)
		pixelScript = `<script>
(function(){
  var q = window.nx = window.nx || function(){ (window.nx.q = window.nx.q || []).push(arguments); };
  q('init', ` + string(tokJSON) + `);
  q('track', 'PageView', ` + string(pvMetaJSON) + `);
  document.addEventListener('click', function(ev){
    var el = ev.target && ev.target.closest ? ev.target.closest('[data-dl-track]') : null;
    if (!el) return;
    q('track', 'Download', {
      app_slug: ` + string(slugJSON) + `,
      app_name: ` + string(nameJSON) + `,
      asset_id: el.getAttribute('data-asset-id') || '',
      platform: el.getAttribute('data-platform') || '',
      version: el.getAttribute('data-version') || '',
      channel: el.getAttribute('data-channel') || 'stable'
    });
  }, true);
})();
</script><script async src="/pixel.js"></script>`
	}

	copiedJSON, _ := json.Marshal(str.CopiedBtn)
	dirAttr := ""
	if str.IsRTL {
		dirAttr = ` dir="rtl"`
	}

	body.WriteString(`<!doctype html>
<html lang="` + html.EscapeString(str.HTMLLang) + `"` + dirAttr + `>
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=1">
<title>` + html.EscapeString(app.Name) + ` - ` + html.EscapeString(str.TitleSuffix) + `</title>
<style>
/* ===== 4 套零 AI 味精工主题（minimal 极简白瓷 / obsidian 暗夜碳墨 / editorial 瑞士报刊 / store 原生商店）===== */
:root{
  --bg:#f5f5f7;--card:#ffffff;--surface:#fafafa;--surface-2:#f4f4f5;
  --text:#09090b;--text-2:#3f3f46;--muted:#71717a;--subtle:#a1a1aa;
  --border:rgba(9,9,11,.085);--border-strong:rgba(9,9,11,.16);
  --cta-bg:#18181b;--cta-hover:#27272a;--cta-text:#ffffff;
  --accent:#18181b;--accent-bar:#18181b;--icon-bg:#18181b;--icon-text:#fafafa;
  --pill-bg:#f4f4f5;--pill-text:#3f3f46;--pill-border:rgba(9,9,11,.08);
  --success:#059669;--radius-card:20px;--radius-inner:11px;--radius-btn:12px;
  --shadow-card:0 20px 48px -18px rgba(9,9,11,.11),0 0 0 1px rgba(9,9,11,.06),inset 0 1px 0 rgba(255,255,255,.9);
}
body.tpl-obsidian{
  --bg:#07080a;--card:#111216;--surface:#17181d;--surface-2:#1f2027;
  --text:#fafafa;--text-2:#d4d4d8;--muted:#a1a1aa;--subtle:#71717a;
  --border:rgba(255,255,255,.09);--border-strong:rgba(255,255,255,.17);
  --cta-bg:#fafafa;--cta-hover:#e4e4e7;--cta-text:#09090b;
  --accent:#3b82f6;--accent-bar:#3b82f6;--icon-bg:#1c1d24;--icon-text:#fafafa;
  --pill-bg:rgba(255,255,255,.06);--pill-text:#d4d4d8;--pill-border:rgba(255,255,255,.1);
  --success:#10b981;--radius-card:18px;--radius-inner:10px;--radius-btn:11px;
  --shadow-card:0 32px 72px -18px rgba(0,0,0,.78),0 0 0 1px rgba(255,255,255,.09);
  background-image:linear-gradient(rgba(255,255,255,.026) 1px,transparent 1px),linear-gradient(90deg,rgba(255,255,255,.026) 1px,transparent 1px);
  background-size:40px 40px;
}
body.tpl-editorial{
  --bg:#f4f1ea;--card:#fffdf9;--surface:#f7f4ed;--surface-2:#eeeae0;
  --text:#1c1917;--text-2:#44403c;--muted:#78716c;--subtle:#a8a29e;
  --border:rgba(28,25,23,.12);--border-strong:rgba(28,25,23,.24);
  --cta-bg:#14532d;--cta-hover:#166534;--cta-text:#fafaf9;
  --accent:#14532d;--accent-bar:#14532d;--icon-bg:#1c1917;--icon-text:#fafaf9;
  --pill-bg:#f0ece3;--pill-text:#44403c;--pill-border:rgba(28,25,23,.14);
  --success:#15803d;--radius-card:8px;--radius-inner:5px;--radius-btn:6px;
  --shadow-card:0 16px 40px -18px rgba(28,25,23,.14),0 0 0 1px rgba(28,25,23,.1);
}
body.tpl-store{
  --bg:#f2f2f7;--card:#ffffff;--surface:#f5f5f7;--surface-2:#ebebef;
  --text:#1d1d1f;--text-2:#424245;--muted:#6e6e73;--subtle:#86868b;
  --border:rgba(0,0,0,.07);--border-strong:rgba(0,0,0,.14);
  --cta-bg:#0071e3;--cta-hover:#0077ed;--cta-text:#ffffff;
  --accent:#0071e3;--accent-bar:#0071e3;--icon-bg:#1d1d1f;--icon-text:#ffffff;
  --pill-bg:#f5f5f7;--pill-text:#424245;--pill-border:transparent;
  --success:#059669;--radius-card:24px;--radius-inner:14px;--radius-btn:999px;
  --shadow-card:0 14px 36px -14px rgba(0,0,0,.09),0 0 0 1px rgba(0,0,0,.04);
}
*{box-sizing:border-box}
body{margin:0;min-height:100vh;padding:24px 16px 40px;display:flex;align-items:center;justify-content:center;font-family:-apple-system,BlinkMacSystemFont,"SF Pro Display","PingFang SC","Hiragino Sans GB","Segoe UI",sans-serif;background-color:var(--bg);color:var(--text);-webkit-font-smoothing:antialiased}
.inapp-overlay{position:fixed;top:0;left:0;right:0;background:#18181b;color:#fafafa;padding:11px 16px;font-size:12.5px;text-align:end;z-index:50;border-bottom:1px solid rgba(255,255,255,.1)}
.card{position:relative;width:100%;max-width:468px;background:var(--card);border-radius:var(--radius-card);overflow:hidden;box-shadow:var(--shadow-card)}
body.tpl-obsidian .card::before{content:"";position:absolute;top:0;left:12%;right:12%;height:1px;background:linear-gradient(90deg,transparent,rgba(255,255,255,.26),transparent);pointer-events:none;z-index:2}
.hero{padding:18px 22px 20px;border-bottom:1px solid var(--border);background:var(--card)}
body.tpl-editorial .hero{border-top:4px solid var(--cta-bg);border-bottom:1px solid var(--border-strong)}
body.tpl-store .hero{border-bottom:none;padding-bottom:14px}
.hero-top{display:flex;align-items:center;justify-content:space-between;gap:8px;min-height:28px}
.hero-pills{display:flex;align-items:center;gap:6px;flex-wrap:wrap}
.hero-pill{font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:11px;font-weight:600;letter-spacing:.02em;padding:3px 9px;border-radius:6px;background:var(--pill-bg);border:1px solid var(--pill-border);color:var(--pill-text)}
body.tpl-editorial .hero-pill{border-radius:3px;text-transform:uppercase;letter-spacing:.05em}
body.tpl-store .hero-pill{border-radius:999px;font-family:inherit;font-size:11.5px}
.hero-pill.accent{background:rgba(217,119,6,.1);border-color:rgba(217,119,6,.24);color:#b45309}
body.tpl-obsidian .hero-pill.accent{color:#fbbf24}
.lang-wrap{position:relative;display:inline-flex;align-items:center;flex-shrink:0}
.lang-select{appearance:none;-webkit-appearance:none;background:var(--pill-bg);color:var(--text);border:1px solid var(--pill-border);border-radius:7px;padding:4px 24px 4px 10px;font-size:11.5px;font-weight:500;cursor:pointer;outline:none;background-image:linear-gradient(45deg,transparent 50%,var(--muted) 50%),linear-gradient(135deg,var(--muted) 50%,transparent 50%);background-position:calc(100% - 12px) 50%,calc(100% - 8px) 50%;background-size:4px 4px,4px 4px;background-repeat:no-repeat;transition:border-color .14s}
html[dir="rtl"] .lang-select{padding:4px 10px 4px 24px;background-position:8px 50%,12px 50%}
.lang-select:hover,.lang-select:focus{border-color:var(--border-strong)}
.lang-select option{color:#09090b;background:#fff}
.head{display:flex;align-items:center;gap:15px;margin-top:18px}
.icon-frame{flex-shrink:0;border-radius:16px;overflow:hidden;border:1px solid var(--border);box-shadow:0 4px 12px rgba(0,0,0,.06)}
body.tpl-editorial .icon-frame{border-radius:6px;box-shadow:none}
body.tpl-store .icon-frame{border-radius:18px;box-shadow:0 8px 20px rgba(0,0,0,.09)}
.app-icon,.app-icon-fallback{width:62px;height:62px;display:block}
body.tpl-store .app-icon,body.tpl-store .app-icon-fallback{width:66px;height:66px}
.app-icon{object-fit:cover;background:var(--surface)}
.app-icon-fallback{background:var(--icon-bg);color:var(--icon-text);display:flex;align-items:center;justify-content:center;font-size:25px;font-weight:700;letter-spacing:-.02em}
.head-text{min-width:0;flex:1}
h1{margin:0;font-size:21px;font-weight:700;line-height:1.25;letter-spacing:-.025em;color:var(--text)}
body.tpl-editorial h1{font-family:Georgia,"Songti SC","Noto Serif SC",serif;font-size:23px;letter-spacing:-.01em}
.summary{margin:5px 0 0;color:var(--muted);font-size:13px;line-height:1.5}
.sheet-body{padding:20px 22px 18px}
body.tpl-store .sheet-body{padding-top:6px}
.btn-download{display:flex;align-items:center;justify-content:center;gap:9px;width:100%;height:48px;padding:0 18px;background:var(--cta-bg);color:var(--cta-text);text-decoration:none;font-weight:600;font-size:14.5px;letter-spacing:-.01em;border-radius:var(--radius-btn);transition:background-color .14s ease,transform .12s ease}
.btn-download:hover{background:var(--cta-hover);transform:translateY(-1px)}
.btn-download:active{transform:translateY(0)}
.dl-svg{width:17px;height:17px;flex-shrink:0}
.spec-strip{margin-top:16px;display:grid;grid-template-columns:repeat(3,1fr);border:1px solid var(--border);border-radius:var(--radius-inner);background:var(--surface);overflow:hidden}
body.tpl-store .spec-strip{border-color:transparent;background:var(--surface)}
.spec-item{text-align:center;display:flex;flex-direction:column;gap:3px;min-width:0;padding:11px 6px;border-inline-end:1px solid var(--border)}
.spec-item:last-child{border-inline-end:none}
.spec-div{display:none}
.spec-k{font-size:10.5px;color:var(--subtle);font-weight:500;text-transform:uppercase;letter-spacing:.04em}
.spec-v{font-size:13px;font-weight:600;color:var(--text);font-variant-numeric:tabular-nums;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.mono{font-family:ui-monospace,SFMono-Regular,Menlo,monospace}
.sha-line{display:flex;align-items:center;gap:7px;margin-top:12px;font-size:11px;color:var(--muted);background:var(--surface);padding:8px 10px;border-radius:var(--radius-inner);border:1px solid var(--border)}
body.tpl-store .sha-line{border-color:transparent}
.sha-ic{width:14px;height:14px;color:var(--success);flex-shrink:0}
.sha-k{font-weight:600;color:var(--text);flex-shrink:0}
.sha-line code{font-family:ui-monospace,SFMono-Regular,Menlo,monospace;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;flex:1;direction:ltr;text-align:start}
.sha-copy{border:1px solid var(--border);background:var(--card);color:var(--text);font-size:11px;font-weight:600;padding:3px 9px;border-radius:6px;cursor:pointer;flex-shrink:0;transition:border-color .14s,background .14s}
.sha-copy:hover{border-color:var(--border-strong);background:var(--surface-2)}
.section-title{font-size:10.5px;font-weight:600;color:var(--subtle);letter-spacing:.07em;text-transform:uppercase;margin:18px 0 8px}
.notes-wrap{display:flex;gap:11px;padding:12px 13px;border-radius:var(--radius-inner);background:var(--surface);border:1px solid var(--border)}
body.tpl-store .notes-wrap{border-color:transparent}
.notes-accent{width:2.5px;border-radius:999px;background:var(--accent-bar);flex-shrink:0}
.changelog pre{margin:0;white-space:pre-wrap;font-family:inherit;font-size:13px;line-height:1.65;color:var(--text-2);flex:1}
.other-list{margin-top:18px;border-top:1px solid var(--border);padding-top:2px}
.asset-grid{display:flex;flex-direction:column;gap:7px}
.asset-row{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:10px 12px;border:1px solid var(--border);border-radius:var(--radius-inner);background:var(--surface);color:var(--text);text-decoration:none;transition:border-color .14s,background .14s}
body.tpl-store .asset-row{border-color:transparent}
.asset-row:hover{border-color:var(--border-strong);background:var(--surface-2)}
.ar-left{display:flex;align-items:center;gap:10px;min-width:0}
.ar-ic{width:32px;height:32px;border-radius:8px;background:var(--card);border:1px solid var(--border);display:flex;align-items:center;justify-content:center;color:var(--text);flex-shrink:0}
.plat-svg{width:16px;height:16px}
.ar-meta{min-width:0}
.ar-top{display:flex;align-items:center;flex-wrap:wrap;gap:6px;font-size:13px}
.ar-plat{font-weight:600}
.asset-row .ver{color:var(--text-2);font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:12px;font-weight:600}
.ar-sub{margin-top:2px;font-size:11.5px;color:var(--muted);font-variant-numeric:tabular-nums}
.ar-dl{width:28px;height:28px;border-radius:7px;background:var(--card);border:1px solid var(--border);color:var(--text-2);display:flex;align-items:center;justify-content:center;flex-shrink:0;transition:background .14s,color .14s,border-color .14s}
.asset-row:hover .ar-dl{background:var(--cta-bg);border-color:var(--cta-bg);color:var(--cta-text)}
.mini-pill{font-size:10px;font-weight:600;padding:1px 6px;border-radius:5px}
.mini-pill.warn{background:rgba(217,119,6,.12);color:#b45309}
.mini-pill.danger{background:rgba(220,38,38,.1);color:#dc2626}
.desc-box p{margin:0;font-size:13px;line-height:1.68;color:var(--muted)}
.code-form{padding:22px 18px;border-radius:14px;background:var(--surface);border:1px solid var(--border);text-align:center}
.lock-badge{width:42px;height:42px;margin:0 auto 12px;border-radius:11px;background:var(--surface-2);border:1px solid var(--border);color:var(--text);display:flex;align-items:center;justify-content:center}
.lock-title{font-size:15.5px;font-weight:600;margin-bottom:4px;color:var(--text)}
.code-label{margin:0 0 14px;font-size:13px;color:var(--muted)}
.err-tip{margin:0 0 12px;padding:7px 10px;border-radius:8px;background:rgba(220,38,38,.1);font-size:12.5px;color:#dc2626}
.code-row{display:flex;gap:8px}
.code-input{flex:1;padding:10px 12px;border:1px solid var(--border-strong);border-radius:9px;background:var(--card);color:var(--text);font-size:14px;outline:none}
.code-input:focus{border-color:var(--accent)}
.btn-primary{padding:10px 18px;border:none;border-radius:9px;background:var(--cta-bg);color:var(--cta-text);font-weight:600;cursor:pointer}
.empty-box{text-align:center;padding:28px 16px;color:var(--muted);font-size:13.5px;background:var(--surface);border-radius:12px;border:1px dashed var(--border-strong)}
.foot{margin-top:20px;padding-top:13px;border-top:1px solid var(--border);display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;font-size:11.5px;color:var(--subtle);font-variant-numeric:tabular-nums}
.foot-meta{display:flex;align-items:center;gap:10px;flex-wrap:wrap}
.foot-share{border:1px solid var(--border);background:var(--surface);color:var(--muted);font-size:11px;font-weight:500;padding:3px 9px;border-radius:6px;cursor:pointer;transition:border-color .14s,color .14s}
.foot-share:hover{border-color:var(--border-strong);color:var(--text)}
</style>
</head>
<body class="tpl-` + html.EscapeString(tpl) + `">` + inAppBanner + `
<main class="card">
  <header class="hero">
    <div class="hero-top">
      <div class="hero-pills">` + heroBadgeHTML + `</div>
      <div class="lang-wrap">
        <select class="lang-select" aria-label="Language" onchange="switchLang(this.value)">` + langOptions.String() + `</select>
      </div>
    </div>
    <div class="head">
      <div class="icon-frame">` + iconHTML + `</div>
      <div class="head-text">
        <h1>` + html.EscapeString(app.Name) + `</h1>` +
		func() string {
			if localizedSummary != "" {
				return `<p class="summary">` + html.EscapeString(localizedSummary) + `</p>`
			}
			return ""
		}() + `
      </div>
    </div>
  </header>
  <div class="sheet-body">
    ` + mainSection.String() + descHTML + `
    <div class="foot">
      <div class="foot-meta">
        <span>` + html.EscapeString(fmt.Sprintf(str.TotalDownloadsFmt, strconv.FormatInt(app.TotalDownloads, 10))) + `</span>` +
		func() string {
			if primary != nil {
				return `<span>·</span><span>` + html.EscapeString(fmt.Sprintf(str.UpdatedAtFmt, primary.UpdatedAt.Format("2006-01-02"))) + `</span>`
			}
			return ``
		}() + `
      </div>
      <button type="button" class="foot-share" onclick="copyPageLink(this)">` + html.EscapeString(str.CopyBtn) + ` URL</button>
    </div>
  </div>
</main>
<script>
function switchLang(nextLang){
  var u=new URL(window.location.href);
  u.searchParams.set('lang', nextLang);
  window.location.href=u.toString();
}
function flashCopied(b){
  if(!b)return;
  if(!b.dataset.orig)b.dataset.orig=b.textContent;
  clearTimeout(b._t);
  b.textContent=` + string(copiedJSON) + `;
  b._t=setTimeout(function(){b.textContent=b.dataset.orig;},1500);
}
function copySha(){
  var el=document.getElementById('shaCode');
  if(!el||!navigator.clipboard)return;
  navigator.clipboard.writeText(el.textContent||'').then(function(){
    flashCopied(document.querySelector('.sha-copy'));
  });
}
function copyPageLink(btn){
  if(!navigator.clipboard)return;
  var u=new URL(window.location.href);
  u.searchParams.delete('preview');
  u.searchParams.delete('tpl');
  navigator.clipboard.writeText(u.toString()).then(function(){
    flashCopied(btn);
  });
}
</script>` + pixelScript + `
</body>
</html>`)
	return body.String()
}

// injectLandingDeviceEnrichScript 在公开落地页注入非阻塞高熵设备信号采集脚本：
// 通过 navigator.userAgentData.getHighEntropyValues(['model','platform','platformVersion','architecture']) + 屏幕尺寸/DPR
// 突破 Chrome Android 10; K UA 冻结并原地回填本次 LandingView 记录（绝不阻断页面交互，预览模式不注入）。
func injectLandingDeviceEnrichScript(htmlDoc, slug, tid string) string {
	epJSON, _ := json.Marshal("/d/" + url.PathEscape(slug) + "/telemetry")
	tidJSON, _ := json.Marshal(tid)
	snippet := `<script>(function(){try{var ep=` + string(epJSON) + `,tid=` + string(tidJSON) + `;function send(m){var body=JSON.stringify({event:"LandingDeviceEnrich",transaction_id:tid,screen_width:(window.screen&&screen.width)||0,screen_height:(window.screen&&screen.height)||0,timezone:(Intl&&Intl.DateTimeFormat&&Intl.DateTimeFormat().resolvedOptions().timeZone)||"",meta:m});if(navigator.sendBeacon){navigator.sendBeacon(ep,new Blob([body],{type:"application/json"}));}else if(window.fetch){fetch(ep,{method:"POST",headers:{"Content-Type":"application/json"},body:body,keepalive:true}).catch(function(){});}}var base={dpr:window.devicePixelRatio||0};if(navigator.userAgentData&&navigator.userAgentData.getHighEntropyValues){navigator.userAgentData.getHighEntropyValues(["model","platform","platformVersion","architecture"]).then(function(v){if(v){if(v.model)base.model=v.model;if(v.platform)base.platform=v.platform;if(v.platformVersion)base.os_version=v.platformVersion;if(v.architecture)base.arch=v.architecture;}send(base);}).catch(function(){send(base);});}else{send(base);}}catch(_){}})();</script>`
	if idx := strings.LastIndex(htmlDoc, "</body>"); idx >= 0 {
		return htmlDoc[:idx] + snippet + htmlDoc[idx:]
	}
	return htmlDoc + snippet
}
