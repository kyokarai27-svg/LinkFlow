package cloakcache

import (
	"strings"
	"testing"
	"time"

	"demosite-api/model"
)

// legacyMatch 是改造前 controller 里那套 DB 版匹配逻辑的等价复刻,
// 用来做「新内存版行为必须与旧版逐条一致」的对拍。
//
// 对应改造前的 evaluateCloakRules / matchAllConditions / matchCondition / containsIgnoreCase。
func legacyMatch(groups []model.CloakGroup, rules []model.CloakRule, linkGroupID *uint, v *Visitor) (string, string, *uint) {
	// 模拟 SQL: WHERE is_active AND (is_global OR id = linkGroupID) ORDER BY priority, id
	var cand []model.CloakGroup
	for _, g := range groups {
		if !g.IsActive {
			continue
		}
		if g.IsGlobal || (linkGroupID != nil && g.ID == *linkGroupID) {
			cand = append(cand, g)
		}
	}
	stableSortGroups(cand)

	byGroup := map[uint][]model.CloakRule{}
	for _, r := range rules {
		if !r.IsActive {
			continue
		}
		byGroup[r.GroupID] = append(byGroup[r.GroupID], r)
	}

	for _, g := range cand {
		for _, rule := range byGroup[g.ID] {
			if !legacyMatchAll(rule.Conditions, v) {
				continue
			}
			u := rule.SafePageUrl
			if rule.Action == "show_offer" || rule.Action == "redirect" {
				u = rule.OfferPageUrl
			}
			id := rule.ID
			return rule.Action, u, &id
		}
	}
	return "", "", nil
}

func stableSortGroups(g []model.CloakGroup) {
	for i := 1; i < len(g); i++ {
		for j := i; j > 0; j-- {
			a, b := g[j-1], g[j]
			if a.Priority < b.Priority || (a.Priority == b.Priority && a.ID <= b.ID) {
				break
			}
			g[j-1], g[j] = g[j], g[j-1]
		}
	}
}

func legacyMatchAll(conds []model.CloakCondition, v *Visitor) bool {
	if len(conds) == 0 {
		return false
	}
	for _, c := range conds {
		if !legacyMatchOne(c, v) {
			return false
		}
	}
	return true
}

func legacyMatchOne(cond model.CloakCondition, v *Visitor) bool {
	var target string
	switch cond.Type {
	case "country":
		target = v.Country
	case "device":
		target = v.Device
	case "device_model":
		target = v.DeviceModel
	case "device_brand":
		target = v.DeviceBrand
	case "browser":
		target = v.Browser
	case "os":
		target = v.OS
	case "os_version":
		target = v.OSVersion
	case "language":
		target = v.Language
	case "referer":
		target = v.Referrer
	case "crawler":
		target = v.Crawler
	case "ip_type":
		target = v.IPType
	case "isp":
		target = v.ISP
	case "region":
		target = v.Region
	case "city":
		target = v.City
	default:
		return true
	}

	lower := strings.ToLower(target)
	found := false
	for _, val := range cond.Values {
		if strings.ToLower(val) == lower || strings.Contains(lower, strings.ToLower(val)) {
			found = true
			break
		}
	}
	if cond.Operator == "include" {
		return found
	}
	return !found
}

// newCache 造一个只带快照、不连 DB 的 Cache,供纯逻辑测试
func newCache(groups []model.CloakGroup, rules []model.CloakRule) *Cache {
	c := &Cache{}
	c.snap.Store(buildSnapshot(activeGroups(groups), activeRules(rules)))
	return c
}

// activeGroups / activeRules 模拟 Reload 里 SQL 的 is_active 过滤 + 排序
func activeGroups(in []model.CloakGroup) []model.CloakGroup {
	var out []model.CloakGroup
	for _, g := range in {
		if g.IsActive {
			out = append(out, g)
		}
	}
	stableSortGroups(out)
	return out
}

func activeRules(in []model.CloakRule) []model.CloakRule {
	var out []model.CloakRule
	for _, r := range in {
		if r.IsActive {
			out = append(out, r)
		}
	}
	// 模拟 ORDER BY group_id, priority, id
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			a, b := out[j-1], out[j]
			less := a.GroupID < b.GroupID ||
				(a.GroupID == b.GroupID && a.Priority < b.Priority) ||
				(a.GroupID == b.GroupID && a.Priority == b.Priority && a.ID <= b.ID)
			if less {
				break
			}
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
	return out
}

func uptr(u uint) *uint { return &u }

// 一套覆盖分组优先级 / 组内优先级 / include-exclude / 大小写 / 子串 的规则集
func fixture() ([]model.CloakGroup, []model.CloakRule) {
	groups := []model.CloakGroup{
		{ID: 1, IsActive: true, IsGlobal: true, Priority: 10},   // 全局,最先评估
		{ID: 2, IsActive: true, IsGlobal: false, Priority: 5},   // 非全局但优先级更高
		{ID: 3, IsActive: false, IsGlobal: true, Priority: 1},   // 停用,永远不参与
		{ID: 4, IsActive: true, IsGlobal: false, Priority: 100}, // 非全局,靠后
	}
	rules := []model.CloakRule{
		// 组 1:拦中国大陆移动端
		{ID: 11, GroupID: 1, IsActive: true, Priority: 1, Action: "show_safe",
			SafePageUrl: "https://safe.example/g1",
			Conditions: []model.CloakCondition{
				{Type: "country", Operator: "include", Values: model.StringArray{"CN"}},
				{Type: "device", Operator: "include", Values: model.StringArray{"mobile"}},
			}},
		// 组 1:排除 Chrome 之外的浏览器
		{ID: 12, GroupID: 1, IsActive: true, Priority: 2, Action: "block",
			Conditions: []model.CloakCondition{
				{Type: "browser", Operator: "exclude", Values: model.StringArray{"chrome"}},
			}},
		// 组 2:爬虫直接放安全页(组优先级 5,比组 1 先评估)
		{ID: 21, GroupID: 2, IsActive: true, Priority: 1, Action: "redirect",
			OfferPageUrl: "https://offer.example/g2",
			Conditions: []model.CloakCondition{
				{Type: "crawler", Operator: "include", Values: model.StringArray{"googlebot"}},
			}},
		// 组 2:停用的规则,不该命中
		{ID: 22, GroupID: 2, IsActive: false, Priority: 0, Action: "block",
			Conditions: []model.CloakCondition{
				{Type: "country", Operator: "include", Values: model.StringArray{"CN"}},
			}},
		// 组 3 挂在停用分组下
		{ID: 31, GroupID: 3, IsActive: true, Priority: 1, Action: "block",
			Conditions: []model.CloakCondition{
				{Type: "country", Operator: "include", Values: model.StringArray{"CN"}},
			}},
		// 组 4:空条件规则 —— 必须视为不命中
		{ID: 41, GroupID: 4, IsActive: true, Priority: 1, Action: "block",
			Conditions: []model.CloakCondition{}},
		// 组 4:子串匹配 ISP
		{ID: 42, GroupID: 4, IsActive: true, Priority: 2, Action: "show_offer",
			OfferPageUrl: "https://offer.example/g4",
			Conditions: []model.CloakCondition{
				{Type: "isp", Operator: "include", Values: model.StringArray{"alibaba"}},
			}},
	}
	return groups, rules
}

func TestMatchAgreesWithLegacy(t *testing.T) {
	groups, rules := fixture()
	cache := newCache(groups, rules)

	cases := []struct {
		name        string
		linkGroupID *uint
		v           Visitor
	}{
		{"中国移动端 Chrome / 无绑定分组", nil,
			Visitor{Country: "CN", Device: "mobile", Browser: "Chrome"}},
		{"中国移动端 Safari(触发 exclude 规则)", nil,
			Visitor{Country: "CN", Device: "mobile", Browser: "Safari"}},
		{"美国桌面 Chrome — 全不命中", nil,
			Visitor{Country: "US", Device: "desktop", Browser: "Chrome"}},
		{"googlebot + 绑定组 2 → 组 2 优先级更高先命中", uptr(2),
			Visitor{Country: "CN", Device: "mobile", Browser: "Chrome", Crawler: "googlebot"}},
		{"googlebot 但没绑组 2 → 组 2 不参与", nil,
			Visitor{Country: "CN", Device: "mobile", Browser: "Chrome", Crawler: "googlebot"}},
		{"绑定停用的组 3 → 组 3 不参与", uptr(3),
			Visitor{Country: "CN", Device: "desktop", Browser: "Chrome"}},
		{"绑定组 4 空条件规则不命中,落到 ISP 子串规则", uptr(4),
			Visitor{Country: "US", Device: "desktop", Browser: "Chrome", ISP: "Alibaba Cloud LLC"}},
		{"绑定组 4 但 ISP 不匹配 → 全不命中", uptr(4),
			Visitor{Country: "US", Device: "desktop", Browser: "Chrome", ISP: "Comcast"}},
		{"大小写混写的国家码", nil,
			Visitor{Country: "cn", Device: "Mobile", Browser: "Chrome"}},
		{"绑定不存在的分组 id", uptr(999),
			Visitor{Country: "US", Device: "desktop", Browser: "Chrome"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := tc.v
			gotAction, gotURL, gotID := cache.Match(tc.linkGroupID, &v)

			g, r := fixture()
			wantAction, wantURL, wantID := legacyMatch(g, r, tc.linkGroupID, &v)

			if gotAction != wantAction || gotURL != wantURL {
				t.Errorf("action/url 不一致:\n 新版 = (%q, %q)\n 旧版 = (%q, %q)",
					gotAction, gotURL, wantAction, wantURL)
			}
			switch {
			case gotID == nil && wantID != nil:
				t.Errorf("ruleID 不一致: 新版 nil, 旧版 %d", *wantID)
			case gotID != nil && wantID == nil:
				t.Errorf("ruleID 不一致: 新版 %d, 旧版 nil", *gotID)
			case gotID != nil && wantID != nil && *gotID != *wantID:
				t.Errorf("ruleID 不一致: 新版 %d, 旧版 %d", *gotID, *wantID)
			}
		})
	}
}

func TestEmptyConditionsNeverMatch(t *testing.T) {
	groups := []model.CloakGroup{{ID: 1, IsActive: true, IsGlobal: true, Priority: 1}}
	rules := []model.CloakRule{
		{ID: 1, GroupID: 1, IsActive: true, Action: "block", Conditions: nil},
	}
	cache := newCache(groups, rules)
	v := Visitor{Country: "CN"}
	if action, _, id := cache.Match(nil, &v); action != "" || id != nil {
		t.Fatalf("空条件规则不该命中,却返回 action=%q id=%v", action, id)
	}
}

func TestNeedsCrawler(t *testing.T) {
	noCrawler := newCache(
		[]model.CloakGroup{{ID: 1, IsActive: true, IsGlobal: true}},
		[]model.CloakRule{{ID: 1, GroupID: 1, IsActive: true, Conditions: []model.CloakCondition{
			{Type: "country", Operator: "include", Values: model.StringArray{"CN"}},
		}}},
	)
	if noCrawler.NeedsCrawler() {
		t.Error("没有 crawler 条件时 NeedsCrawler 应为 false(可跳过 UA 爬虫解析)")
	}

	withCrawler := newCache(
		[]model.CloakGroup{{ID: 1, IsActive: true, IsGlobal: true}},
		[]model.CloakRule{{ID: 1, GroupID: 1, IsActive: true, Conditions: []model.CloakCondition{
			{Type: "crawler", Operator: "include", Values: model.StringArray{"googlebot"}},
		}}},
	)
	if !withCrawler.NeedsCrawler() {
		t.Error("存在 crawler 条件时 NeedsCrawler 应为 true")
	}
}

func TestUnknownConditionTypePasses(t *testing.T) {
	// 未知条件类型放行(与改造前 default: return true 一致):
	// 该规则只有这一个未知条件,所以应当命中
	cache := newCache(
		[]model.CloakGroup{{ID: 1, IsActive: true, IsGlobal: true}},
		[]model.CloakRule{{ID: 7, GroupID: 1, IsActive: true, Action: "block",
			Conditions: []model.CloakCondition{
				{Type: "no_such_type", Operator: "include", Values: model.StringArray{"x"}},
			}}},
	)
	v := Visitor{}
	action, _, id := cache.Match(nil, &v)
	if action != "block" || id == nil || *id != 7 {
		t.Fatalf("未知条件类型应放行并命中规则 7,实际 action=%q id=%v", action, id)
	}
}

func TestGeoIPRequirement(t *testing.T) {
	groups := []model.CloakGroup{
		{ID: 1, IsActive: true, IsGlobal: false, Priority: 10}, // 仅设备/爬虫条件 → None
		{ID: 2, IsActive: true, IsGlobal: false, Priority: 10}, // 仅 country + device → CountryOnly
		{ID: 3, IsActive: true, IsGlobal: false, Priority: 10}, // 含 ip_type → Full
		{ID: 4, IsActive: false, IsGlobal: true, Priority: 1},  // 停用的全局分组 → 不计入
	}
	rules := []model.CloakRule{
		{ID: 10, GroupID: 1, IsActive: true, Conditions: []model.CloakCondition{
			{Type: "device", Operator: "include", Values: model.StringArray{"mobile"}},
			{Type: "crawler", Operator: "include", Values: model.StringArray{"googlebot"}},
		}},
		{ID: 20, GroupID: 2, IsActive: true, Conditions: []model.CloakCondition{
			{Type: "country", Operator: "include", Values: model.StringArray{"JP"}},
			{Type: "device", Operator: "include", Values: model.StringArray{"mobile"}},
		}},
		{ID: 30, GroupID: 3, IsActive: true, Conditions: []model.CloakCondition{
			{Type: "country", Operator: "include", Values: model.StringArray{"IN"}},
			{Type: "ip_type", Operator: "include", Values: model.StringArray{"hosting"}},
		}},
		{ID: 40, GroupID: 4, IsActive: true, Conditions: []model.CloakCondition{
			{Type: "isp", Operator: "include", Values: model.StringArray{"aws"}},
		}},
	}
	cache := newCache(groups, rules)

	if got := cache.GeoIPRequirement(nil); got != GeoIPNone {
		t.Fatalf("未绑定分组且无生效全局分组应为 GeoIPNone,实际 %v", got)
	}
	if got := cache.GeoIPRequirement(uptr(1)); got != GeoIPNone {
		t.Fatalf("仅设备/爬虫规则的分组应为 GeoIPNone,实际 %v", got)
	}
	if got := cache.GeoIPRequirement(uptr(2)); got != GeoIPCountryOnly {
		t.Fatalf("仅 country+device 的分组应为 GeoIPCountryOnly,实际 %v", got)
	}
	if got := cache.GeoIPRequirement(uptr(3)); got != GeoIPFull {
		t.Fatalf("含 ip_type 的分组应为 GeoIPFull,实际 %v", got)
	}

	// 全局分组启用 country 条件后,即使未绑定分组的短链也必须升级为 GeoIPCountryOnly
	groupsGlobal := []model.CloakGroup{{ID: 9, IsActive: true, IsGlobal: true, Priority: 1}}
	rulesGlobal := []model.CloakRule{{ID: 90, GroupID: 9, IsActive: true, Conditions: []model.CloakCondition{
		{Type: "country", Operator: "include", Values: model.StringArray{"US"}},
	}}}
	cacheGlobal := newCache(groupsGlobal, rulesGlobal)
	if got := cacheGlobal.GeoIPRequirement(nil); got != GeoIPCountryOnly {
		t.Fatalf("存在全局 country 分组时未绑定短链应为 GeoIPCountryOnly,实际 %v", got)
	}
}

func TestMatchSynonymDeviceAndIPType(t *testing.T) {
	groups := []model.CloakGroup{
		{ID: 1, IsActive: true, IsGlobal: false, Priority: 1},
		{ID: 2, IsActive: true, IsGlobal: false, Priority: 2},
		{ID: 3, IsActive: true, IsGlobal: false, Priority: 3},
		{ID: 4, IsActive: true, IsGlobal: false, Priority: 4},
	}
	rules := []model.CloakRule{
		{ID: 101, GroupID: 1, IsActive: true, Priority: 1, Action: "show_safe", SafePageUrl: "https://safe/m",
			Conditions: []model.CloakCondition{{Type: "device", Operator: "include", Values: model.StringArray{"mobile"}}}},
		{ID: 102, GroupID: 2, IsActive: true, Priority: 1, Action: "show_safe", SafePageUrl: "https://safe/p",
			Conditions: []model.CloakCondition{{Type: "device", Operator: "include", Values: model.StringArray{"phone"}}}},
		{ID: 103, GroupID: 3, IsActive: true, Priority: 1, Action: "block",
			Conditions: []model.CloakCondition{{Type: "ip_type", Operator: "include", Values: model.StringArray{"datacenter"}}}},
		{ID: 104, GroupID: 4, IsActive: true, Priority: 1, Action: "block",
			Conditions: []model.CloakCondition{{Type: "ip_type", Operator: "include", Values: model.StringArray{"hosting"}}}},
	}
	cache := newCache(groups, rules)

	if act, _, _ := cache.Match(uptr(1), &Visitor{Device: "phone"}); act != "show_safe" {
		t.Fatalf("device rule ['mobile'] MUST match visitor Device='phone', got %q", act)
	}
	if act, _, _ := cache.Match(uptr(2), &Visitor{Device: "mobile"}); act != "show_safe" {
		t.Fatalf("device rule ['phone'] MUST match visitor Device='mobile', got %q", act)
	}
	if act, _, _ := cache.Match(uptr(1), &Visitor{Device: "desktop"}); act != "" {
		t.Fatalf("device rule ['mobile'] MUST NOT match desktop, got %q", act)
	}
	if act, _, _ := cache.Match(uptr(3), &Visitor{IPType: "hosting"}); act != "block" {
		t.Fatalf("ip_type rule ['datacenter'] MUST match visitor IPType='hosting', got %q", act)
	}
	if act, _, _ := cache.Match(uptr(4), &Visitor{IPType: "datacenter"}); act != "block" {
		t.Fatalf("ip_type rule ['hosting'] MUST match visitor IPType='datacenter', got %q", act)
	}
	if act, _, _ := cache.Match(uptr(3), &Visitor{IPType: "residential"}); act != "" {
		t.Fatalf("ip_type rule ['datacenter'] MUST NOT match residential, got %q", act)
	}
}

func TestCloak20DimensionsOperatorsValidationAndMatchDetailed(t *testing.T) {
	// 1. ValidateCondition Fail-Closed checks
	if err := ValidateCondition("user_agent", "regex", []string{"[unclosed"}); err == nil {
		t.Fatalf("invalid regex MUST fail validation")
	}
	if err := ValidateCondition("ip_cidr", "cidr", []string{"999.999.1.1/24"}); err == nil {
		t.Fatalf("invalid CIDR MUST fail validation")
	}
	if err := ValidateCondition("schedule_hour", "include", []string{"25-30"}); err == nil {
		t.Fatalf("invalid schedule_hour MUST fail validation")
	}
	// 空 values 阻断：防止 exclude 或 url_param missing 误杀 100% 流量
	if err := ValidateCondition("country", "exclude", []string{}); err == nil {
		t.Fatalf("empty values on exclude MUST fail validation")
	}
	if err := ValidateCondition("url_param", "missing", []string{"  "}); err == nil {
		t.Fatalf("empty values on url_param missing MUST fail validation")
	}
	if err := ValidateCondition("url_param", "include", []string{"utm_source="}); err == nil {
		t.Fatalf("key= with empty value on url_param MUST fail validation")
	}
	// 非法维度 × 操作符组合必须拒绝
	if err := ValidateCondition("schedule_hour", "missing", []string{"09"}); err == nil {
		t.Fatalf("schedule_hour + missing MUST fail validation")
	}
	if err := ValidateCondition("ip_cidr", "regex", []string{"1.2.3.4"}); err == nil {
		t.Fatalf("ip_cidr + regex MUST fail validation")
	}
	if err := ValidateCondition("country", "cidr", []string{"1.2.3.0/24"}); err == nil {
		t.Fatalf("country + cidr MUST fail validation")
	}
	// 非 url_param 的一元 exists/missing 允许空 values
	if err := ValidateCondition("referer", "missing", nil); err != nil {
		t.Fatalf("unary referer missing with empty values should pass: %v", err)
	}
	if err := ValidateCondition("ip_cidr", "cidr", []string{"203.0.113.0/24", "2001:db8::/32"}); err != nil {
		t.Fatalf("valid IPv4/IPv6 CIDR should pass: %v", err)
	}
	if err := ValidateCondition("schedule_hour", "include", []string{"22-06"}); err != nil {
		t.Fatalf("wrap-around schedule_hour 22-06 should pass: %v", err)
	}

	// 2. Full Cloak 2.0 rules: ASN, ip_cidr, device_price_tier, url_param missing/exists, schedule_hour, user_agent regex
	groups := []model.CloakGroup{
		{ID: 10, Name: "ReviewShield", IsActive: true, IsGlobal: true, Priority: 1},
		{ID: 20, Name: "AdParamGate", IsActive: true, IsGlobal: false, Priority: 2},
		{ID: 30, Name: "PriceTierSplit", IsActive: true, IsGlobal: false, Priority: 3},
	}
	rules := []model.CloakRule{
		{ID: 201, GroupID: 10, Name: "BlockGoogleASN", IsActive: true, Priority: 1, Action: "show_safe", SafePageUrl: "https://safe/asn",
			Conditions: []model.CloakCondition{
				{Type: "asn", Operator: "include", Values: model.StringArray{"15169", "AS32934"}},
			}},
		{ID: 202, GroupID: 10, Name: "BlockReviewCIDR", IsActive: true, Priority: 2, Action: "block",
			Conditions: []model.CloakCondition{
				{Type: "ip_cidr", Operator: "cidr", Values: model.StringArray{"66.249.64.0/19"}},
			}},
		{ID: 203, GroupID: 10, Name: "HeadlessRegex", IsActive: true, Priority: 3, Action: "show_safe", SafePageUrl: "https://safe/ua",
			Conditions: []model.CloakCondition{
				{Type: "user_agent", Operator: "regex", Values: model.StringArray{`headlesschrome|playwright|selenium`}},
			}},
		{ID: 204, GroupID: 20, Name: "RequireAdClickID", IsActive: true, Priority: 1, Action: "show_safe", SafePageUrl: "https://safe/noad",
			Conditions: []model.CloakCondition{
				{Type: "url_param", Operator: "missing", Values: model.StringArray{"gclid", "fbclid", "ttclid"}},
			}},
		{ID: 205, GroupID: 20, Name: "OffHoursSafe", IsActive: true, Priority: 2, Action: "show_safe", SafePageUrl: "https://safe/night",
			Conditions: []model.CloakCondition{
				{Type: "schedule_hour", Operator: "include", Values: model.StringArray{"22-06"}},
			}},
		{ID: 206, GroupID: 30, Name: "UltraTierOffer", IsActive: true, Priority: 1, Action: "redirect", OfferPageUrl: "https://offer/vip",
			Conditions: []model.CloakCondition{
				{Type: "device_price_tier", Operator: "exact", Values: model.StringArray{"ultra", "flagship"}},
			}},
	}
	cache := newCache(groups, rules)

	if !cache.NeedsQueryParams() {
		t.Fatalf("expected NeedsQueryParams()=true when url_param rule exists")
	}
	if cache.GeoIPRequirement(nil) != GeoIPFull {
		t.Fatalf("expected GeoIPFull when global ASN rule exists")
	}

	// ASN matching normalizes AS15169 <-> 15169
	if act, u, _ := cache.Match(nil, &Visitor{ASN: "AS15169"}); act != "show_safe" || u != "https://safe/asn" {
		t.Fatalf("ASN rule failed: got %q %q", act, u)
	}
	// CIDR matching
	if act, _, _ := cache.Match(nil, &Visitor{IP: "66.249.66.12"}); act != "block" {
		t.Fatalf("CIDR rule failed: got %q", act)
	}
	// Regex UA matching
	if act, u, _ := cache.Match(nil, &Visitor{UserAgent: "Mozilla/5.0 HeadlessChrome/120.0"}); act != "show_safe" || u != "https://safe/ua" {
		t.Fatalf("Regex UA rule failed: got %q %q", act, u)
	}
	// url_param missing sends organic visitor to safe page; with gclid passes; multi-value params evaluated completely
	dayTime := time.Date(2026, 12, 25, 14, 0, 0, 0, time.UTC)
	if act, u, _ := cache.Match(uptr(20), &Visitor{Now: dayTime}); act != "show_safe" || u != "https://safe/noad" {
		t.Fatalf("url_param missing rule failed: got %q %q", act, u)
	}
	if act, _, _ := cache.Match(uptr(20), &Visitor{QueryParams: map[string][]string{"gclid": {"", "abc"}}, Now: dayTime}); act != "" {
		t.Fatalf("visitor with multi-value gclid during daytime should pass, got %q", act)
	}
	// wrap-around schedule_hour 22-06 matches 03:00 UTC
	nightTime := time.Date(2026, 12, 25, 3, 0, 0, 0, time.UTC)
	if act, u, _ := cache.Match(uptr(20), &Visitor{QueryParams: map[string][]string{"gclid": {"abc"}}, Now: nightTime}); act != "show_safe" || u != "https://safe/night" {
		t.Fatalf("wrap-around schedule_hour 22-06 failed at 03:00 UTC: got %q %q", act, u)
	}
	// 运行期 Fail-Closed：遗留空 values 的 exclude / url_param missing 绝不误杀流量
	legacyEmpty := newCache(
		[]model.CloakGroup{{ID: 99, IsActive: true, IsGlobal: true, Priority: 1}},
		[]model.CloakRule{
			{ID: 901, GroupID: 99, IsActive: true, Priority: 1, Action: "block",
				Conditions: []model.CloakCondition{{Type: "country", Operator: "exclude", Values: model.StringArray{}}}},
			{ID: 902, GroupID: 99, IsActive: true, Priority: 2, Action: "block",
				Conditions: []model.CloakCondition{{Type: "url_param", Operator: "missing", Values: model.StringArray{}}}},
		},
	)
	if act, _, _ := legacyEmpty.Match(nil, &Visitor{Country: "US"}); act != "" {
		t.Fatalf("legacy empty exclude/url_param missing MUST fail closed (no match), got %q", act)
	}
	// device_price_tier exact + MatchDetailed
	det := cache.MatchDetailed(uptr(30), &Visitor{DevicePriceTier: "ultra", Now: dayTime})
	if !det.Matched || det.Action != "redirect" || det.TargetURL != "https://offer/vip" || det.MatchedRuleName != "UltraTierOffer" || len(det.Evaluated) == 0 {
		t.Fatalf("MatchDetailed unexpected result: %+v", det)
	}
}

// BenchmarkMatch 热路径基准:应当是纯内存、0 分配
func BenchmarkMatch(b *testing.B) {
	groups, rules := fixture()
	cache := newCache(groups, rules)
	v := Visitor{Country: "US", Device: "desktop", Browser: "Chrome", ISP: "Comcast"}
	gid := uint(4)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cache.Match(&gid, &v)
	}
}
