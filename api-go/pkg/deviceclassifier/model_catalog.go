package deviceclassifier

import (
	"math"
	"regexp"
	"strings"
)

// ClientHints 汇总来自 HTTP Sec-CH-UA-* 请求头或前端 JS navigator.userAgentData.getHighEntropyValues 的设备信号。
// 用于突破 Android Chrome 110+ UA 冻结("Linux; Android 10; K")以及辅助 iOS 屏幕+DPR 机型推断。
type ClientHints struct {
	Model           string  // Sec-CH-UA-Model 或 userAgentData.model (如 "V2437", "CPH2381", "SM-A236E")
	Platform        string  // Sec-CH-UA-Platform (如 "Android", "iOS", "Windows", "macOS")
	PlatformVersion string  // Sec-CH-UA-Platform-Version (如 "14.0.0", "16.0.0")
	Mobile          string  // Sec-CH-UA-Mobile ("?1" / "?0")
	Arch            string  // Sec-CH-UA-Arch (如 "arm", "x86")
	BrandHint       string  // 可选显式厂商提示 (来自安卓安装器 Build.BRAND 或前端透传)
	ScreenWidth     int     // 可选逻辑屏幕宽(辅助 iPhone 机型推断)
	ScreenHeight    int     // 可选逻辑屏幕高
	DPR             float64 // 可选 devicePixelRatio
}

// ParseHeaderHints 从 HTTP 请求头解析标准 User-Agent Client Hints。
func ParseHeaderHints(getHeader func(string) string) ClientHints {
	if getHeader == nil {
		return ClientHints{}
	}
	return ClientHints{
		Model:           unquoteCH(getHeader("Sec-CH-UA-Model")),
		Platform:        unquoteCH(getHeader("Sec-CH-UA-Platform")),
		PlatformVersion: unquoteCH(getHeader("Sec-CH-UA-Platform-Version")),
		Mobile:          strings.TrimSpace(getHeader("Sec-CH-UA-Mobile")),
		Arch:            unquoteCH(getHeader("Sec-CH-UA-Arch")),
	}
}

func unquoteCH(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	return strings.TrimSpace(s)
}

var (
	reXiaomiCode    = regexp.MustCompile(`^2[0-9]{3}[0-9A-Z]{4,7}[IGCE]?$`)
	reAndroidToken  = regexp.MustCompile(`(?i)Android\s+([0-9]+(?:\.[0-9]+)*)`)
	reIOSToken      = regexp.MustCompile(`(?i)(?:CPU\s+(?:iPhone\s+)?OS|iPhone\s+OS)\s+([0-9]+(?:_[0-9]+)*)`)
	reSafeCHToken   = regexp.MustCompile(`^[A-Za-z0-9 ._+/,\-()]+$`)
	reCHPlatformVer = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,4}){0,3}$`)
)

func truncStr(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if maxRunes <= 0 || len(s) <= maxRunes {
		return s
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes])
}

func sanitizeCHField(raw string, maxLen int) string {
	s := unquoteCH(raw)
	if s == "" {
		return ""
	}
	if len(s) > maxLen {
		s = s[:maxLen]
	}
	s = strings.TrimSpace(s)
	if s == "" || !reSafeCHToken.MatchString(s) {
		return ""
	}
	return s
}

func normalizeCHPlatform(raw string) string {
	s := sanitizeCHField(raw, 32)
	if s == "" {
		return ""
	}
	switch strings.ToLower(s) {
	case "android":
		return "Android"
	case "ios", "ipados", "ipad os", "iphone os":
		return "iOS"
	case "windows", "win32", "win64":
		return "Windows"
	case "macos", "mac os", "mac os x", "osx", "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	case "chrome os", "chromeos", "chromium os":
		return "Chrome OS"
	case "harmonyos", "openharmony":
		return "HarmonyOS"
	default:
		return ""
	}
}

func sanitizeCHPlatformVersion(raw string) string {
	s := sanitizeCHField(raw, 24)
	if s == "" || !reCHPlatformVer.MatchString(s) {
		return ""
	}
	return s
}

// SanitizeHints 对不可信外部请求头 / JSON meta 的 ClientHints 做严格白名单字符集、平台枚举与版本号正则校验，
// 防止严格 MySQL 超列宽报错，或借合法 Model + 随机 PlatformVersion/Platform 膨胀指纹库与污染 by_os。
func SanitizeHints(h ClientHints) ClientHints {
	out := ClientHints{
		Model:           sanitizeCHField(h.Model, 64),
		Platform:        normalizeCHPlatform(h.Platform),
		PlatformVersion: sanitizeCHPlatformVersion(h.PlatformVersion),
		Mobile:          strings.TrimSpace(h.Mobile),
		Arch:            sanitizeCHField(h.Arch, 24),
		BrandHint:       sanitizeCHField(h.BrandHint, 48),
		ScreenWidth:     h.ScreenWidth,
		ScreenHeight:    h.ScreenHeight,
		DPR:             h.DPR,
	}
	if out.Mobile != "?1" && out.Mobile != "?0" {
		out.Mobile = ""
	}
	if out.Model == "K" || strings.EqualFold(out.Model, "unknown") {
		out.Model = ""
	}
	return out
}

// IsRecognizedModel 判断外部传入的型号是否命中官方设备库 / 444 词典 / 确定性品牌规则，
// 用于阻断随机伪造的 Sec-CH-UA-Model 无限膨胀 device_fingerprints 表与 L1 缓存。
func IsRecognizedModel(modelCode string) bool {
	m := sanitizeCHField(modelCode, 64)
	if m == "" || m == "K" {
		return false
	}
	if _, _, _, _, ok := lookupPlayCatalog(m); ok {
		return true
	}
	if _, ok := lookupMarketingInfo(m); ok {
		return true
	}
	if _, _, _, ok := ResolveBrandFromModel(m); ok {
		return true
	}
	return false
}

// NormalizeBrand 统一各渠道上报的厂商名称大小写。
func NormalizeBrand(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "unknown") {
		return ""
	}
	switch strings.ToLower(s) {
	case "vivo", "iqoo", "jovi":
		return "vivo"
	case "xiaomi", "redmi", "poco":
		return "Xiaomi"
	case "motorola", "moto":
		return "Motorola"
	case "oppo":
		return "OPPO"
	case "oneplus":
		return "OnePlus"
	case "samsung":
		return "Samsung"
	case "realme":
		return "realme"
	case "infinix":
		return "Infinix"
	case "nothing", "cmf", "cmf by nothing":
		return "Nothing"
	case "aiplus", "ai+":
		return "AIPLUS"
	case "lava":
		return "Lava"
	case "tecno":
		return "TECNO"
	case "hmd", "hmd global", "nokia":
		return "HMD Global"
	case "google":
		return "Google"
	case "lenovo":
		return "Lenovo"
	case "itel":
		return "itel"
	case "honor":
		return "HONOR"
	case "huawei":
		return "Huawei"
	case "apple":
		return "Apple"
	case "asus":
		return "ASUS"
	case "sony":
		return "Sony"
	case "tcl":
		return "TCL"
	case "acer":
		return "Acer"
	case "acerpure":
		return "Acerpure"
	case "redroid":
		return "redroid"
	default:
		return s
	}
}

// ResolveBrandFromModel 离线 O(1) + 规则引擎：由型号代号精确反查厂商与设备分类。
// 1. 优先命中内置 444 款真实海外设备词典（精准区分 OnePlus CPH* 与 OPPO CPH*、vivo I2*/V2*、Nothing A0* 等）；
// 2. 未命中的新机型回落确定性前缀/正则规则（覆盖 Samsung/Xiaomi/vivo/OPPO/OnePlus/realme/Motorola/Pixel/Infinix/TECNO/Lava/HMD/HONOR/Huawei/Lenovo/Apple 等）。
func ResolveBrandFromModel(modelCode string) (brand, canonicalModel, category string, ok bool) {
	m := strings.TrimSpace(modelCode)
	if m == "" || m == "K" || strings.EqualFold(m, "unknown") {
		return "", "", "", false
	}
	upper := strings.ToUpper(m)

	if entry, hit := exactModelCatalog[upper]; hit {
		return entry.Brand, entry.Model, entry.Category, true
	}

	// Deterministic brand rules for unseen models
	switch {
	case strings.HasPrefix(upper, "SM-") || strings.HasPrefix(upper, "SC-") || strings.HasPrefix(upper, "GT-") || strings.HasPrefix(upper, "SCH-") || strings.HasPrefix(upper, "SGH-") || strings.HasPrefix(upper, "SAMSUNG "):
		cat := "phone"
		if strings.HasPrefix(upper, "SM-T") || strings.HasPrefix(upper, "SM-X") || strings.HasPrefix(upper, "SM-P") {
			cat = "tablet"
		}
		return "Samsung", m, cat, true

	case strings.HasPrefix(upper, "RMX") || strings.HasPrefix(upper, "REALME "):
		return "realme", m, "phone", true

	case strings.HasPrefix(upper, "PIXEL "):
		return "Google", "Pixel " + strings.TrimSpace(m[6:]), "phone", true

	case strings.HasPrefix(upper, "MOTO ") || strings.HasPrefix(upper, "MOTOROLA ") || strings.HasPrefix(upper, "XT"):
		return "Motorola", m, "phone", true

	case strings.HasPrefix(upper, "TECNO "):
		return "TECNO", m, "phone", true

	case strings.HasPrefix(upper, "INFINIX ") || (strings.HasPrefix(upper, "X6") && len(upper) >= 5 && len(upper) <= 7):
		return "Infinix", m, "phone", true

	case strings.HasPrefix(upper, "ITEL "):
		return "itel", m, "phone", true

	case strings.HasPrefix(upper, "LAVA ") || strings.HasPrefix(upper, "LXX") || strings.HasPrefix(upper, "LZG") || strings.HasPrefix(upper, "LZX"):
		return "Lava", m, "phone", true

	case strings.HasPrefix(upper, "AI+ "):
		return "AIPLUS", m, "phone", true

	case strings.HasPrefix(upper, "HMD ") || strings.HasPrefix(upper, "NOKIA ") || strings.HasPrefix(upper, "TA-"):
		return "HMD Global", m, "phone", true

	case strings.HasPrefix(upper, "NOTHING ") || strings.HasPrefix(upper, "AIN0"):
		return "Nothing", m, "phone", true

	case strings.HasPrefix(upper, "ONEPLUS ") || strings.HasPrefix(upper, "LE2") || strings.HasPrefix(upper, "NE2") || strings.HasPrefix(upper, "KB2") || strings.HasPrefix(upper, "DN2") || strings.HasPrefix(upper, "IN2") || strings.HasPrefix(upper, "BE2") || strings.HasPrefix(upper, "AC2") || strings.HasPrefix(upper, "MT2") || strings.HasPrefix(upper, "GM19") || strings.HasPrefix(upper, "HD19"):
		return "OnePlus", m, "phone", true

	case strings.HasPrefix(upper, "CPH") || strings.HasPrefix(upper, "OPPO ") || strings.HasPrefix(upper, "PG") || strings.HasPrefix(upper, "PE") || strings.HasPrefix(upper, "PF") || strings.HasPrefix(upper, "PH") || strings.HasPrefix(upper, "PK"):
		if len(upper) >= 6 || strings.HasPrefix(upper, "OPPO ") || strings.HasPrefix(upper, "CPH") {
			return "OPPO", m, "phone", true
		}

	case strings.HasPrefix(upper, "VIVO ") || ((strings.HasPrefix(upper, "V2") || strings.HasPrefix(upper, "V1") || strings.HasPrefix(upper, "I2") || strings.HasPrefix(upper, "PD2")) && len(upper) >= 5 && len(upper) <= 8):
		cm := m
		if strings.HasPrefix(upper, "VIVO ") {
			cm = "vivo " + strings.TrimSpace(m[5:])
		}
		return "vivo", cm, "phone", true

	case strings.HasPrefix(upper, "REDMI ") || strings.HasPrefix(upper, "POCO ") || strings.HasPrefix(upper, "XIAOMI ") || strings.HasPrefix(upper, "MI ") || strings.HasPrefix(upper, "M20") || strings.HasPrefix(upper, "M21") || reXiaomiCode.MatchString(upper):
		return "Xiaomi", m, "phone", true

	case strings.HasPrefix(upper, "HONOR ") || strings.HasSuffix(upper, "-NX1") || strings.HasPrefix(upper, "ALI-") || strings.HasPrefix(upper, "CRT-") || strings.HasPrefix(upper, "FNE-") || strings.HasPrefix(upper, "PGT-") || strings.HasPrefix(upper, "REA-") || strings.HasPrefix(upper, "RMO-") || strings.HasPrefix(upper, "VER-"):
		return "HONOR", m, "phone", true

	case strings.HasPrefix(upper, "HUAWEI ") || strings.HasPrefix(upper, "ELS-") || strings.HasPrefix(upper, "ANA-") || strings.HasPrefix(upper, "NOH-") || strings.HasPrefix(upper, "JAD-") || strings.HasPrefix(upper, "CET-") || strings.HasPrefix(upper, "ALN-") || strings.HasPrefix(upper, "BRA-"):
		return "Huawei", m, "phone", true

	case strings.HasPrefix(upper, "LENOVO ") || strings.HasPrefix(upper, "TB3") || strings.HasPrefix(upper, "TB-"):
		return "Lenovo", m, "tablet", true

	case strings.HasPrefix(upper, "KF") && len(upper) >= 5 && len(upper) <= 8:
		return "Amazon", "Fire Tablet " + upper, "tablet", true

	case strings.HasPrefix(upper, "ASUS_") || strings.HasPrefix(upper, "AI2"):
		return "ASUS", m, "phone", true

	case strings.HasPrefix(upper, "SONY ") || strings.HasPrefix(upper, "XQ-"):
		return "Sony", m, "phone", true

	case strings.HasPrefix(upper, "LG-") || strings.HasPrefix(upper, "LM-"):
		return "LG", m, "phone", true

	case strings.HasPrefix(upper, "ZTE ") || strings.HasPrefix(upper, "BLADE "):
		return "ZTE", m, "phone", true

	case strings.HasPrefix(upper, "REDROID"):
		return "redroid", m, "phone", true

	case strings.HasPrefix(upper, "IPHONE"):
		return "Apple", m, "phone", true

	case strings.HasPrefix(upper, "IPAD"):
		return "Apple", m, "tablet", true
	}

	return "", m, "", false
}

// InferIOSModel 基于逻辑屏幕分辨率 + DPR 推断 iPhone 机型区间（用于 Safari/iOS WebView 无型号 UA 补全）。
func InferIOSModel(screenW, screenH int, dpr float64) string {
	if screenW <= 0 || screenH <= 0 {
		return ""
	}
	w, h := screenW, screenH
	if w > h {
		w, h = h, w
	}
	scale := int(math.Round(dpr))
	if scale <= 0 {
		scale = 3
	}
	switch {
	case w == 440 && h == 956:
		return "iPhone 16 Pro Max"
	case w == 402 && h == 874:
		return "iPhone 16 Pro"
	case w == 430 && h == 932:
		return "iPhone 14/15/16 Plus/Pro Max"
	case w == 393 && h == 852:
		return "iPhone 14 Pro / 15 / 16"
	case w == 428 && h == 926:
		return "iPhone 12/13 Pro Max / 14 Plus"
	case w == 390 && h == 844:
		return "iPhone 12 / 13 / 14"
	case w == 375 && h == 812:
		return "iPhone X / XS / 11 Pro / mini"
	case w == 414 && h == 896 && scale >= 3:
		return "iPhone XS Max / 11 Pro Max"
	case w == 414 && h == 896:
		return "iPhone XR / 11"
	case w == 414 && h == 736:
		return "iPhone 6/7/8 Plus"
	case w == 375 && h == 667:
		return "iPhone SE / 6 / 7 / 8"
	default:
		return ""
	}
}

// ExtractModelFromUA 从传统或 WebView User-Agent 中提取原始型号代号与系统版本。
// 自动过滤 Chrome UA 冻结占位符 "K" 和 WebView 标记 "wv"。
func ExtractModelFromUA(ua string) (modelCode, osName, osVer string) {
	ua = strings.TrimSpace(ua)
	if ua == "" {
		return "", "", ""
	}
	if m := reAndroidToken.FindStringSubmatch(ua); len(m) > 1 {
		osName = "Android"
		osVer = cleanOSVersion(m[1])
	} else if m := reIOSToken.FindStringSubmatch(ua); len(m) > 1 {
		osName = "iOS"
		osVer = cleanOSVersion(strings.ReplaceAll(m[1], "_", "."))
	}

	start := strings.IndexByte(ua, '(')
	if start < 0 {
		return "", osName, osVer
	}
	rest := ua[start+1:]
	end := strings.IndexByte(rest, ')')
	if end < 0 {
		return "", osName, osVer
	}
	inside := rest[:end]
	if osName == "Android" {
		parts := strings.Split(inside, ";")
		for i := len(parts) - 1; i >= 0; i-- {
			tok := strings.TrimSpace(parts[i])
			if tok == "" || tok == "wv" || tok == "K" || tok == "U" || tok == "Mobile" {
				continue
			}
			low := strings.ToLower(tok)
			if low == "linux" || strings.HasPrefix(low, "android") || strings.HasPrefix(low, "harmonyos") ||
				len(tok) <= 2 || (len(tok) == 5 && (tok[2] == '-' || tok[2] == '_')) {
				continue
			}
			if idx := strings.Index(tok, "Build/"); idx >= 0 {
				tok = strings.TrimSpace(tok[:idx])
			}
			if tok != "" && tok != "K" && tok != "wv" {
				modelCode = tok
				break
			}
		}
	}
	return modelCode, osName, osVer
}

func cleanOSVersion(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "0.0.0" || s == "0" {
		return ""
	}
	for strings.HasSuffix(s, ".0") && strings.Count(s, ".") >= 1 {
		trimmed := strings.TrimSuffix(s, ".0")
		if trimmed == "" {
			break
		}
		s = trimmed
	}
	return s
}

func formatDeviceName(brand, model string) string {
	b := strings.TrimSpace(brand)
	m := strings.TrimSpace(model)
	if b == "" {
		return m
	}
	if m == "" {
		return b
	}
	lowB := strings.ToLower(b)
	lowM := strings.ToLower(m)
	if strings.HasPrefix(lowM, lowB+" ") || strings.EqualFold(b, m) {
		return m
	}
	// 防止父子品牌拼接出 "OPPO realme C51" / "Nothing CMF by Nothing ..." 等重名
	for _, sub := range []string{
		"realme ", "redmi ", "poco ", "iqoo ", "jovi ", "cmf ", "oneplus ",
		"oppo ", "vivo ", "xiaomi ", "samsung ", "motorola ", "lenovo ",
		"nothing ", "honor ", "huawei ", "infinix ", "tecno ", "itel ",
		"lava ", "acer ", "acerpure ", "nokia ", "hmd ", "pixel ",
	} {
		if strings.HasPrefix(lowM, sub) {
			return m
		}
	}
	if strings.EqualFold(b, "Motorola") && strings.HasPrefix(lowM, "moto ") {
		return "Motorola " + m
	}
	if strings.EqualFold(b, "AIPLUS") && strings.HasPrefix(strings.ToUpper(m), "AI+ ") {
		return m
	}
	if strings.EqualFold(b, "Apple") && (strings.HasPrefix(m, "iPhone") || strings.HasPrefix(m, "iPad")) {
		return m
	}
	return b + " " + m
}

// ExtractFingerprintWithHints 在普通 UA 指纹基础上融入 Client Hints 真实型号与系统版本，
// 防止 Chrome UA 冻结后所有 Android 设备都折叠成同一个 "Linux; Android 10" 指纹。
// 严格限制输出长度 <= 480（适配 device_fingerprints.fingerprint varchar(500)），且拒绝把随机伪造的
// 不可识别型号拼入指纹导致表与 L1 缓存膨胀。
func ExtractFingerprintWithHints(ua string, hints ClientHints) string {
	hints = SanitizeHints(hints)
	base := truncStr(ExtractFingerprint(ua), 480)
	m := hints.Model
	if m == "" || !IsRecognizedModel(m) {
		return base
	}
	if base != "" && strings.Contains(strings.ToLower(base), strings.ToLower(m)) {
		return base
	}
	osVer := cleanOSVersion(hints.PlatformVersion)
	plat := hints.Platform
	if plat == "" && strings.Contains(strings.ToLower(ua), "android") {
		plat = "Android"
	}
	if strings.EqualFold(plat, "Android") {
		if osVer != "" {
			return truncStr("Linux; Android "+osVer+"; "+m, 480)
		}
		return truncStr("Linux; Android; "+m, 480)
	}
	if base != "" {
		return truncStr(base+"; "+m, 480)
	}
	return truncStr(m, 480)
}

// Resolve 使用离线 45k Google Play 官方库 + 444 机型词典 + 前缀规则 + Client Hints + iOS 屏幕推断，0ms 同步解析设备厂商与型号。
func Resolve(ua string, hints ClientHints) LookupResult {
	hints = SanitizeHints(hints)
	fp := ExtractFingerprintWithHints(ua, hints)
	uaModel, uaOS, uaOSVer := ExtractModelFromUA(ua)
	uaModel = sanitizeCHField(uaModel, 64)

	// 1. 优先采用 Client Hints 提供的真实型号与系统版本（不受 Chrome Android 10; K 冻结影响）
	modelCode := strings.TrimSpace(hints.Model)
	if modelCode == "" || modelCode == "K" {
		modelCode = uaModel
	}
	osName := strings.TrimSpace(hints.Platform)
	if osName == "" {
		osName = uaOS
	}
	osVer := cleanOSVersion(hints.PlatformVersion)
	if osVer == "" {
		osVer = uaOSVer
	}

	brand := NormalizeBrand(hints.BrandHint)
	cat := ""
	canonicalModel := modelCode
	deviceName := ""
	releaseYear := 0
	confidence := 0

	// 0. 检查 Apple 原生硬件标识符（如 iPhone17,1 / iPhone18,3 / iPad14,5）
	if appleHW := extractAppleHardwareID(ua); appleHW != "" {
		if mi, ok := lookupMarketingInfo(appleHW); ok {
			brand = mi.Brand
			canonicalModel = appleHW
			deviceName = mi.DeviceName
			cat = mi.Category
			releaseYear = mi.ReleaseYear
			osName = "iOS"
			confidence = 98
		}
	}

	if modelCode != "" && deviceName == "" {
		// 1. 先检查 444 款权威 Excel 精确词典，锁定权威品牌与规范型号（确保与 SeedCatalogModels 100% 一致，不被 Play 跨品牌条目改写）
		exactEntry, exactOK := exactModelCatalog[strings.ToUpper(strings.TrimSpace(modelCode))]
		if exactOK {
			if brand == "" {
				brand = exactEntry.Brand
			}
			canonicalModel = exactEntry.Model
			cat = exactEntry.Category
		}

		// 2. 查询 Google Play 官方 45,000+ 认证设备库与精选商业机型库，复用真实销售产品名
		playBrand, playMkt, playDevName, playCat, playHasRealName, playOK := lookupPlayCatalogRaw(modelCode)
		curated, curatedOK := lookupMarketingInfo(modelCode)

		if curatedOK {
			releaseYear = curated.ReleaseYear
		}
		if playOK && playHasRealName {
			if brand == "" {
				brand = playBrand
			}
			if exactOK {
				// 权威 Excel 命中时保留权威品牌，同时复用 Play 真实销售产品名（禁止父子品牌重名）
				deviceName = formatDeviceName(brand, playMkt)
			} else {
				deviceName = playDevName
			}
			if cat == "" {
				cat = playCat
			}
			confidence = 97
		} else if curatedOK {
			if brand == "" {
				brand = curated.Brand
			}
			deviceName = curated.DeviceName
			if cat == "" {
				cat = curated.Category
			}
			confidence = 96
		} else if playOK {
			if brand == "" {
				brand = playBrand
			}
			if cat == "" {
				cat = playCat
			}
			confidence = 94
		}

		// 3. 兜底规则（未命中精确词典与 Play 时的前缀/正则品牌识别）
		if exactOK {
			if confidence == 0 {
				confidence = 95
			}
		} else if b, cm, c, ok := ResolveBrandFromModel(modelCode); ok {
			if brand == "" {
				brand = b
			}
			if canonicalModel == "" {
				canonicalModel = cm
			}
			if cat == "" {
				cat = c
			}
			if confidence == 0 {
				confidence = 94
			}
		} else if brand != "" && confidence == 0 {
			cat = "phone"
			confidence = 88
		}
	}

	lowUA := strings.ToLower(ua)
	// 1.5 已知爬虫/自动化探针识别（避免把爬虫长期留在 unknown）
	if brand == "" && canonicalModel == "" {
		if botName := detectKnownBot(lowUA); botName != "" {
			return LookupResult{
				Found:       true,
				Fingerprint: fp,
				Category:    "bot",
				OS:          osName,
				OSVersion:   osVer,
				Brand:       "Bot",
				Model:       botName,
				DeviceName:  botName,
				Confidence:  90,
			}
		}
	}

	// 2. iOS / iPadOS 设备：通过屏幕分辨率 + DPR 推断 iPhone 机型
	if (strings.Contains(lowUA, "iphone") || strings.Contains(lowUA, "ipad") || strings.EqualFold(osName, "iOS")) && brand == "" {
		brand = "Apple"
		osName = "iOS"
		if strings.Contains(lowUA, "ipad") {
			cat = "tablet"
			canonicalModel = "iPad"
			confidence = 85
		} else {
			cat = "phone"
			inferred := InferIOSModel(hints.ScreenWidth, hints.ScreenHeight, hints.DPR)
			if inferred != "" {
				canonicalModel = inferred
				confidence = 82
			} else {
				canonicalModel = "iPhone"
				confidence = 75
			}
		}
	}

	// 3. 桌面端兜底（避免桌面浏览器在设备指纹库一直显示未知）
	if brand == "" && canonicalModel == "" {
		switch {
		case strings.Contains(lowUA, "macintosh") || strings.EqualFold(osName, "macOS"):
			brand = "Apple"
			canonicalModel = "Mac"
			osName = "macOS"
			cat = "desktop"
			confidence = 80
		case strings.Contains(lowUA, "windows") || strings.EqualFold(osName, "Windows"):
			osName = "Windows"
			cat = "desktop"
			canonicalModel = "Windows PC"
			confidence = 75
		case !strings.Contains(lowUA, "android") && (strings.Contains(lowUA, "x11; linux") || strings.Contains(lowUA, "linux x86_64") || strings.Contains(lowUA, "ubuntu")):
			osName = "Linux"
			cat = "desktop"
			canonicalModel = "Linux PC"
			confidence = 72
		}
	}

	if brand == "" && canonicalModel == "" {
		return LookupResult{Fingerprint: fp}
	}
	if cat == "" {
		if hints.Mobile == "?1" || strings.EqualFold(osName, "Android") || strings.Contains(lowUA, "mobile") {
			cat = "phone"
		} else {
			cat = "desktop"
		}
	}
	if osName == "" && (cat == "phone" || cat == "tablet") && brand != "Apple" {
		osName = "Android"
	}

	if deviceName == "" {
		deviceName = formatDeviceName(brand, canonicalModel)
	}
	launchPrice, priceTier := EstimateLaunchPrice(brand, deviceName, cat)
	return LookupResult{
		Found:       true,
		Fingerprint: truncStr(fp, 480),
		Category:    truncStr(cat, 20),
		OS:          truncStr(osName, 50),
		OSVersion:   truncStr(osVer, 30),
		Brand:       truncStr(brand, 60),
		Model:       truncStr(canonicalModel, 120),
		DeviceName:  truncStr(deviceName, 160),
		ReleaseYear: releaseYear,
		LaunchPrice: truncStr(launchPrice, 40),
		PriceTier:   truncStr(priceTier, 20),
		Confidence:  confidence,
	}
}

func detectKnownBot(lowUA string) string {
	if lowUA == "" {
		return ""
	}
	bots := []struct {
		needle string
		label  string
	}{
		{"googlebot", "Googlebot"},
		{"bingbot", "Bingbot"},
		{"facebookexternalhit", "Facebook Bot"},
		{"facebot", "Facebook Bot"},
		{"twitterbot", "Twitter Bot"},
		{"telegrambot", "Telegram Bot"},
		{"whatsapp", "WhatsApp Bot"},
		{"applebot", "Applebot"},
		{"yandexbot", "YandexBot"},
		{"baiduspider", "Baiduspider"},
		{"duckduckbot", "DuckDuckBot"},
		{"petalbot", "PetalBot"},
		{"bytespider", "Bytespider"},
		{"gptbot", "GPTBot"},
		{"claudebot", "ClaudeBot"},
		{"ahrefsbot", "AhrefsBot"},
		{"semrushbot", "SemrushBot"},
		{"slackbot", "Slackbot"},
		{"discordbot", "Discordbot"},
		{"headlesschrome", "Headless Chrome"},
		{"lighthouse", "Lighthouse"},
		{"shieldlink-destination-health", "Health Probe"},
		{"curl/", "curl"},
		{"wget/", "wget"},
		{"python-requests", "Python Requests"},
		{"go-http-client", "Go HTTP Client"},
	}
	for _, b := range bots {
		if strings.Contains(lowUA, b.needle) {
			return b.label
		}
	}
	return ""
}
