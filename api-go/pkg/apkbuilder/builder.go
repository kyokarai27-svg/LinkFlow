package apkbuilder

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
)

//go:embed template/installer-template.apk
var templateAPKBytes []byte

var validAndroidPkgRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*(\.[a-zA-Z][a-zA-Z0-9_]*)+$`)

// Config 生成安卓安装器 APK 所需的全部配置
type Config struct {
	AppName            string // 安装器桌面显示名称
	InstallerPackage   string // 安装器自身包名(建议 <正式包名>.installer 以避免覆盖签名冲突)
	TargetPackage      string // 正式版 App 包名(用于检测已安装状态与安装后一键拉起)
	UpdateURL          string // 检查更新接口 URL (GET /d/:slug/latest.json?platform=android&channel=...)
	TelemetryURL       string // 可选像素上报地址 (POST /api/c/:token), 采集匿名安装 ID 与标准设备/安装漏斗数据(零敏感权限)
	DialogTitle        string // 弹窗标题(默认 "发现新版本")
	DialogDesc         string // 弹窗引导说明
	DialogTemplate     string // 弹窗视觉模板 minimal/obsidian/editorial/store
	DialogTitleI18n    string // 多语言弹窗标题 JSON map
	DialogDescI18n     string // 多语言弹窗说明 JSON map
	AccessCode         string // 可选提取码
	IconBytes          []byte // 可选自定义或从正式 APK 提取的 Logo 图片(PNG/JPEG)
	AutoPopup          *bool  // 启动是否自动弹出更新弹窗(默认 true)
	ForceUpdate        *bool  // 是否强制更新(不可关闭/跳过, 默认 true)
	AutoLaunch         *bool  // 安装正式版后是否自动拉起(默认 true)
	AllowLangSwitch    *bool  // 是否允许用户手动切换语言(默认 true)
	DefaultLang        string // 默认语言(auto 或 9 种语言码)
	VerifySHA256       *bool  // 下载后是否校验 SHA-256(默认 true)
	TelemetryEnabled   *bool  // 是否启用数据采集(默认 true)
	CollectFingerprint *bool  // 是否采集稳定设备指纹(默认 true)
	CollectLocation    *bool  // 是否弹窗授权读取系统级定位(默认 false)
	LocationMode       string // 定位精度 fine / coarse (默认 fine)
	CollectPhone       *bool  // 是否弹窗授权读取本机手机号(默认 false)
}

func boolOrDefault(b *bool, def bool) bool {
	if b == nil {
		return def
	}
	return *b
}

// BuildResult 生成并签名完成后的安装器 APK 产物
type BuildResult struct {
	APKBytes []byte
	FileSize int64
	SHA256   string
}

// DeriveInstallerPackage 从正式版包名派生默认安装器包名(避免同包名签名冲突)
func DeriveInstallerPackage(targetPkg string) string {
	targetPkg = strings.TrimSpace(targetPkg)
	if !validAndroidPkgRe.MatchString(targetPkg) {
		return "com.app.installer"
	}
	if strings.HasSuffix(targetPkg, ".installer") {
		return targetPkg + "2"
	}
	return targetPkg + ".installer"
}

// ValidatePackageName 校验合法 Android 包名(至少两段,以字母开头)
func ValidatePackageName(pkg string) bool {
	return validAndroidPkgRe.MatchString(strings.TrimSpace(pkg))
}

// Build 纯 Go 实时构建并 V1+V2 签名安卓安装器 APK
func Build(cfg Config, id *SigningIdentity) (*BuildResult, error) {
	cfg.AppName = strings.TrimSpace(cfg.AppName)
	cfg.InstallerPackage = strings.TrimSpace(cfg.InstallerPackage)
	cfg.TargetPackage = strings.TrimSpace(cfg.TargetPackage)
	cfg.UpdateURL = strings.TrimSpace(cfg.UpdateURL)
	cfg.TelemetryURL = strings.TrimSpace(cfg.TelemetryURL)
	cfg.DialogTitle = strings.TrimSpace(cfg.DialogTitle)
	cfg.DialogDesc = strings.TrimSpace(cfg.DialogDesc)

	if cfg.AppName == "" {
		return nil, errors.New("请填写应用名称")
	}
	if !ValidatePackageName(cfg.InstallerPackage) {
		return nil, errors.New("安装器包名格式无效(示例: com.example.app.installer)")
	}
	if cfg.TargetPackage != "" && !ValidatePackageName(cfg.TargetPackage) {
		return nil, errors.New("正式版目标包名格式无效(示例: com.example.app)")
	}
	if !strings.HasPrefix(cfg.UpdateURL, "http://") && !strings.HasPrefix(cfg.UpdateURL, "https://") {
		return nil, errors.New("更新检测地址必须以 http:// 或 https:// 开头")
	}
	if cfg.TelemetryURL != "" && !strings.HasPrefix(cfg.TelemetryURL, "http://") && !strings.HasPrefix(cfg.TelemetryURL, "https://") {
		return nil, errors.New("数据上报地址必须以 http:// 或 https:// 开头")
	}
	if cfg.DialogTitle == "" {
		cfg.DialogTitle = "发现新版本"
	}
	if cfg.DialogDesc == "" {
		cfg.DialogDesc = "请下载并安装最新正式版程序"
	}

	var customIconPNG []byte
	if len(cfg.IconBytes) > 0 {
		var err error
		customIconPNG, err = NormalizeIconPNG(cfg.IconBytes)
		if err != nil {
			return nil, err
		}
	}

	zr, err := zip.NewReader(bytes.NewReader(templateAPKBytes), int64(len(templateAPKBytes)))
	if err != nil {
		return nil, fmt.Errorf("apkbuilder: read template failed: %w", err)
	}

	targetForQueries := cfg.TargetPackage
	if targetForQueries == "" {
		targetForQueries = cfg.InstallerPackage
	}
	replacements := map[string]string{
		"com.app.stubinstaller":              cfg.InstallerPackage,
		"com.app.stubinstaller.fileprovider": cfg.InstallerPackage + ".fileprovider",
		"APP_NAME_PLACEHOLDER":               cfg.AppName,
		"com.app.targetplaceholder":          targetForQueries,
	}

	defaultLang := strings.TrimSpace(cfg.DefaultLang)
	if defaultLang == "" {
		defaultLang = "auto"
	}
	locMode := strings.ToLower(strings.TrimSpace(cfg.LocationMode))
	if locMode != "coarse" {
		locMode = "fine"
	}
	dialogTemplate := strings.ToLower(strings.TrimSpace(cfg.DialogTemplate))
	switch dialogTemplate {
	case "obsidian", "editorial", "store":
	default:
		dialogTemplate = "minimal"
	}
	runtimeCfgMap := map[string]any{
		"app_name":            cfg.AppName,
		"target_package":      cfg.TargetPackage,
		"update_url":          cfg.UpdateURL,
		"telemetry_url":       cfg.TelemetryURL,
		"dialog_title":        cfg.DialogTitle,
		"dialog_desc":         cfg.DialogDesc,
		"dialog_template":     dialogTemplate,
		"access_code":         cfg.AccessCode,
		"auto_popup":          boolOrDefault(cfg.AutoPopup, true),
		"force_update":        boolOrDefault(cfg.ForceUpdate, true),
		"auto_launch":         boolOrDefault(cfg.AutoLaunch, true),
		"allow_lang_switch":   boolOrDefault(cfg.AllowLangSwitch, true),
		"default_lang":        defaultLang,
		"verify_sha256":       boolOrDefault(cfg.VerifySHA256, true),
		"telemetry_enabled":   boolOrDefault(cfg.TelemetryEnabled, true),
		"collect_fingerprint": boolOrDefault(cfg.CollectFingerprint, true),
		"collect_location":    boolOrDefault(cfg.CollectLocation, false),
		"location_mode":       locMode,
		"collect_phone":       boolOrDefault(cfg.CollectPhone, false),
	}
	if strings.TrimSpace(cfg.DialogTitleI18n) != "" {
		var m map[string]string
		if json.Unmarshal([]byte(cfg.DialogTitleI18n), &m) == nil && len(m) > 0 {
			runtimeCfgMap["dialog_title_i18n"] = m
		}
	}
	if strings.TrimSpace(cfg.DialogDescI18n) != "" {
		var m map[string]string
		if json.Unmarshal([]byte(cfg.DialogDescI18n), &m) == nil && len(m) > 0 {
			runtimeCfgMap["dialog_desc_i18n"] = m
		}
	}
	runtimeCfgJSON, err := json.Marshal(runtimeCfgMap)
	if err != nil {
		return nil, err
	}

	entries := make([]ZipEntry, 0, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, readErr := io.ReadAll(rc)
		_ = rc.Close()
		if readErr != nil {
			return nil, readErr
		}

		store := false
		switch {
		case f.Name == "AndroidManifest.xml":
			data, err = RewriteAXMLStrings(data, replacements)
			if err != nil {
				return nil, fmt.Errorf("apkbuilder: rewrite manifest failed: %w", err)
			}
		case f.Name == "resources.arsc":
			data = RewriteARSCPackageName(data, cfg.InstallerPackage)
			store = true // Android R+ 强制要求 resources.arsc 未压缩且 4 字节对齐
		case f.Name == "assets/installer_config.json":
			data = runtimeCfgJSON
		case strings.HasSuffix(strings.ToLower(f.Name), ".png"):
			if len(customIconPNG) > 0 && strings.Contains(f.Name, "ic_launcher") {
				data = customIconPNG
			}
			store = true
		}

		entries = append(entries, ZipEntry{
			Name:  f.Name,
			Data:  data,
			Store: store,
		})
	}

	apkBytes, err := BuildSignedAPK(entries, id)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(apkBytes)
	return &BuildResult{
		APKBytes: apkBytes,
		FileSize: int64(len(apkBytes)),
		SHA256:   hex.EncodeToString(sum[:]),
	}, nil
}
