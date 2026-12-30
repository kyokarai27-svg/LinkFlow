package deviceclassifier

import (
	"regexp"
	"strings"
)

type marketingInfo struct {
	Brand       string
	DeviceName  string
	Category    string
	ReleaseYear int
}

var reAppleHWID = regexp.MustCompile(`(?i)\b(iPhone\d+,\d+|iPad\d+,\d+)\b`)

// marketingCatalog 公开的硬件型号代号 → 真实商业机型名称 & 发布年份映射（Apple 硬件 ID + 海外高频 Android 型号）。
// 键均为大写规范化型号代号。
var marketingCatalog = map[string]marketingInfo{
	// === Apple iPhone 硬件标识符（App / WebView / Darwin UA）===
	"IPHONE10,1": {"Apple", "iPhone 8", "phone", 2017},
	"IPHONE10,4": {"Apple", "iPhone 8", "phone", 2017},
	"IPHONE10,2": {"Apple", "iPhone 8 Plus", "phone", 2017},
	"IPHONE10,5": {"Apple", "iPhone 8 Plus", "phone", 2017},
	"IPHONE10,3": {"Apple", "iPhone X", "phone", 2017},
	"IPHONE10,6": {"Apple", "iPhone X", "phone", 2017},
	"IPHONE11,2": {"Apple", "iPhone XS", "phone", 2018},
	"IPHONE11,4": {"Apple", "iPhone XS Max", "phone", 2018},
	"IPHONE11,6": {"Apple", "iPhone XS Max", "phone", 2018},
	"IPHONE11,8": {"Apple", "iPhone XR", "phone", 2018},
	"IPHONE12,1": {"Apple", "iPhone 11", "phone", 2019},
	"IPHONE12,3": {"Apple", "iPhone 11 Pro", "phone", 2019},
	"IPHONE12,5": {"Apple", "iPhone 11 Pro Max", "phone", 2019},
	"IPHONE12,8": {"Apple", "iPhone SE (2nd gen)", "phone", 2020},
	"IPHONE13,1": {"Apple", "iPhone 12 mini", "phone", 2020},
	"IPHONE13,2": {"Apple", "iPhone 12", "phone", 2020},
	"IPHONE13,3": {"Apple", "iPhone 12 Pro", "phone", 2020},
	"IPHONE13,4": {"Apple", "iPhone 12 Pro Max", "phone", 2020},
	"IPHONE14,2": {"Apple", "iPhone 13 Pro", "phone", 2021},
	"IPHONE14,3": {"Apple", "iPhone 13 Pro Max", "phone", 2021},
	"IPHONE14,4": {"Apple", "iPhone 13 mini", "phone", 2021},
	"IPHONE14,5": {"Apple", "iPhone 13", "phone", 2021},
	"IPHONE14,6": {"Apple", "iPhone SE (3rd gen)", "phone", 2022},
	"IPHONE14,7": {"Apple", "iPhone 14", "phone", 2022},
	"IPHONE14,8": {"Apple", "iPhone 14 Plus", "phone", 2022},
	"IPHONE15,2": {"Apple", "iPhone 14 Pro", "phone", 2022},
	"IPHONE15,3": {"Apple", "iPhone 14 Pro Max", "phone", 2022},
	"IPHONE15,4": {"Apple", "iPhone 15", "phone", 2023},
	"IPHONE15,5": {"Apple", "iPhone 15 Plus", "phone", 2023},
	"IPHONE16,1": {"Apple", "iPhone 15 Pro", "phone", 2023},
	"IPHONE16,2": {"Apple", "iPhone 15 Pro Max", "phone", 2023},
	"IPHONE17,1": {"Apple", "iPhone 16 Pro", "phone", 2024},
	"IPHONE17,2": {"Apple", "iPhone 16 Pro Max", "phone", 2024},
	"IPHONE17,3": {"Apple", "iPhone 16", "phone", 2024},
	"IPHONE17,4": {"Apple", "iPhone 16 Plus", "phone", 2024},
	"IPHONE17,5": {"Apple", "iPhone 16e", "phone", 2025},
	"IPHONE18,1": {"Apple", "iPhone 17 Pro", "phone", 2025},
	"IPHONE18,2": {"Apple", "iPhone 17 Pro Max", "phone", 2025},
	"IPHONE18,3": {"Apple", "iPhone 17", "phone", 2025},
	"IPHONE18,4": {"Apple", "iPhone 17 Air", "phone", 2025},
	"IPHONE19,1": {"Apple", "iPhone 18 Pro", "phone", 2026},
	"IPHONE19,2": {"Apple", "iPhone 18 Pro Max", "phone", 2026},
	"IPHONE19,3": {"Apple", "iPhone 18", "phone", 2026},
	"IPHONE19,4": {"Apple", "iPhone 18 Air", "phone", 2026},

	// === Samsung Galaxy 高频机型 ===
	"SM-S911B": {"Samsung", "Samsung Galaxy S23", "phone", 2023},
	"SM-S916B": {"Samsung", "Samsung Galaxy S23+", "phone", 2023},
	"SM-S918B": {"Samsung", "Samsung Galaxy S23 Ultra", "phone", 2023},
	"SM-S921B": {"Samsung", "Samsung Galaxy S24", "phone", 2024},
	"SM-S926B": {"Samsung", "Samsung Galaxy S24+", "phone", 2024},
	"SM-S928B": {"Samsung", "Samsung Galaxy S24 Ultra", "phone", 2024},
	"SM-S931B": {"Samsung", "Samsung Galaxy S25", "phone", 2025},
	"SM-S936B": {"Samsung", "Samsung Galaxy S25+", "phone", 2025},
	"SM-S938B": {"Samsung", "Samsung Galaxy S25 Ultra", "phone", 2025},
	"SM-A055F": {"Samsung", "Samsung Galaxy A05", "phone", 2023},
	"SM-A057F": {"Samsung", "Samsung Galaxy A05s", "phone", 2023},
	"SM-A065F": {"Samsung", "Samsung Galaxy A06", "phone", 2024},
	"SM-A145F": {"Samsung", "Samsung Galaxy A14", "phone", 2023},
	"SM-A146B": {"Samsung", "Samsung Galaxy A14 5G", "phone", 2023},
	"SM-A155F": {"Samsung", "Samsung Galaxy A15", "phone", 2024},
	"SM-A156E": {"Samsung", "Samsung Galaxy A15 5G", "phone", 2024},
	"SM-A165F": {"Samsung", "Samsung Galaxy A16", "phone", 2024},
	"SM-A166E": {"Samsung", "Samsung Galaxy A16 5G", "phone", 2024},
	"SM-A236E": {"Samsung", "Samsung Galaxy A23 5G", "phone", 2022},
	"SM-A256E": {"Samsung", "Samsung Galaxy A25 5G", "phone", 2024},
	"SM-A346E": {"Samsung", "Samsung Galaxy A34 5G", "phone", 2023},
	"SM-A356E": {"Samsung", "Samsung Galaxy A35 5G", "phone", 2024},
	"SM-A546E": {"Samsung", "Samsung Galaxy A54 5G", "phone", 2023},
	"SM-A556E": {"Samsung", "Samsung Galaxy A55 5G", "phone", 2024},
	"SM-M146B": {"Samsung", "Samsung Galaxy M14 5G", "phone", 2023},
	"SM-M346B": {"Samsung", "Samsung Galaxy M34 5G", "phone", 2023},
	"SM-M356B": {"Samsung", "Samsung Galaxy M35 5G", "phone", 2024},
	"SM-E146B": {"Samsung", "Samsung Galaxy F14 5G", "phone", 2023},
	"SM-F731B": {"Samsung", "Samsung Galaxy Z Flip5", "phone", 2023},
	"SM-F946B": {"Samsung", "Samsung Galaxy Z Fold5", "phone", 2023},
	"SM-F956B": {"Samsung", "Samsung Galaxy Z Fold6", "phone", 2024},

	// === OPPO 高频机型 ===
	"CPH1803": {"OPPO", "OPPO A3s", "phone", 2018},
	"CPH1909": {"OPPO", "OPPO A5s", "phone", 2019},
	"CPH1923": {"OPPO", "OPPO A1k", "phone", 2019},
	"CPH2015": {"OPPO", "OPPO A31", "phone", 2020},
	"CPH2083": {"OPPO", "OPPO A12", "phone", 2020},
	"CPH2179": {"OPPO", "OPPO A15s", "phone", 2020},
	"CPH2185": {"OPPO", "OPPO A15", "phone", 2020},
	"CPH2239": {"OPPO", "OPPO A54", "phone", 2021},
	"CPH2269": {"OPPO", "OPPO A16", "phone", 2021},
	"CPH2387": {"OPPO", "OPPO A57", "phone", 2022},
	"CPH2477": {"OPPO", "OPPO A17k", "phone", 2022},
	"CPH2591": {"OPPO", "OPPO A59 5G", "phone", 2023},
	"CPH2641": {"OPPO", "OPPO A3x", "phone", 2024},
	"CPH2625": {"OPPO", "OPPO F27 Pro+", "phone", 2024},
	"CPH2705": {"OPPO", "OPPO Reno13 5G", "phone", 2025},

	// === OnePlus CPH* 机型 ===
	"CPH2381": {"OnePlus", "OnePlus Nord CE 2 Lite 5G", "phone", 2022},
	"CPH2467": {"OnePlus", "OnePlus Nord CE 3 Lite 5G", "phone", 2023},
	"CPH2569": {"OnePlus", "OnePlus Nord CE 3 5G", "phone", 2023},
	"CPH2581": {"OnePlus", "OnePlus 12", "phone", 2024},
	"CPH2611": {"OnePlus", "OnePlus Nord CE 4", "phone", 2024},
	"CPH2619": {"OnePlus", "OnePlus Nord CE 4 Lite 5G", "phone", 2024},
	"CPH2649": {"OnePlus", "OnePlus 13", "phone", 2025},

	// === vivo / iQOO 高频机型 ===
	"VIVO 1820": {"vivo", "vivo Y91i", "phone", 2019},
	"VIVO 1906": {"vivo", "vivo Y11", "phone", 2019},
	"VIVO Y11":  {"vivo", "vivo Y11", "phone", 2019},
	"VIVO Y17":  {"vivo", "vivo Y17", "phone", 2019},
	"VIVO Y19":  {"vivo", "vivo Y19", "phone", 2019},
	"VIVO 1935": {"vivo", "vivo Y50", "phone", 2020},
	"VIVO 1938": {"vivo", "vivo Y30", "phone", 2020},
	"V2027":     {"vivo", "vivo Y20i", "phone", 2020},
	"V2029":     {"vivo", "vivo Y20", "phone", 2020},
	"V2043":     {"vivo", "vivo Y20G", "phone", 2021},
	"V2111":     {"vivo", "vivo Y21", "phone", 2021},
	"V2120":     {"vivo", "vivo Y15s", "phone", 2021},
	"V2204":     {"vivo", "vivo Y21G", "phone", 2022},
	"V2310":     {"vivo", "vivo Y17s", "phone", 2023},
	"V2430":     {"vivo", "vivo Y19s", "phone", 2024},
	"V2437":     {"vivo", "vivo T4x 5G", "phone", 2025},
	"I2208":     {"vivo", "iQOO Z6 Lite 5G", "phone", 2022},
	"I2218":     {"vivo", "iQOO Z7s 5G", "phone", 2023},
	"I2302":     {"vivo", "iQOO Z9 5G", "phone", 2024},
	"I2401":     {"vivo", "iQOO Z9x 5G", "phone", 2024},

	// === Xiaomi / Redmi / POCO 高频机型 ===
	"M2006C3LI":  {"Xiaomi", "Redmi 9A", "phone", 2020},
	"M2006C3MII": {"Xiaomi", "Redmi 9 (India)", "phone", 2020},
	"2201117TY":  {"Xiaomi", "Redmi Note 11", "phone", 2022},
	"23021RAAEG": {"Xiaomi", "Redmi Note 12", "phone", 2023},
	"23129RAA4G": {"Xiaomi", "Redmi Note 13", "phone", 2024},
	"23124RA7EO": {"Xiaomi", "Redmi Note 13 4G", "phone", 2024},
	"2409BRN2CA": {"Xiaomi", "Redmi 14C", "phone", 2024},
	"2411DRN47I": {"Xiaomi", "Redmi 14C 5G", "phone", 2025},
	"25028RN03A": {"Xiaomi", "Redmi A5", "phone", 2025},
	"25028RN03I": {"Xiaomi", "Redmi A5 (India)", "phone", 2025},

	// === realme 高频机型 ===
	"RMX3231": {"realme", "realme C11 (2021)", "phone", 2021},
	"RMX3511": {"realme", "realme C35", "phone", 2022},
	"RMX3630": {"realme", "realme Narzo 50i Prime", "phone", 2022},
	"RMX3710": {"realme", "realme C55", "phone", 2023},
	"RMX3760": {"realme", "realme C53", "phone", 2023},
	"RMX3830": {"realme", "realme Note 50", "phone", 2024},
	"RMX3890": {"realme", "realme C65", "phone", 2024},
	"RMX3930": {"realme", "realme C61", "phone", 2024},

	// === Google Pixel ===
	"PIXEL 6A":       {"Google", "Google Pixel 6a", "phone", 2022},
	"PIXEL 7":        {"Google", "Google Pixel 7", "phone", 2022},
	"PIXEL 7 PRO":    {"Google", "Google Pixel 7 Pro", "phone", 2022},
	"PIXEL 7A":       {"Google", "Google Pixel 7a", "phone", 2023},
	"PIXEL 8":        {"Google", "Google Pixel 8", "phone", 2023},
	"PIXEL 8 PRO":    {"Google", "Google Pixel 8 Pro", "phone", 2023},
	"PIXEL 8A":       {"Google", "Google Pixel 8a", "phone", 2024},
	"PIXEL 9":        {"Google", "Google Pixel 9", "phone", 2024},
	"PIXEL 9 PRO":    {"Google", "Google Pixel 9 Pro", "phone", 2024},
	"PIXEL 9 PRO XL": {"Google", "Google Pixel 9 Pro XL", "phone", 2024},
	"PIXEL 9A":       {"Google", "Google Pixel 9a", "phone", 2025},
	"PIXEL 10":       {"Google", "Google Pixel 10", "phone", 2025},
	"PIXEL 10 PRO":   {"Google", "Google Pixel 10 Pro", "phone", 2025},
	"PIXEL 10A":      {"Google", "Google Pixel 10a", "phone", 2026},

	// === Nothing ===
	"A063": {"Nothing", "Nothing Phone (1)", "phone", 2022},
	"A065": {"Nothing", "Nothing Phone (2)", "phone", 2023},
	"A142": {"Nothing", "Nothing Phone (2a)", "phone", 2024},

	// === TECNO / Infinix ===
	"TECNO BG6":     {"TECNO", "TECNO Spark Go 2024", "phone", 2023},
	"TECNO KI5K":    {"TECNO", "TECNO Spark 10C", "phone", 2023},
	"TECNO KI7":     {"TECNO", "TECNO Spark 10 Pro", "phone", 2023},
	"TECNO KL4":     {"TECNO", "TECNO Spark Go 1", "phone", 2024},
	"TECNO KM4":     {"TECNO", "TECNO Spark 30C", "phone", 2024},
	"TECNO KM5":     {"TECNO", "TECNO Spark 30", "phone", 2024},
	"TECNO KN3":     {"TECNO", "TECNO Spark Go 2", "phone", 2025},
	"INFINIX X6525": {"Infinix", "Infinix Smart 8", "phone", 2023},

	// === Amazon Fire Tablets ===
	"KFONWI": {"Amazon", "Amazon Fire HD 8 (2020)", "tablet", 2020},
	"KFTRWI": {"Amazon", "Amazon Fire HD 10 (2021)", "tablet", 2021},
	"KFTUWI": {"Amazon", "Amazon Fire 7 (2022)", "tablet", 2022},
}

// lookupMarketingInfo 根据硬件型号代号反查商业机型名称与发布年份。
func lookupMarketingInfo(modelCode string) (marketingInfo, bool) {
	k := strings.ToUpper(strings.TrimSpace(modelCode))
	if k == "" {
		return marketingInfo{}, false
	}
	info, ok := marketingCatalog[k]
	return info, ok
}

// extractAppleHardwareID 从 UA 中提取原生 Apple 硬件标识符（如 iPhone17,1 / iPhone18,3 / iPad14,5）。
func extractAppleHardwareID(ua string) string {
	m := reAppleHWID.FindStringSubmatch(ua)
	if len(m) > 1 {
		return m[1]
	}
	return ""
}
