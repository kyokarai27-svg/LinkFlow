// Package rrcounter 为 roundrobin 分流模式提供内存原子轮询计数器。
//
// 改造前(controller.selectTarget 的 roundrobin 分支)每个请求要打两次 DB:
//
//	UPDATE links SET rr_counter = rr_counter + 1 WHERE id = ?   -- 写
//	SELECT rr_counter FROM links WHERE id = ?                   -- 再读回来
//
// 两个问题:
//  1. 性能:热路径上一次写 + 一次读,还是同一行的 row lock 热点
//  2. 正确性:UPDATE 和 SELECT 是两条独立语句,并发下多个请求可能读到同一个
//     rr_counter 值,轮询会退化成"多个请求打同一个目标",本来就不是严格轮询
//
// 换成进程内 atomic.Int64 之后,单实例内是严格递增的,反而比原来更准。
// 计数值每 flushInterval 回写一次 links.rr_counter,重启后能接着数。
//
// 多实例部署说明:轮询变成"每实例各自轮询"。由于前端负载均衡本身会把请求
// 大致均分到各实例,各实例独立轮询的整体分布依然是均匀的;而改造前的 DB 版
// 因为上面第 2 点的竞态,本来也不是全局严格轮询。
package rrcounter

import (
	"log"
	"sync"
	"sync/atomic"
	"time"

	"demosite-api/model"

	"gorm.io/gorm"
)

type entry struct {
	val     atomic.Int64 // 当前计数(权威值)
	flushed atomic.Int64 // 上次已落库的值,用来跳过没变化的行
}

// Counter roundrobin 计数器
type Counter struct {
	db        *gorm.DB
	flushIntv time.Duration

	mu    sync.RWMutex
	state map[uint]*entry

	stopCh    chan struct{}
	wg        sync.WaitGroup
	startOnce sync.Once
	stopOnce  sync.Once
}

// New 创建计数器。flushInterval <= 0 时取默认 5 秒。
func New(db *gorm.DB, flushInterval time.Duration) *Counter {
	if flushInterval <= 0 {
		flushInterval = 5 * time.Second
	}
	return &Counter{
		db:        db,
		flushIntv: flushInterval,
		state:     make(map[uint]*entry),
		stopCh:    make(chan struct{}),
	}
}

// Next 返回该 link 自增之后的轮询序号(纳秒级,不碰 DB)。
//
// seed 是该 link 在 DB 里的 rr_counter 当前值,只在进程内首次遇到这个 link
// 时用来播种,之后一律以内存值为准。调用方用 (Next()-1) % len(rules) 取下标,
// 与改造前的算法保持一致。
func (c *Counter) Next(linkID uint, seed int64) int64 {
	if linkID == 0 {
		return 0
	}
	// 快路径:已在内存里,只需读锁
	c.mu.RLock()
	e, ok := c.state[linkID]
	c.mu.RUnlock()
	if ok {
		return e.val.Add(1)
	}

	// 慢路径:首次遇到这个 link,用 DB 里的值播种(double-check 防并发重复播种)
	c.mu.Lock()
	e, ok = c.state[linkID]
	if !ok {
		e = &entry{}
		if seed < 0 {
			seed = 0
		}
		e.val.Store(seed)
		e.flushed.Store(seed)
		c.state[linkID] = e
	}
	c.mu.Unlock()
	return e.val.Add(1)
}

// Delete 移除已删除短链的轮询状态,避免内存泄漏和无效 UPDATE
func (c *Counter) Delete(linkID uint) {
	if linkID == 0 {
		return
	}
	c.mu.Lock()
	delete(c.state, linkID)
	c.mu.Unlock()
}

func (c *Counter) Start() {
	c.startOnce.Do(func() {
		c.wg.Add(1)
		go c.flushLoop()
		log.Printf("[rrcounter] started: flush=%v", c.flushIntv)
	})
}

// Stop 停掉后台循环并把最新计数落库(优雅停机调用)
func (c *Counter) Stop() {
	c.stopOnce.Do(func() {
		close(c.stopCh)
		c.wg.Wait()
		c.flush()
		log.Println("[rrcounter] stopped")
	})
}

func (c *Counter) flushLoop() {
	defer c.wg.Done()
	ticker := time.NewTicker(c.flushIntv)
	defer ticker.Stop()
	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			c.flush()
		}
	}
}

// flush 把有变化的计数写回 links.rr_counter。
// 这里写的是绝对值(不是增量),因为内存值才是权威值。
func (c *Counter) flush() {
	type pair struct {
		id  uint
		val int64
	}
	var dirty []pair

	c.mu.RLock()
	for id, e := range c.state {
		cur := e.val.Load()
		if cur != e.flushed.Load() {
			dirty = append(dirty, pair{id: id, val: cur})
		}
	}
	c.mu.RUnlock()

	if len(dirty) == 0 {
		return
	}

	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, d := range dirty {
		err := c.db.Model(&model.Link{}).Where("id = ?", d.id).
			UpdateColumn("rr_counter", d.val).Error
		if err != nil {
			log.Printf("[rrcounter] update link=%d rr_counter=%d failed: %v", d.id, d.val, err)
			continue // 不更新 flushed,下个窗口自然重试
		}
		if e, ok := c.state[d.id]; ok {
			e.flushed.Store(d.val)
		}
	}
}

// === 包级单例 ===

var (
	defaultInstance *Counter
	defaultMu       sync.RWMutex
)

func SetDefault(c *Counter) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultInstance = c
}

func Default() *Counter {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultInstance
}
