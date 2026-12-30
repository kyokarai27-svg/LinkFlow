package clickbuffer

import (
	"log"
	"sync"
	"sync/atomic"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/geoip"

	"gorm.io/gorm"
)

// Buffer 异步批量写 click_logs
//
// 设计:
//   - Push 是非阻塞的 channel send;channel 满了就丢弃(写日志 + 计数)
//   - Worker 每 1 秒 OR 攒够 batchSize 触发,一次 INSERT VALUES (...) 多行
//   - 进程退出时 Flush() 把残余数据落库
//
// 单条 click_log 写入路径耗时 ~微秒级(channel push),不阻塞 redirect。
const defaultTombstoneTTL = 2 * time.Minute

type Buffer struct {
	db        *gorm.DB
	ch        chan model.ClickLog
	batchSize int
	flushIntv time.Duration

	// 可选测试钩子:为空时走 b.db.CreateInBatches
	writeBatch func(batch []model.ClickLog) error

	// 已删除短链墓碑:屏蔽缓冲区内及短暂窗口内在途请求的残余写入,
	// 防止 DELETE click_logs 提交后被异步 flush 重新写回孤儿日志。
	tombMu        sync.RWMutex
	tombstones    map[uint]time.Time
	hasTombstones atomic.Bool
	tombstoneTTL  time.Duration

	// 批量清理日志时的全局时间截断水位(UnixNano):<= 该时间的缓冲日志直接丢弃,
	// 防止执行「清理网站日志」后 1 秒内的异步 flush 又把旧日志写回库中。
	dropBefore atomic.Int64

	// 单短链清理时的时间截断水位(linkID -> UnixNano):只丢弃该短链 <= 水位的缓冲日志,
	// 不影响该短链在清理之后的新点击,也不影响其他短链。
	linkDropBefore    map[uint]int64
	hasLinkDropBefore atomic.Bool

	// 串行化单次 flush(过滤+落库)与 DiscardLink/DiscardBefore 屏障,闭合反向竞态
	flushMu sync.Mutex

	stopCh chan struct{}
	wg     sync.WaitGroup
	once   sync.Once

	// 监控指标
	dropped atomic.Int64
	written atomic.Int64
}

type Options struct {
	Capacity      int           // channel 缓冲容量
	BatchSize     int           // 单次 bulk insert 最多多少条
	FlushInterval time.Duration // 定时器间隔
}

func New(db *gorm.DB, opts Options) *Buffer {
	if opts.Capacity <= 0 {
		opts.Capacity = 50000
	}
	if opts.BatchSize <= 0 {
		opts.BatchSize = 500
	}
	if opts.FlushInterval <= 0 {
		opts.FlushInterval = 1 * time.Second
	}
	return &Buffer{
		db:             db,
		ch:             make(chan model.ClickLog, opts.Capacity),
		batchSize:      opts.BatchSize,
		flushIntv:      opts.FlushInterval,
		tombstones:     make(map[uint]time.Time),
		linkDropBefore: make(map[uint]int64),
		tombstoneTTL:   defaultTombstoneTTL,
		stopCh:         make(chan struct{}),
	}
}

// SanitizeClickLog 规整并按列宽安全截断 ClickLog 字符串字段,防止单个超长字段(如含组织名的 ASN)
// 触发 MySQL Error 1406 拖垮整批 bulk INSERT。
func SanitizeClickLog(e *model.ClickLog) {
	if e == nil {
		return
	}
	e.ShortCode = geoip.TruncateRunes(e.ShortCode, 20)
	e.IP = geoip.TruncateRunes(e.IP, 45)
	e.Country = geoip.TruncateRunes(e.Country, 50)
	e.Region = geoip.TruncateRunes(e.Region, 80)
	e.City = geoip.TruncateRunes(e.City, 80)
	e.ISP = geoip.TruncateRunes(e.ISP, 160)
	e.ASN = geoip.NormalizeASN(e.ASN)
	e.IPType = geoip.TruncateRunes(e.IPType, 20)
	e.Device = geoip.TruncateRunes(e.Device, 20)
	e.DeviceBrand = geoip.TruncateRunes(e.DeviceBrand, 60)
	e.DeviceModel = geoip.TruncateRunes(e.DeviceModel, 160)
	e.Browser = geoip.TruncateRunes(e.Browser, 50)
	e.OS = geoip.TruncateRunes(e.OS, 50)
	e.OSVersion = geoip.TruncateRunes(e.OSVersion, 30)
	e.Referrer = geoip.TruncateRunes(e.Referrer, 2048)
	e.ReferrerType = geoip.TruncateRunes(e.ReferrerType, 20)
	e.ClickID = geoip.TruncateRunes(e.ClickID, 64)
	e.UserAgent = geoip.TruncateRunes(e.UserAgent, 500)
	e.AcceptLanguage = geoip.TruncateRunes(e.AcceptLanguage, 120)
}

// Push 非阻塞入队;满了直接丢弃并增加 dropped 计数
// redirect 路径直接调用,~纳秒级
func (b *Buffer) Push(entry model.ClickLog) {
	if b.isDiscarded(entry.LinkID) {
		return
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = time.Now()
	}
	if cutoff := b.dropBefore.Load(); cutoff > 0 && entry.CreatedAt.UnixNano() <= cutoff {
		return
	}
	if b.isDroppedByLinkCutoff(entry.LinkID, entry.CreatedAt) {
		return
	}
	SanitizeClickLog(&entry)
	select {
	case b.ch <- entry:
	default:
		b.dropped.Add(1)
	}
}

// DiscardLinkBefore 丢弃指定短链创建时间早于等于 cutoff 的缓冲日志,并等待正在执行的 flush 结束。
// 供「单短链按时间范围清理」调用:不会屏蔽该短链在 cutoff 之后的新点击。
func (b *Buffer) DiscardLinkBefore(linkID uint, cutoff time.Time) {
	if linkID == 0 || cutoff.IsZero() {
		return
	}
	ns := cutoff.UnixNano()
	b.tombMu.Lock()
	if b.linkDropBefore == nil {
		b.linkDropBefore = make(map[uint]int64)
	}
	if old := b.linkDropBefore[linkID]; ns > old {
		b.linkDropBefore[linkID] = ns
	}
	b.hasLinkDropBefore.Store(true)
	b.tombMu.Unlock()

	b.flushMu.Lock()
	b.flushMu.Unlock()
}

func (b *Buffer) isDroppedByLinkCutoff(linkID uint, createdAt time.Time) bool {
	if linkID == 0 || createdAt.IsZero() || !b.hasLinkDropBefore.Load() {
		return false
	}
	b.tombMu.RLock()
	cutoff, ok := b.linkDropBefore[linkID]
	b.tombMu.RUnlock()
	return ok && createdAt.UnixNano() <= cutoff
}

// DiscardBefore 丢弃创建时间早于等于 cutoff 的缓冲日志,并等待正在执行的 flush 落库结束。
// 供「清理网站日志」在 DELETE click_logs 之前调用,防止异步 flush 把刚清理的日志重新写回。
func (b *Buffer) DiscardBefore(cutoff time.Time) {
	if cutoff.IsZero() {
		return
	}
	ns := cutoff.UnixNano()
	for {
		old := b.dropBefore.Load()
		if ns <= old {
			break
		}
		if b.dropBefore.CompareAndSwap(old, ns) {
			break
		}
	}
	b.flushMu.Lock()
	b.flushMu.Unlock()
}

// DiscardLink 标记短链已删除:屏蔽缓冲区内及短暂窗口内在途请求的残余点击日志,
// 并等待正在执行中的一次 flush 落库结束,以便调用方随后补扫 DB、彻底闭合反向竞态。
func (b *Buffer) DiscardLink(linkID uint) {
	if linkID == 0 {
		return
	}
	ttl := b.tombstoneTTL
	if ttl <= 0 {
		ttl = defaultTombstoneTTL
	}
	now := time.Now()
	b.tombMu.Lock()
	if b.tombstones == nil {
		b.tombstones = make(map[uint]time.Time)
	}
	b.sweepTombstonesLocked(now)
	b.tombstones[linkID] = now.Add(ttl)
	b.hasTombstones.Store(true)
	b.tombMu.Unlock()

	// 屏障:若 worker 正持有 flushMu 写库,等到该批次落库结束再返回
	b.flushMu.Lock()
	b.flushMu.Unlock()
}

func (b *Buffer) isDiscarded(linkID uint) bool {
	if linkID == 0 || !b.hasTombstones.Load() {
		return false
	}
	b.tombMu.RLock()
	exp, ok := b.tombstones[linkID]
	b.tombMu.RUnlock()
	if !ok {
		return false
	}
	return time.Now().Before(exp)
}

func (b *Buffer) sweepTombstonesLocked(now time.Time) {
	for id, exp := range b.tombstones {
		if !now.Before(exp) {
			delete(b.tombstones, id)
		}
	}
	if len(b.tombstones) == 0 {
		b.hasTombstones.Store(false)
	}
}

func (b *Buffer) filterPending(pending []model.ClickLog) []model.ClickLog {
	cutoff := b.dropBefore.Load()
	hasTombs := b.hasTombstones.Load()
	hasLinkCutoffs := b.hasLinkDropBefore.Load()
	if !hasTombs && !hasLinkCutoffs && cutoff == 0 {
		return pending
	}

	var now time.Time
	locked := false
	if hasTombs || hasLinkCutoffs {
		now = time.Now()
		b.tombMu.Lock()
		locked = true
		if hasTombs {
			b.sweepTombstonesLocked(now)
			hasTombs = len(b.tombstones) > 0
		}
		hasLinkCutoffs = len(b.linkDropBefore) > 0
		if !hasTombs && !hasLinkCutoffs {
			b.tombMu.Unlock()
			locked = false
		}
	}
	if !hasTombs && !hasLinkCutoffs && cutoff == 0 {
		return pending
	}

	out := pending[:0]
	for _, item := range pending {
		if cutoff > 0 && !item.CreatedAt.IsZero() && item.CreatedAt.UnixNano() <= cutoff {
			continue
		}
		if hasLinkCutoffs && !item.CreatedAt.IsZero() {
			if linkCut, ok := b.linkDropBefore[item.LinkID]; ok && item.CreatedAt.UnixNano() <= linkCut {
				continue
			}
		}
		if hasTombs {
			if exp, ok := b.tombstones[item.LinkID]; ok && now.Before(exp) {
				continue
			}
		}
		out = append(out, item)
	}
	if locked {
		b.tombMu.Unlock()
	}
	return out
}

// Stats 返回累计统计(用于监控/告警)
func (b *Buffer) Stats() (written, dropped int64, queueLen int) {
	return b.written.Load(), b.dropped.Load(), len(b.ch)
}

// Start 启动后台 worker
func (b *Buffer) Start() {
	b.once.Do(func() {
		b.wg.Add(1)
		go b.workerLoop()
		log.Printf("[clickbuffer] started: cap=%d batch=%d flush=%v",
			cap(b.ch), b.batchSize, b.flushIntv)
	})
}

// Stop 停止 worker 并等待残余数据落库
// 容器停机时调用,确保不丢数据
func (b *Buffer) Stop() {
	close(b.stopCh)
	b.wg.Wait()
	log.Printf("[clickbuffer] stopped: written=%d dropped=%d",
		b.written.Load(), b.dropped.Load())
}

func (b *Buffer) workerLoop() {
	defer b.wg.Done()
	ticker := time.NewTicker(b.flushIntv)
	defer ticker.Stop()

	pending := make([]model.ClickLog, 0, b.batchSize)

	flush := func() {
		if len(pending) == 0 {
			return
		}
		b.flushMu.Lock()
		filtered := b.filterPending(pending)
		if len(filtered) > 0 {
			var err error
			if b.writeBatch != nil {
				err = b.writeBatch(filtered)
			} else {
				// 一次 SQL: INSERT INTO click_logs (...) VALUES (...), (...), ...
				err = b.db.CreateInBatches(&filtered, b.batchSize).Error
			}
			if err != nil {
				log.Printf("[clickbuffer] bulk insert failed: %v", err)
			} else {
				b.written.Add(int64(len(filtered)))
			}
		}
		b.flushMu.Unlock()
		pending = pending[:0]
	}

	for {
		select {
		case <-b.stopCh:
			// 优雅停机:把 channel 里所有剩余项目都拉出来 flush
			for {
				select {
				case item := <-b.ch:
					pending = append(pending, item)
					if len(pending) >= b.batchSize {
						flush()
					}
				default:
					flush()
					return
				}
			}

		case <-ticker.C:
			flush()

		case item := <-b.ch:
			pending = append(pending, item)
			if len(pending) >= b.batchSize {
				flush()
			}
		}
	}
}

// === 包级单例 ===

var (
	defaultInstance *Buffer
	defaultMu       sync.RWMutex
)

func SetDefault(b *Buffer) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultInstance = b
}

func Default() *Buffer {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultInstance
}
