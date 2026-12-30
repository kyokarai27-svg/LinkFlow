package blocklist

import (
	"context"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/deltacounter"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// Service 黑名单门禁服务
//
// 设计原则:
//   - Check 是同步纳秒级:内存索引 map + CIDR 切片
//   - Observe 是异步 fire-and-forget:不阻塞 redirect
//   - Reload 在 admin add/remove 后被调用,重建内存索引
//   - 启动时定时任务清理过期条目并 reload
type Service struct {
	db  *gorm.DB
	rdb *redis.Client

	matcher  *matcher
	detector *detector

	// hitCounter 把 ip_blocklist.hit_count 的累加合并到后台批量回写。
	// 被拦截的请求往往是攻击流量,原来每次命中都 go 一个 goroutine 打同一行
	// UPDATE,行锁排队能让单条 UPDATE 涨到几百毫秒 —— 黑名单反而成了放大器。
	hitCounter *deltacounter.Counter

	// obsCh detector 事件的有界队列。原来每次跳转都 spawn 一个 goroutine 跑
	// runDetectors,QPS 一万就是一万个 goroutine;现在固定 worker 消费,满了丢弃。
	obsCh      chan Observation
	obsWorkers int
	obsDropped atomic.Int64

	mu  sync.RWMutex
	cfg Config

	// banMu 串行化 autoBan 的 check-then-create,防止并发插出重复封禁记录
	banMu sync.Mutex

	stopCh   chan struct{}
	workerWG sync.WaitGroup
	once     sync.Once
	stopOnce sync.Once
}

const (
	obsQueueSize   = 20000
	obsWorkerCount = 4
)

func New(db *gorm.DB, rdb *redis.Client) *Service {
	return &Service{
		db:         db,
		rdb:        rdb,
		matcher:    newMatcher(),
		detector:   newDetector(rdb),
		cfg:        DefaultConfig(),
		hitCounter: deltacounter.NewWithTouch(db, "ip_blocklist", "hit_count", "last_hit_at", 5*time.Second),
		obsCh:      make(chan Observation, obsQueueSize),
		obsWorkers: obsWorkerCount,
		stopCh:     make(chan struct{}),
	}
}

// === 配置管理 ===

func (s *Service) GetConfig() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

func (s *Service) SetConfig(cfg Config) {
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
}

// === 索引重载 ===

// Reload 从 DB 拉取所有未过期条目,重建内存索引
func (s *Service) Reload() error {
	now := time.Now()
	var entries []model.IpBlocklist
	err := s.db.Where("expires_at IS NULL OR expires_at > ?", now).
		Find(&entries).Error
	if err != nil {
		return err
	}
	s.matcher.Replace(entries)
	be, ae, bc, ac := s.matcher.Stats()
	log.Printf("[blocklist] reloaded: blockExact=%d allowExact=%d blockCIDR=%d allowCIDR=%d", be, ae, bc, ac)
	return nil
}

// === 同步检查(redirect 路径调用)===

// Check 检查 IP 是否在黑名单(白名单优先)
//
// 返回:
//   - Blocked=false, Entry=nil:未命中,放行
//   - Blocked=false, Entry≠nil:白名单命中,放行
//   - Blocked=true,  Entry≠nil:黑名单命中,拦截
func (s *Service) Check(ip string) CheckResult {
	if !s.cfg.Enabled {
		return CheckResult{}
	}
	return s.matcher.Check(ip)
}

// RecordHit 增加某条目的 hit_count(命中后调用)
//
// 纯内存 atomic 累加,由 deltacounter 每 5 秒合并成一条 UPDATE 回写。
// 改造前是每次命中 spawn 一个 goroutine 直接 UPDATE 同一行:被扫描/刷量时
// 成千上万个 goroutine 抢同一把行锁,实测单条 UPDATE 会飙到 270ms+。
func (s *Service) RecordHit(entryID uint) {
	if entryID == 0 {
		return
	}
	s.hitCounter.Incr(entryID)
}

// === 异步观察(detector 入口)===

// Observe 把一次请求事件喂给检测器,不阻塞 redirect
func (s *Service) Observe(obs Observation) {
	if !s.cfg.Enabled {
		return
	}
	if obs.IP == "" {
		return
	}
	// 非阻塞入队;队列满了直接丢弃(检测器是尽力而为的风控,不能拖慢跳转)
	select {
	case s.obsCh <- obs:
	default:
		s.obsDropped.Add(1)
	}
}

// obsWorker 消费 detector 事件队列
func (s *Service) obsWorker() {
	defer s.workerWG.Done()
	run := func(obs Observation) {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[blocklist] Observe panic: %v", r)
			}
		}()
		s.runDetectors(obs)
	}
	for {
		select {
		case <-s.stopCh:
			// 退出前把队列里剩的尽量跑完
			for {
				select {
				case obs := <-s.obsCh:
					run(obs)
				default:
					return
				}
			}
		case obs := <-s.obsCh:
			run(obs)
		}
	}
}

// ObserveStats 返回被丢弃的 detector 事件数与当前队列长度(监控用)
func (s *Service) ObserveStats() (dropped int64, queueLen int) {
	return s.obsDropped.Load(), len(s.obsCh)
}

func (s *Service) runDetectors(obs Observation) {
	cfg := s.GetConfig()
	det := cfg.Detectors
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// 1. rate_limit:60 秒内总请求数
	if det.RateLimit.Enabled && det.RateLimit.Threshold > 0 {
		count := s.detector.Incr(ctx, keyRateLimit(obs.IP), det.RateLimit.WindowSeconds)
		if count >= int64(det.RateLimit.Threshold) {
			s.autoBan(obs.IP, model.BlockReasonRateLimit, det.RateLimit.BanSeconds, "detector:rate_limit")
		}
	}

	// 2. scanner:60 秒内访问的不同短码数(只在短码存在时才算合法访问;404 走 spam_404)
	if det.Scanner.Enabled && det.Scanner.Threshold > 0 && obs.LinkFound && obs.ShortCode != "" {
		uniq := s.detector.AddUnique(ctx, keyScanner(obs.IP), obs.ShortCode, det.Scanner.WindowSeconds)
		if uniq >= int64(det.Scanner.Threshold) {
			s.autoBan(obs.IP, model.BlockReasonScanner, det.Scanner.BanSeconds, "detector:scanner")
		}
	}

	// 3. spam_404:累计请求不存在的短码数(window=0 表示永久累计)
	if det.Spam404.Enabled && det.Spam404.Threshold > 0 && !obs.LinkFound {
		count := s.detector.Incr(ctx, keySpam404(obs.IP), det.Spam404.WindowSeconds)
		if count >= int64(det.Spam404.Threshold) {
			s.autoBan(obs.IP, model.BlockReason404Spam, det.Spam404.BanSeconds, "detector:404_spam")
		}
	}

	// 4. cloak_abuse:14 天滚动窗口内 cloak 命中次数
	if det.CloakAbuse.Enabled && det.CloakAbuse.Threshold > 0 && obs.CloakHit {
		count := s.detector.Incr(ctx, keyCloakAbuse(obs.IP), det.CloakAbuse.WindowSeconds)
		if count >= int64(det.CloakAbuse.Threshold) {
			s.autoBan(obs.IP, model.BlockReasonCloakAbuse, det.CloakAbuse.BanSeconds, "detector:cloak_abuse")
		}
	}
}

// autoBan 由 detector 触发的自动加黑
// 已存在同 IP 同 reason 的活跃条目时不重复创建,只刷新 expires_at
//
// banMu 串行化整段 check-then-create:表上没有 (ip, reason) 唯一索引,
// 多个 detector 并发触发同一个 IP 时会全部落进 ErrRecordNotFound 分支,
// 给同一 IP 插出多条重复封禁记录(实测一次压测就插了 4 条)。
// autoBan 只在真正触发封禁时才走到,频率极低,加锁成本可以忽略。
func (s *Service) autoBan(ip, reason string, banSeconds int, source string) {
	s.banMu.Lock()
	defer s.banMu.Unlock()

	now := time.Now()
	var expiresAt *time.Time
	if banSeconds > 0 {
		t := now.Add(time.Duration(banSeconds) * time.Second)
		expiresAt = &t
	}

	// upsert
	var existing model.IpBlocklist
	err := s.db.Where("ip = ? AND reason = ?", ip, reason).First(&existing).Error
	if err == gorm.ErrRecordNotFound {
		entry := model.IpBlocklist{
			IP:        ip,
			IsCIDR:    strings.Contains(ip, "/"),
			Reason:    reason,
			Source:    source,
			ExpiresAt: expiresAt,
			CreatedBy: "system",
		}
		if err := s.db.Create(&entry).Error; err != nil {
			log.Printf("[blocklist] 自动封禁写入失败 ip=%s reason=%s: %v", ip, reason, err)
			return
		}
		log.Printf("[blocklist] auto-ban ip=%s reason=%s expires=%v", ip, reason, expiresAt)
		if err := s.Reload(); err != nil {
			log.Printf("[blocklist] 自动封禁后重载索引失败 ip=%s: %v", ip, err)
		}
		return
	}
	if err != nil {
		return
	}
	// 已存在:刷新过期时间(取更晚的)
	if expiresAt == nil {
		if err := s.db.Model(&existing).Updates(map[string]interface{}{
			"expires_at": nil,
			"hit_count":  gorm.Expr("hit_count + 1"),
		}).Error; err != nil {
			log.Printf("[blocklist] 刷新永久封禁失败 ip=%s reason=%s: %v", ip, reason, err)
		}
	} else if existing.ExpiresAt == nil || expiresAt.After(*existing.ExpiresAt) {
		if err := s.db.Model(&existing).Updates(map[string]interface{}{
			"expires_at": expiresAt,
			"hit_count":  gorm.Expr("hit_count + 1"),
		}).Error; err != nil {
			log.Printf("[blocklist] 延长封禁到期时间失败 ip=%s reason=%s: %v", ip, reason, err)
		}
	}
	if err := s.Reload(); err != nil {
		log.Printf("[blocklist] 刷新封禁后重载索引失败 ip=%s: %v", ip, err)
	}
}

// === 后台任务 ===

// Start 启动后台:detector worker 池 + hit_count 合并回写 + 每 5 分钟清理过期条目
func (s *Service) Start() {
	s.once.Do(func() {
		_ = s.Reload()
		s.hitCounter.Start()
		for i := 0; i < s.obsWorkers; i++ {
			s.workerWG.Add(1)
			go s.obsWorker()
		}
		go s.sweepLoop()
		log.Printf("[blocklist] service started: detector workers=%d queue=%d", s.obsWorkers, cap(s.obsCh))
	})
}

// Stop 停掉 worker、排空 detector 队列并把 hit_count 残余落库
func (s *Service) Stop() {
	s.stopOnce.Do(func() {
		close(s.stopCh)
		s.workerWG.Wait()
		s.hitCounter.Stop()
		if dropped, _ := s.ObserveStats(); dropped > 0 {
			log.Printf("[blocklist] stopped: dropped %d detector events", dropped)
		}
	})
}

func (s *Service) sweepLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			s.sweep()
		}
	}
}

func (s *Service) sweep() {
	now := time.Now()
	res := s.db.Where("expires_at IS NOT NULL AND expires_at <= ?", now).
		Delete(&model.IpBlocklist{})
	if res.RowsAffected > 0 {
		log.Printf("[blocklist] sweeped %d expired entries", res.RowsAffected)
	}
	_ = s.Reload()
}

// === 包级单例 ===

var (
	defaultInstance *Service
	defaultMu       sync.RWMutex
)

func SetDefault(s *Service) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultInstance = s
}

func Default() *Service {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultInstance
}
