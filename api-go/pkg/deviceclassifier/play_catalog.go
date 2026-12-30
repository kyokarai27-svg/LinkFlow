package deviceclassifier

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strings"
	"sync"
)

//go:embed play_devices.tsv.gz
var playDevicesGZ []byte

type playDeviceEntry struct {
	Brand         string
	MarketingName string
}

var (
	playCatalogOnce sync.Once
	playCatalogMap  map[string]playDeviceEntry
)

func loadPlayCatalog() map[string]playDeviceEntry {
	playCatalogOnce.Do(func() {
		m := make(map[string]playDeviceEntry, 46000)
		gr, err := gzip.NewReader(bytes.NewReader(playDevicesGZ))
		if err != nil {
			playCatalogMap = m
			return
		}
		defer gr.Close()
		sc := bufio.NewScanner(gr)
		sc.Buffer(make([]byte, 64*1024), 512*1024)
		for sc.Scan() {
			line := sc.Text()
			parts := strings.Split(line, "\t")
			if len(parts) < 3 {
				continue
			}
			k := strings.TrimSpace(parts[0])
			if k == "" {
				continue
			}
			m[k] = playDeviceEntry{
				Brand:         strings.TrimSpace(parts[1]),
				MarketingName: strings.TrimSpace(parts[2]),
			}
		}
		playCatalogMap = m
	})
	return playCatalogMap
}

// lookupPlayCatalog 查询 Google Play 官方 45,000+ 认证设备库，返回规范品牌、商业销售产品名与设备类别。
// hasRealName=true 表示 Google 官方词典给出了区别于原始型号代号的真实销售产品名（如 "Galaxy S23 Ultra" / "OPPO A3s"）。
func lookupPlayCatalog(modelCode string) (brand, deviceName, category string, hasRealName bool, ok bool) {
	brand, _, deviceName, category, hasRealName, ok = lookupPlayCatalogRaw(modelCode)
	return
}

// lookupPlayCatalogRaw 同时返回原始 marketingName，供权威 444 词典命中时按权威品牌重新拼装产品名。
func lookupPlayCatalogRaw(modelCode string) (brand, marketingName, deviceName, category string, hasRealName bool, ok bool) {
	key := strings.ToUpper(strings.TrimSpace(modelCode))
	if key == "" || key == "K" || key == "UNKNOWN" {
		return "", "", "", "", false, false
	}
	catalog := loadPlayCatalog()
	entry, hit := catalog[key]
	if !hit {
		return "", "", "", "", false, false
	}
	brand = NormalizeBrand(entry.Brand)
	mkt := strings.TrimSpace(entry.MarketingName)
	marketingName = mkt
	if mkt != "" && !strings.EqualFold(mkt, key) && !strings.EqualFold(mkt, brand+" "+key) {
		hasRealName = true
		deviceName = formatDeviceName(brand, mkt)
	} else {
		deviceName = formatDeviceName(brand, modelCode)
	}

	lowName := strings.ToLower(deviceName + " " + mkt)
	category = "phone"
	switch {
	case strings.Contains(lowName, " tab") || strings.HasPrefix(lowName, "tab ") ||
		strings.Contains(lowName, " pad") || strings.Contains(lowName, "tablet") ||
		strings.Contains(lowName, "ipad") || strings.Contains(lowName, "fire hd") ||
		strings.Contains(lowName, "fire 7") || strings.Contains(lowName, "chromebook"):
		category = "tablet"
	case strings.Contains(lowName, " tv") || strings.Contains(lowName, "bravia") ||
		strings.Contains(lowName, "shield android tv") || strings.Contains(lowName, "chromecast") ||
		strings.Contains(lowName, "mi box") || strings.Contains(lowName, "fire tv"):
		category = "tv"
	case strings.Contains(lowName, " watch") || strings.HasPrefix(lowName, "watch "):
		category = "wearable"
	}
	return brand, marketingName, deviceName, category, hasRealName, true
}

// EstimateLaunchPrice 根据品牌、商业销售产品名与设备类别估算新机参考发布售价区间（USD）与消费档位。
// 档位枚举: entry (<$200) / mid ($200-$399) / upper_mid ($400-$699) / flagship ($700-$999) / ultra ($1000+)
func EstimateLaunchPrice(brand, deviceName, category string) (priceRange, tier string) {
	if category == "bot" {
		return "", ""
	}
	b := strings.ToLower(strings.TrimSpace(brand))
	n := strings.ToLower(strings.TrimSpace(deviceName))

	if category == "desktop" {
		if b == "apple" || strings.Contains(n, "mac") {
			return "$999–$2,499", "ultra"
		}
		return "$499–$1,299", "upper_mid"
	}
	if category == "tv" {
		return "$299–$999", "upper_mid"
	}
	if category == "wearable" {
		return "$199–$499", "mid"
	}

	switch b {
	case "apple":
		switch {
		case strings.Contains(n, "pro max"):
			return "$1,099–$1,199", "ultra"
		case strings.Contains(n, "pro") && strings.Contains(n, "iphone"):
			return "$999", "flagship"
		case strings.Contains(n, "plus") || strings.Contains(n, "air") && strings.Contains(n, "iphone"):
			return "$899", "flagship"
		case strings.Contains(n, "se") || strings.Contains(n, "16e") || strings.Contains(n, "xr"):
			return "$429–$599", "upper_mid"
		case strings.Contains(n, "ipad pro"):
			return "$799–$1,299", "ultra"
		case strings.Contains(n, "ipad air"):
			return "$599–$799", "upper_mid"
		case strings.Contains(n, "ipad"):
			return "$329–$499", "upper_mid"
		default:
			return "$799–$999", "flagship"
		}

	case "samsung":
		switch {
		case strings.Contains(n, "z fold") || strings.Contains(n, "ultra") || strings.Contains(n, "tab s9") || strings.Contains(n, "tab s10"):
			return "$1,199–$1,899", "ultra"
		case strings.Contains(n, "z flip") || strings.Contains(n, "s24+") || strings.Contains(n, "s25+") || strings.Contains(n, "s23+"):
			return "$999", "flagship"
		case strings.Contains(n, "galaxy s") || strings.Contains(n, "note20") || strings.Contains(n, "note 20"):
			return "$799–$999", "flagship"
		case strings.Contains(n, "fe") || strings.Contains(n, "a55") || strings.Contains(n, "a54") || strings.Contains(n, "a56") || strings.Contains(n, "a53") || strings.Contains(n, "a73") || strings.Contains(n, "m55") || strings.Contains(n, "f55"):
			return "$399–$599", "upper_mid"
		case strings.Contains(n, "a35") || strings.Contains(n, "a34") || strings.Contains(n, "a36") || strings.Contains(n, "a33") || strings.Contains(n, "a25") || strings.Contains(n, "a24") || strings.Contains(n, "a26") || strings.Contains(n, "a23") || strings.Contains(n, "m34") || strings.Contains(n, "m35") || strings.Contains(n, "tab a"):
			return "$220–$369", "mid"
		case strings.Contains(n, "a0") || strings.Contains(n, "m0") || strings.Contains(n, "f0"):
			return "$99–$149", "entry"
		default:
			return "$149–$229", "entry"
		}

	case "google":
		switch {
		case strings.Contains(n, "fold"):
			return "$1,799", "ultra"
		case strings.Contains(n, "pro xl"):
			return "$1,099", "ultra"
		case strings.Contains(n, "pro"):
			return "$999", "flagship"
		case strings.Contains(n, "a"):
			return "$449–$499", "upper_mid"
		default:
			return "$699–$799", "flagship"
		}

	case "oneplus":
		switch {
		case strings.Contains(n, "open"):
			return "$1,699", "ultra"
		case strings.Contains(n, "nord ce") && strings.Contains(n, "lite"):
			return "$219–$299", "mid"
		case strings.Contains(n, "nord n"):
			return "$179–$269", "mid"
		case strings.Contains(n, "nord"):
			return "$349–$499", "upper_mid"
		case strings.Contains(n, "12r") || strings.Contains(n, "13r") || strings.Contains(n, "11r") || strings.Contains(n, "ace"):
			return "$499–$599", "upper_mid"
		default:
			return "$699–$899", "flagship"
		}

	case "xiaomi":
		switch {
		case strings.Contains(n, "ultra") || strings.Contains(n, "mix fold"):
			return "$999–$1,499", "ultra"
		case strings.Contains(n, "xiaomi 1") && !strings.Contains(n, "t") && !strings.Contains(n, "lite"):
			return "$699–$999", "flagship"
		case strings.Contains(n, "poco f") || strings.Contains(n, "14t") || strings.Contains(n, "13t") || strings.Contains(n, "civi"):
			return "$399–$599", "upper_mid"
		case strings.Contains(n, "note") && strings.Contains(n, "pro"):
			return "$269–$399", "mid"
		case strings.Contains(n, "poco x") || strings.Contains(n, "redmi note"):
			return "$189–$299", "mid"
		case strings.Contains(n, "poco m") || strings.Contains(n, "redmi 1"):
			return "$129–$199", "entry"
		default:
			return "$89–$159", "entry"
		}

	case "vivo":
		switch {
		case strings.Contains(n, "x fold") || strings.Contains(n, "x100 ultra") || strings.Contains(n, "x200 pro") || strings.Contains(n, "x100 pro"):
			return "$999–$1,499", "ultra"
		case strings.Contains(n, "vivo x") || strings.Contains(n, " x100") || strings.Contains(n, " x200") || strings.Contains(n, " x90") || strings.Contains(n, " x80") || strings.Contains(n, "iqoo 1"):
			return "$649–$899", "flagship"
		case strings.Contains(n, "vivo v") || strings.Contains(n, " v30") || strings.Contains(n, " v40") || strings.Contains(n, " v50") || strings.Contains(n, " v29") || strings.Contains(n, "iqoo neo"):
			return "$349–$549", "upper_mid"
		case strings.Contains(n, "vivo t") || strings.Contains(n, " t3") || strings.Contains(n, " t4") || strings.Contains(n, "iqoo z"):
			return "$179–$299", "mid"
		default:
			return "$109–$219", "entry"
		}

	case "oppo":
		switch {
		case strings.Contains(n, "find n") || strings.Contains(n, "find x") && strings.Contains(n, "ultra"):
			return "$1,099–$1,599", "ultra"
		case strings.Contains(n, "find x"):
			return "$799–$999", "flagship"
		case strings.Contains(n, "reno"):
			return "$369–$599", "upper_mid"
		case strings.Contains(n, " f2") || strings.Contains(n, " k1"):
			return "$239–$369", "mid"
		default:
			return "$109–$229", "entry"
		}

	case "realme":
		switch {
		case strings.Contains(n, "gt"):
			return "$449–$699", "upper_mid"
		case strings.Contains(n, "pro+") || strings.Contains(n, "pro"):
			return "$269–$399", "mid"
		case strings.Contains(n, "narzo") || strings.Contains(n, "p1") || strings.Contains(n, "p2") || strings.Contains(n, "p3"):
			return "$169–$259", "mid"
		default:
			return "$99–$169", "entry"
		}

	case "motorola":
		switch {
		case strings.Contains(n, "razr"):
			return "$699–$999", "flagship"
		case strings.Contains(n, "edge"):
			return "$349–$599", "upper_mid"
		case strings.Contains(n, "moto g"):
			return "$159–$279", "mid"
		default:
			return "$89–$149", "entry"
		}

	case "nothing":
		switch {
		case strings.Contains(n, "cmf"):
			return "$199–$249", "mid"
		case strings.Contains(n, "(2a)") || strings.Contains(n, "(3a)"):
			return "$329–$399", "mid"
		default:
			return "$499–$699", "upper_mid"
		}

	case "honor", "huawei":
		switch {
		case strings.Contains(n, "magic v") || strings.Contains(n, "mate xt") || strings.Contains(n, "ultimate") || strings.Contains(n, "pura 70 ultra"):
			return "$1,199–$1,899", "ultra"
		case strings.Contains(n, "magic") || strings.Contains(n, "mate ") || strings.Contains(n, "pura "):
			return "$749–$1,099", "flagship"
		case strings.Contains(n, "nova") || strings.Contains(n, "200") || strings.Contains(n, "90"):
			return "$349–$549", "upper_mid"
		default:
			return "$139–$269", "mid"
		}

	case "tecno", "infinix":
		switch {
		case strings.Contains(n, "phantom") || strings.Contains(n, "zero"):
			return "$329–$599", "upper_mid"
		case strings.Contains(n, "camon") || strings.Contains(n, "note ") || strings.Contains(n, "gt "):
			return "$179–$289", "mid"
		case strings.Contains(n, "pop") || strings.Contains(n, "smart"):
			return "$79–$119", "entry"
		default:
			return "$109–$179", "entry"
		}

	case "amazon":
		return "$59–$149", "entry"

	case "itel", "lava", "aiplus", "hmd global":
		return "$79–$159", "entry"

	case "lenovo":
		if category == "tablet" {
			return "$149–$349", "mid"
		}
		return "$199–$399", "mid"

	case "sony", "asus":
		return "$699–$1,199", "flagship"
	}

	if category == "tablet" {
		return "$159–$399", "mid"
	}
	if category == "phone" {
		return "$129–$299", "mid"
	}
	return "", ""
}
