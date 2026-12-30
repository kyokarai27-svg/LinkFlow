package blocklist

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// detector 滑动窗口计数器
//
// 优先用 Redis(支持多实例共享 + 自动过期),无 Redis 时降级到进程内 map
type detector struct {
	rdb *redis.Client

	// 进程内 fallback
	mu      sync.Mutex
	memCnt  map[string]*memCounter
}

type memCounter struct {
	count     int64
	resetAt   time.Time
	uniqueSet map[string]struct{} // 用于 scanner 类(去重计数)
}

func newDetector(rdb *redis.Client) *detector {
	d := &detector{
		rdb:    rdb,
		memCnt: make(map[string]*memCounter),
	}
	if rdb == nil {
		go d.memSweeper()
	}
	return d
}

// === 计数器(rate_limit / cloak_abuse / 404_spam)===

// Incr 累加并返回当前窗口内的计数
// windowSec=0 表示永久累计(不重置)
func (d *detector) Incr(ctx context.Context, key string, windowSec int) int64 {
	if d.rdb != nil {
		pipe := d.rdb.TxPipeline()
		incr := pipe.Incr(ctx, key)
		if windowSec > 0 {
			pipe.Expire(ctx, key, time.Duration(windowSec)*time.Second)
		}
		_, _ = pipe.Exec(ctx)
		return incr.Val()
	}
	// 内存 fallback
	d.mu.Lock()
	defer d.mu.Unlock()
	c, ok := d.memCnt[key]
	if !ok || (windowSec > 0 && time.Now().After(c.resetAt)) {
		c = &memCounter{
			count:   0,
			resetAt: time.Now().Add(time.Duration(windowSec) * time.Second),
		}
		d.memCnt[key] = c
	}
	c.count++
	return c.count
}

// === 唯一集计数(scanner —— 同 IP 访问的不同短码数)===

// AddUnique 加入去重集合并返回集合大小
func (d *detector) AddUnique(ctx context.Context, key, member string, windowSec int) int64 {
	if d.rdb != nil {
		pipe := d.rdb.TxPipeline()
		add := pipe.SAdd(ctx, key, member)
		if windowSec > 0 {
			pipe.Expire(ctx, key, time.Duration(windowSec)*time.Second)
		}
		card := pipe.SCard(ctx, key)
		_, _ = pipe.Exec(ctx)
		_ = add
		return card.Val()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	c, ok := d.memCnt[key]
	if !ok || (windowSec > 0 && time.Now().After(c.resetAt)) {
		c = &memCounter{
			uniqueSet: make(map[string]struct{}),
			resetAt:   time.Now().Add(time.Duration(windowSec) * time.Second),
		}
		d.memCnt[key] = c
	}
	if c.uniqueSet == nil {
		c.uniqueSet = make(map[string]struct{})
	}
	c.uniqueSet[member] = struct{}{}
	return int64(len(c.uniqueSet))
}

// Reset 清除某 key 的计数(手动解封后调用)
func (d *detector) Reset(ctx context.Context, key string) {
	if d.rdb != nil {
		_ = d.rdb.Del(ctx, key).Err()
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.memCnt, key)
}

// === 内存版本的过期清扫 ===

func (d *detector) memSweeper() {
	t := time.NewTicker(2 * time.Minute)
	defer t.Stop()
	for range t.C {
		now := time.Now()
		d.mu.Lock()
		for k, c := range d.memCnt {
			if !c.resetAt.IsZero() && now.After(c.resetAt) {
				delete(d.memCnt, k)
			}
		}
		d.mu.Unlock()
	}
}

// === Key 拼接辅助 ===

func keyRateLimit(ip string) string  { return fmt.Sprintf("blk:rate:%s", ip) }
func keyScanner(ip string) string    { return fmt.Sprintf("blk:scan:%s", ip) }
func keySpam404(ip string) string    { return fmt.Sprintf("blk:404:%s", ip) }
func keyCloakAbuse(ip string) string { return fmt.Sprintf("blk:cloak:%s", ip) }
