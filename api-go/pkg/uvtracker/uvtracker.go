package uvtracker

import (
	"context"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"demosite-api/model"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// Tracker 独立访客追踪器
//
// 替代原本每次跳转都 SELECT COUNT(*) FROM click_logs WHERE link_id=? AND ip=?
// 用 Redis SET 自然去重 + O(1) 写入。
//
// Key: uv:{link_id}:{YYYYMMDD}    (天级粒度,每天一个独立 set,自动 25h 过期)
//
// 每天 00:30 把昨日 set cardinality 累加到 Link.unique_visitors,然后 DEL 昨日 set。
// 无 Redis 时 IsNew 直接返回 true(每次都算新访客,简化降级);Track 不写库。
type Tracker struct {
	db  *gorm.DB
	rdb *redis.Client

	// 异步写入队列:热路径只做一次非阻塞 channel send,
	// 由固定数量的 worker 去打 Redis,避免每次点击 spawn 一个无上限 goroutine。
	ch      chan job
	workers int

	// 已删除短链墓碑:屏蔽队列中残余的 job 与短暂窗口内在途请求的 SADD
	tombMu        sync.RWMutex
	tombstones    map[uint]time.Time
	hasTombstones atomic.Bool
	tombstoneTTL  time.Duration

	// 读写锁屏障:worker 写 Redis 持 RLock(并发零竞争),DiscardLink 持 Lock 等待在途写入结束再删 Redis key
	trackMu sync.RWMutex

	stopCh   chan struct{}
	workerWG sync.WaitGroup
	once     sync.Once
	stopOnce sync.Once

	dropped atomic.Int64
	tracked atomic.Int64
}

// job 一条待写入的 UV 记录
type job struct {
	linkID uint
	ip     string
}

const (
	defaultQueueSize    = 20000
	defaultWorkers      = 8
	defaultTombstoneTTL = 2 * time.Minute
)

func New(db *gorm.DB, rdb *redis.Client) *Tracker {
	return &Tracker{
		db:           db,
		rdb:          rdb,
		ch:           make(chan job, defaultQueueSize),
		workers:      defaultWorkers,
		tombstones:   make(map[uint]time.Time),
		tombstoneTTL: defaultTombstoneTTL,
		stopCh:       make(chan struct{}),
	}
}

// TrackAsync 非阻塞地记录一次访问(热路径调用)。
//
// 只做一次 channel send(纳秒级),队列满了直接丢弃并计数 —— UV 是统计数据,
// 宁可丢一点也不能阻塞跳转。相比改造前「每次点击 go func(){...}」:
//   - 不再有无上限的 goroutine 增长
//   - 并发打 Redis 的连接数被 worker 数量钳住
func (t *Tracker) TrackAsync(linkID uint, ip string) {
	if t.rdb == nil || linkID == 0 || ip == "" || t.isDiscarded(linkID) {
		return
	}
	select {
	case t.ch <- job{linkID: linkID, ip: ip}:
	default:
		t.dropped.Add(1)
	}
}

// DiscardLink 标记短链已删除:屏蔽队列残余及短暂窗口内在途请求的 UV 写入,
// 等待在途 worker 完成当前 Redis 操作后,清理 Redis 中该短链所有 uv:{linkID}:* 键。
func (t *Tracker) DiscardLink(ctx context.Context, linkID uint) {
	if linkID == 0 {
		return
	}
	ttl := t.tombstoneTTL
	if ttl <= 0 {
		ttl = defaultTombstoneTTL
	}
	now := time.Now()
	t.tombMu.Lock()
	if t.tombstones == nil {
		t.tombstones = make(map[uint]time.Time)
	}
	t.sweepTombstonesLocked(now)
	t.tombstones[linkID] = now.Add(ttl)
	t.hasTombstones.Store(true)
	t.tombMu.Unlock()

	// 屏障:等待正在执行 SADD 的 worker 退出临界区,避免删完 key 又被旧写入重建
	t.trackMu.Lock()
	t.trackMu.Unlock()

	t.deleteRedisKeys(ctx, linkID)
}

// FlushLink 清理某在用短链在 Redis 中的 UV 集合(uv:{linkID}:*),但不标记墓碑,
// 清理完成后新访客会继续正常累计独立访客。供「单短链数据清理」使用。
func (t *Tracker) FlushLink(ctx context.Context, linkID uint) {
	if linkID == 0 {
		return
	}
	t.trackMu.Lock()
	t.trackMu.Unlock()
	t.deleteRedisKeys(ctx, linkID)
}

func (t *Tracker) deleteRedisKeys(ctx context.Context, linkID uint) {
	if t.rdb == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	delCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	pattern := fmt.Sprintf("uv:%d:*", linkID)
	var cursor uint64
	for {
		keys, next, err := t.rdb.Scan(delCtx, cursor, pattern, 500).Result()
		if err != nil {
			log.Printf("[uvtracker] delete scan link=%d failed: %v", linkID, err)
			return
		}
		if len(keys) > 0 {
			if err := t.rdb.Del(delCtx, keys...).Err(); err != nil {
				log.Printf("[uvtracker] delete keys link=%d failed: %v", linkID, err)
			}
		}
		if next == 0 {
			return
		}
		cursor = next
	}
}

func (t *Tracker) isDiscarded(linkID uint) bool {
	if linkID == 0 || !t.hasTombstones.Load() {
		return false
	}
	t.tombMu.RLock()
	exp, ok := t.tombstones[linkID]
	t.tombMu.RUnlock()
	if !ok {
		return false
	}
	return time.Now().Before(exp)
}

func (t *Tracker) sweepTombstonesLocked(now time.Time) {
	for id, exp := range t.tombstones {
		if !now.Before(exp) {
			delete(t.tombstones, id)
		}
	}
	if len(t.tombstones) == 0 {
		t.hasTombstones.Store(false)
	}
}

// QueueStats 返回 (已写入, 已丢弃, 当前队列长度),供监控用
func (t *Tracker) QueueStats() (tracked, dropped int64, queueLen int) {
	return t.tracked.Load(), t.dropped.Load(), len(t.ch)
}

func (t *Tracker) runWorker() {
	defer t.workerWG.Done()
	for {
		select {
		case <-t.stopCh:
			// 退出前尽量把队列里剩的写完,避免停机丢数
			for {
				select {
				case j := <-t.ch:
					t.trackOne(j)
				default:
					return
				}
			}
		case j := <-t.ch:
			t.trackOne(j)
		}
	}
}

func (t *Tracker) trackOne(j job) {
	t.trackMu.RLock()
	defer t.trackMu.RUnlock()
	if t.isDiscarded(j.linkID) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	t.Track(ctx, j.linkID, j.ip)
	t.tracked.Add(1)
}

func dayKey(linkID uint, t time.Time) string {
	return fmt.Sprintf("uv:%d:%s", linkID, t.UTC().Format("20060102"))
}

// Track 记录一次访问,返回 isNew=true 表示这是该 IP 今天对该链接的首次访问
//
// 用 SADD 的返回值(0=已存在 / 1=新增)判定。无 Redis 时简化为 true。
func (t *Tracker) Track(ctx context.Context, linkID uint, ip string) bool {
	if linkID == 0 || ip == "" || t.isDiscarded(linkID) {
		return false
	}
	if t.rdb == nil {
		return true
	}
	key := dayKey(linkID, time.Now())
	pipe := t.rdb.TxPipeline()
	add := pipe.SAdd(ctx, key, ip)
	pipe.Expire(ctx, key, 25*time.Hour) // 比 24h 多 1h,避免边界
	if _, err := pipe.Exec(ctx); err != nil {
		log.Printf("[uvtracker] track err=%v", err)
		return false
	}
	return add.Val() > 0
}

// === 后台日终聚合 ===

// Start 启动写入 worker 池 + 日终聚合 goroutine(每天 00:30 把昨日 cardinality 累加到 Link)
func (t *Tracker) Start() {
	if t.rdb == nil {
		return
	}
	t.once.Do(func() {
		for i := 0; i < t.workers; i++ {
			t.workerWG.Add(1)
			go t.runWorker()
		}
		go t.aggregateLoop()
		log.Printf("[uvtracker] started: workers=%d queue=%d", t.workers, cap(t.ch))
	})
}

// Stop 停掉 worker 并把队列残余写完
func (t *Tracker) Stop() {
	t.stopOnce.Do(func() {
		close(t.stopCh)
		t.workerWG.Wait()
		tracked, dropped, _ := t.QueueStats()
		log.Printf("[uvtracker] stopped: tracked=%d dropped=%d", tracked, dropped)
	})
}

func (t *Tracker) aggregateLoop() {
	for {
		// 等到下一个 00:30
		now := time.Now().UTC()
		next := time.Date(now.Year(), now.Month(), now.Day(), 0, 30, 0, 0, time.UTC).Add(24 * time.Hour)
		dur := time.Until(next)
		select {
		case <-t.stopCh:
			return
		case <-time.After(dur):
			t.aggregateYesterday()
		}
	}
}

func (t *Tracker) aggregateYesterday() {
	yesterday := time.Now().UTC().Add(-24 * time.Hour)
	pattern := fmt.Sprintf("uv:*:%s", yesterday.Format("20060102"))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	// 用 SCAN 而非 KEYS,避免阻塞 Redis
	iter := t.rdb.Scan(ctx, 0, pattern, 100).Iterator()
	count := 0
	for iter.Next(ctx) {
		key := iter.Val()
		// 提取 link_id
		var linkID uint
		_, err := fmt.Sscanf(key, "uv:%d:", &linkID)
		if err != nil || linkID == 0 {
			continue
		}
		if t.isDiscarded(linkID) {
			t.rdb.Del(ctx, key)
			continue
		}
		card, err := t.rdb.SCard(ctx, key).Result()
		if err != nil || card == 0 {
			continue
		}
		// 累加到 Link.unique_visitors
		t.db.Model(&model.Link{}).Where("id = ?", linkID).
			UpdateColumn("unique_visitors", gorm.Expr("unique_visitors + ?", card))
		// 删掉昨日 set 释放内存
		t.rdb.Del(ctx, key)
		count++
	}
	if count > 0 {
		log.Printf("[uvtracker] aggregated %d link UVs from yesterday", count)
	}
}

// === 包级单例 ===

var (
	defaultInstance *Tracker
	defaultMu       sync.RWMutex
)

func SetDefault(t *Tracker) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultInstance = t
}

func Default() *Tracker {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultInstance
}
