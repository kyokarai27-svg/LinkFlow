package geoip

import (
	"context"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Strategy 请求分发策略
type Strategy string

const (
	StrategyRoundRobin Strategy = "roundrobin" // 轮询（默认，均摊配额）
	StrategyPriority   Strategy = "priority"   // 严格优先级（按配置顺序，前面失败才走后面）
)

// CircuitState 单个 GeoIP provider 的熔断状态快照(供监控与管理接口展示)
type CircuitState struct {
	Open             bool   `json:"open"`
	RemainingSeconds int    `json:"remaining_seconds"`
	ConsecutiveFails int    `json:"consecutive_fails"`
	TotalFails       int    `json:"total_fails"`
	Reason           string `json:"reason,omitempty"`
	LastError        string `json:"last_error,omitempty"`
}

type providerHealth struct {
	consecutiveFails int
	totalFails       int
	lastError        string
	lastFailAt       time.Time
	openUntil        time.Time
	openReason       string
	probing          bool // 半开探测中:冷却期满后同一时刻只放 1 个探测请求,避免并发穿透
}

type inflightCall struct {
	done chan struct{}
	info *IPInfo
	err  error
}

// 熔断冷却时长常量(支持单测覆写时钟或验证)
const (
	cooldownQuotaExceeded = 30 * time.Minute // 日/月配额耗尽或 401/403 鉴权失败:立即熔断 30 分钟
	cooldownRateLimited   = 10 * time.Minute // HTTP 429 / 频率限流:立即熔断 10 分钟
	transientTripCount    = 3                // 瞬时错误(超时/5xx/空响应)连续失败 3 次触发熔断
)

// Manager 多 provider 级联管理器
//   - L1: 进程内 TTL 缓存 (Cache, 默认 10 万条 / 24h)
//   - L2: Redis (RedisCache, 默认 15 天, 可选)
//   - L3: MySQL 持久化缓存 (DBCache, 默认 15 天, 无 Redis 或重启后依然命中)
//   - Circuit Breaker: 429/配额耗尽立即熔断, 瞬时报错连续 3 次自动熔断并指数退避, 冷却后半开探测自动恢复
//   - Singleflight: 同 IP / 网段并发未命中只发 1 次外部请求
type Manager struct {
	providers []Provider
	disabled  bool
	l1        *Cache
	l2        *RedisCache
	l3        *DBCache
	quota     *QuotaTracker
	strategy  Strategy
	timeout   time.Duration

	// 可选时钟注入(默认 time.Now,供单测确定性推进时间)
	nowFn func() time.Time

	rrIdx atomic.Uint64

	mu     sync.Mutex
	health map[string]*providerHealth

	sfMu     sync.Mutex
	inflight map[string]*inflightCall
}

// Options Manager 初始化参数
type Options struct {
	Providers []Provider
	Disabled  bool
	Strategy  Strategy
	L1TTL     time.Duration
	L1Size    int
	L2        *RedisCache
	L3        *DBCache
	Quota     *QuotaTracker
	Timeout   time.Duration
}

// NewManager 创建查询管理器
func NewManager(opts Options) *Manager {
	if opts.Timeout <= 0 {
		opts.Timeout = 2 * time.Second
	}
	if opts.L1TTL <= 0 {
		opts.L1TTL = 24 * time.Hour
	}
	if opts.L1Size <= 0 {
		opts.L1Size = 100000
	}
	if opts.Strategy == "" {
		opts.Strategy = StrategyRoundRobin
	}
	providers := opts.Providers
	if opts.Disabled {
		providers = nil
	} else if len(providers) == 0 {
		providers = []Provider{NewIPAPI(), NewIPWhoIs(), NewFreeIPAPI()}
	}
	return &Manager{
		providers: providers,
		disabled:  opts.Disabled,
		l1:        NewCache(opts.L1TTL, opts.L1Size),
		l2:        opts.L2,
		l3:        opts.L3,
		quota:     opts.Quota,
		strategy:  opts.Strategy,
		timeout:   opts.Timeout,
		nowFn:     time.Now,
		health:    make(map[string]*providerHealth, len(providers)),
		inflight:  make(map[string]*inflightCall),
	}
}

// Stop 关闭内部后台协程(L1 sweeper 与 L3 DB 异步落库协程)
func (m *Manager) Stop() {
	if m == nil {
		return
	}
	if m.l1 != nil {
		m.l1.Stop()
	}
	if m.l3 != nil {
		m.l3.Stop()
	}
}

func (m *Manager) now() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

// Providers 返回当前链上的所有 provider 名字
func (m *Manager) Providers() []string {
	names := make([]string, 0, len(m.providers))
	for _, p := range m.providers {
		names = append(names, p.Name())
	}
	return names
}

// Strategy 返回当前策略
func (m *Manager) Strategy() Strategy { return m.strategy }

// CacheStats 返回缓存状态摘要
func (m *Manager) CacheStats() map[string]interface{} {
	var l3Entries int64
	if m.l3 != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		l3Entries = m.l3.Count(ctx)
		cancel()
	}
	return map[string]interface{}{
		"disabled":    m.disabled,
		"l1_entries":  m.l1.Size(),
		"l1_max_size": m.l1.maxSize,
		"l2_redis":    m.l2 != nil,
		"l3_db":       m.l3 != nil,
		"l3_entries":  l3Entries,
	}
}

// QuotaSnapshot 暴露配额快照
func (m *Manager) QuotaSnapshot(ctx context.Context) map[string]map[string]int64 {
	if m.quota == nil {
		return nil
	}
	return m.quota.Snapshot(ctx)
}

// Lookup 向后兼容:等价于高精度查询(完整 IP 匹配)
func (m *Manager) Lookup(ip string) (*IPInfo, error) {
	return m.LookupWithPrecision(ip, true)
}

// LookupWithPrecision 支持精度切换:
//   - highPrecision=true  完整 IP(前三段+第四段)做 key,命中更准确但缓存复用低
//   - highPrecision=false 只按前三段(/24;IPv6 按 /48)做 key,同网段任意 IP 复用结果
func (m *Manager) LookupWithPrecision(ip string, highPrecision bool) (*IPInfo, error) {
	return m.LookupWithBudget(ip, highPrecision, 0)
}

// LookupWithBudget 带总耗时预算的查询(maxBudget <= 0 时自动给默认上限)。
// 读顺序: L1 内存 → L2 Redis → L3 MySQL 持久化缓存 → 外部健康 provider(singleflight 去重)。
func (m *Manager) LookupWithBudget(ip string, highPrecision bool, maxBudget time.Duration) (*IPInfo, error) {
	if ip == "" {
		return nil, ErrEmptyIP
	}
	if net.ParseIP(ip) == nil {
		return nil, ErrInvalidIP
	}
	if IsPrivateIP(ip) {
		return &IPInfo{IP: ip, IPType: "local", Provider: "local"}, nil
	}
	if m.disabled || len(m.providers) == 0 {
		return nil, ErrDisabled
	}

	// ====== 1. 三级缓存快读(L1 内存 → L2 Redis → L3 MySQL)======
	if cached, ok := m.LookupCacheOnlyWithPrecision(ip, highPrecision); ok && cached != nil {
		return cached, nil
	}

	// ====== 2. 外部查询(按 queryKey 做 singleflight 去重,防惊群)======
	prefix := ipPrefix(ip)
	queryIP := ip
	sfKey := "ip:" + ip
	if !highPrecision {
		if na := networkAddress(ip); na != "" {
			queryIP = na
		}
		if prefix != "" {
			sfKey = "rep:" + prefix
		}
	}

	budget := maxBudget
	if budget <= 0 {
		// 默认总预算:最多不超过 2 个 provider 的超时上限(兜底 4s),防止 11 个源串行拖死请求
		budget = m.timeout * 2
		if budget > 4*time.Second {
			budget = 4 * time.Second
		}
		if budget < 1500*time.Millisecond {
			budget = 1500 * time.Millisecond
		}
	}

	info, err := m.doSingleflight(sfKey, func() (*IPInfo, error) {
		return m.lookupExternal(ip, queryIP, prefix, highPrecision, budget)
	})
	if err != nil || info == nil {
		return nil, err
	}
	return cloneWithIP(info, ip), nil
}

func (m *Manager) doSingleflight(key string, fn func() (*IPInfo, error)) (*IPInfo, error) {
	m.sfMu.Lock()
	if call, exists := m.inflight[key]; exists {
		m.sfMu.Unlock()
		<-call.done
		return call.info, call.err
	}
	call := &inflightCall{done: make(chan struct{})}
	m.inflight[key] = call
	m.sfMu.Unlock()

	call.info, call.err = fn()

	m.sfMu.Lock()
	delete(m.inflight, key)
	m.sfMu.Unlock()
	close(call.done)
	return call.info, call.err
}

func (m *Manager) lookupExternal(origIP, queryIP, prefix string, highPrecision bool, budget time.Duration) (*IPInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()

	order := m.providerOrder()

	for _, idx := range order {
		if ctx.Err() != nil {
			break
		}
		p := m.providers[idx]
		name := p.Name()

		// 1. 熔断停用检查(O(1) 跳过已熔断源,0 HTTP 开销,0 日志刷屏)
		allowed, isProbe := m.allowProvider(name)
		if !allowed {
			continue
		}

		// 2. 月度配额检查
		if m.quota != nil && m.quota.Exhausted(ctx, name) {
			m.releaseProbe(name, isProbe)
			continue
		}

		// 3. 单源请求超时受总预算和单源超时两者较短者约束
		pCtx, pCancel := context.WithTimeout(ctx, m.timeout)
		info, err := p.Lookup(pCtx, queryIP)
		pCancel()

		if err != nil || info == nil || info.Country == "" {
			if err == nil {
				err = ErrProviderEmpty
			}
			m.recordFailure(name, err, isProbe)
			continue
		}

		m.recordSuccess(name, isProbe)
		info.Provider = name
		normalizeIPType(info)

		// ====== 回填三级缓存 ======
		m.storeCaches(ctx, origIP, prefix, highPrecision, info)

		if m.quota != nil {
			m.quota.Incr(ctx, name)
		}

		return cloneWithIP(info, origIP), nil
	}

	return nil, ErrAllFailed
}

func (m *Manager) storeCaches(ctx context.Context, ip, prefix string, highPrecision bool, info *IPInfo) {
	if highPrecision {
		m.l1.Set(ip, info)
		if m.l2 != nil {
			m.l2.Set(ctx, ip, info)
		}
		if m.l3 != nil {
			m.l3.SetAsync(ip, info)
		}
		// 顺便刷新 /24 代表值,低精度链接可复用
		if prefix != "" {
			m.l1.Set(repKey(prefix), info)
			if m.l2 != nil {
				m.l2.SetRep(ctx, prefix, info)
			}
			if m.l3 != nil {
				m.l3.SetRepAsync(prefix, info)
			}
		}
	} else if prefix != "" {
		m.l1.Set(repKey(prefix), info)
		if m.l2 != nil {
			m.l2.SetRep(ctx, prefix, info)
		}
		if m.l3 != nil {
			m.l3.SetRepAsync(prefix, info)
		}
	}
}

// LookupOrEmpty 失败时返回仅含 IP 的占位结构(高精度)
func (m *Manager) LookupOrEmpty(ip string) *IPInfo {
	return m.LookupOrEmptyWithPrecision(ip, true)
}

// LookupOrEmptyWithPrecision 精度可控版本
func (m *Manager) LookupOrEmptyWithPrecision(ip string, highPrecision bool) *IPInfo {
	info, err := m.LookupWithPrecision(ip, highPrecision)
	if err != nil || info == nil {
		return &IPInfo{IP: ip, IPType: "unknown"}
	}
	return info
}

// LookupCacheOnly 只查 L1/L2/L3 缓存,**永远不调用外部 provider**(高精度优先,回退 /24 代表值)。
func (m *Manager) LookupCacheOnly(ip string) (*IPInfo, bool) {
	if info, ok := m.LookupCacheOnlyWithPrecision(ip, true); ok {
		return info, true
	}
	return m.LookupCacheOnlyWithPrecision(ip, false)
}

// LookupCacheOnlyWithPrecision 按精度只查 L1 内存 → L2 Redis → L3 MySQL,永不发起外部 HTTP 请求。
func (m *Manager) LookupCacheOnlyWithPrecision(ip string, highPrecision bool) (*IPInfo, bool) {
	if ip == "" || net.ParseIP(ip) == nil {
		return nil, false
	}
	if IsPrivateIP(ip) {
		return &IPInfo{IP: ip, IPType: "local", Provider: "local"}, true
	}
	prefix := ipPrefix(ip)

	// 1. L1 进程内存
	if highPrecision {
		if cached := m.l1.Get(ip); cached != nil {
			return cached, true
		}
	} else if prefix != "" {
		if cached := m.l1.Get(repKey(prefix)); cached != nil {
			return cloneWithIP(cached, ip), true
		}
	}

	// 2. L2 Redis
	if m.l2 != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		if highPrecision {
			if cached := m.l2.Get(ctx, ip); cached != nil {
				cancel()
				m.l1.Set(ip, cached)
				return cached, true
			}
		} else if prefix != "" {
			if cached := m.l2.GetRep(ctx, prefix); cached != nil {
				cancel()
				m.l1.Set(repKey(prefix), cached)
				return cloneWithIP(cached, ip), true
			}
		}
		cancel()
	}

	// 3. L3 MySQL 持久化缓存(主键点查 ~0.3ms,命中后回填 L1)
	if m.l3 != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		if highPrecision {
			if cached := m.l3.Get(ctx, ip); cached != nil {
				cancel()
				m.l1.Set(ip, cached)
				return cached, true
			}
		} else if prefix != "" {
			if cached := m.l3.GetRep(ctx, prefix); cached != nil {
				cancel()
				m.l1.Set(repKey(prefix), cached)
				return cloneWithIP(cached, ip), true
			}
		}
		cancel()
	}

	return nil, false
}

// === 自动熔断器实现 ===

// allowProvider 判断某 provider 当前是否可调用。
// 返回 (allowed, isProbe):
//   - 熔断未到期 → (false, false)
//   - 熔断已到期且尚无探测在途 → 放行 1 个半开探测请求 (true, true)
//   - 熔断已到期但已有探测在途 → 其余并发先跳过 (false, false),防穿透风暴
//   - 正常闭合状态 → (true, false)
func (m *Manager) allowProvider(name string) (allowed bool, isProbe bool) {
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()

	h, ok := m.health[name]
	if !ok || h.openUntil.IsZero() {
		return true, false
	}
	if now.Before(h.openUntil) {
		return false, false
	}
	// 冷却期已过 → 半开状态,只放 1 个探测请求
	if h.probing {
		return false, false
	}
	h.probing = true
	return true, true
}

func (m *Manager) releaseProbe(name string, isProbe bool) {
	if !isProbe {
		return
	}
	m.mu.Lock()
	if h, ok := m.health[name]; ok {
		h.probing = false
	}
	m.mu.Unlock()
}

func (m *Manager) recordSuccess(name string, isProbe bool) {
	m.mu.Lock()
	h, ok := m.health[name]
	wasOpen := ok && !h.openUntil.IsZero()
	if ok {
		h.consecutiveFails = 0
		h.openUntil = time.Time{}
		h.openReason = ""
		h.probing = false
	}
	m.mu.Unlock()

	if wasOpen || isProbe {
		log.Printf("[geoip] circuit CLOSED (recovered) provider=%s", name)
	}
}

func (m *Manager) recordFailure(name string, err error, isProbe bool) {
	now := m.now()
	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	}

	m.mu.Lock()
	h, ok := m.health[name]
	if !ok {
		h = &providerHealth{}
		m.health[name] = h
	}
	h.totalFails++
	h.consecutiveFails++
	h.lastError = errMsg
	h.lastFailAt = now
	h.probing = false

	cooldown, reason := classifyFailureCooldown(errMsg, h.consecutiveFails, isProbe)
	trippedNow := false
	if cooldown > 0 {
		h.openUntil = now.Add(cooldown)
		h.openReason = reason
		trippedNow = true
	}
	consec := h.consecutiveFails
	m.mu.Unlock()

	if trippedNow {
		log.Printf("[geoip] circuit OPEN provider=%s cooldown=%v consecutive_fails=%d reason=%s err=%s",
			name, cooldown, consec, reason, truncStr(errMsg, 180))
	} else {
		log.Printf("[geoip] provider=%s err=%s (consecutive_fails=%d)", name, truncStr(errMsg, 180), consec)
	}
}

// classifyFailureCooldown 根据报错类型和连续失败次数决定是否触发熔断及冷却时间。
func classifyFailureCooldown(errMsg string, consecutiveFails int, isProbe bool) (time.Duration, string) {
	low := strings.ToLower(errMsg)

	// 1. 配额耗尽 / 鉴权失败:第 1 次报错立即熔断 30 分钟
	if strings.Contains(low, "daily quota") ||
		strings.Contains(low, "per day exceeded") ||
		strings.Contains(low, "quota exceeded") ||
		strings.Contains(low, "monthly") ||
		strings.Contains(low, "http 401") ||
		strings.Contains(low, "http 403") ||
		strings.Contains(low, "invalid key") ||
		strings.Contains(low, "unauthorized") {
		return cooldownQuotaExceeded, "quota_or_auth"
	}

	// 2. 限流 (HTTP 429 / rate limit):第 1 次报错立即熔断 10 分钟
	if strings.Contains(low, "http 429") ||
		strings.Contains(low, "rate limit") ||
		strings.Contains(low, "too many requests") {
		return cooldownRateLimited, "rate_limited"
	}

	// 3. 半开探测失败或连续瞬时错误达到阈值:指数退避熔断
	if isProbe || consecutiveFails >= transientTripCount {
		switch {
		case consecutiveFails <= 3:
			return 2 * time.Minute, "consecutive_errors"
		case consecutiveFails == 4:
			return 5 * time.Minute, "consecutive_errors"
		case consecutiveFails == 5:
			return 15 * time.Minute, "consecutive_errors"
		default:
			return 30 * time.Minute, "consecutive_errors"
		}
	}

	return 0, ""
}

// ResetCircuit 手动复位熔断状态。provider 为空时复位全部 provider,返回实际复位的数量。
func (m *Manager) ResetCircuit(provider string) int {
	m.mu.Lock()
	defer m.mu.Unlock()

	resetCount := 0
	if provider != "" {
		if h, ok := m.health[provider]; ok {
			h.consecutiveFails = 0
			h.openUntil = time.Time{}
			h.openReason = ""
			h.probing = false
			h.lastError = ""
			resetCount = 1
		}
	} else {
		for _, h := range m.health {
			h.consecutiveFails = 0
			h.openUntil = time.Time{}
			h.openReason = ""
			h.probing = false
			h.lastError = ""
			resetCount++
		}
	}
	if resetCount > 0 {
		log.Printf("[geoip] circuit manually reset target=%q count=%d", provider, resetCount)
	}
	return resetCount
}

// CircuitStatus 返回全部 provider 的熔断状态快照
func (m *Manager) CircuitStatus() map[string]CircuitState {
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make(map[string]CircuitState, len(m.providers))
	for _, p := range m.providers {
		name := p.Name()
		st := CircuitState{}
		if h, ok := m.health[name]; ok {
			st.ConsecutiveFails = h.consecutiveFails
			st.TotalFails = h.totalFails
			st.LastError = truncStr(h.lastError, 160)
			if !h.openUntil.IsZero() && now.Before(h.openUntil) {
				st.Open = true
				st.RemainingSeconds = int(h.openUntil.Sub(now).Seconds())
				if st.RemainingSeconds < 1 {
					st.RemainingSeconds = 1
				}
				st.Reason = h.openReason
			}
		}
		out[name] = st
	}
	return out
}

// Failures 返回每个 provider 累计失败次数(保持接口向后兼容)
func (m *Manager) Failures() map[string]int {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]int, len(m.health))
	for k, h := range m.health {
		out[k] = h.totalFails
	}
	return out
}

// === 辅助 ===

// ipPrefix 返回低精度聚合的键前缀
//   - IPv4: 前三段,如 "1.2.3"
//   - IPv6: 前 48 位(3 个 hextet),如 "2001:db8:cafe"
func ipPrefix(ip string) string {
	p := net.ParseIP(ip)
	if p == nil {
		return ""
	}
	if v4 := p.To4(); v4 != nil {
		return strconv.Itoa(int(v4[0])) + "." + strconv.Itoa(int(v4[1])) + "." + strconv.Itoa(int(v4[2]))
	}
	b := p.To16()
	if b == nil {
		return ""
	}
	return fmt.Sprintf("%x:%x:%x",
		uint16(b[0])<<8|uint16(b[1]),
		uint16(b[2])<<8|uint16(b[3]),
		uint16(b[4])<<8|uint16(b[5]),
	)
}

// networkAddress 返回网络地址(/24 或 /48),用作低精度 provider 查询
func networkAddress(ip string) string {
	p := net.ParseIP(ip)
	if p == nil {
		return ""
	}
	if v4 := p.To4(); v4 != nil {
		return v4.Mask(net.CIDRMask(24, 32)).String()
	}
	return p.Mask(net.CIDRMask(48, 128)).String()
}

func repKey(prefix string) string { return "rep:" + prefix }

// cloneWithIP 返回一个 IPInfo 副本,并把 IP 字段替换成调用方的真实 IP
func cloneWithIP(info *IPInfo, ip string) *IPInfo {
	if info == nil {
		return nil
	}
	out := *info
	out.IP = ip
	return &out
}

// providerOrder 根据策略返回本次查询的 provider 访问顺序（索引）
func (m *Manager) providerOrder() []int {
	n := len(m.providers)
	order := make([]int, 0, n)

	switch m.strategy {
	case StrategyPriority:
		for i := 0; i < n; i++ {
			order = append(order, i)
		}
	default: // RoundRobin
		start := int(m.rrIdx.Add(1)-1) % n
		for i := 0; i < n; i++ {
			order = append(order, (start+i)%n)
		}
	}
	return order
}

// normalizeIPType 在 provider 返回数据基础上补全 IPType 并规整 ASN 字段
func normalizeIPType(info *IPInfo) {
	if info == nil {
		return
	}
	if info.ASN != "" {
		info.ASN = NormalizeASN(info.ASN)
	}
	if info.IPType != "" {
		return
	}
	switch {
	case info.IsTor:
		info.IPType = "tor"
	case info.IsProxy:
		info.IPType = "proxy"
	case info.IsHosting:
		info.IPType = "hosting"
	case info.IsMobile:
		info.IPType = "mobile"
	default:
		info.IPType = "residential"
	}
}

// === 包级单例 ===

var (
	defaultMu      sync.RWMutex
	defaultManager *Manager
)

func SetDefault(m *Manager) {
	defaultMu.Lock()
	old := defaultManager
	defaultManager = m
	defaultMu.Unlock()
	if old != nil && old != m {
		old.Stop()
	}
}

func Default() *Manager {
	defaultMu.RLock()
	m := defaultManager
	defaultMu.RUnlock()
	if m != nil {
		return m
	}
	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultManager == nil {
		defaultManager = NewManager(Options{})
	}
	return defaultManager
}
