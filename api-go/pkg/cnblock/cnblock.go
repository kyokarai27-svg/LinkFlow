package cnblock

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/binary"
	"net/netip"
	"sort"
	"strings"
	"sync"

	"demosite-api/pkg/geoip"
)

//go:embed cn_ipv4.txt
var cnIPv4Raw []byte

//go:embed cn_ipv6.txt
var cnIPv6Raw []byte

type ipv4Range struct {
	start uint32
	end   uint32
}

type ipv6Range struct {
	startHi, startLo uint64
	endHi, endLo     uint64
}

var (
	initOnce sync.Once
	v4Ranges []ipv4Range
	v6Ranges []ipv6Range
)

func ensureLoaded() {
	initOnce.Do(func() {
		v4Ranges = parseIPv4Zones(cnIPv4Raw)
		v6Ranges = parseIPv6Zones(cnIPv6Raw)
	})
}

func parseIPv4Zones(raw []byte) []ipv4Range {
	var list []ipv4Range
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		pfx, err := netip.ParsePrefix(line)
		if err != nil || !pfx.Addr().Is4() {
			continue
		}
		pfx = pfx.Masked()
		b := pfx.Addr().As4()
		start := binary.BigEndian.Uint32(b[:])
		bits := pfx.Bits()
		var mask uint32
		if bits == 0 {
			mask = 0
		} else {
			mask = ^uint32(0) << (32 - bits)
		}
		end := start | ^mask
		list = append(list, ipv4Range{start: start, end: end})
	}
	if len(list) == 0 {
		return nil
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].start != list[j].start {
			return list[i].start < list[j].start
		}
		return list[i].end < list[j].end
	})
	merged := list[:0]
	for _, r := range list {
		if len(merged) == 0 || uint64(r.start) > uint64(merged[len(merged)-1].end)+1 {
			merged = append(merged, r)
		} else if r.end > merged[len(merged)-1].end {
			merged[len(merged)-1].end = r.end
		}
	}
	return merged
}

func cmp128(aHi, aLo, bHi, bLo uint64) int {
	if aHi < bHi {
		return -1
	}
	if aHi > bHi {
		return 1
	}
	if aLo < bLo {
		return -1
	}
	if aLo > bLo {
		return 1
	}
	return 0
}

func isAdjacentOrOverlap128(prevEndHi, prevEndLo, nextStartHi, nextStartLo uint64) bool {
	if cmp128(nextStartHi, nextStartLo, prevEndHi, prevEndLo) <= 0 {
		return true
	}
	if prevEndHi == ^uint64(0) && prevEndLo == ^uint64(0) {
		return true
	}
	endPlusOneHi, endPlusOneLo := prevEndHi, prevEndLo+1
	if endPlusOneLo == 0 {
		endPlusOneHi++
	}
	return nextStartHi == endPlusOneHi && nextStartLo == endPlusOneLo
}

func mergeIPv6Ranges(list []ipv6Range) []ipv6Range {
	if len(list) == 0 {
		return nil
	}
	sort.Slice(list, func(i, j int) bool {
		if c := cmp128(list[i].startHi, list[i].startLo, list[j].startHi, list[j].startLo); c != 0 {
			return c < 0
		}
		return cmp128(list[i].endHi, list[i].endLo, list[j].endHi, list[j].endLo) < 0
	})
	merged := list[:0]
	for _, r := range list {
		if len(merged) == 0 || !isAdjacentOrOverlap128(merged[len(merged)-1].endHi, merged[len(merged)-1].endLo, r.startHi, r.startLo) {
			merged = append(merged, r)
		} else if cmp128(r.endHi, r.endLo, merged[len(merged)-1].endHi, merged[len(merged)-1].endLo) > 0 {
			merged[len(merged)-1].endHi = r.endHi
			merged[len(merged)-1].endLo = r.endLo
		}
	}
	return merged
}

func containsIPv6(ranges []ipv6Range, hi, lo uint64) bool {
	idx := sort.Search(len(ranges), func(i int) bool {
		return cmp128(ranges[i].endHi, ranges[i].endLo, hi, lo) >= 0
	})
	return idx < len(ranges) &&
		cmp128(hi, lo, ranges[idx].startHi, ranges[idx].startLo) >= 0 &&
		cmp128(hi, lo, ranges[idx].endHi, ranges[idx].endLo) <= 0
}

func parseIPv6Zones(raw []byte) []ipv6Range {
	var list []ipv6Range
	sc := bufio.NewScanner(bytes.NewReader(raw))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		pfx, err := netip.ParsePrefix(line)
		if err != nil || !pfx.Addr().Is6() {
			continue
		}
		pfx = pfx.Masked()
		b := pfx.Addr().As16()
		sHi := binary.BigEndian.Uint64(b[0:8])
		sLo := binary.BigEndian.Uint64(b[8:16])
		bits := pfx.Bits()
		var eHi, eLo uint64
		switch {
		case bits == 0:
			eHi, eLo = ^uint64(0), ^uint64(0)
		case bits < 64:
			hostMask := ^uint64(0) >> bits
			eHi = sHi | hostMask
			eLo = ^uint64(0)
		case bits == 64:
			eHi = sHi
			eLo = ^uint64(0)
		case bits < 128:
			hostMask := ^uint64(0) >> (bits - 64)
			eHi = sHi
			eLo = sLo | hostMask
		default:
			eHi, eLo = sHi, sLo
		}
		list = append(list, ipv6Range{startHi: sHi, startLo: sLo, endHi: eHi, endLo: eLo})
	}
	return mergeIPv6Ranges(list)
}

// IsMainlandChinaIP 使用内嵌离线中国大陆 IPv4(5515 段)与 IPv6(2035 段)CIDR 表做纳秒级判定。
// 自动剥离 IPv4-mapped IPv6 (::ffff:a.b.c.d) 防止绕过; 本地回环与私网地址恒返回 false。
func IsMainlandChinaIP(ipStr string) bool {
	ensureLoaded()
	ipStr = strings.TrimSpace(ipStr)
	if ipStr == "" {
		return false
	}
	addr, err := netip.ParseAddr(ipStr)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || !addr.IsGlobalUnicast() {
		return false
	}
	if addr.Is4() {
		b := addr.As4()
		v := binary.BigEndian.Uint32(b[:])
		idx := sort.Search(len(v4Ranges), func(i int) bool {
			return v4Ranges[i].end >= v
		})
		return idx < len(v4Ranges) && v >= v4Ranges[idx].start && v <= v4Ranges[idx].end
	}
	b := addr.As16()
	hi := binary.BigEndian.Uint64(b[0:8])
	lo := binary.BigEndian.Uint64(b[8:16])
	return containsIPv6(v6Ranges, hi, lo)
}

// IsMainlandChinaRequest 综合离线 CIDR 表、边缘国家头(CF-IPCountry)与 GeoIP 缓存双重核验。
func IsMainlandChinaRequest(ipStr, cfCountryHeader string) bool {
	if strings.EqualFold(strings.TrimSpace(cfCountryHeader), "CN") {
		return true
	}
	if IsMainlandChinaIP(ipStr) {
		return true
	}
	if gm := geoip.Default(); gm != nil && strings.TrimSpace(ipStr) != "" {
		if info, ok := gm.LookupCacheOnly(ipStr); ok && info != nil && strings.EqualFold(strings.TrimSpace(info.Country), "CN") {
			return true
		}
	}
	return false
}

// Stats 返回当前加载的离线中国大陆网段数(用于状态展示与自检)
func Stats() (ipv4Count int, ipv6Count int) {
	ensureLoaded()
	return len(v4Ranges), len(v6Ranges)
}
