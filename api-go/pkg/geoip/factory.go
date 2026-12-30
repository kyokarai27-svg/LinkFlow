package geoip

import (
	"log"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// ChainConfig 从应用层构建 Manager 的完整配置
type ChainConfig struct {
	Providers []string // 按顺序
	Strategy  string   // "roundrobin" (默认) | "priority"
	L1TTL     time.Duration
	L1Size    int
	L2TTL     time.Duration // Redis / L3 DB 缓存 TTL,默认 15 天
	Timeout   time.Duration

	// Provider keys
	BigDataCloudKey  string
	IPAPIProKey      string
	IPAPICoKey       string
	IPInfoToken      string
	IPGeolocationKey string
	IPLocateKey      string
	IP2LocationKey   string
	IPBaseKey        string

	// Redis(nil 则禁用 L2 + Redis 配额统计)
	Redis *redis.Client

	// DB(非 nil 时启用 L3 MySQL 持久化 IP 缓存,无 Redis 或重启后依然命中)
	DB *gorm.DB

	// 自定义月度配额上限(覆盖 DefaultQuotas)
	Quotas map[string]int64
}

// BuildManager 构建带两级缓存 + 轮询/配额均衡的 Manager
func BuildManager(cfg ChainConfig) *Manager {
	providers := make([]Provider, 0, len(cfg.Providers))
	for _, name := range cfg.Providers {
		switch name {
		case "ip-api":
			providers = append(providers, NewIPAPI())
		case "ip-api-pro":
			if cfg.IPAPIProKey == "" {
				log.Printf("[geoip] skip ip-api-pro: IPAPI_PRO_KEY not set")
				continue
			}
			providers = append(providers, NewIPAPIPro(cfg.IPAPIProKey))
		case "ipwho.is", "ipwhois":
			providers = append(providers, NewIPWhoIs())
		case "bigdatacloud":
			if cfg.BigDataCloudKey == "" {
				log.Printf("[geoip] skip bigdatacloud: BIGDATACLOUD_KEY not set")
				continue
			}
			providers = append(providers, NewBigDataCloud(cfg.BigDataCloudKey))
		case "ipapi.co":
			providers = append(providers, NewIPAPICo(cfg.IPAPICoKey))
		case "ipinfo.io":
			providers = append(providers, NewIPInfoIO(cfg.IPInfoToken))
		case "ipgeolocation.io", "ipgeolocation":
			if cfg.IPGeolocationKey == "" {
				log.Printf("[geoip] skip ipgeolocation.io: IPGEOLOCATION_KEY not set")
				continue
			}
			providers = append(providers, NewIPGeolocation(cfg.IPGeolocationKey))
		case "freeipapi":
			providers = append(providers, NewFreeIPAPI())
		case "db-ip", "dbip":
			providers = append(providers, NewDBIP())
		case "geojs", "geojs.io":
			providers = append(providers, NewGeoJS())
		case "iplocate", "iplocate.io":
			providers = append(providers, NewIPLocate(cfg.IPLocateKey))
		case "ip2location", "ip2location.io":
			providers = append(providers, NewIP2Location(cfg.IP2LocationKey))
		case "ipbase", "ipbase.com":
			if cfg.IPBaseKey == "" {
				log.Printf("[geoip] skip ipbase: IPBASE_KEY not set")
				continue
			}
			providers = append(providers, NewIPBase(cfg.IPBaseKey))
		default:
			log.Printf("[geoip] unknown provider: %s (ignored)", name)
		}
	}

	if len(providers) == 0 {
		log.Printf("[geoip] no valid providers configured, falling back to defaults")
		providers = []Provider{NewIPAPI(), NewIPWhoIs(), NewFreeIPAPI()}
	}

	// L2 Redis 缓存
	var l2 *RedisCache
	if cfg.Redis != nil {
		l2 = NewRedisCache(cfg.Redis, cfg.L2TTL)
	}

	// L3 MySQL 持久化缓存(无 Redis 或进程重启后依然保持高命中率)
	var l3 *DBCache
	if cfg.DB != nil {
		l3 = NewDBCache(cfg.DB, cfg.L2TTL)
	}

	// 配额追踪（Redis 可用则跨实例共享，否则进程内）
	quota := NewQuotaTracker(cfg.Redis, cfg.Quotas)

	strategy := StrategyRoundRobin
	if cfg.Strategy == string(StrategyPriority) {
		strategy = StrategyPriority
	}

	m := NewManager(Options{
		Providers: providers,
		Strategy:  strategy,
		L1TTL:     cfg.L1TTL,
		L1Size:    cfg.L1Size,
		L2:        l2,
		L3:        l3,
		Quota:     quota,
		Timeout:   cfg.Timeout,
	})
	if l3 != nil {
		go l3.WarmupL1(m.l1)
	}
	log.Printf("[geoip] providers=%v strategy=%s l1=%d/%v redis=%v db_cache=%v l2ttl=%v",
		m.Providers(), strategy, m.l1.maxSize, m.l1.ttl, cfg.Redis != nil, l3 != nil, cfg.L2TTL)
	return m
}
