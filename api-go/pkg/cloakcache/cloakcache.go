// Package cloakcache 把斗篷分组/规则/条件整体缓存在进程内存里,让短链跳转的
// 斗篷评估过程做到 0 次同步 DB 查询、0 热路径正则/CIDR 编译开销。
//
// 斗篷 2.0 能力:
//   - 全量快照 + atomic.Pointer 热切换:读路径完全无锁
//   - 新增维度: asn / ip_cidr / device_price_tier / url_param / schedule_hour / user_agent
//   - 新增操作符: include / exclude / exact / regex(预编译) / cidr(预解析) / exists / missing
//   - 提供 MatchDetailed 供后台斗篷调试沙箱复用唯一真源(0 副作用)
package cloakcache

import (
	"fmt"
	"log"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"demosite-api/model"

	"gorm.io/gorm"
)

// Visitor 斗篷条件求值需要的访客字段。
type Visitor struct {
	IP              string
	Country         string
	Region          string
	City            string
	ISP             string
	ASN             string
	IPType          string
	Device          string
	DeviceBrand     string
	DeviceModel     string
	DevicePriceTier string
	Browser         string
	OS              string
	OSVersion       string
	Language        string
	Referrer        string
	UserAgent       string
	Crawler         string              // 由调用方按需计算,见 Cache.NeedsCrawler
	QueryParams     map[string][]string // 小写 key -> 全部值列表, 由调用方按需解析,见 Cache.NeedsQueryParams
	Now             time.Time           // 可选,为空时取 time.Now().UTC(),用于 schedule_hour 确定性求值
}

// Condition 预处理过的条件:Values 已小写化,regex/cidr/hours 已在快照加载时预编译完成。
type Condition struct {
	Type      string
	Operator  string // include / exclude / exact / regex / cidr / exists / missing
	Values    []string
	RawValues []string
	Regexes   []*regexp.Regexp
	CIDRs     []*net.IPNet
	Hours     [24]bool
	HasHours  bool
}

// Rule 预处理过的规则(只保留评估、调试和跳转要用的字段)
type Rule struct {
	ID           uint
	Name         string
	Action       string
	SafePageUrl  string
	OfferPageUrl string
	Conditions   []Condition
}

// Group 预处理过的分组,Rules 已按 (priority, id) 排好序
type Group struct {
	ID       uint
	Name     string
	IsGlobal bool
	Rules    []Rule
}

// ConditionEval 调试沙箱单条条件求值明细
type ConditionEval struct {
	Type        string   `json:"type"`
	Operator    string   `json:"operator"`
	Values      []string `json:"values"`
	ActualValue string   `json:"actual_value"`
	Matched     bool     `json:"matched"`
}

// RuleEval 调试沙箱单条规则求值明细
type RuleEval struct {
	GroupID    uint            `json:"group_id"`
	GroupName  string          `json:"group_name"`
	RuleID     uint            `json:"rule_id"`
	RuleName   string          `json:"rule_name"`
	Action     string          `json:"action"`
	Matched    bool            `json:"matched"`
	Conditions []ConditionEval `json:"conditions"`
}

// DetailedResult 斗篷调试沙箱完整推演结果
type DetailedResult struct {
	Matched          bool       `json:"matched"`
	Action           string     `json:"action"`
	TargetURL        string     `json:"target_url"`
	MatchedGroupID   uint       `json:"matched_group_id,omitempty"`
	MatchedGroupName string     `json:"matched_group_name,omitempty"`
	MatchedRuleID    uint       `json:"matched_rule_id,omitempty"`
	MatchedRuleName  string     `json:"matched_rule_name,omitempty"`
	Evaluated        []RuleEval `json:"evaluated"`
}

// GeoIPNeed 描述评估某条短链的斗篷规则时,对 GeoIP 信息的依赖程度
type GeoIPNeed int

const (
	GeoIPNone GeoIPNeed = iota
	GeoIPCountryOnly
	GeoIPFull
)

type snapshot struct {
	ordered          []Group
	globalOnly       []Group
	needsCrawler     bool
	needsQueryParams bool
	globalGeoNeed    GeoIPNeed
	groupGeoNeed     map[uint]GeoIPNeed
	ruleCount        int
}

var emptySnapshot = &snapshot{}

// Cache 斗篷规则内存缓存
type Cache struct {
	db          *gorm.DB
	refreshIntv time.Duration

	snap     atomic.Pointer[snapshot]
	reloadMu sync.Mutex

	stopCh    chan struct{}
	wg        sync.WaitGroup
	startOnce sync.Once
	stopOnce  sync.Once

	reloads atomic.Int64
}

func New(db *gorm.DB, refreshInterval time.Duration) (*Cache, error) {
	if refreshInterval <= 0 {
		refreshInterval = 30 * time.Second
	}
	c := &Cache{
		db:          db,
		refreshIntv: refreshInterval,
		stopCh:      make(chan struct{}),
	}
	c.snap.Store(emptySnapshot)
	if err := c.Reload(); err != nil {
		return nil, err
	}
	return c, nil
}

// NewFromMemory 供调试沙箱或 DB 兜底构造一次性内存快照(不启后台协程)
func NewFromMemory(groups []model.CloakGroup, rules []model.CloakRule) *Cache {
	c := &Cache{}
	c.snap.Store(buildSnapshot(groups, rules))
	return c
}

func (c *Cache) Start() {
	c.startOnce.Do(func() {
		c.wg.Add(1)
		go c.refreshLoop()
		log.Printf("[cloakcache] started: refresh=%v", c.refreshIntv)
	})
}

func (c *Cache) Stop() {
	c.stopOnce.Do(func() {
		close(c.stopCh)
		c.wg.Wait()
		log.Printf("[cloakcache] stopped: reloads=%d", c.reloads.Load())
	})
}

func (c *Cache) refreshLoop() {
	defer c.wg.Done()
	ticker := time.NewTicker(c.refreshIntv)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			if err := c.Reload(); err != nil {
				log.Printf("[cloakcache] 定时重载失败: %v", err)
			}
		}
	}
}

func (c *Cache) Invalidate() {
	if err := c.Reload(); err != nil {
		log.Printf("[cloakcache] 失效重载失败: %v", err)
	}
}

func (c *Cache) NeedsCrawler() bool {
	return c.load().needsCrawler
}

func (c *Cache) NeedsQueryParams() bool {
	return c.load().needsQueryParams
}

func (c *Cache) GeoIPRequirement(linkGroupID *uint) GeoIPNeed {
	s := c.load()
	need := s.globalGeoNeed
	if linkGroupID != nil && s.groupGeoNeed != nil {
		if gNeed := s.groupGeoNeed[*linkGroupID]; gNeed > need {
			need = gNeed
		}
	}
	return need
}

func conditionGeoIPNeed(condType string) GeoIPNeed {
	switch condType {
	case "country":
		return GeoIPCountryOnly
	case "region", "city", "isp", "asn", "ip_type":
		return GeoIPFull
	default:
		return GeoIPNone
	}
}

func (c *Cache) Stats() (groups, rules int, reloads int64) {
	s := c.load()
	return len(s.ordered), s.ruleCount, c.reloads.Load()
}

func (c *Cache) load() *snapshot {
	if s := c.snap.Load(); s != nil {
		return s
	}
	return emptySnapshot
}

func (c *Cache) Reload() error {
	c.reloadMu.Lock()
	defer c.reloadMu.Unlock()

	var groups []model.CloakGroup
	if err := c.db.Where("is_active = ?", true).
		Order("priority ASC, id ASC").Find(&groups).Error; err != nil {
		return err
	}

	var rules []model.CloakRule
	if len(groups) > 0 {
		if err := c.db.Preload("Conditions").
			Where("is_active = ?", true).
			Order("group_id ASC, priority ASC, id ASC").
			Find(&rules).Error; err != nil {
			return err
		}
	}

	c.snap.Store(buildSnapshot(groups, rules))
	c.reloads.Add(1)
	return nil
}

// ValidateCondition 在管理端创建/更新斗篷规则时校验维度×操作符允许矩阵、非空值约束、正则、CIDR 与时段格式(Fail-Closed)。
func ValidateCondition(condType, operator string, values []string) error {
	ct := strings.ToLower(strings.TrimSpace(condType))
	op := strings.ToLower(strings.TrimSpace(operator))
	if op == "" {
		op = "include"
	}
	if ct == "" {
		return fmt.Errorf("条件类型不能为空")
	}
	// 1. 严格收敛维度 × 操作符允许矩阵
	switch ct {
	case "ip_cidr":
		if op != "cidr" && op != "exclude" {
			return fmt.Errorf("IP/CIDR 条件仅支持 cidr 或 exclude 操作符，不支持 %s", op)
		}
	case "schedule_hour":
		if op != "include" && op != "exclude" {
			return fmt.Errorf("投放时段条件仅支持 include 或 exclude 操作符，不支持 %s", op)
		}
	case "url_param":
		switch op {
		case "exists", "missing", "include", "exclude", "exact", "regex":
		default:
			return fmt.Errorf("URL 参数条件不支持操作符: %s", op)
		}
	default:
		switch op {
		case "include", "exclude", "exact", "regex", "exists", "missing":
		default:
			return fmt.Errorf("条件 %s 不支持操作符: %s", ct, op)
		}
	}

	// 提取非空去白值
	nonEmpty := make([]string, 0, len(values))
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			nonEmpty = append(nonEmpty, trimmed)
		}
	}

	// 2. 仅非 url_param 的一元存在性操作符(exists/missing)允许空 values；
	// 其余所有条件（含 include/exclude/exact/regex/cidr 及 url_param 的 exists/missing）必须至少有 1 个非空值，
	// 彻底阻断空 exclude 或空 url_param missing 对 100% 流量误杀。
	unaryNoValueAllowed := ct != "url_param" && (op == "exists" || op == "missing")
	if !unaryNoValueAllowed && len(nonEmpty) == 0 {
		return fmt.Errorf("条件 %s (%s) 至少需要填写一个非空匹配值", ct, op)
	}

	if ct == "url_param" && op != "regex" {
		for _, v := range nonEmpty {
			if eq := strings.IndexByte(v, '='); eq >= 0 {
				k := strings.TrimSpace(v[:eq])
				val := strings.TrimSpace(v[eq+1:])
				if k == "" || val == "" {
					return fmt.Errorf("URL 参数键值对 %q 格式非法（示例: utm_source=google 或直接填 gclid）", v)
				}
			}
		}
	}

	if op == "regex" {
		for _, pat := range nonEmpty {
			if len(pat) > 256 {
				return fmt.Errorf("正则表达式过长(上限 256 字符)")
			}
			if _, err := regexp.Compile("(?i)" + pat); err != nil {
				return fmt.Errorf("非法正则表达式 %q: %v", pat, err)
			}
		}
	}
	if op == "cidr" || ct == "ip_cidr" {
		for _, v := range nonEmpty {
			if _, ok := parseIPOrCIDR(v); !ok {
				return fmt.Errorf("非法 IP 或 CIDR 网段: %q", v)
			}
		}
	}
	if ct == "schedule_hour" {
		for _, v := range nonEmpty {
			if _, ok := parseHourRange(v); !ok {
				return fmt.Errorf("非法时段格式 %q (示例: 09-18 或 22-06 或 14)", v)
			}
		}
	}
	return nil
}

func parseIPOrCIDR(raw string) (*net.IPNet, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, false
	}
	if strings.Contains(s, "/") {
		_, ipNet, err := net.ParseCIDR(s)
		if err != nil || ipNet == nil {
			return nil, false
		}
		return ipNet, true
	}
	ip := net.ParseIP(s)
	if ip == nil {
		return nil, false
	}
	if v4 := ip.To4(); v4 != nil {
		return &net.IPNet{IP: v4, Mask: net.CIDRMask(32, 32)}, true
	}
	return &net.IPNet{IP: ip.To16(), Mask: net.CIDRMask(128, 128)}, true
}

func parseHourRange(raw string) ([24]bool, bool) {
	var bits [24]bool
	s := strings.TrimSpace(raw)
	if s == "" {
		return bits, false
	}
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		left := strings.TrimSpace(s[:idx])
		right := strings.TrimSpace(s[idx+1:])
		start, err1 := strconv.Atoi(left)
		end, err2 := strconv.Atoi(right)
		if err1 != nil || err2 != nil || start < 0 || start > 23 || end < 0 || end > 23 {
			return bits, false
		}
		if start <= end {
			for h := start; h <= end; h++ {
				bits[h] = true
			}
		} else {
			// 跨午夜区间，例如 22-06
			for h := start; h <= 23; h++ {
				bits[h] = true
			}
			for h := 0; h <= end; h++ {
				bits[h] = true
			}
		}
		return bits, true
	}
	h, err := strconv.Atoi(s)
	if err != nil || h < 0 || h > 23 {
		return bits, false
	}
	bits[h] = true
	return bits, true
}

func compileCondition(cond model.CloakCondition) Condition {
	ct := strings.ToLower(strings.TrimSpace(cond.Type))
	op := strings.ToLower(strings.TrimSpace(cond.Operator))
	if op == "" {
		op = "include"
	}
	vals := make([]string, 0, len(cond.Values))
	rawVals := make([]string, 0, len(cond.Values))
	for _, v := range cond.Values {
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			continue
		}
		rawVals = append(rawVals, trimmed)
		vals = append(vals, strings.ToLower(trimmed))
	}
	c := Condition{
		Type:      ct,
		Operator:  op,
		Values:    vals,
		RawValues: rawVals,
	}
	if op == "regex" {
		for _, raw := range rawVals {
			if len(raw) > 256 {
				continue
			}
			if re, err := regexp.Compile("(?i)" + raw); err == nil {
				c.Regexes = append(c.Regexes, re)
			}
		}
	}
	if op == "cidr" || ct == "ip_cidr" {
		for _, raw := range rawVals {
			if n, ok := parseIPOrCIDR(raw); ok {
				c.CIDRs = append(c.CIDRs, n)
			}
		}
	}
	if ct == "schedule_hour" {
		for _, raw := range rawVals {
			if bits, ok := parseHourRange(raw); ok {
				for h := 0; h < 24; h++ {
					if bits[h] {
						c.Hours[h] = true
						c.HasHours = true
					}
				}
			}
		}
	}
	return c
}

func buildSnapshot(groups []model.CloakGroup, rules []model.CloakRule) *snapshot {
	byGroup := make(map[uint][]Rule, len(groups))
	groupGeoNeed := make(map[uint]GeoIPNeed, len(groups))
	needsCrawler := false
	needsQueryParams := false
	total := 0

	for _, r := range rules {
		conds := make([]Condition, 0, len(r.Conditions))
		ruleGeoNeed := GeoIPNone
		for _, cond := range r.Conditions {
			compiled := compileCondition(cond)
			if compiled.Type == "crawler" {
				needsCrawler = true
			}
			if compiled.Type == "url_param" {
				needsQueryParams = true
			}
			if cn := conditionGeoIPNeed(compiled.Type); cn > ruleGeoNeed {
				ruleGeoNeed = cn
			}
			conds = append(conds, compiled)
		}
		if len(conds) > 0 && ruleGeoNeed > groupGeoNeed[r.GroupID] {
			groupGeoNeed[r.GroupID] = ruleGeoNeed
		}
		byGroup[r.GroupID] = append(byGroup[r.GroupID], Rule{
			ID:           r.ID,
			Name:         r.Name,
			Action:       r.Action,
			SafePageUrl:  r.SafePageUrl,
			OfferPageUrl: r.OfferPageUrl,
			Conditions:   conds,
		})
		total++
	}

	ordered := make([]Group, 0, len(groups))
	globalOnly := make([]Group, 0, len(groups))
	globalGeoNeed := GeoIPNone
	for _, g := range groups {
		grp := Group{ID: g.ID, Name: g.Name, IsGlobal: g.IsGlobal, Rules: byGroup[g.ID]}
		ordered = append(ordered, grp)
		if g.IsGlobal {
			globalOnly = append(globalOnly, grp)
			if gn := groupGeoNeed[g.ID]; gn > globalGeoNeed {
				globalGeoNeed = gn
			}
		}
	}
	sortGroups(ordered, groups)
	sortGroups(globalOnly, groups)

	return &snapshot{
		ordered:          ordered,
		globalOnly:       globalOnly,
		needsCrawler:     needsCrawler,
		needsQueryParams: needsQueryParams,
		globalGeoNeed:    globalGeoNeed,
		groupGeoNeed:     groupGeoNeed,
		ruleCount:        total,
	}
}

func sortGroups(target []Group, src []model.CloakGroup) {
	prio := make(map[uint]int, len(src))
	for _, g := range src {
		prio[g.ID] = g.Priority
	}
	sort.SliceStable(target, func(i, j int) bool {
		pi, pj := prio[target[i].ID], prio[target[j].ID]
		if pi != pj {
			return pi < pj
		}
		return target[i].ID < target[j].ID
	})
}

func (c *Cache) Match(linkGroupID *uint, v *Visitor) (action, url string, ruleID *uint) {
	s := c.load()

	candidates := s.globalOnly
	if linkGroupID != nil {
		candidates = s.ordered
	}

	for i := range candidates {
		g := &candidates[i]
		if !g.IsGlobal && (linkGroupID == nil || g.ID != *linkGroupID) {
			continue
		}
		for j := range g.Rules {
			rule := &g.Rules[j]
			if !matchAll(rule.Conditions, v) {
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

// MatchDetailed 与 Match 共用完全相同的求值函数，返回逐组逐规则逐条件的命中追踪，供斗篷调试沙箱使用。
func (c *Cache) MatchDetailed(linkGroupID *uint, v *Visitor) DetailedResult {
	s := c.load()
	res := DetailedResult{Evaluated: []RuleEval{}}

	candidates := s.globalOnly
	if linkGroupID != nil {
		candidates = s.ordered
	}

	for i := range candidates {
		g := &candidates[i]
		if !g.IsGlobal && (linkGroupID == nil || g.ID != *linkGroupID) {
			continue
		}
		for j := range g.Rules {
			rule := &g.Rules[j]
			re := RuleEval{
				GroupID:    g.ID,
				GroupName:  g.Name,
				RuleID:     rule.ID,
				RuleName:   rule.Name,
				Action:     rule.Action,
				Conditions: make([]ConditionEval, 0, len(rule.Conditions)),
			}
			allOK := len(rule.Conditions) > 0
			for k := range rule.Conditions {
				cond := &rule.Conditions[k]
				ok := matchOne(cond, v)
				if !ok {
					allOK = false
				}
				re.Conditions = append(re.Conditions, ConditionEval{
					Type:        cond.Type,
					Operator:    cond.Operator,
					Values:      cond.RawValues,
					ActualValue: actualValueForDisplay(cond.Type, v),
					Matched:     ok,
				})
			}
			re.Matched = allOK
			res.Evaluated = append(res.Evaluated, re)

			if allOK && !res.Matched {
				u := rule.SafePageUrl
				if rule.Action == "show_offer" || rule.Action == "redirect" {
					u = rule.OfferPageUrl
				}
				res.Matched = true
				res.Action = rule.Action
				res.TargetURL = u
				res.MatchedGroupID = g.ID
				res.MatchedGroupName = g.Name
				res.MatchedRuleID = rule.ID
				res.MatchedRuleName = rule.Name
			}
		}
	}
	return res
}

func matchAll(conds []Condition, v *Visitor) bool {
	if len(conds) == 0 {
		return false
	}
	for i := range conds {
		if !matchOne(&conds[i], v) {
			return false
		}
	}
	return true
}

func normalizeASNLower(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "as") {
		rest := strings.TrimPrefix(s, "as")
		if idx := strings.IndexByte(rest, ' '); idx > 0 {
			rest = rest[:idx]
		}
		return "as" + rest
	}
	if _, err := strconv.Atoi(s); err == nil {
		return "as" + s
	}
	return s
}

func matchOne(cond *Condition, v *Visitor) bool {
	// 1. 特殊维度：IP/CIDR 网段匹配（若无合法预解析网段，Fail-Closed 视为不命中避免误杀全站）
	if cond.Type == "ip_cidr" || cond.Operator == "cidr" {
		if len(cond.CIDRs) == 0 {
			return false
		}
		ip := net.ParseIP(strings.TrimSpace(v.IP))
		inNet := false
		if ip != nil {
			for _, n := range cond.CIDRs {
				if n.Contains(ip) {
					inNet = true
					break
				}
			}
		}
		if cond.Operator == "exclude" {
			return !inNet
		}
		return inNet
	}

	// 2. 特殊维度：UTC 投放时段 (0-23)（无合法时段时 Fail-Closed 不命中）
	if cond.Type == "schedule_hour" {
		if !cond.HasHours {
			return false
		}
		now := v.Now
		if now.IsZero() {
			now = time.Now().UTC()
		} else {
			now = now.UTC()
		}
		inHour := cond.Hours[now.Hour()]
		if cond.Operator == "exclude" {
			return !inHour
		}
		return inHour
	}

	// 3. 特殊维度：URL 查询参数（无配置参数键时 Fail-Closed 不命中，避免空 missing 拦截全部流量）
	if cond.Type == "url_param" {
		if len(cond.Values) == 0 {
			return false
		}
		matched := matchURLParam(cond, v.QueryParams)
		if cond.Operator == "exclude" || cond.Operator == "missing" {
			return !matched
		}
		return matched
	}

	rawTarget, known := field(cond.Type, v)
	if !known {
		return true
	}
	target := strings.ToLower(strings.TrimSpace(rawTarget))
	if cond.Type == "asn" {
		target = normalizeASNLower(target)
	}

	switch cond.Operator {
	case "exists":
		return target != ""
	case "missing":
		return target == ""
	case "regex":
		if target == "" || len(cond.Regexes) == 0 {
			return false
		}
		for _, re := range cond.Regexes {
			if re.MatchString(rawTarget) {
				return true
			}
		}
		return false
	case "exact":
		if target == "" || len(cond.Values) == 0 {
			return false
		}
		for _, val := range cond.Values {
			if matchExactValue(cond.Type, target, val) {
				return true
			}
		}
		return false
	default: // include / exclude
		if len(cond.Values) == 0 {
			return false
		}
		found := false
		for _, val := range cond.Values {
			if matchConditionValue(cond.Type, target, val) {
				found = true
				break
			}
		}
		if cond.Operator == "exclude" {
			return !found
		}
		return found
	}
}

func matchURLParam(cond *Condition, params map[string][]string) bool {
	if len(params) == 0 {
		return false
	}
	if cond.Operator == "regex" {
		if len(cond.Regexes) == 0 {
			return false
		}
		for k, vals := range params {
			for _, val := range vals {
				pair := k + "=" + val
				for _, re := range cond.Regexes {
					if re.MatchString(pair) || re.MatchString(k) || re.MatchString(val) {
						return true
					}
				}
			}
		}
		return false
	}
	for _, spec := range cond.Values {
		if eq := strings.IndexByte(spec, '='); eq > 0 {
			k := strings.TrimSpace(spec[:eq])
			wantV := strings.TrimSpace(spec[eq+1:])
			if k == "" || wantV == "" {
				continue
			}
			actualVals, ok := params[k]
			if !ok {
				continue
			}
			for _, actualV := range actualVals {
				lowActual := strings.ToLower(strings.TrimSpace(actualV))
				if cond.Operator == "exact" {
					if lowActual == wantV {
						return true
					}
				} else if strings.Contains(lowActual, wantV) {
					return true
				}
			}
		} else {
			// 纯参数名，例如 "gclid" / "fbclid" / "ttclid"：任一同名参数值非空即命中
			if actualVals, ok := params[spec]; ok {
				for _, actualV := range actualVals {
					if strings.TrimSpace(actualV) != "" {
						return true
					}
				}
			}
		}
	}
	return false
}

func matchExactValue(condType, target, val string) bool {
	if condType == "asn" {
		val = normalizeASNLower(val)
	}
	if target == val {
		return true
	}
	switch condType {
	case "device":
		return (target == "phone" && val == "mobile") || (target == "mobile" && val == "phone")
	case "ip_type":
		return (target == "hosting" && val == "datacenter") || (target == "datacenter" && val == "hosting")
	}
	return false
}

func matchConditionValue(condType, target, val string) bool {
	if target == "" || val == "" {
		return false
	}
	if condType == "asn" {
		val = normalizeASNLower(val)
		return target == val
	}
	if strings.Contains(target, val) {
		return true
	}
	switch condType {
	case "device":
		if (target == "phone" && val == "mobile") || (target == "mobile" && val == "phone") {
			return true
		}
	case "ip_type":
		if (target == "hosting" && val == "datacenter") || (target == "datacenter" && val == "hosting") {
			return true
		}
	}
	return false
}

func actualValueForDisplay(condType string, v *Visitor) string {
	switch condType {
	case "ip_cidr":
		return v.IP
	case "schedule_hour":
		now := v.Now
		if now.IsZero() {
			now = time.Now().UTC()
		} else {
			now = now.UTC()
		}
		return fmt.Sprintf("%02d:00 UTC", now.Hour())
	case "url_param":
		if len(v.QueryParams) == 0 {
			return ""
		}
		keys := make([]string, 0, len(v.QueryParams))
		for k := range v.QueryParams {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			for _, val := range v.QueryParams[k] {
				parts = append(parts, k+"="+val)
			}
		}
		return strings.Join(parts, "&")
	default:
		val, _ := field(condType, v)
		return val
	}
}

func field(condType string, v *Visitor) (string, bool) {
	switch condType {
	case "country":
		return v.Country, true
	case "device":
		return v.Device, true
	case "device_model":
		return v.DeviceModel, true
	case "device_brand":
		return v.DeviceBrand, true
	case "device_price_tier":
		return v.DevicePriceTier, true
	case "browser":
		return v.Browser, true
	case "os":
		return v.OS, true
	case "os_version":
		return v.OSVersion, true
	case "language":
		return v.Language, true
	case "referer":
		return v.Referrer, true
	case "user_agent":
		return v.UserAgent, true
	case "crawler":
		return v.Crawler, true
	case "ip_type":
		return v.IPType, true
	case "isp":
		return v.ISP, true
	case "asn":
		return v.ASN, true
	case "region":
		return v.Region, true
	case "city":
		return v.City, true
	default:
		return "", false
	}
}

// === 包级单例 ===

var (
	defaultInstance *Cache
	defaultMu       sync.RWMutex
)

func SetDefault(c *Cache) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultInstance = c
}

func Default() *Cache {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultInstance
}

func InvalidateDefault() {
	if c := Default(); c != nil {
		c.Invalidate()
	}
}
