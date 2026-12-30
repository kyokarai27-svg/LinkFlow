package controller

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/apkbuilder"
	"demosite-api/pkg/apkmeta"
	"demosite-api/pkg/response"
	"demosite-api/pkg/s3client"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (ctl *PackageDistController) installerSigningIdentity() (*apkbuilder.SigningIdentity, error) {
	root, err := ctl.storageRoot()
	if err != nil {
		return nil, err
	}
	return apkbuilder.LoadOrCreateSigningIdentity(filepath.Join(root, "_keys", "installer_signing.pem"))
}

func decodeDataURLBytes(raw string) ([]byte, string) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "data:") {
		return nil, ""
	}
	comma := strings.IndexByte(raw, ',')
	if comma < 0 {
		return nil, ""
	}
	meta := raw[5:comma]
	mime := ""
	if semi := strings.IndexByte(meta, ';'); semi >= 0 {
		mime = meta[:semi]
	}
	if !strings.Contains(meta, ";base64") {
		return nil, ""
	}
	b, err := base64.StdEncoding.DecodeString(raw[comma+1:])
	if err != nil || len(b) == 0 || len(b) > 2<<20 {
		return nil, ""
	}
	return b, mime
}

// InspectAssetAPK 从当前应用已上传的本地 Android APK 产物识别名称、包名、版本号与真实图标
// POST /api/admin/packages/:id/installer/inspect-asset
func (ctl *PackageDistController) InspectAssetAPK(c *gin.Context) {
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
		AssetID uint `json:"asset_id"`
	}
	_ = c.ShouldBindJSON(&req)

	var asset model.AppPackageAsset
	q := ctl.DB.Where("app_id = ? AND platform = ? AND storage_type = ?", app.ID, "android", "local")
	if req.AssetID > 0 {
		q = q.Where("id = ?", req.AssetID)
	} else {
		q = q.Order("is_active DESC, version_code DESC, id DESC")
	}
	if err := q.First(&asset).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "当前应用暂无本地 Android APK 产物，请直接上传正式版 APK 进行识别")
			return
		}
		failDB(c, "查询 Android 安装包", err)
		return
	}

	fullPath, err := ctl.resolveSafeStoragePath(asset.StoragePath)
	if err != nil {
		response.Fail(c, 404, "本地安装包文件不存在")
		return
	}
	meta, err := apkmeta.ParseFile(fullPath)
	if err != nil {
		response.Fail(c, 422, "解析 APK 失败: "+err.Error())
		return
	}
	response.Success(c, gin.H{
		"asset_id":      asset.ID,
		"file_name":     asset.FileName,
		"package_name":  meta.PackageName,
		"version_name":  meta.VersionName,
		"version_code":  meta.VersionCode,
		"app_name":      meta.AppName,
		"icon_data_url": meta.IconDataURL,
		"suggested_pkg": apkbuilder.DeriveInstallerPackage(meta.PackageName),
	})
}

func parseFormBoolOrDefault(raw string, def bool) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	default:
		return def
	}
}

func normalizeInstallerDefaultLang(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "auto") {
		return "auto"
	}
	if matched := normalizeLandingLangTag(s); matched != "" {
		return matched
	}
	return "auto"
}

// UpdateInstallerPolicy 实时保存安卓安装器控制策略(无需重新打包 APK,已分发安装器下次检查更新立即生效)
// PUT /api/admin/packages/:id/installer/policy
func (ctl *PackageDistController) UpdateInstallerPolicy(c *gin.Context) {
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
		DialogTitle        *string `json:"dialog_title"`
		DialogTitleI18n    *string `json:"dialog_title_i18n"`
		DialogDesc         *string `json:"dialog_desc"`
		DialogDescI18n     *string `json:"dialog_desc_i18n"`
		DialogTemplate     *string `json:"dialog_template"`
		AutoPopup          *bool   `json:"auto_popup"`
		ForceUpdate        *bool   `json:"force_update"`
		AutoLaunch         *bool   `json:"auto_launch"`
		AllowLangSwitch    *bool   `json:"allow_lang_switch"`
		DefaultLang        *string `json:"default_lang"`
		VerifySHA256       *bool   `json:"verify_sha256"`
		TelemetryEnabled   *bool   `json:"telemetry_enabled"`
		CollectFingerprint *bool   `json:"collect_fingerprint"`
		CollectLocation    *bool   `json:"collect_location"`
		LocationMode       *string `json:"location_mode"`
		CollectPhone       *bool   `json:"collect_phone"`
		Channel            *string `json:"channel"`
		UpdateURL          *string `json:"update_url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}

	updates := map[string]any{}
	if req.DialogTitle != nil {
		updates["installer_dialog_title"] = strings.TrimSpace(*req.DialogTitle)
	}
	if req.DialogTitleI18n != nil {
		updates["installer_dialog_title_i18n"] = sanitizeI18nMapJSON(*req.DialogTitleI18n)
	}
	if req.DialogDesc != nil {
		updates["installer_dialog_desc"] = strings.TrimSpace(*req.DialogDesc)
	}
	if req.DialogDescI18n != nil {
		updates["installer_dialog_desc_i18n"] = sanitizeI18nMapJSON(*req.DialogDescI18n)
	}
	if req.DialogTemplate != nil {
		updates["installer_dialog_template"] = normalizeUITemplate(*req.DialogTemplate)
	}
	if req.AutoPopup != nil {
		updates["installer_auto_popup"] = *req.AutoPopup
	}
	if req.ForceUpdate != nil {
		updates["installer_force_update"] = *req.ForceUpdate
	}
	if req.AutoLaunch != nil {
		updates["installer_auto_launch"] = *req.AutoLaunch
	}
	if req.AllowLangSwitch != nil {
		updates["installer_allow_lang_switch"] = *req.AllowLangSwitch
	}
	if req.DefaultLang != nil {
		updates["installer_default_lang"] = normalizeInstallerDefaultLang(*req.DefaultLang)
	}
	if req.VerifySHA256 != nil {
		updates["installer_verify_sha256"] = *req.VerifySHA256
	}
	if req.TelemetryEnabled != nil {
		updates["installer_telemetry_enabled"] = *req.TelemetryEnabled
	}
	if req.CollectFingerprint != nil {
		updates["installer_collect_fingerprint"] = *req.CollectFingerprint
	}
	if req.CollectLocation != nil {
		updates["installer_collect_location"] = *req.CollectLocation
	}
	if req.LocationMode != nil {
		lm := strings.ToLower(strings.TrimSpace(*req.LocationMode))
		if lm != "coarse" {
			lm = "fine"
		}
		updates["installer_location_mode"] = lm
	}
	if req.CollectPhone != nil {
		updates["installer_collect_phone"] = *req.CollectPhone
	}
	if req.Channel != nil {
		updates["installer_channel"] = normalizeChannel(*req.Channel)
	}
	if req.UpdateURL != nil {
		u := strings.TrimSpace(*req.UpdateURL)
		if u != "" && !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
			response.BadRequest(c, "更新检测地址必须以 http:// 或 https:// 开头")
			return
		}
		updates["installer_update_url"] = u
	}

	if len(updates) > 0 {
		if failDB(c, "更新安卓安装器控制策略", ctl.DB.Model(&model.AppDistribution{}).Where("id = ?", app.ID).Updates(updates).Error) {
			return
		}
	}
	_ = ctl.DB.First(&app, app.ID).Error
	response.Success(c, gin.H{"app": app})
}

// GenerateInstaller 生成并 V1+V2 签名安卓安装器 APK
// POST /api/admin/packages/:id/installer/generate
// 支持 multipart/form-data(可同时上传正式版 apk_file 和/或自定义 icon_file)与 application/json
func (ctl *PackageDistController) GenerateInstaller(c *gin.Context) {
	var app model.AppDistribution
	if err := ctl.DB.First(&app, c.Param("id")).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "应用不存在")
			return
		}
		failDB(c, "查询应用分发项目", err)
		return
	}

	var (
		appName            string
		installerPkg       string
		targetPkg          string
		updateURL          string
		dialogTitle        string
		dialogTitleI18n    string
		dialogDesc         string
		dialogDescI18n     string
		dialogTemplate     = normalizeUITemplate(app.InstallerDialogTemplate)
		channel            string
		iconDataURL        string
		sourceAssetID      uint
		alsoPublishRelease bool
		autoPopup          = true
		forceUpdate        = true
		autoLaunch         = true
		allowLangSwitch    = true
		defaultLang        = "auto"
		verifySHA256       = true
		telemetryEnabled   = true
		collectFingerprint = true
		collectLocation    = false
		locationMode       = "fine"
		collectPhone       = false
		iconBytes          []byte
		uploadedAPKPath    string
		uploadedAPKName    string
		uploadedAPKSize    int64
		uploadedAPKSHA256  string
		uploadedAPKMeta    *apkmeta.Meta
	)

	ct := c.ContentType()
	if strings.HasPrefix(ct, "multipart/form-data") {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPackageUploadBytes+16<<20)
		appName = strings.TrimSpace(c.PostForm("app_name"))
		installerPkg = strings.TrimSpace(c.PostForm("installer_package"))
		targetPkg = strings.TrimSpace(c.PostForm("target_package"))
		updateURL = strings.TrimSpace(c.PostForm("update_url"))
		dialogTitle = strings.TrimSpace(c.PostForm("dialog_title"))
		dialogTitleI18n = sanitizeI18nMapJSON(c.PostForm("dialog_title_i18n"))
		dialogDesc = strings.TrimSpace(c.PostForm("dialog_desc"))
		dialogDescI18n = sanitizeI18nMapJSON(c.PostForm("dialog_desc_i18n"))
		if rawTpl := strings.TrimSpace(c.PostForm("dialog_template")); rawTpl != "" {
			dialogTemplate = normalizeUITemplate(rawTpl)
		}
		channel = normalizeChannel(c.PostForm("channel"))
		iconDataURL = strings.TrimSpace(c.PostForm("icon_data_url"))
		if sid, err := strconv.ParseUint(strings.TrimSpace(c.PostForm("source_asset_id")), 10, 64); err == nil {
			sourceAssetID = uint(sid)
		}
		alsoPublishRelease = c.PostForm("also_publish_release") == "true" || c.PostForm("also_publish_release") == "1"
		autoPopup = parseFormBoolOrDefault(c.PostForm("auto_popup"), true)
		forceUpdate = parseFormBoolOrDefault(c.PostForm("force_update"), true)
		autoLaunch = parseFormBoolOrDefault(c.PostForm("auto_launch"), true)
		allowLangSwitch = parseFormBoolOrDefault(c.PostForm("allow_lang_switch"), true)
		defaultLang = normalizeInstallerDefaultLang(c.PostForm("default_lang"))
		verifySHA256 = parseFormBoolOrDefault(c.PostForm("verify_sha256"), true)
		telemetryEnabled = parseFormBoolOrDefault(c.PostForm("telemetry_enabled"), true)
		collectFingerprint = parseFormBoolOrDefault(c.PostForm("collect_fingerprint"), true)
		collectLocation = parseFormBoolOrDefault(c.PostForm("collect_location"), false)
		if strings.EqualFold(strings.TrimSpace(c.PostForm("location_mode")), "coarse") {
			locationMode = "coarse"
		}
		collectPhone = parseFormBoolOrDefault(c.PostForm("collect_phone"), false)

		// 可选自定义图标文件
		if ih, err := c.FormFile("icon_file"); err == nil && ih != nil {
			if ih.Size > 2<<20 {
				response.BadRequest(c, "图标文件不能超过 2 MB")
				return
			}
			f, err := ih.Open()
			if err == nil {
				b, _ := io.ReadAll(io.LimitReader(f, 2<<20))
				_ = f.Close()
				if len(b) > 0 {
					iconBytes = b
				}
			}
		}

		// 可选同时上传正式版 APK
		if ah, err := c.FormFile("apk_file"); err == nil && ah != nil {
			if ah.Size > maxPackageUploadBytes {
				response.BadRequest(c, fmt.Sprintf("正式版 APK 不能超过 %d MB", maxPackageUploadBytes>>20))
				return
			}
			origName := filepath.Base(strings.TrimSpace(ah.Filename))
			if strings.ToLower(filepath.Ext(origName)) != ".apk" {
				response.BadRequest(c, "请上传 .apk 格式的安卓安装包")
				return
			}
			tmp, err := os.CreateTemp("", "demosite-official-*.apk")
			if err != nil {
				response.Fail(c, 500, "创建临时文件失败")
				return
			}
			tmpPath := tmp.Name()
			defer func() {
				if tmpPath != "" {
					_ = os.Remove(tmpPath)
				}
			}()
			src, err := ah.Open()
			if err != nil {
				_ = tmp.Close()
				response.Fail(c, 500, "读取上传 APK 失败")
				return
			}
			hasher := sha256.New()
			n, copyErr := io.Copy(io.MultiWriter(tmp, hasher), io.LimitReader(src, maxPackageUploadBytes+1))
			_ = src.Close()
			_ = tmp.Close()
			if copyErr != nil || n > maxPackageUploadBytes {
				response.Fail(c, 500, "保存上传 APK 失败")
				return
			}
			meta, parseErr := apkmeta.ParseFile(tmpPath)
			if parseErr != nil {
				response.Fail(c, 422, "识别正式版 APK 失败: "+parseErr.Error())
				return
			}
			uploadedAPKMeta = meta
			uploadedAPKPath = tmpPath
			uploadedAPKName = origName
			uploadedAPKSize = n
			uploadedAPKSHA256 = hex.EncodeToString(hasher.Sum(nil))
			if appName == "" && meta.AppName != "" {
				appName = meta.AppName
			}
			if targetPkg == "" && meta.PackageName != "" {
				targetPkg = meta.PackageName
			}
			if len(iconBytes) == 0 && len(meta.IconBytes) > 0 {
				iconBytes = meta.IconBytes
			}
		}
	} else {
		var req struct {
			AppName            string `json:"app_name"`
			InstallerPackage   string `json:"installer_package"`
			TargetPackage      string `json:"target_package"`
			UpdateURL          string `json:"update_url"`
			DialogTitle        string `json:"dialog_title"`
			DialogTitleI18n    string `json:"dialog_title_i18n"`
			DialogDesc         string `json:"dialog_desc"`
			DialogDescI18n     string `json:"dialog_desc_i18n"`
			DialogTemplate     string `json:"dialog_template"`
			Channel            string `json:"channel"`
			IconDataURL        string `json:"icon_data_url"`
			SourceAssetID      uint   `json:"source_asset_id"`
			AutoPopup          *bool  `json:"auto_popup"`
			ForceUpdate        *bool  `json:"force_update"`
			AutoLaunch         *bool  `json:"auto_launch"`
			AllowLangSwitch    *bool  `json:"allow_lang_switch"`
			DefaultLang        string `json:"default_lang"`
			VerifySHA256       *bool  `json:"verify_sha256"`
			TelemetryEnabled   *bool  `json:"telemetry_enabled"`
			CollectFingerprint *bool  `json:"collect_fingerprint"`
			CollectLocation    *bool  `json:"collect_location"`
			LocationMode       string `json:"location_mode"`
			CollectPhone       *bool  `json:"collect_phone"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			response.BadRequest(c, "参数错误")
			return
		}
		appName = strings.TrimSpace(req.AppName)
		installerPkg = strings.TrimSpace(req.InstallerPackage)
		targetPkg = strings.TrimSpace(req.TargetPackage)
		updateURL = strings.TrimSpace(req.UpdateURL)
		dialogTitle = strings.TrimSpace(req.DialogTitle)
		dialogTitleI18n = sanitizeI18nMapJSON(req.DialogTitleI18n)
		dialogDesc = strings.TrimSpace(req.DialogDesc)
		dialogDescI18n = sanitizeI18nMapJSON(req.DialogDescI18n)
		if strings.TrimSpace(req.DialogTemplate) != "" {
			dialogTemplate = normalizeUITemplate(req.DialogTemplate)
		}
		channel = normalizeChannel(req.Channel)
		iconDataURL = strings.TrimSpace(req.IconDataURL)
		sourceAssetID = req.SourceAssetID
		if req.AutoPopup != nil {
			autoPopup = *req.AutoPopup
		}
		if req.ForceUpdate != nil {
			forceUpdate = *req.ForceUpdate
		}
		if req.AutoLaunch != nil {
			autoLaunch = *req.AutoLaunch
		}
		if req.AllowLangSwitch != nil {
			allowLangSwitch = *req.AllowLangSwitch
		}
		defaultLang = normalizeInstallerDefaultLang(req.DefaultLang)
		if req.VerifySHA256 != nil {
			verifySHA256 = *req.VerifySHA256
		}
		if req.TelemetryEnabled != nil {
			telemetryEnabled = *req.TelemetryEnabled
		}
		if req.CollectFingerprint != nil {
			collectFingerprint = *req.CollectFingerprint
		}
		if req.CollectLocation != nil {
			collectLocation = *req.CollectLocation
		}
		if strings.EqualFold(strings.TrimSpace(req.LocationMode), "coarse") {
			locationMode = "coarse"
		}
		if req.CollectPhone != nil {
			collectPhone = *req.CollectPhone
		}
	}

	// 从 icon_data_url 或已有本地 APK 补齐图标
	if len(iconBytes) == 0 && iconDataURL != "" {
		if b, _ := decodeDataURLBytes(iconDataURL); len(b) > 0 {
			iconBytes = b
		}
	}
	if len(iconBytes) == 0 && app.InstallerIconData != "" {
		if b, _ := decodeDataURLBytes(app.InstallerIconData); len(b) > 0 {
			iconBytes = b
		}
	}
	if (len(iconBytes) == 0 || targetPkg == "" || appName == "") && sourceAssetID > 0 {
		var srcAsset model.AppPackageAsset
		if err := ctl.DB.Where("id = ? AND app_id = ? AND storage_type = ?", sourceAssetID, app.ID, "local").First(&srcAsset).Error; err == nil {
			if full, err := ctl.resolveSafeStoragePath(srcAsset.StoragePath); err == nil {
				if meta, err := apkmeta.ParseFile(full); err == nil && meta != nil {
					if appName == "" && meta.AppName != "" {
						appName = meta.AppName
					}
					if targetPkg == "" && meta.PackageName != "" {
						targetPkg = meta.PackageName
					}
					if len(iconBytes) == 0 && len(meta.IconBytes) > 0 {
						iconBytes = meta.IconBytes
					}
				}
			}
		}
	}

	if appName == "" {
		appName = app.Name
	}
	if targetPkg == "" {
		targetPkg = strings.TrimSpace(app.BundleID)
	}
	if installerPkg == "" {
		installerPkg = apkbuilder.DeriveInstallerPackage(targetPkg)
	}
	if updateURL == "" {
		base := packageServerOrigin(c)
		updateURL = fmt.Sprintf("%s/d/%s/latest.json?platform=android&channel=%s", base, url.PathEscape(app.Slug), url.QueryEscape(channel))
	}

	// 若用户勾选了同步发布上传的正式版 APK，先将正式版落盘为 Android 活跃版本
	var publishedAsset *model.AppPackageAsset
	if alsoPublishRelease && uploadedAPKPath != "" && uploadedAPKMeta != nil {
		root, err := ctl.storageRoot()
		if err != nil {
			response.Fail(c, 500, "初始化存储目录失败")
			return
		}
		subDir := strconv.FormatUint(uint64(app.ID), 10)
		if err := os.MkdirAll(filepath.Join(root, subDir), 0755); err != nil {
			response.Fail(c, 500, "创建存储目录失败")
			return
		}
		rb := make([]byte, 8)
		_, _ = rand.Read(rb)
		relPath := filepath.ToSlash(filepath.Join(subDir, fmt.Sprintf("%d_%s.apk", time.Now().Unix(), hex.EncodeToString(rb))))
		finalPath, err := ctl.resolveSafeStoragePath(relPath)
		if err != nil {
			response.Fail(c, 500, "非法存储路径")
			return
		}
		// 复制临时文件到正式存储目录
		if err := copyFileAtomic(uploadedAPKPath, finalPath); err != nil {
			response.Fail(c, 500, "保存正式版 APK 失败: "+err.Error())
			return
		}
		verName := strings.TrimSpace(uploadedAPKMeta.VersionName)
		if verName == "" {
			verName = "1.0.0"
		}
		verCode := uploadedAPKMeta.VersionCode
		if verCode <= 0 {
			verCode = 1
		}
		asset := model.AppPackageAsset{
			AppID:         app.ID,
			Platform:      "android",
			Arch:          "universal",
			Channel:       channel,
			Version:       verName,
			VersionCode:   verCode,
			Changelog:     "通过安卓安装器同步发布",
			StorageType:   "local",
			FileName:      uploadedAPKName,
			StoragePath:   relPath,
			FileSize:      uploadedAPKSize,
			SHA256:        uploadedAPKSHA256,
			MimeType:      "application/vnd.android.package-archive",
			RolloutWeight: 100,
			IsActive:      true,
		}
		if err := ctl.DB.Transaction(func(tx *gorm.DB) error {
			if err := deactivateSiblingAssets(tx, app.ID, "android", "universal", channel, 0); err != nil {
				return err
			}
			return tx.Create(&asset).Error
		}); err != nil {
			ctl.removeLocalFileQuiet(relPath)
			failDB(c, "发布正式版安装包", err)
			return
		}
		publishedAsset = &asset
	}

	// 加载签名身份并纯 Go 构建 V1+V2 签名安装器 APK
	id, err := ctl.installerSigningIdentity()
	if err != nil {
		response.Fail(c, 500, "初始化签名证书失败: "+err.Error())
		return
	}

	// 规整图标以便同时保存预览 DataURL
	savedIconDataURL := ""
	if len(iconBytes) > 0 {
		normPNG, normErr := apkbuilder.NormalizeIconPNG(iconBytes)
		if normErr != nil {
			response.BadRequest(c, "图标处理失败: "+normErr.Error())
			return
		}
		iconBytes = normPNG
		savedIconDataURL = "data:image/png;base64," + base64.StdEncoding.EncodeToString(normPNG)
	}

	// 始终注入应用内置安装遥测地址(/d/:slug/telemetry，复用 updateURL 同源域名确保真机可达)；
	// 无论是否绑定像素任务都会自动记录全量安装明细，若已绑定像素任务则会同步转发归因与 Postback。
	teleOrigin := packageServerOrigin(c)
	if parsedUp, pErr := url.Parse(updateURL); pErr == nil && (parsedUp.Scheme == "http" || parsedUp.Scheme == "https") && parsedUp.Host != "" {
		teleOrigin = parsedUp.Scheme + "://" + parsedUp.Host
	}
	telemetryURL := fmt.Sprintf("%s/d/%s/telemetry", teleOrigin, url.PathEscape(app.Slug))

	buildRes, err := apkbuilder.Build(apkbuilder.Config{
		AppName:            appName,
		InstallerPackage:   installerPkg,
		TargetPackage:      targetPkg,
		UpdateURL:          updateURL,
		TelemetryURL:       telemetryURL,
		DialogTitle:        dialogTitle,
		DialogDesc:         dialogDesc,
		DialogTemplate:     dialogTemplate,
		DialogTitleI18n:    dialogTitleI18n,
		DialogDescI18n:     dialogDescI18n,
		AccessCode:         app.AccessCode,
		IconBytes:          iconBytes,
		AutoPopup:          &autoPopup,
		ForceUpdate:        &forceUpdate,
		AutoLaunch:         &autoLaunch,
		AllowLangSwitch:    &allowLangSwitch,
		DefaultLang:        defaultLang,
		VerifySHA256:       &verifySHA256,
		TelemetryEnabled:   &telemetryEnabled,
		CollectFingerprint: &collectFingerprint,
		CollectLocation:    &collectLocation,
		LocationMode:       locationMode,
		CollectPhone:       &collectPhone,
	}, id)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	// 原子落盘安装器 APK
	root, err := ctl.storageRoot()
	if err != nil {
		response.Fail(c, 500, "初始化存储目录失败")
		return
	}
	subDir := strconv.FormatUint(uint64(app.ID), 10)
	if err := os.MkdirAll(filepath.Join(root, subDir), 0755); err != nil {
		response.Fail(c, 500, "创建存储目录失败")
		return
	}
	rb := make([]byte, 8)
	_, _ = rand.Read(rb)
	relPath := filepath.ToSlash(filepath.Join(subDir, fmt.Sprintf("installer_%d_%s.apk", time.Now().Unix(), hex.EncodeToString(rb))))
	finalPath, err := ctl.resolveSafeStoragePath(relPath)
	if err != nil {
		response.Fail(c, 500, "非法存储路径")
		return
	}
	tmpPath := finalPath + ".tmp"
	if err := os.WriteFile(tmpPath, buildRes.APKBytes, 0644); err != nil {
		response.Fail(c, 500, "写入安装器 APK 失败")
		return
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		response.Fail(c, 500, "落盘安装器 APK 失败")
		return
	}

	oldPath := app.InstallerStoragePath
	now := time.Now()
	dlFileName := fmt.Sprintf("%s-installer.apk", app.Slug)
	if dialogTitle == "" {
		dialogTitle = "发现新版本"
	}
	if dialogDesc == "" {
		dialogDesc = "请下载并安装最新正式版程序"
	}

	updates := map[string]any{
		"installer_enabled":             true,
		"installer_app_name":            appName,
		"installer_package":             installerPkg,
		"installer_target_pkg":          targetPkg,
		"installer_update_url":          updateURL,
		"installer_dialog_title":        dialogTitle,
		"installer_dialog_title_i18n":   dialogTitleI18n,
		"installer_dialog_desc":         dialogDesc,
		"installer_dialog_desc_i18n":    dialogDescI18n,
		"installer_dialog_template":     dialogTemplate,
		"installer_auto_popup":          autoPopup,
		"installer_force_update":        forceUpdate,
		"installer_auto_launch":         autoLaunch,
		"installer_allow_lang_switch":   allowLangSwitch,
		"installer_default_lang":        defaultLang,
		"installer_verify_sha256":       verifySHA256,
		"installer_telemetry_enabled":   telemetryEnabled,
		"installer_collect_fingerprint": collectFingerprint,
		"installer_collect_location":    collectLocation,
		"installer_location_mode":       locationMode,
		"installer_collect_phone":       collectPhone,
		"installer_channel":             channel,
		"installer_file_name":           dlFileName,
		"installer_storage_path":        relPath,
		"installer_file_size":           buildRes.FileSize,
		"installer_sha256":              buildRes.SHA256,
		"installer_icon_data":           savedIconDataURL,
		"installer_built_at":            &now,
	}
	if app.BundleID == "" && targetPkg != "" {
		updates["bundle_id"] = targetPkg
	}

	if err := ctl.DB.Model(&model.AppDistribution{}).Where("id = ?", app.ID).Updates(updates).Error; err != nil {
		ctl.removeLocalFileQuiet(relPath)
		failDB(c, "保存安卓安装器信息", err)
		return
	}
	if oldPath != "" && oldPath != relPath {
		ctl.removeLocalFileQuiet(oldPath)
	}

	_ = ctl.DB.First(&app, app.ID).Error
	response.Success(c, gin.H{
		"app":               app,
		"installer_url":     fmt.Sprintf("%s/d/%s/installer.apk", packageServerOrigin(c), url.PathEscape(app.Slug)),
		"telemetry_enabled": telemetryURL != "",
		"telemetry_url":     telemetryURL,
		"published_asset":   publishedAsset,
	})
}

// DeleteInstaller 删除已生成的安卓安装器 APK
// DELETE /api/admin/packages/:id/installer
func (ctl *PackageDistController) DeleteInstaller(c *gin.Context) {
	var app model.AppDistribution
	if err := ctl.DB.First(&app, c.Param("id")).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "应用不存在")
			return
		}
		failDB(c, "查询应用分发项目", err)
		return
	}
	oldPath := app.InstallerStoragePath
	updates := map[string]any{
		"installer_enabled":      false,
		"installer_file_name":    "",
		"installer_storage_path": "",
		"installer_file_size":    0,
		"installer_sha256":       "",
		"installer_built_at":     nil,
	}
	if failDB(c, "清除安卓安装器", ctl.DB.Model(&model.AppDistribution{}).Where("id = ?", app.ID).Updates(updates).Error) {
		return
	}
	if oldPath != "" {
		ctl.removeLocalFileQuiet(oldPath)
	}
	response.SuccessMsg(c, "已删除安装器")
}

// PublicDownloadInstaller 公开下载已生成的安卓安装器 APK (支持提取码、黑名单、斗篷与 Range 断点续传)
// GET /d/:slug/installer.apk
func (ctl *PackageDistController) PublicDownloadInstaller(c *gin.Context) {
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
	if !app.InstallerEnabled || app.InstallerStoragePath == "" {
		c.String(http.StatusNotFound, "该应用尚未生成安卓安装器")
		return
	}

	fullPath, err := ctl.resolveSafeStoragePath(app.InstallerStoragePath)
	if err != nil {
		c.String(http.StatusNotFound, "安装器文件不存在")
		return
	}
	f, err := os.Open(fullPath)
	if err != nil {
		c.String(http.StatusNotFound, "安装器文件不存在")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		c.String(http.StatusNotFound, "安装器文件不可用")
		return
	}

	dlName := app.InstallerFileName
	if dlName == "" {
		dlName = app.Slug + "-installer.apk"
	}
	if !ctl.chargeInstallerDownloadQuota(c, *app, dlName) {
		return
	}
	c.Header("Content-Disposition", s3client.BuildContentDisposition(dlName))
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Type", "application/vnd.android.package-archive")
	if app.InstallerSHA256 != "" {
		c.Header("ETag", `"`+app.InstallerSHA256+`"`)
	}
	http.ServeContent(c.Writer, c.Request, dlName, st.ModTime(), f)
}

func copyFileAtomic(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()
	tmp := dstPath + ".tmp"
	dst, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmp)
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	if err := os.Rename(tmp, dstPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}
