package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port   string
	DBHost string
	DBPort string
	DBUser string
	DBPass string
	DBName string

	DBPool DBPoolConfig
	Redis  RedisConfig
	GeoIP  GeoIPConfig
}

// DBPoolConfig MySQL 连接池配置
//
// 不配置的话 Go database/sql 默认是 MaxIdleConns=2 / MaxOpenConns=无限:
// 高并发下超过 2 个的并发查询每次都要重新握手建连(TCP + MySQL 认证 ~1-3ms),
// 同时连接数无上限增长会直接撞穿 MySQL 的 max_connections。
//
// 环境变量:
//
//	DB_MAX_OPEN_CONNS      最大打开连接数,默认 100(务必 < MySQL max_connections)
//	DB_MAX_IDLE_CONNS      最大空闲连接数,默认 = MaxOpen(全部保持热连接,避免反复握手)
//	DB_CONN_MAX_LIFETIME   连接最长存活(秒),默认 1800;需短于 MySQL wait_timeout
//	DB_CONN_MAX_IDLE_TIME  空闲连接最长保留(秒),默认 300
type DBPoolConfig struct {
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
}

// RedisConfig Redis 连接配置
//
// 环境变量:
//
//	REDIS_ADDR     地址 host:port（为空则禁用 Redis,退化为进程内缓存）
//	REDIS_PASSWORD 密码
//	REDIS_DB       数据库序号,默认 0
type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

// GeoIPConfig IP 地理信息查询链配置
//
// 环境变量:
//
//	GEOIP_ENABLED          是否启用,默认 true
//	GEOIP_PROVIDERS        逗号分隔的 provider 列表,默认 "bigdatacloud,ipinfo.io,ipapi.co,ip-api,ipwho.is,freeipapi"
//	                       可选: ip-api, ip-api-pro, ipwho.is, bigdatacloud, ipapi.co, ipinfo.io, ipgeolocation.io, freeipapi
//	GEOIP_STRATEGY         roundrobin (默认,配额均摊) | priority (严格顺序)
//	GEOIP_L1_TTL           L1 进程缓存 TTL(秒),默认 3600
//	GEOIP_L1_SIZE          L1 缓存条目上限,默认 10000
//	GEOIP_L2_TTL           L2 Redis 缓存 TTL(秒),默认 604800 (7 天)
//	GEOIP_TIMEOUT          单 provider 超时(毫秒),默认 3000
//
//	BIGDATACLOUD_KEY       BigDataCloud API Key (免费 10k/月)
//	IPAPI_PRO_KEY          ip-api.com 付费 Key
//	IPAPICO_KEY            ipapi.co Key (免费 30k/月)
//	IPINFO_TOKEN           ipinfo.io Token (免费 50k/月)
//	IPGEOLOCATION_KEY      ipgeolocation.io Key (免费 1k/天)
//	IPLOCATE_KEY           iplocate.io Key (无 key 1k/天,含 key 更高)
//	IP2LOCATION_KEY        ip2location.io Key (无 key 500/天,含 key 30k/月)
//	IPBASE_KEY             ipbase.com Key (免费 10k/月)
//
// 无需 key 的免费 provider: ip-api, ipwho.is, freeipapi, db-ip, geojs
type GeoIPConfig struct {
	Enabled   bool
	Providers []string
	Strategy  string
	L1TTL     time.Duration
	L1Size    int
	L2TTL     time.Duration
	Timeout   time.Duration

	BigDataCloudKey  string
	IPAPIProKey      string
	IPAPICoKey       string
	IPInfoToken      string
	IPGeolocationKey string
	IPLocateKey      string
	IP2LocationKey   string
	IPBaseKey        string
}

func Load() *Config {
	// 先加载 .env / .env.local 到进程环境(shell 导出的值仍然优先)
	LoadDotEnv()

	return &Config{
		Port:   getEnv("PORT", "9110"),
		DBHost: os.Getenv("DB_HOST"),
		DBPort: os.Getenv("DB_PORT"),
		DBUser: os.Getenv("DB_USER"),
		DBPass: os.Getenv("DB_PASS"),
		DBName: os.Getenv("DB_NAME"),

		DBPool: loadDBPool(),

		Redis: RedisConfig{
			Addr:     os.Getenv("REDIS_ADDR"),
			Password: os.Getenv("REDIS_PASSWORD"),
			DB:       getEnvInt("REDIS_DB", 0),
		},

		GeoIP: GeoIPConfig{
			Enabled: getEnvBool("GEOIP_ENABLED", true),
			Providers: splitCSV(getEnv("GEOIP_PROVIDERS",
				"bigdatacloud,ipinfo.io,ipapi.co,ipbase,db-ip,iplocate,ip2location,ip-api,geojs,ipwho.is,freeipapi")),
			Strategy: getEnv("GEOIP_STRATEGY", "roundrobin"),
			L1TTL:    time.Duration(getEnvInt("GEOIP_L1_TTL", 86400)) * time.Second,
			L1Size:   getEnvInt("GEOIP_L1_SIZE", 100000),
			L2TTL:    time.Duration(getEnvInt("GEOIP_L2_TTL", 1296000)) * time.Second,
			Timeout:  time.Duration(getEnvInt("GEOIP_TIMEOUT", 2000)) * time.Millisecond,

			BigDataCloudKey:  os.Getenv("BIGDATACLOUD_KEY"),
			IPAPIProKey:      os.Getenv("IPAPI_PRO_KEY"),
			IPAPICoKey:       os.Getenv("IPAPICO_KEY"),
			IPInfoToken:      os.Getenv("IPINFO_TOKEN"),
			IPGeolocationKey: os.Getenv("IPGEOLOCATION_KEY"),
			IPLocateKey:      os.Getenv("IPLOCATE_KEY"),
			IP2LocationKey:   os.Getenv("IP2LOCATION_KEY"),
			IPBaseKey:        os.Getenv("IPBASE_KEY"),
		},
	}
}

// loadDBPool 读取连接池参数。
// MaxIdle 默认拉到和 MaxOpen 一样高:短链跳转是短平快查询,让连接常驻远比反复握手划算。
func loadDBPool() DBPoolConfig {
	maxOpen := getEnvInt("DB_MAX_OPEN_CONNS", 100)
	if maxOpen <= 0 {
		maxOpen = 100
	}
	maxIdle := getEnvInt("DB_MAX_IDLE_CONNS", maxOpen)
	if maxIdle <= 0 {
		maxIdle = maxOpen
	}
	// idle 不能超过 open,否则多出来的配置无意义
	if maxIdle > maxOpen {
		maxIdle = maxOpen
	}
	return DBPoolConfig{
		MaxOpenConns:    maxOpen,
		MaxIdleConns:    maxIdle,
		ConnMaxLifetime: time.Duration(getEnvInt("DB_CONN_MAX_LIFETIME", 1800)) * time.Second,
		ConnMaxIdleTime: time.Duration(getEnvInt("DB_CONN_MAX_IDLE_TIME", 300)) * time.Second,
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	v := strings.ToLower(os.Getenv(key))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return fallback
}

func splitCSV(s string) []string {
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
