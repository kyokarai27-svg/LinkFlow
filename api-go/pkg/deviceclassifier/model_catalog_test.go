package deviceclassifier

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestExactExcelCatalogDisambiguation(t *testing.T) {
	cases := []struct {
		modelCode string
		wantBrand string
		wantCat   string
	}{
		// OnePlus vs OPPO CPH* 精确区分（依赖 444 款 Excel 词典，不能仅靠前缀）
		{"CPH2381", "OnePlus", "phone"},
		{"CPH2467", "OnePlus", "phone"},
		{"CPH2705", "OPPO", "phone"},
		{"CPH2625", "OPPO", "phone"},
		// vivo / iQOO
		{"V2437", "vivo", "phone"},
		{"I2208", "vivo", "phone"},
		// Xiaomi / Redmi
		{"2411DRN47I", "Xiaomi", "phone"},
		// Nothing / Lenovo Tablet
		{"A063", "Nothing", "phone"},
		{"TB311FU", "Lenovo", "tablet"},
		// Unseen production UA models via deterministic rules
		{"CPH1803", "OPPO", "phone"},
		{"vivo Y11", "vivo", "phone"},
		{"VIVO Y17", "vivo", "phone"},
		{"SM-S918B", "Samsung", "phone"},
		{"RMX3231", "realme", "phone"},
		{"Pixel 9a", "Google", "phone"},
		{"SM-X710", "Samsung", "tablet"},
		{"KFONWI", "Amazon", "tablet"},
	}

	for _, tc := range cases {
		brand, _, cat, ok := ResolveBrandFromModel(tc.modelCode)
		if !ok {
			t.Fatalf("ResolveBrandFromModel(%q) returned ok=false, want brand=%s", tc.modelCode, tc.wantBrand)
		}
		if brand != tc.wantBrand || cat != tc.wantCat {
			t.Errorf("ResolveBrandFromModel(%q) = (%q, %q), want (%q, %q)", tc.modelCode, brand, cat, tc.wantBrand, tc.wantCat)
		}
	}
}

func TestResolveFrozenChromeWithClientHints(t *testing.T) {
	frozenUA := "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Mobile Safari/537.36"

	// 无 Client Hints 时，绝不把冻结占位符 "K" 当成型号
	r0 := Resolve(frozenUA, ClientHints{})
	if r0.Model == "K" || r0.DeviceName == "K" {
		t.Fatalf("frozen token 'K' leaked as model: %+v", r0)
	}

	// 携带 Sec-CH-UA-Model + PlatformVersion 时应突破冻结精确还原
	hints := ClientHints{
		Model:           "V2437",
		Platform:        "Android",
		PlatformVersion: "16.0.0",
		Mobile:          "?1",
	}
	r := Resolve(frozenUA, hints)
	if !r.Found || r.Brand != "vivo" || r.Model != "V2437" || r.DeviceName != "vivo T4x 5G" || r.ReleaseYear != 2025 || r.OS != "Android" || r.OSVersion != "16" || r.Category != "phone" {
		t.Fatalf("Resolve with Client Hints mismatch: got %+v", r)
	}
	if r.Fingerprint == ExtractFingerprint(frozenUA) {
		t.Fatalf("fingerprint did not incorporate Client Hints model: %q", r.Fingerprint)
	}

	// 验证原生 Apple 硬件标识符精确区分 iPhone 16 Pro vs iPhone 18 Pro 与发布年份
	r16 := Resolve("MyApp/1.0 (iPhone17,1; iOS 18.2; Scale/3.00)", ClientHints{})
	if !r16.Found || r16.Brand != "Apple" || r16.DeviceName != "iPhone 16 Pro" || r16.ReleaseYear != 2024 {
		t.Fatalf("iPhone17,1 mismatch: %+v", r16)
	}
	r18 := Resolve("MyApp/1.0 (iPhone19,1; iOS 20.0; Scale/3.00)", ClientHints{})
	if !r18.Found || r18.Brand != "Apple" || r18.DeviceName != "iPhone 18 Pro" || r18.ReleaseYear != 2026 {
		t.Fatalf("iPhone19,1 mismatch: %+v", r18)
	}
	rS23 := Resolve("Mozilla/5.0 (Linux; Android 13; SM-S918B) AppleWebKit/537.36 Mobile Safari/537.36", ClientHints{})
	if !rS23.Found || rS23.Brand != "Samsung" || rS23.DeviceName != "Samsung Galaxy S23 Ultra" || rS23.ReleaseYear != 2023 || rS23.PriceTier != "ultra" || rS23.LaunchPrice == "" {
		t.Fatalf("SM-S918B marketing name/price mismatch: %+v", rS23)
	}

	// 验证 Google Play 官方 45,000+ 设备库解析真实销售产品名（非裸型号代号）与新机售价区间
	rF29 := Resolve("Mozilla/5.0 (Linux; Android 15; CPH2705) AppleWebKit/537.36 Mobile Safari/537.36", ClientHints{})
	if !rF29.Found || rF29.Brand != "OPPO" || rF29.DeviceName != "OPPO F29 Pro 5G" || rF29.LaunchPrice == "" {
		t.Fatalf("CPH2705 Play catalog mismatch: %+v", rF29)
	}
	rY04 := Resolve("Mozilla/5.0 (Linux; Android 15; V2430) AppleWebKit/537.36 Mobile Safari/537.36", ClientHints{})
	if !rY04.Found || rY04.Brand != "vivo" || rY04.DeviceName != "vivo Y04" || rY04.PriceTier != "entry" {
		t.Fatalf("V2430 Play catalog mismatch: %+v", rY04)
	}
	rY21 := Resolve("Mozilla/5.0 (Linux; Android 12; V2111) AppleWebKit/537.36 Mobile Safari/537.36", ClientHints{})
	if !rY21.Found || rY21.Brand != "vivo" || rY21.DeviceName != "vivo Y21" || rY21.LaunchPrice == "" {
		t.Fatalf("V2111 curated marketing name mismatch: %+v", rY21)
	}
}

func TestResolveIOSAndBotsAndDesktop(t *testing.T) {
	iosUA := "Mozilla/5.0 (iPhone; CPU iPhone OS 18_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1"
	rIOS := Resolve(iosUA, ClientHints{ScreenWidth: 440, ScreenHeight: 956, DPR: 3})
	if !rIOS.Found || rIOS.Brand != "Apple" || rIOS.DeviceName != "iPhone 16 Pro Max" || rIOS.OS != "iOS" || rIOS.OSVersion != "18.7" {
		t.Fatalf("iOS inference mismatch: %+v", rIOS)
	}

	botUA := "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)"
	rBot := Resolve(botUA, ClientHints{})
	if !rBot.Found || rBot.Category != "bot" {
		t.Fatalf("bot detection mismatch: %+v", rBot)
	}

	linuxUA := "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36"
	rLinux := Resolve(linuxUA, ClientHints{})
	if !rLinux.Found || rLinux.Category != "desktop" || rLinux.OS != "Linux" {
		t.Fatalf("linux desktop mismatch: %+v", rLinux)
	}

	// 验证内置词典总量至少包含全部 444 款 Excel 机型
	if len(exactModelCatalog) < 444 {
		t.Fatalf("expected >= 444 models in exactModelCatalog, got %d", len(exactModelCatalog))
	}
}

func TestUntrustedClientHintsSanitizationAndColumnLimits(t *testing.T) {
	frozenUA := "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Mobile Safari/537.36"
	baseFP := ExtractFingerprint(frozenUA)

	// 1. 伪造 1000 字符随机串与控制字符不得混入指纹键，且指纹长度严格 <= 480
	randomSpoof := "x" + string(make([]byte, 0)) + "RandomJunkModel999999999999999999999999999999999999999999999999999999999"
	evilModel := randomSpoof + "\r\n<script>alert(1)</script>"
	for i := 0; i < 10; i++ {
		evilModel += randomSpoof
	}
	fpSpoof := ExtractFingerprintWithHints(frozenUA, ClientHints{
		Model:           evilModel,
		Platform:        "Android\x00" + randomSpoof,
		PlatformVersion: "15.0.0.0.0.0.0.0.0.0.0.0.0.0",
		BrandHint:       randomSpoof,
	})
	if len([]rune(fpSpoof)) > 480 {
		t.Fatalf("ExtractFingerprintWithHints exceeded 480 runes: %d", len([]rune(fpSpoof)))
	}
	if fpSpoof != baseFP {
		t.Fatalf("unrecognized spoofed Sec-CH-UA-Model polluted fingerprint: got %q, want base %q", fpSpoof, baseFP)
	}

	// 2. 超长合法 UA 分支也严格截断 <= 480
	longUA := "Mozilla/5.0 (Linux; Android 14; " + evilModel + ") AppleWebKit/537.36 Mobile Safari/537.36"
	fpLong := ExtractFingerprintWithHints(longUA, ClientHints{})
	if len([]rune(fpLong)) > 480 {
		t.Fatalf("long UA fingerprint exceeded 480 runes: %d", len([]rune(fpLong)))
	}

	// 3. Resolve 返回字段严格满足 MySQL 8.0 列宽约束
	res := Resolve(frozenUA, ClientHints{
		Model:           "V2437",
		Platform:        "Android",
		PlatformVersion: "16.1.2.3.4.5.6.7.8.9.10.11.12.13.14",
		BrandHint:       evilModel,
	})
	if len([]rune(res.Brand)) > 60 || len([]rune(res.Model)) > 120 || len([]rune(res.DeviceName)) > 160 || len([]rune(res.OS)) > 50 || len([]rune(res.OSVersion)) > 30 {
		t.Fatalf("Resolve fields exceeded DB column limits: %+v", res)
	}

	// 4. 不可识别的随机型号不污染 IsRecognizedModel
	if IsRecognizedModel("TotallyFakeRandomStr42981") {
		t.Fatalf("random string MUST NOT pass IsRecognizedModel")
	}
	if !IsRecognizedModel("V2437") || !IsRecognizedModel("SM-S918B") {
		t.Fatalf("valid catalog models MUST pass IsRecognizedModel")
	}

	// 5. 合法 Model + 随机伪造 PlatformVersion / 非标准 Platform 不得膨胀指纹或污染 by_os
	spoofedHints := SanitizeHints(ClientHints{
		Model:           "V2437",
		Platform:        "FakeOS_999",
		PlatformVersion: "15.evil.9999999",
	})
	if spoofedHints.Platform != "" || spoofedHints.PlatformVersion != "" {
		t.Fatalf("SanitizeHints MUST drop non-enum platform and non-numeric version, got %+v", spoofedHints)
	}
	fpValid := ExtractFingerprintWithHints(frozenUA, ClientHints{Model: "V2437", Platform: "FakeOS_999", PlatformVersion: "abc123"})
	if fpValid != "Linux; Android; V2437" {
		t.Fatalf("spoofed PlatformVersion/Platform MUST NOT alter fingerprint: got %q", fpValid)
	}
	resSpoofOS := Resolve(frozenUA, ClientHints{Model: "V2437", Platform: "FakeOS_999", PlatformVersion: "not-a-ver"})
	if resSpoofOS.OS != "Android" {
		t.Fatalf("non-standard Platform MUST NOT pollute OS: got %q", resSpoofOS.OS)
	}

	// 6. normalizeFingerprint 对多字节 UTF-8 按 rune 截断，绝不产生非法 UTF-8 残字节
	longUTF8 := strings.Repeat("中", 600)
	normUTF8 := normalizeFingerprint(longUTF8)
	if !utf8.ValidString(normUTF8) || len([]rune(normUTF8)) > 480 {
		t.Fatalf("normalizeFingerprint corrupted UTF-8 or exceeded 480 runes: valid=%v runes=%d", utf8.ValidString(normUTF8), len([]rune(normUTF8)))
	}
}

func TestAll444ExcelCatalogBrandConsistencyAndNoDuplicateSubBrand(t *testing.T) {
	// 1. 子品牌归并验证
	if got := NormalizeBrand("CMF by Nothing"); got != "Nothing" {
		t.Fatalf("NormalizeBrand('CMF by Nothing') = %q, want 'Nothing'", got)
	}
	if got := NormalizeBrand("JOVI"); got != "vivo" {
		t.Fatalf("NormalizeBrand('JOVI') = %q, want 'vivo'", got)
	}
	if got := formatDeviceName("OPPO", "realme C51"); got != "realme C51" {
		t.Fatalf("formatDeviceName('OPPO', 'realme C51') = %q, MUST NOT produce duplicated parent+subbrand", got)
	}

	// 2. 6 款曾发生跨品牌冲突的权威机型精确校验（不传 BrandHint）
	conflictCases := []struct {
		model     string
		wantBrand string
	}{
		{"RMX3830", "realme"},
		{"A001", "Nothing"},
		{"A015", "Nothing"},
		{"V2427", "vivo"},
		{"XT2571-1", "Lenovo"},
		{"ACERONE LIQUID S272E4", "Acerpure"},
	}
	for _, tc := range conflictCases {
		r := Resolve("", ClientHints{Model: tc.model})
		if !r.Found || r.Brand != tc.wantBrand {
			t.Fatalf("Resolve(model=%q) without BrandHint = brand:%q dev:%q, want brand:%q", tc.model, r.Brand, r.DeviceName, tc.wantBrand)
		}
		if strings.HasPrefix(strings.ToLower(r.DeviceName), "oppo realme ") {
			t.Fatalf("Resolve(model=%q) produced duplicated parent/subbrand name: %q", tc.model, r.DeviceName)
		}
	}

	// 3. 全量 444 款权威 Excel 词典一致性检验：无 BrandHint 与带 BrandHint 均严格保持权威品牌
	for _, item := range exactModelCatalog {
		rNoHint := Resolve("", ClientHints{Model: item.Model})
		if !rNoHint.Found || rNoHint.Brand != item.Brand {
			t.Fatalf("exact catalog %q without BrandHint: got brand=%q (dev=%q), want %q", item.Model, rNoHint.Brand, rNoHint.DeviceName, item.Brand)
		}
		rWithHint := Resolve("", ClientHints{Model: item.Model, BrandHint: item.Brand})
		if rWithHint.Brand != item.Brand || rNoHint.Brand != rWithHint.Brand {
			t.Fatalf("exact catalog %q brand diverged between with/without BrandHint: %q vs %q", item.Model, rNoHint.Brand, rWithHint.Brand)
		}
	}
}

func TestShouldUpgradeDeviceModelAndBackfillPreservation(t *testing.T) {
	// 1. 严禁拿泛化名 "iPhone" 降级覆盖历史通过屏幕推断落库的 "iPhone 16 Pro Max"
	genericIOS := Resolve("Mozilla/5.0 (iPhone; CPU iPhone OS 18_7 like Mac OS X) AppleWebKit/605.1.15 Mobile/15E148 Safari/604.1", ClientHints{})
	if shouldUpgradeDeviceModel("Apple", "iPhone 16 Pro Max", genericIOS) {
		t.Fatalf("generic %q MUST NOT overwrite precise 'iPhone 16 Pro Max'", genericIOS.DeviceName)
	}

	// 2. 冻结 UA 历史已识别的商业产品名绝不被降级
	frozenUA := "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Mobile Safari/537.36"
	if shouldUpgradeDeviceModel("vivo", "vivo T4x 5G", Resolve(frozenUA, ClientHints{})) {
		t.Fatalf("frozen UA MUST NOT overwrite existing commercial name 'vivo T4x 5G'")
	}

	// 3. 历史裸硬件代号（含冻结 UA 曾写入的 V2437 或 "vivo V2437"）可严格升级为真实商业销售名
	rawCode := extractExistingRawModelCode("vivo", "vivo V2437")
	if rawCode != "V2437" {
		t.Fatalf("extractExistingRawModelCode('vivo', 'vivo V2437') = %q, want 'V2437'", rawCode)
	}
	resV2437 := Resolve(frozenUA, ClientHints{Model: rawCode, BrandHint: "vivo"})
	if !shouldUpgradeDeviceModel("vivo", "vivo V2437", resV2437) || resV2437.DeviceName != "vivo T4x 5G" {
		t.Fatalf("expected raw code 'vivo V2437' to strictly upgrade to 'vivo T4x 5G', got %+v", resV2437)
	}
	if !shouldUpgradeDeviceModel("", "V2437", resV2437) {
		t.Fatalf("expected bare code 'V2437' to strictly upgrade to 'vivo T4x 5G'")
	}

	// 4. 空值允许填充
	resOPPO := Resolve("Mozilla/5.0 (Linux; Android 15; CPH2705) AppleWebKit/537.36 Mobile Safari/537.36", ClientHints{})
	if !shouldUpgradeDeviceModel("", "", resOPPO) {
		t.Fatalf("empty existing model should be filled with %q", resOPPO.DeviceName)
	}
}
