package geoip

import (
	"context"
	"errors"
	"net"
	"strings"
)

// IPInfo 标准化 IP 信息（所有 provider 返回统一结构）
type IPInfo struct {
	IP          string  `json:"ip"`
	Country     string  `json:"country"`      // ISO-2 代码，如 "US" / "CN"
	CountryName string  `json:"country_name"` // 国家全名
	Region      string  `json:"region"`       // 省/州
	City        string  `json:"city"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Timezone    string  `json:"timezone"`
	ISP         string  `json:"isp"`
	ASN         string  `json:"asn"`
	Org         string  `json:"org"`

	// IPType: residential / datacenter / mobile / hosting / business / local / unknown
	IPType    string `json:"ip_type"`
	IsProxy   bool   `json:"is_proxy"`
	IsVPN     bool   `json:"is_vpn"`
	IsTor     bool   `json:"is_tor"`
	IsHosting bool   `json:"is_hosting"`
	IsMobile  bool   `json:"is_mobile"`

	Provider string `json:"provider"` // 命中的 provider 名称
}

// Provider IP 信息查询 provider 接口
type Provider interface {
	Name() string
	Lookup(ctx context.Context, ip string) (*IPInfo, error)
}

var (
	ErrEmptyIP       = errors.New("geoip: empty ip")
	ErrInvalidIP     = errors.New("geoip: invalid ip")
	ErrDisabled      = errors.New("geoip: service disabled")
	ErrAllFailed     = errors.New("geoip: all providers failed")
	ErrProviderEmpty = errors.New("geoip: provider returned empty result")
)

// NormalizeASN 从各 GeoIP 源返回的杂乱 ASN 字符串(如 "AS55836 Reliance Jio Infocomm Limited" 或 "15169")
// 中提取标准化纯 ASN 编号(如 "AS55836"),长度上限 20 字符以严格匹配数据库 varchar(20) 列宽。
func NormalizeASN(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parts := strings.Fields(raw)
	if len(parts) == 0 {
		return ""
	}
	first := strings.ToUpper(parts[0])
	if strings.HasPrefix(first, "AS") && len(first) > 2 && isAllASCII(first[2:]) {
		return TruncateRunes(first, 20)
	}
	if isAllASCII(first) {
		return TruncateRunes("AS"+first, 20)
	}
	return TruncateRunes(first, 20)
}

func isAllASCII(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// TruncateRunes 按 UTF-8 字符(rune)安全截断,避免切碎多字节字符导致 MySQL utf8mb4 写入报错。
func TruncateRunes(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

// IsPrivateIP 私网/回环/链路本地 IP 判定
func IsPrivateIP(ipStr string) bool {
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return true
	}
	return false
}
