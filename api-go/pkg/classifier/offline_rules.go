package classifier

import (
	"log"
	"strings"
	"time"

	"demosite-api/model"

	"gorm.io/gorm"
)

type offlineISPRule struct {
	Category   string
	Confidence int
	Reason     string
}

// knownASNCatalog 高频真实 ASN 精确分类表（覆盖全球主流云/代理/移动蜂窝/住宅宽带运营商，0ms 离线生效）
var knownASNCatalog = map[string]offlineISPRule{
	// === 主流海外移动蜂窝 ===
	"AS55836":  {model.IspCategoryMobile, 95, "Reliance Jio 印度移动蜂窝网络"},
	"AS45609":  {model.IspCategoryMobile, 95, "Bharti Airtel 印度移动蜂窝网络"},
	"AS38266":  {model.IspCategoryMobile, 95, "Vodafone Idea 印度移动蜂窝网络"},
	"AS45271":  {model.IspCategoryMobile, 95, "Vodafone Idea 印度移动蜂窝网络"},
	"AS24432":  {model.IspCategoryMobile, 94, "Robi / TM International 孟加拉移动网络"},
	"AS24389":  {model.IspCategoryMobile, 95, "GrameenPhone 孟加拉移动蜂窝网络"},
	"AS45245":  {model.IspCategoryMobile, 95, "Banglalink 孟加拉移动蜂窝网络"},
	"AS58717":  {model.IspCategoryMobile, 92, "Teletalk 孟加拉移动网络"},
	"AS9605":   {model.IspCategoryMobile, 95, "NTT DOCOMO 日本移动网络"},
	"AS138384": {model.IspCategoryMobile, 95, "Rakuten Mobile 日本移动网络"},
	"AS17676":  {model.IspCategoryMobile, 90, "SoftBank BB 日本移动/宽带网络"},
	"AS21928":  {model.IspCategoryMobile, 95, "T-Mobile USA 移动蜂窝网络"},
	"AS22394":  {model.IspCategoryMobile, 95, "Verizon Wireless 移动蜂窝网络"},
	"AS20057":  {model.IspCategoryMobile, 95, "AT&T Mobility 移动蜂窝网络"},
	"AS27651":  {model.IspCategoryMobile, 92, "Entel Chile 移动/电信网络"},
	"AS52341":  {model.IspCategoryMobile, 94, "WOM SpA 智利移动蜂窝网络"},
	"AS264694": {model.IspCategoryMobile, 94, "WOM Chile 移动蜂窝网络"},
	"AS27995":  {model.IspCategoryMobile, 92, "Claro Chile 移动/宽带网络"},
	"AS12252":  {model.IspCategoryMobile, 92, "America Movil Peru / Claro 秘鲁移动网络"},
	"AS37577":  {model.IspCategoryMobile, 92, "Orange Burkina Faso 移动网络"},
	"AS28403":  {model.IspCategoryMobile, 94, "Telcel 墨西哥移动网络"},
	"AS23693":  {model.IspCategoryMobile, 95, "Telkomsel 印尼移动网络"},
	"AS24203":  {model.IspCategoryMobile, 94, "XL Axiata 印尼移动网络"},
	"AS4761":   {model.IspCategoryMobile, 94, "Indosat 印尼移动网络"},
	"AS7552":   {model.IspCategoryMobile, 92, "Viettel 越南移动/电信网络"},
	"AS131429": {model.IspCategoryMobile, 94, "Mobifone 越南移动网络"},
	"AS132199": {model.IspCategoryMobile, 94, "Globe Telecom 菲律宾移动网络"},
	"AS10139":  {model.IspCategoryMobile, 94, "Smart Communications 菲律宾移动网络"},
	"AS133481": {model.IspCategoryMobile, 94, "AIS 泰国移动网络"},
	"AS132061": {model.IspCategoryMobile, 94, "TrueMove H 泰国移动网络"},
	"AS9534":   {model.IspCategoryMobile, 94, "Maxis 马来西亚移动网络"},
	"AS24514":  {model.IspCategoryMobile, 94, "Digi 马来西亚移动网络"},
	"AS10030":  {model.IspCategoryMobile, 94, "Celcom 马来西亚移动网络"},
	"AS9644":   {model.IspCategoryMobile, 95, "SK Telecom 韩国移动网络"},
	"AS17858":  {model.IspCategoryMobile, 92, "LG Uplus 韩国移动/宽带"},

	// === 主流海外住宅宽带 ===
	"AS24560":  {model.IspCategoryResidential, 94, "Bharti Airtel Telemedia 印度固网宽带"},
	"AS9829":   {model.IspCategoryResidential, 92, "BSNL National Internet Backbone 印度宽带"},
	"AS138754": {model.IspCategoryResidential, 90, "Kerala Communicators Cable 印度有线宽带"},
	"AS24309":  {model.IspCategoryResidential, 92, "ACT Fibernet 印度光纤宽带"},
	"AS17488":  {model.IspCategoryResidential, 92, "Hathway Cable 印度有线宽带"},
	"AS133982": {model.IspCategoryResidential, 92, "Excitel Broadband 印度宽带"},
	"AS45916":  {model.IspCategoryResidential, 92, "Gujarat Telelink / GTPL 印度宽带"},
	"AS133661": {model.IspCategoryResidential, 90, "Netplus Broadband 印度宽带"},
	"AS23860":  {model.IspCategoryResidential, 92, "Alliance Broadband 印度宽带"},
	"AS17665":  {model.IspCategoryResidential, 90, "ONEOTT Intertainment 印度宽带"},
	"AS63969":  {model.IspCategoryResidential, 90, "Race Online 孟加拉宽带"},
	"AS23688":  {model.IspCategoryResidential, 90, "Link3 Technologies 孟加拉宽带"},
	"AS23956":  {model.IspCategoryResidential, 90, "Amber IT 孟加拉宽带"},
	"AS58689":  {model.IspCategoryResidential, 88, "ICC Communication 孟加拉宽带"},
	"AS131464": {model.IspCategoryResidential, 90, "Digi Jadoo Broadband 孟加拉宽带"},
	"AS137967": {model.IspCategoryResidential, 88, "Digicon Telecommunication 孟加拉宽带"},
	"AS138640": {model.IspCategoryResidential, 88, "HelloTech Limited 孟加拉宽带"},
	"AS14593":  {model.IspCategoryResidential, 94, "Starlink / SpaceX 卫星住宅宽带"},
	"AS27901":  {model.IspCategoryResidential, 90, "Pacifico Cable 智利宽带"},
	"AS18126":  {model.IspCategoryResidential, 92, "Chubu Telecommunications 日本光纤宽带"},
	"AS2519":   {model.IspCategoryResidential, 92, "ARTERIA Networks 日本宽带"},
	"AS8151":   {model.IspCategoryResidential, 94, "Uninet / Telmex 墨西哥住宅宽带"},
	"AS17072":  {model.IspCategoryResidential, 92, "Totalplay 墨西哥光纤宽带"},
	"AS28548":  {model.IspCategoryResidential, 92, "Izzi / Cablevision 墨西哥宽带"},
	"AS13999":  {model.IspCategoryResidential, 92, "Megacable 墨西哥宽带"},
	"AS7418":   {model.IspCategoryResidential, 94, "Telefónica Chile 智利宽带"},
	"AS22047":  {model.IspCategoryResidential, 94, "VTR 智利住宅宽带"},
	"AS2516":   {model.IspCategoryResidential, 94, "KDDI 日本住宅宽带"},
	"AS2518":   {model.IspCategoryResidential, 94, "BIGLOBE 日本住宅宽带"},
	"AS2527":   {model.IspCategoryResidential, 94, "Sony Network Communications 日本宽带"},
	"AS9824":   {model.IspCategoryResidential, 94, "JCOM 日本有线宽带"},
	"AS4713":   {model.IspCategoryResidential, 92, "NTT OCN 日本宽带"},
	"AS7922":   {model.IspCategoryResidential, 95, "Comcast Xfinity 美国住宅宽带"},
	"AS20115":  {model.IspCategoryResidential, 95, "Charter Spectrum 美国住宅宽带"},
	"AS7018":   {model.IspCategoryResidential, 95, "AT&T 美国宽带"},
	"AS701":    {model.IspCategoryResidential, 95, "Verizon 美国宽带"},
	"AS22773":  {model.IspCategoryResidential, 95, "Cox Communications 美国住宅宽带"},
	"AS3320":   {model.IspCategoryResidential, 95, "Deutsche Telekom 德国住宅宽带"},
	"AS3215":   {model.IspCategoryResidential, 95, "Orange France 法国住宅宽带"},
	"AS12322":  {model.IspCategoryResidential, 95, "Free SAS 法国住宅宽带"},
	"AS2856":   {model.IspCategoryResidential, 95, "BT Group 英国住宅宽带"},
	"AS5089":   {model.IspCategoryResidential, 95, "Virgin Media 英国住宅宽带"},
	"AS5607":   {model.IspCategoryResidential, 95, "Sky UK 英国住宅宽带"},
	"AS4766":   {model.IspCategoryResidential, 94, "KT Corp 韩国宽带"},
	"AS9318":   {model.IspCategoryResidential, 94, "SK Broadband 韩国宽带"},
	"AS7713":   {model.IspCategoryResidential, 94, "Telkom Indonesia / IndiHome 印尼宽带"},
	"AS45899":  {model.IspCategoryResidential, 94, "VNPT 越南宽带"},
	"AS18403":  {model.IspCategoryResidential, 94, "FPT Telecom 越南宽带"},
	"AS9299":   {model.IspCategoryResidential, 94, "PLDT 菲律宾宽带"},
	"AS17639":  {model.IspCategoryResidential, 94, "Converge ICT 菲律宾宽带"},
	"AS4788":   {model.IspCategoryResidential, 94, "TM Net / Unifi 马来西亚宽带"},
	"AS3758":   {model.IspCategoryResidential, 94, "SingTel 新加坡宽带"},
	"AS4657":   {model.IspCategoryResidential, 94, "StarHub 新加坡宽带"},
	"AS28573":  {model.IspCategoryResidential, 94, "Claro Brasil 巴西住宅宽带"},
	"AS26599":  {model.IspCategoryResidential, 94, "Vivo / Telefônica Brasil 巴西宽带"},

	// === 代理 / VPN ===
	"AS39832":  {model.IspCategoryProxy, 95, "Opera Software 代理/压缩中转网络"},
	"AS212238": {model.IspCategoryVPN, 94, "Datacamp / CDN77 VPN 常用节点"},
	"AS9009":   {model.IspCategoryVPN, 92, "M247 常用 VPN / 代理机房"},
	"AS60068":  {model.IspCategoryVPN, 90, "Datacamp Limited 常用代理/CDN"},
	"AS209103": {model.IspCategoryVPN, 92, "Proton / VPN 节点"},
	"AS198093": {model.IspCategoryVPN, 94, "Mullvad VPN"},

	// === 主流云厂商 / 数据中心 / IDC ===
	"AS13335":  {model.IspCategoryHosting, 98, "Cloudflare 云/CDN 节点"},
	"AS16509":  {model.IspCategoryHosting, 98, "Amazon AWS 数据中心"},
	"AS14618":  {model.IspCategoryHosting, 98, "Amazon AWS 数据中心"},
	"AS15169":  {model.IspCategoryHosting, 98, "Google LLC / Cloud 数据中心"},
	"AS396982": {model.IspCategoryHosting, 98, "Google Cloud 数据中心"},
	"AS8075":   {model.IspCategoryHosting, 98, "Microsoft Azure 数据中心"},
	"AS14061":  {model.IspCategoryHosting, 98, "DigitalOcean 云服务器"},
	"AS24940":  {model.IspCategoryHosting, 98, "Hetzner Online 数据中心"},
	"AS16276":  {model.IspCategoryHosting, 98, "OVHcloud 数据中心"},
	"AS20473":  {model.IspCategoryHosting, 98, "Vultr / Constant 数据中心"},
	"AS63949":  {model.IspCategoryHosting, 98, "Akamai / Linode 数据中心"},
	"AS45102":  {model.IspCategoryHosting, 98, "Alibaba Cloud 阿里云数据中心"},
	"AS37963":  {model.IspCategoryHosting, 98, "Alibaba Cloud 阿里云数据中心"},
	"AS132203": {model.IspCategoryHosting, 98, "Tencent Cloud 腾讯云数据中心"},
	"AS45090":  {model.IspCategoryHosting, 98, "Tencent Cloud 腾讯云数据中心"},
	"AS31898":  {model.IspCategoryHosting, 98, "Oracle Cloud 数据中心"},
	"AS136907": {model.IspCategoryHosting, 98, "Huawei Cloud 华为云数据中心"},
	"AS51167":  {model.IspCategoryHosting, 96, "Contabo 数据中心"},
	"AS12876":  {model.IspCategoryHosting, 96, "Scaleway / Online S.A.S 数据中心"},
	"AS54113":  {model.IspCategoryHosting, 96, "Fastly CDN/数据中心"},
	"AS20940":  {model.IspCategoryHosting, 96, "Akamai Technologies 数据中心"},
	"AS36352":  {model.IspCategoryHosting, 95, "ColoCrossing 数据中心"},
	"AS46606":  {model.IspCategoryHosting, 95, "Unified Layer 数据中心"},
	"AS199524": {model.IspCategoryHosting, 95, "G-Core Labs 数据中心"},
	"AS21859":  {model.IspCategoryHosting, 95, "Zenlayer 数据中心"},
	"AS398101": {model.IspCategoryHosting, 95, "GoDaddy 数据中心"},
	"AS174":    {model.IspCategoryHosting, 90, "Cogent Communications 骨干/机房"},
}

// ResolveOffline 使用内置 ASN 精确库 + 运营商/组织关键词规则 0ms 离线识别 IP 类型。
func ResolveOffline(asn, isp, org string) LookupResult {
	key := normalizeASN(asn)
	if key != "" {
		if hit, ok := knownASNCatalog[key]; ok {
			return LookupResult{
				Found:       true,
				Category:    hit.Category,
				Confidence:  hit.Confidence,
				AIReasoning: hit.Reason,
			}
		}
	}

	hay := strings.ToLower(strings.TrimSpace(isp + " " + org))
	if hay == "" {
		return LookupResult{}
	}

	// 1. VPN 明确特征
	for _, kw := range []string{
		"nordvpn", "expressvpn", "mullvad", "protonvpn", "proton ag", "surfshark",
		"private internet access", "cyberghost", "windscribe", "vyprvpn", "purevpn",
		"tunnelbear", "hotspot shield", "vpn ", " vpn", "openvpn", "wireguard",
	} {
		if strings.Contains(hay, kw) {
			return LookupResult{
				Found:       true,
				Category:    model.IspCategoryVPN,
				Confidence:  90,
				AIReasoning: "内置运营商规则识别: VPN 服务商",
			}
		}
	}

	// 2. Proxy / 匿名中转
	for _, kw := range []string{
		"opera software", "tor exit", "tor project", "bright data", "luminati",
		"oxylabs", "smartproxy", "netnut", "packetstream", "proxy", "anonymizer",
	} {
		if strings.Contains(hay, kw) {
			return LookupResult{
				Found:       true,
				Category:    model.IspCategoryProxy,
				Confidence:  88,
				AIReasoning: "内置运营商规则识别: 代理/中转网络",
			}
		}
	}

	// 3. 云服务商 / IDC / 机房
	for _, kw := range []string{
		"amazon", "aws", "google cloud", "google llc", "microsoft corporation", "azure",
		"digitalocean", "cloudflare", "hetzner", "ovh", "vultr", "linode", "akamai",
		"alibaba", "aliyun", "tencent", "oracle", "huawei cloud", "contabo", "scaleway",
		"leaseweb", "choopa", "datacamp", "m247", "rackspace", "fastly", "equinix",
		"g-core", "gcore", "zenlayer", "ucloud", "byteplus", "kamatera", "upcloud",
		"ionos", "godaddy", "hostinger", "namecheap", "bluehost", "dreamhost",
		"hosting", "datacenter", "data center", "colocation", "colo ", "vps", "server",
		"cloud", "idc", "dedicated", "cdn",
	} {
		if strings.Contains(hay, kw) {
			return LookupResult{
				Found:       true,
				Category:    model.IspCategoryHosting,
				Confidence:  88,
				AIReasoning: "内置运营商规则识别: 云/数据中心机房",
			}
		}
	}

	// 4. 移动蜂窝运营商
	for _, kw := range []string{
		"mobile", "cellular", "wireless", "mobility", "lte", "5g",
		"reliance jio", "bharti airtel", "vodafone", "grameenphone", "banglalink",
		"robi axiata", "tm international", "t-mobile", "docomo", "telkomsel",
		"xl axiata", "indosat", "viettel", "mobifone", "smart communications",
		"globe telecom", "truemove", "dtac", "maxis", "celcom", "digi telecommunications",
		"entel", "wom ", "telcel", "digicel", "safaricom", "mtn ", "airtel",
		"softbank", "kddi", "rakuten", "sk telecom", "o2 ", "three uk", "ee limited",
	} {
		if strings.Contains(hay, kw) && !strings.Contains(hay, "telemedia") && !strings.Contains(hay, "broadband") && !strings.Contains(hay, "cable") {
			return LookupResult{
				Found:       true,
				Category:    model.IspCategoryMobile,
				Confidence:  85,
				AIReasoning: "内置运营商规则识别: 移动蜂窝网络",
			}
		}
	}

	// 5. 住宅宽带 / 固网 ISP
	for _, kw := range []string{
		"broadband", "cable", "fiber", "fibre", "ftth", "adsl", "vdsl", "dsl",
		"telemedia", "residential", "internet service", "isp", "telecom", "telekom",
		"telecommunications", "telefonica", "telefónica", "communications",
		"comcast", "xfinity", "charter", "spectrum", "cox ", "verizon", "at&t",
		"bell canada", "rogers", "telus", "bt group", "virgin media", "sky uk",
		"orange", "free sas", "sfr", "movistar", "claro", "telmex", "uninet",
		"totalplay", "izzi", "megacable", "vtr", "directv", "biglobe", "jcom",
		"nifty", "ocn", "sony network", "kt corp", "lg uplus", "singtel", "starhub",
		"pldt", "converge", "tm net", "unifi", "vnpt", "fpt ", "telkom", "indihome",
		"biznet", "myrepublic", "act fibernet", "hathway", "bsnl", "national internet backbone",
		"railtel", "alliance broadband", "tikona", "excitel", "gtpl", "asianet",
		"race online", "amber it", "link3", "carnival", "dot internet", "online limited",
		"network", "net ", "internet", "online",
	} {
		if strings.Contains(hay, kw) {
			return LookupResult{
				Found:       true,
				Category:    model.IspCategoryResidential,
				Confidence:  80,
				AIReasoning: "内置运营商规则识别: 宽带/电信接入商",
			}
		}
	}

	// 6. 企业 / 机构 / 教育专线
	for _, kw := range []string{
		"university", "college", "institute", "school", "education", "academic",
		"hospital", "bank", "financial", "insurance", "government", "ministry",
		"enterprise", "corporation", "corp.", "ltd", "limited", "inc.", "llc", "gmbh", "s.a.",
	} {
		if strings.Contains(hay, kw) {
			return LookupResult{
				Found:       true,
				Category:    model.IspCategoryBusiness,
				Confidence:  72,
				AIReasoning: "内置运营商规则识别: 企业/机构网络",
			}
		}
	}

	return LookupResult{}
}

// BackfillCatalogDB 扫描所有未分类且未人工锁定的运营商 ASN，用内置规则即时分类（单调游标 id > lastID）。
func BackfillCatalogDB(db *gorm.DB, cache *lookupCache) (scanned int, updated int, err error) {
	if db == nil {
		return 0, 0, nil
	}
	const batchSize = 500
	var lastID uint
	now := time.Now()
	for {
		var list []model.IspClassification
		qErr := db.Where("id > ? AND manual_override = ? AND category = ?",
			lastID, false, model.IspCategoryUnknown).
			Order("id ASC").
			Limit(batchSize).
			Find(&list).Error
		if qErr != nil {
			return scanned, updated, qErr
		}
		if len(list) == 0 {
			break
		}
		for _, rec := range list {
			lastID = rec.ID
			scanned++
			resolved := ResolveOffline(rec.ASN, rec.ISP, rec.Org)
			if !resolved.Found {
				continue
			}
			if uErr := db.Model(&model.IspClassification{}).
				Where("id = ? AND manual_override = ?", rec.ID, false).
				Updates(map[string]interface{}{
					"category":      resolved.Category,
					"confidence":    resolved.Confidence,
					"ai_reasoning":  resolved.AIReasoning,
					"ai_model":      "builtin-rules",
					"classified_at": now,
				}).Error; uErr == nil {
				if cache != nil {
					cache.Invalidate(rec.ASN)
				}
				updated++
			}
		}
		if len(list) < batchSize {
			break
		}
	}
	if updated > 0 {
		log.Printf("[classifier] 内置运营商规则已自动补全 %d / %d 条存量 ASN", updated, scanned)
	}
	return scanned, updated, nil
}

// BackfillHistoricalIPTypes 将已分类的 isp_classifications 同步回填到 click_logs 与 package_install_logs 的 ip_type。
func BackfillHistoricalIPTypes(db *gorm.DB) (clickUpdated int, installUpdated int, err error) {
	if db == nil {
		return 0, 0, nil
	}
	asnMap := make(map[string]string, 1024)
	var lastID uint
	for {
		var rows []model.IspClassification
		if qErr := db.Select("id, asn, category").
			Where("id > ? AND category <> '' AND category <> ?", lastID, model.IspCategoryUnknown).
			Order("id ASC").
			Limit(1000).
			Find(&rows).Error; qErr != nil {
			return 0, 0, qErr
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			lastID = r.ID
			if k := normalizeASN(r.ASN); k != "" {
				asnMap[k] = r.Category
			}
		}
		if len(rows) < 1000 {
			break
		}
	}

	const batchSize = 500
	var clickLastID uint
	for {
		var rows []model.ClickLog
		if qErr := db.Select("id, asn, isp, ip_type").
			Where("id > ? AND (ip_type = '' OR ip_type = 'unknown') AND (asn <> '' OR isp <> '')", clickLastID).
			Order("id ASC").
			Limit(batchSize).
			Find(&rows).Error; qErr != nil {
			return clickUpdated, installUpdated, qErr
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			clickLastID = r.ID
			cat := ""
			if k := normalizeASN(r.ASN); k != "" {
				cat = asnMap[k]
			}
			if cat == "" {
				if off := ResolveOffline(r.ASN, r.ISP, ""); off.Found {
					cat = off.Category
				}
			}
			if cat == "" {
				continue
			}
			if uErr := db.Model(&model.ClickLog{}).Where("id = ?", r.ID).Update("ip_type", cat).Error; uErr != nil {
				return clickUpdated, installUpdated, uErr
			}
			clickUpdated++
		}
		if len(rows) < batchSize {
			break
		}
	}

	var instLastID uint
	for {
		var rows []model.PackageInstallLog
		if qErr := db.Select("id, asn, isp, ip_type").
			Where("id > ? AND (ip_type = '' OR ip_type = 'unknown') AND (asn <> '' OR isp <> '')", instLastID).
			Order("id ASC").
			Limit(batchSize).
			Find(&rows).Error; qErr != nil {
			return clickUpdated, installUpdated, qErr
		}
		if len(rows) == 0 {
			break
		}
		for _, r := range rows {
			instLastID = r.ID
			cat := ""
			if k := normalizeASN(r.ASN); k != "" {
				cat = asnMap[k]
			}
			if cat == "" {
				if off := ResolveOffline(r.ASN, r.ISP, ""); off.Found {
					cat = off.Category
				}
			}
			if cat == "" {
				continue
			}
			if uErr := db.Model(&model.PackageInstallLog{}).Where("id = ?", r.ID).Update("ip_type", cat).Error; uErr != nil {
				return clickUpdated, installUpdated, uErr
			}
			installUpdated++
		}
		if len(rows) < batchSize {
			break
		}
	}

	if clickUpdated > 0 || installUpdated > 0 {
		log.Printf("[classifier] 历史 IP 类型回填完成: click_logs=%d, package_install_logs=%d", clickUpdated, installUpdated)
	}
	return clickUpdated, installUpdated, nil
}
