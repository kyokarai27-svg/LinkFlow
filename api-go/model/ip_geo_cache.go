package model

import "time"

// IpGeoCache 持久化 IP 地理信息缓存(L3 MySQL 缓存)
//
// 当生产环境未启用 Redis 时,进程内 L1 缓存在重启或过期后会全部失效,
// 导致大量重复 IP 重新请求外部 GeoIP API。本表以 cache_key 为主键:
//   - "ip:<ip>"       完整 IP 粒度(高精度)
//   - "rep:<prefix>"  /24 或 /48 网段代表值(低精度共享)
//
// 单次主键点查耗时 ~0.3ms,写入走异步队列不阻塞短链跳转,后台定时清理过期行。
type IpGeoCache struct {
	CacheKey    string    `gorm:"type:varchar(64);primaryKey;comment:缓存键 ip:<ip> 或 rep:<prefix>" json:"cache_key"`
	Country     string    `gorm:"type:varchar(16);default:'';comment:国家 ISO-2" json:"country"`
	CountryName string    `gorm:"type:varchar(80);default:'';comment:国家全名" json:"country_name"`
	Region      string    `gorm:"type:varchar(80);default:'';comment:省/州" json:"region"`
	City        string    `gorm:"type:varchar(80);default:'';comment:城市" json:"city"`
	ISP         string    `gorm:"type:varchar(160);default:'';comment:运营商" json:"isp"`
	ASN         string    `gorm:"type:varchar(64);default:'';comment:ASN" json:"asn"`
	Org         string    `gorm:"type:varchar(160);default:'';comment:组织" json:"org"`
	IPType      string    `gorm:"type:varchar(20);default:'';comment:IP 性质" json:"ip_type"`
	IsProxy     bool      `gorm:"default:false" json:"is_proxy"`
	IsVPN       bool      `gorm:"default:false" json:"is_vpn"`
	IsTor       bool      `gorm:"default:false" json:"is_tor"`
	IsHosting   bool      `gorm:"default:false" json:"is_hosting"`
	IsMobile    bool      `gorm:"default:false" json:"is_mobile"`
	Provider    string    `gorm:"type:varchar(40);default:'';comment:来源 provider" json:"provider"`
	ExpiresAt   time.Time `gorm:"index;not null;comment:过期时间" json:"expires_at"`
	UpdatedAt   time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

func (IpGeoCache) TableName() string { return "ip_geo_cache" }
