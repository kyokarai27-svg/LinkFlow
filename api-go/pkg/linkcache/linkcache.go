package linkcache

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"time"

	"demosite-api/model"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// Cached 缓存载体:Link + 所有 active routing rules
//
// 一次性查回避免 redirect 时多次 DB 读。
type Cached struct {
	Link   model.Link          `json:"link"`
	Rules  []model.RoutingRule `json:"rules"`
}

// Cache Link by short_code 的两级缓存
//
//   - L1: 进程内 sync.Map(纳秒级,无需序列化)
//   - L2: Redis(跨实例共享,默认 1h)
//
// 写路径(Update/Delete)调用 Invalidate 主动失效。
type Cache struct {
	db        *gorm.DB
	rdb       *redis.Client
	ttl       time.Duration
	prefix    string
	negPrefix string

	// L1 内存缓存
	mu     sync.RWMutex
	memory map[string]*memEntry

	// L1 负缓存(短码不存在的情况)
	negMemory map[string]time.Time

	// 优雅退出控制
	stopCh chan struct{}
	once   sync.Once
}

type memEntry struct {
	cached    *Cached
	expiresAt time.Time
}

func New(db *gorm.DB, rdb *redis.Client, ttl time.Duration) *Cache {
	if ttl <= 0 {
		ttl = 1 * time.Hour
	}
	c := &Cache{
		db:        db,
		rdb:       rdb,
		ttl:       ttl,
		prefix:    "link:by_code:",
		negPrefix: "link:neg:",
		memory:    make(map[string]*memEntry),
		negMemory: make(map[string]time.Time),
		stopCh:    make(chan struct{}),
	}
	go c.sweeper()
	return c
}

// Stop 关闭后台 sweeper(graceful shutdown 调用)
func (c *Cache) Stop() {
	c.once.Do(func() {
		close(c.stopCh)
	})
}

// === 读路径 ===

// GetByCode 取指定短码的 Link + Rules,顺序:L1 → L2 → DB
//
// 返回 nil 表示短码不存在(已加入负缓存)。
// found=false 表示 link 还存在但状态非 active(由调用方判断)。
func (c *Cache) GetByCode(ctx context.Context, code string) *Cached {
	if code == "" {
		return nil
	}

	// L1 命中
	c.mu.RLock()
	if e, ok := c.memory[code]; ok && time.Now().Before(e.expiresAt) {
		c.mu.RUnlock()
		return e.cached
	}
	// L1 负缓存命中
	if exp, ok := c.negMemory[code]; ok && time.Now().Before(exp) {
		c.mu.RUnlock()
		return nil
	}
	c.mu.RUnlock()

	// L2 Redis 命中
	if c.rdb != nil {
		val, err := c.rdb.Get(ctx, c.prefix+code).Bytes()
		if err == nil {
			var cached Cached
			if json.Unmarshal(val, &cached) == nil {
				c.setMem(code, &cached)
				return &cached
			}
		} else if err == redis.Nil {
			// 检查 Redis 负缓存
			if _, nerr := c.rdb.Get(ctx, c.negPrefix+code).Result(); nerr == nil {
				c.setNegMem(code)
				return nil
			}
		}
	}

	// DB 兜底
	cached := c.loadFromDB(code)
	if cached == nil {
		// 短码不存在 → 写负缓存(短 TTL,避免攻击者反复扫描打 DB)
		c.setNegMem(code)
		if c.rdb != nil {
			_ = c.rdb.Set(ctx, c.negPrefix+code, "1", 1*time.Minute).Err()
		}
		return nil
	}
	// 写入 L1 + L2
	c.setMem(code, cached)
	if c.rdb != nil {
		if b, err := json.Marshal(cached); err == nil {
			_ = c.rdb.Set(ctx, c.prefix+code, b, c.ttl).Err()
		}
	}
	return cached
}

func (c *Cache) loadFromDB(code string) *Cached {
	var link model.Link
	if err := c.db.Where("short_code = ?", code).First(&link).Error; err != nil {
		return nil
	}
	var rules []model.RoutingRule
	if err := c.db.Where("link_id = ? AND is_active = ?", link.ID, true).
		Order("id ASC").Find(&rules).Error; err != nil {
		// 规则查询失败时不能把"查不到"缓存成"没有规则" —— 那会让分流静默失效,
		// 而且会被写进 L1/L2 缓存持续 1 小时。直接返回 nil 让本次走 404/主 URL,
		// 下次请求重新尝试。
		log.Printf("[linkcache] code=%s 加载分流规则失败,本次不缓存: %v", code, err)
		return nil
	}
	return &Cached{Link: link, Rules: rules}
}

func (c *Cache) setMem(code string, cached *Cached) {
	c.mu.Lock()
	c.memory[code] = &memEntry{
		cached:    cached,
		expiresAt: time.Now().Add(c.ttl),
	}
	c.mu.Unlock()
}

func (c *Cache) setNegMem(code string) {
	c.mu.Lock()
	c.negMemory[code] = time.Now().Add(1 * time.Minute)
	c.mu.Unlock()
}

// === 写路径(主动失效)===

// Invalidate 失效指定 code 的缓存(link 更新/删除/状态切换后调用)
func (c *Cache) Invalidate(code string) {
	if code == "" {
		return
	}
	c.mu.Lock()
	delete(c.memory, code)
	delete(c.negMemory, code)
	c.mu.Unlock()
	if c.rdb != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
		defer cancel()
		_ = c.rdb.Del(ctx, c.prefix+code, c.negPrefix+code).Err()
	}
}

// InvalidateByID 通过 link_id 反查 short_code 后失效
// 用在 link controller 拿到 id 但还没拿到 code 的场景
func (c *Cache) InvalidateByID(linkID uint) {
	var link model.Link
	if c.db.Select("short_code").First(&link, linkID).Error == nil && link.ShortCode != "" {
		c.Invalidate(link.ShortCode)
	}
}

// === 后台 sweep ===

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
			for k, e := range c.memory {
				if now.After(e.expiresAt) {
					delete(c.memory, k)
				}
			}
			for k, exp := range c.negMemory {
				if now.After(exp) {
					delete(c.negMemory, k)
				}
			}
			c.mu.Unlock()
		}
	}
}

// Stats 当前缓存规模
func (c *Cache) Stats() (positive, negative int) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.memory), len(c.negMemory)
}

// === 包级单例 ===

var (
	defaultInstance *Cache
	defaultMu       sync.RWMutex
)

func SetDefault(c *Cache) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultInstance = c
}

func Default() *Cache {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultInstance
}

// 防止 unused import
var _ = fmt.Sprintf
var _ = log.Printf
