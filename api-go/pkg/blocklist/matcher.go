package blocklist

import (
	"net"
	"strings"
	"sync"
	"sync/atomic"

	"demosite-api/model"
)

// matcher 内存索引:精确 IP 走 map,CIDR 走切片
//
// 黑名单和白名单分开存,Check 时先白后黑
type matcher struct {
	mu sync.RWMutex

	// 精确 IP
	blockExact map[string]*model.IpBlocklist
	allowExact map[string]*model.IpBlocklist

	// CIDR 网段
	blockCIDRs []cidrEntry
	allowCIDRs []cidrEntry

	loaded atomic.Bool
}

type cidrEntry struct {
	net   *net.IPNet
	entry *model.IpBlocklist
}

func newMatcher() *matcher {
	return &matcher{
		blockExact: make(map[string]*model.IpBlocklist),
		allowExact: make(map[string]*model.IpBlocklist),
	}
}

// Replace 用一组新条目替换索引(Reload 时调用)
func (m *matcher) Replace(entries []model.IpBlocklist) {
	bExact := make(map[string]*model.IpBlocklist, len(entries))
	aExact := make(map[string]*model.IpBlocklist)
	bCIDRs := make([]cidrEntry, 0)
	aCIDRs := make([]cidrEntry, 0)

	for i := range entries {
		e := &entries[i]
		isAllow := e.Reason == model.BlockReasonWhitelist
		if e.IsCIDR || strings.Contains(e.IP, "/") {
			_, ipnet, err := net.ParseCIDR(e.IP)
			if err != nil {
				continue
			}
			ce := cidrEntry{net: ipnet, entry: e}
			if isAllow {
				aCIDRs = append(aCIDRs, ce)
			} else {
				bCIDRs = append(bCIDRs, ce)
			}
		} else {
			ip := strings.TrimSpace(e.IP)
			if ip == "" {
				continue
			}
			if isAllow {
				aExact[ip] = e
			} else {
				bExact[ip] = e
			}
		}
	}

	m.mu.Lock()
	m.blockExact = bExact
	m.allowExact = aExact
	m.blockCIDRs = bCIDRs
	m.allowCIDRs = aCIDRs
	m.mu.Unlock()
	m.loaded.Store(true)
}

// Check 检查 IP:返回 (是否拦截, 命中条目)
//
// 顺序:
//  1. 白名单精确 / CIDR → 命中即放行
//  2. 黑名单精确 / CIDR → 命中即拦截
//  3. 都不命中 → 放行
func (m *matcher) Check(ip string) CheckResult {
	if ip == "" {
		return CheckResult{}
	}
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return CheckResult{}
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	// 1. 白名单精确
	if e, ok := m.allowExact[ip]; ok {
		return CheckResult{Blocked: false, Entry: e}
	}
	// 2. 白名单 CIDR
	for _, ce := range m.allowCIDRs {
		if ce.net.Contains(parsed) {
			return CheckResult{Blocked: false, Entry: ce.entry}
		}
	}
	// 3. 黑名单精确
	if e, ok := m.blockExact[ip]; ok {
		return CheckResult{Blocked: true, Entry: e}
	}
	// 4. 黑名单 CIDR
	for _, ce := range m.blockCIDRs {
		if ce.net.Contains(parsed) {
			return CheckResult{Blocked: true, Entry: ce.entry}
		}
	}
	return CheckResult{}
}

// Stats 当前索引规模
func (m *matcher) Stats() (blockExact, allowExact, blockCIDR, allowCIDR int) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.blockExact), len(m.allowExact), len(m.blockCIDRs), len(m.allowCIDRs)
}
