package linkcounter

import (
	"log"
	"sync"
	"sync/atomic"
	"time"

	"demosite-api/model"

	"gorm.io/gorm"
)

// Counter 内存累加 + 定期 flush 的链接点击计数器
//
// 解决:高并发下同一 link 的 `UPDATE total_clicks = total_clicks + 1`
// 是热点行,会变成 row-lock 瓶颈。
//
// 方案:
//   - Incr 是 atomic.Int64.Add(1),纳秒级
//   - Flush 每 5 秒一次,把所有累积的增量按 link_id 一次性 UPDATE
//   - 1000 个并发请求同一 link → 1 次 UPDATE 而不是 1000 次
type Counter struct {
	db        *gorm.DB
	flushIntv time.Duration

	mu      sync.Mutex
	pending map[uint]*atomic.Int64

	stopCh chan struct{}
	wg     sync.WaitGroup
	once   sync.Once

	flushedTotal atomic.Int64
}

func New(db *gorm.DB, flushInterval time.Duration) *Counter {
	if flushInterval <= 0 {
		flushInterval = 5 * time.Second
	}
	return &Counter{
		db:        db,
		flushIntv: flushInterval,
		pending:   make(map[uint]*atomic.Int64),
		stopCh:    make(chan struct{}),
	}
}

// Incr 累加某 link 的点击数(纳秒级)
func (c *Counter) Incr(linkID uint) {
	if linkID == 0 {
		return
	}
	c.mu.Lock()
	v, ok := c.pending[linkID]
	if !ok {
		v = &atomic.Int64{}
		c.pending[linkID] = v
	}
	c.mu.Unlock()
	v.Add(1)
}

// Delete 移除已删除短链的待回写计数,避免内存泄漏和无效 UPDATE
func (c *Counter) Delete(linkID uint) {
	if linkID == 0 {
		return
	}
	c.mu.Lock()
	if v, ok := c.pending[linkID]; ok {
		v.Store(0)
		delete(c.pending, linkID)
	}
	c.mu.Unlock()
}

// Stats 返回累计 flush 量
func (c *Counter) Stats() int64 {
	return c.flushedTotal.Load()
}

func (c *Counter) Start() {
	c.once.Do(func() {
		c.wg.Add(1)
		go c.flushLoop()
		log.Printf("[linkcounter] started: flush=%v", c.flushIntv)
	})
}

func (c *Counter) Stop() {
	close(c.stopCh)
	c.wg.Wait()
	c.flush() // 最后再补一次,避免残余
	log.Printf("[linkcounter] stopped: flushed=%d", c.flushedTotal.Load())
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

// flush 把所有累积的增量 UPDATE 到 DB
// 用 swap 拿到瞬时快照,清空累加器,然后逐 link 写
func (c *Counter) flush() {
	// 提取并 reset
	c.mu.Lock()
	if len(c.pending) == 0 {
		c.mu.Unlock()
		return
	}
	snapshot := make(map[uint]int64, len(c.pending))
	for id, v := range c.pending {
		delta := v.Swap(0) // 原子重置
		if delta > 0 {
			snapshot[id] = delta
		}
	}
	c.mu.Unlock()

	if len(snapshot) == 0 {
		return
	}

	// 按 link 批量更新
	// 注意:每个 link 一条 UPDATE,但同一窗口内同 link 的 N 次 Incr 已经合并成 1 次
	totalApplied := int64(0)
	for linkID, delta := range snapshot {
		err := c.db.Model(&model.Link{}).
			Where("id = ?", linkID).
			UpdateColumn("total_clicks", gorm.Expr("total_clicks + ?", delta)).Error
		if err != nil {
			log.Printf("[linkcounter] update link=%d delta=%d failed: %v", linkID, delta, err)
			// 失败的回吐到 pending,下次再试
			c.mu.Lock()
			v, ok := c.pending[linkID]
			if !ok {
				v = &atomic.Int64{}
				c.pending[linkID] = v
			}
			v.Add(delta)
			c.mu.Unlock()
			continue
		}
		totalApplied += delta
	}
	c.flushedTotal.Add(totalApplied)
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
