package geoip

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// DefaultQuotas 各 provider 月度免费额度（0 表示不限或未知）
var DefaultQuotas = map[string]int64{
	"bigdatacloud":     10000, // 10k/月
	"ipinfo.io":        50000, // 50k/月
	"ipapi.co":         30000, // 30k/月
	"ipgeolocation.io": 30000, // 1k/day ≈ 30k/月
	"ipbase":           10000, // 10k/月
	"ip2location":      15000, // 500/day ≈ 15k/月(无 key);有 key 30k/月
	"db-ip":            30000, // 1k/day ≈ 30k/月
	"iplocate":         30000, // 1k/day ≈ 30k/月
	"ip-api":           0,     // 免费无月度上限(45 req/min 限流)
	"ipwho.is":         0,     // 无限
	"freeipapi":        0,     // 无限
	"geojs":            0,     // 无限
}

// QuotaTracker 基于 Redis 的月度配额计数器
// key 格式: geoip:quota:<provider>:<YYYYMM>
// 没有 Redis 时退化为进程内 map（仅本实例内统计）
type QuotaTracker struct {
	redis  *redis.Client
	limits map[string]int64

	// 进程内 fallback
	mu      sync.Mutex
	memUsed map[string]int64
	memMon  string
}

func NewQuotaTracker(client *redis.Client, customLimits map[string]int64) *QuotaTracker {
	limits := make(map[string]int64, len(DefaultQuotas))
	for k, v := range DefaultQuotas {
		limits[k] = v
	}
	for k, v := range customLimits {
		limits[k] = v
	}
	return &QuotaTracker{
		redis:   client,
		limits:  limits,
		memUsed: make(map[string]int64),
		memMon:  monthKey(),
	}
}

func monthKey() string {
	return time.Now().UTC().Format("200601")
}

// Exhausted 判断当前月份该 provider 是否已耗尽额度
func (q *QuotaTracker) Exhausted(ctx context.Context, provider string) bool {
	limit := q.limits[provider]
	if limit <= 0 {
		return false
	}
	used := q.Used(ctx, provider)
	return used >= limit
}

// Used 读取当月已使用额度
func (q *QuotaTracker) Used(ctx context.Context, provider string) int64 {
	if q.redis != nil {
		val, err := q.redis.Get(ctx, q.key(provider)).Int64()
		if err != nil && err != redis.Nil {
			log.Printf("[geoip] quota get err=%v", err)
		}
		return val
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.resetIfNewMonth()
	return q.memUsed[provider]
}

// Incr 在一次成功调用后自增
func (q *QuotaTracker) Incr(ctx context.Context, provider string) {
	if q.limits[provider] <= 0 {
		return // 不限额的 provider 不必计数
	}
	if q.redis != nil {
		key := q.key(provider)
		// INCR + 首次 EXPIRE 至月底，保证自动清理
		pipe := q.redis.TxPipeline()
		pipe.Incr(ctx, key)
		pipe.ExpireAt(ctx, key, endOfMonth())
		if _, err := pipe.Exec(ctx); err != nil {
			log.Printf("[geoip] quota incr err=%v", err)
		}
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.resetIfNewMonth()
	q.memUsed[provider]++
}

// Snapshot 返回所有 provider 的 used/limit 状态（用于 /geoip/providers 接口）
func (q *QuotaTracker) Snapshot(ctx context.Context) map[string]map[string]int64 {
	out := make(map[string]map[string]int64, len(q.limits))
	for name, limit := range q.limits {
		used := q.Used(ctx, name)
		out[name] = map[string]int64{
			"used":  used,
			"limit": limit,
		}
	}
	return out
}

func (q *QuotaTracker) key(provider string) string {
	return fmt.Sprintf("geoip:quota:%s:%s", provider, monthKey())
}

func (q *QuotaTracker) resetIfNewMonth() {
	cur := monthKey()
	if cur != q.memMon {
		q.memUsed = make(map[string]int64)
		q.memMon = cur
	}
}

func endOfMonth() time.Time {
	now := time.Now().UTC()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return first.AddDate(0, 1, 0)
}
