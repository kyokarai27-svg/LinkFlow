package geoip

import (
	"sync"
	"time"
)

type cacheEntry struct {
	info      *IPInfo
	expiresAt time.Time
}

// Cache 简单线程安全 TTL 缓存（定期 sweep）
type Cache struct {
	mu       sync.RWMutex
	data     map[string]cacheEntry
	ttl      time.Duration
	maxSize  int
	stopCh   chan struct{}
	stopOnce sync.Once
}

func NewCache(ttl time.Duration, maxSize int) *Cache {
	if ttl <= 0 {
		ttl = 24 * time.Hour
	}
	if maxSize <= 0 {
		maxSize = 100000
	}
	c := &Cache{
		data:    make(map[string]cacheEntry),
		ttl:     ttl,
		maxSize: maxSize,
		stopCh:  make(chan struct{}),
	}
	go c.sweeper()
	return c
}

// Stop 关闭后台清理协程(热重载或优雅停机时调用,避免 goroutine 泄漏)
func (c *Cache) Stop() {
	if c == nil {
		return
	}
	c.stopOnce.Do(func() { close(c.stopCh) })
}

// Size 返回当前缓存条目数
func (c *Cache) Size() int {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	n := len(c.data)
	c.mu.RUnlock()
	return n
}

func (c *Cache) Get(ip string) *IPInfo {
	c.mu.RLock()
	defer c.mu.RUnlock()
	e, ok := c.data[ip]
	if !ok || time.Now().After(e.expiresAt) {
		return nil
	}
	return e.info
}

func (c *Cache) Set(ip string, info *IPInfo) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.data) >= c.maxSize {
		// 容量超限时优先淘汰过期条目,仍超限再淘汰 ~10%
		now := time.Now()
		for k, e := range c.data {
			if now.After(e.expiresAt) {
				delete(c.data, k)
			}
		}
		if len(c.data) >= c.maxSize {
			n := c.maxSize / 10
			if n < 1 {
				n = 1
			}
			for k := range c.data {
				if n <= 0 {
					break
				}
				delete(c.data, k)
				n--
			}
		}
	}
	c.data[ip] = cacheEntry{
		info:      info,
		expiresAt: time.Now().Add(c.ttl),
	}
}

func (c *Cache) sweeper() {
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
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
}
