package classifier

import (
	"sync"
	"time"
)

// 进程内 LRU-ish cache,用 ASN 作 key 保存查询结果
// 命中走内存,绕过数据库 —— redirect 路径关键性能优化
type cacheEntry struct {
	result    LookupResult
	expiresAt time.Time
}

type lookupCache struct {
	mu      sync.RWMutex
	data    map[string]cacheEntry
	ttl     time.Duration
	maxSize int
}

func newCache(ttl time.Duration, maxSize int) *lookupCache {
	if ttl <= 0 {
		ttl = 1 * time.Hour
	}
	if maxSize <= 0 {
		maxSize = 50000
	}
	c := &lookupCache{
		data:    make(map[string]cacheEntry),
		ttl:     ttl,
		maxSize: maxSize,
	}
	go c.sweeper()
	return c
}

func (c *lookupCache) Get(key string) (LookupResult, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.data[key]
	if !ok || time.Now().After(e.expiresAt) {
		return LookupResult{}, false
	}
	return e.result, true
}

func (c *lookupCache) Set(key string, result LookupResult) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.data) >= c.maxSize {
		// 简单 10% 淘汰,避免无界增长
		n := c.maxSize / 10
		for k := range c.data {
			if n <= 0 {
				break
			}
			delete(c.data, k)
			n--
		}
	}
	c.data[key] = cacheEntry{
		result:    result,
		expiresAt: time.Now().Add(c.ttl),
	}
}

// Invalidate 移除某 key(分类更新后调用)
func (c *lookupCache) Invalidate(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.data, key)
}

func (c *lookupCache) sweeper() {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		now := time.Now()
		c.mu.Lock()
		for k, e := range c.data {
			if now.After(e.expiresAt) {
				delete(c.data, k)
			}
		}
		c.mu.Unlock()
	}
}
