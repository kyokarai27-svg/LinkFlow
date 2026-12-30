// Package deltacounter 提供通用的「内存累加 + 定期合并回写」计数器。
//
// 解决的问题:热路径上形如
//
//	go db.Model(&X{}).Where("id = ?", id).UpdateColumn("clicks", gorm.Expr("clicks + 1"))
//
// 的写法,每次请求都 spawn 一个无上限的 goroutine 去抢连接池,并且同一行会变成
// row-lock 热点。QPS 一万就是一万个 goroutine 同时打 DB,连接池瞬间打满。
//
// 换成 deltacounter 之后:
//   - Incr 是内存 atomic.Add,纳秒级,0 goroutine、0 DB 连接
//   - 后台单 goroutine 每 flushInterval 合并一次:同一窗口内同一行的 N 次
//     Incr 合并成 1 条 UPDATE
//
// 与 pkg/linkcounter 的区别:linkcounter 专做 links.total_clicks,
// 这里是表名/列名可配的通用版,供 routing_rules.clicks、cloak_rules.match_count 等复用。
package deltacounter

import (
	"log"
	"sync"
	"sync/atomic"
	"time"

	"gorm.io/gorm"
)

// Counter 针对「某张表的某个整数列」做按主键累加的计数器。
//
// table / column 只能来自代码里的常量,不接受外部输入(会直接拼进 SQL)。
//
// 注意:flush 后 key 会以 0 值留在 map 里不删除 —— 删除需要在写锁内做,
// 而并发的 Add 可能已经拿到旧指针,删掉会丢计数。因此本计数器只适用于
// 主键集合有界的表(routing_rules / cloak_rules 这类规则表,量级在千以内)。
// 面向 links 这种可能无限增长的表请用 pkg/linkcounter。
type Counter struct {
	db        *gorm.DB
	table     string
	column    string
	touchCol  string // 可选:flush 时一并置为当前时间的列(如 last_hit_at)
	flushIntv time.Duration

	// pending 用 RWMutex 保护 map 结构本身,值是 atomic:
	// 已存在的 key 走读锁 + 原子加,只有首次插入才需要写锁。
	mu      sync.RWMutex
	pending map[uint]*atomic.Int64

	stopCh    chan struct{}
	wg        sync.WaitGroup
	startOnce sync.Once
	stopOnce  sync.Once

	flushedTotal atomic.Int64
}

// New 创建计数器。flushInterval <= 0 时取默认 5 秒。
func New(db *gorm.DB, table, column string, flushInterval time.Duration) *Counter {
	if flushInterval <= 0 {
		flushInterval = 5 * time.Second
	}
	return &Counter{
		db:        db,
		table:     table,
		column:    column,
		flushIntv: flushInterval,
		pending:   make(map[uint]*atomic.Int64),
		stopCh:    make(chan struct{}),
	}
}

// NewWithTouch 同 New,但 flush 时额外把 touchColumn 置为当前时间。
// 用于 hit_count / last_hit_at 这类「计数 + 最后一次时间」成对出现的场景。
func NewWithTouch(db *gorm.DB, table, column, touchColumn string, flushInterval time.Duration) *Counter {
	c := New(db, table, column, flushInterval)
	c.touchCol = touchColumn
	return c
}

// Incr 给某行累加 1(纳秒级,不碰 DB)
func (c *Counter) Incr(id uint) { c.Add(id, 1) }

// Add 给某行累加指定增量
func (c *Counter) Add(id uint, delta int64) {
	if id == 0 || delta == 0 {
		return
	}
	// 快路径:key 已存在,只需读锁
	c.mu.RLock()
	v, ok := c.pending[id]
	c.mu.RUnlock()
	if ok {
		v.Add(delta)
		return
	}
	// 慢路径:首次出现的 id,写锁插入(double-check 防并发重复插入)
	c.mu.Lock()
	v, ok = c.pending[id]
	if !ok {
		v = &atomic.Int64{}
		c.pending[id] = v
	}
	c.mu.Unlock()
	v.Add(delta)
}

// Delete 移除已删除行的待回写计数,避免内存泄漏和无效 UPDATE
func (c *Counter) Delete(ids ...uint) {
	if len(ids) == 0 {
		return
	}
	c.mu.Lock()
	for _, id := range ids {
		if id == 0 {
			continue
		}
		if v, ok := c.pending[id]; ok {
			v.Store(0)
			delete(c.pending, id)
		}
	}
	c.mu.Unlock()
}

// Stats 返回累计已落库的增量总和
func (c *Counter) Stats() int64 { return c.flushedTotal.Load() }

func (c *Counter) Start() {
	c.startOnce.Do(func() {
		c.wg.Add(1)
		go c.flushLoop()
		log.Printf("[deltacounter] %s.%s started: flush=%v", c.table, c.column, c.flushIntv)
	})
}

// Stop 停掉后台循环并把残余增量落库(优雅停机调用)
func (c *Counter) Stop() {
	c.stopOnce.Do(func() {
		close(c.stopCh)
		c.wg.Wait()
		c.flush()
		log.Printf("[deltacounter] %s.%s stopped: flushed=%d", c.table, c.column, c.flushedTotal.Load())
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

// flush 取出当前累积量并写库。
// 用 Swap(0) 原子摘走增量,期间新来的 Incr 会累计到下一个窗口,不会丢。
func (c *Counter) flush() {
	c.mu.RLock()
	if len(c.pending) == 0 {
		c.mu.RUnlock()
		return
	}
	snapshot := make(map[uint]int64, len(c.pending))
	for id, v := range c.pending {
		if delta := v.Swap(0); delta > 0 {
			snapshot[id] = delta
		}
	}
	c.mu.RUnlock()

	if len(snapshot) == 0 {
		return
	}

	applied := int64(0)
	now := time.Now()
	for id, delta := range snapshot {
		var err error
		if c.touchCol != "" {
			err = c.db.Table(c.table).Where("id = ?", id).
				UpdateColumns(map[string]interface{}{
					c.column:   gorm.Expr(c.column+" + ?", delta),
					c.touchCol: now,
				}).Error
		} else {
			err = c.db.Table(c.table).Where("id = ?", id).
				UpdateColumn(c.column, gorm.Expr(c.column+" + ?", delta)).Error
		}
		if err != nil {
			log.Printf("[deltacounter] %s.%s id=%d delta=%d failed: %v", c.table, c.column, id, delta, err)
			// 写失败的增量吐回去,下个窗口重试,不丢数
			c.Add(id, delta)
			continue
		}
		applied += delta
	}
	c.flushedTotal.Add(applied)
}
