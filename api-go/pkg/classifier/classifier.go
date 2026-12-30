package classifier

import (
	"context"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/aiclient"

	"gorm.io/gorm"
)

// Classifier 运营商分类服务
//
// 设计:
//   - Lookup 是同步的快路径(L1 cache → DB),命中即返回,几十微秒
//   - 未命中走 RecordHit 异步分支:fire-and-forget goroutine 写库,绝不阻塞 redirect
//   - Worker 在后台定时拉 unknown 记录,批量送给 AI,回写分类结果
type Classifier struct {
	db    *gorm.DB
	cache *lookupCache

	// 运行控制
	stopCh chan struct{}
	once   sync.Once

	// 触发条件
	hitThreshold     int64         // 累计 hit 多少次才送 AI(过滤偶发流量)
	batchSize        int           // 每批最多多少条
	workerInterval   time.Duration // 定时检查间隔
	pendingThreshold int64         // 待分类数达到这个值立即触发(无视定时器)

	// 内部计数器,用于触发 worker
	pendingCounter atomic.Int64
	triggerCh      chan struct{}
}

// Options 初始化参数
type Options struct {
	HitThreshold     int64
	BatchSize        int
	WorkerInterval   time.Duration
	PendingThreshold int64
	CacheTTL         time.Duration
	CacheSize        int
}

func New(db *gorm.DB, opts Options) *Classifier {
	if opts.HitThreshold <= 0 {
		opts.HitThreshold = 5
	}
	if opts.BatchSize <= 0 {
		opts.BatchSize = 30
	}
	if opts.WorkerInterval <= 0 {
		opts.WorkerInterval = 5 * time.Minute
	}
	if opts.PendingThreshold <= 0 {
		opts.PendingThreshold = 50
	}
	return &Classifier{
		db:               db,
		cache:            newCache(opts.CacheTTL, opts.CacheSize),
		stopCh:           make(chan struct{}),
		hitThreshold:     opts.HitThreshold,
		batchSize:        opts.BatchSize,
		workerInterval:   opts.WorkerInterval,
		pendingThreshold: opts.PendingThreshold,
		triggerCh:        make(chan struct{}, 1),
	}
}

// === 同步快路径 ===

// Lookup 同步查询(redirect 路径调用)
//
//	命中已分类:返回 category 和 confidence
//	未命中或仍是 unknown:返回 Found=false,调用方应继续走默认流程
func (c *Classifier) Lookup(asn string) LookupResult {
	key := normalizeASN(asn)
	if key == "" {
		return LookupResult{}
	}
	// L1 cache
	if r, ok := c.cache.Get(key); ok {
		return r
	}
	// L2 DB
	var rec model.IspClassification
	if err := c.db.Where("asn = ?", key).First(&rec).Error; err != nil {
		// 查不到时先试内置精确 ASN 词典(0ms),再缓存结果
		if off := ResolveOffline(key, "", ""); off.Found {
			c.cache.Set(key, off)
			return off
		}
		empty := LookupResult{}
		c.cache.Set(key, empty)
		return empty
	}
	result := LookupResult{
		Found:       rec.Category != "" && rec.Category != model.IspCategoryUnknown,
		Category:    rec.Category,
		Confidence:  rec.Confidence,
		AIReasoning: rec.AIReasoning,
	}
	if !result.Found {
		if off := ResolveOffline(rec.ASN, rec.ISP, rec.Org); off.Found {
			c.cache.Set(key, off)
			return off
		}
	}
	c.cache.Set(key, result)
	return result
}

// InvalidateCache 清除单个 ASN 的 L1 缓存
func (c *Classifier) InvalidateCache(asn string) {
	if c == nil || c.cache == nil {
		return
	}
	if k := normalizeASN(asn); k != "" {
		c.cache.Invalidate(k)
	}
}

// BackfillCatalog 扫描数据库中未分类的存量 ASN 并使用内置运营商规则离线补全
func (c *Classifier) BackfillCatalog() (int, int, error) {
	if c == nil || c.db == nil {
		return 0, 0, nil
	}
	return BackfillCatalogDB(c.db, c.cache)
}

// === 异步慢路径 ===

// RecordHit 写一次命中(异步,绝不阻塞)
// 调用后立即返回;真正的 DB 写入和 AI 入队都在 goroutine 里
func (c *Classifier) RecordHit(in LookupInput) {
	if normalizeASN(in.ASN) == "" {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[classifier] RecordHit panic: %v", r)
			}
		}()
		rec, err := upsertHit(c.db, in)
		if err != nil || rec == nil {
			return
		}
		// 尚未人工锁定且仍未分类时，优先用内置 ASN/运营商规则 0ms 落库，无需等待外部 AI
		if !rec.ManualOverride && rec.Category == model.IspCategoryUnknown {
			if off := ResolveOffline(rec.ASN, rec.ISP, rec.Org); off.Found {
				now := time.Now()
				if uErr := c.db.Model(&model.IspClassification{}).
					Where("id = ? AND manual_override = ?", rec.ID, false).
					Updates(map[string]interface{}{
						"category":      off.Category,
						"confidence":    off.Confidence,
						"ai_reasoning":  off.AIReasoning,
						"ai_model":      "builtin-rules",
						"classified_at": now,
					}).Error; uErr == nil {
					rec.Category = off.Category
				}
			}
		}
		// 数据已变,失效缓存
		c.cache.Invalidate(rec.ASN)

		// 还是 unknown 且达到阈值 → 触发 worker
		if rec.Category == model.IspCategoryUnknown && rec.HitCount >= c.hitThreshold {
			c.pendingCounter.Add(1)
			if c.pendingCounter.Load() >= c.pendingThreshold {
				c.tryTrigger()
			}
		}
	}()
}

func (c *Classifier) tryTrigger() {
	select {
	case c.triggerCh <- struct{}{}:
	default:
		// 已经有信号在排队,不重复发
	}
}

// === Worker ===

// Start 启动后台 worker
func (c *Classifier) Start() {
	c.once.Do(func() {
		go c.workerLoop()
		log.Printf("[classifier] worker started: hitThreshold=%d batchSize=%d interval=%v",
			c.hitThreshold, c.batchSize, c.workerInterval)
	})
}

// Stop 停止 worker
func (c *Classifier) Stop() {
	close(c.stopCh)
}

func (c *Classifier) workerLoop() {
	ticker := time.NewTicker(c.workerInterval)
	defer ticker.Stop()

	for {
		select {
		case <-c.stopCh:
			return
		case <-ticker.C:
			c.runOnce("interval")
		case <-c.triggerCh:
			c.runOnce("threshold")
		}
	}
}

func (c *Classifier) runOnce(trigger string) {
	client := aiclient.Default()
	if client == nil {
		// AI 未配置,跳过
		return
	}

	// 拉一批待分类的(unknown 且达到 hit 阈值,且未人工锁定)
	var batch []model.IspClassification
	c.db.Where("category = ? AND hit_count >= ? AND manual_override = ?",
		model.IspCategoryUnknown, c.hitThreshold, false).
		Order("hit_count DESC").
		Limit(c.batchSize).
		Find(&batch)

	if len(batch) == 0 {
		return
	}

	log.Printf("[classifier] worker run trigger=%s batch=%d", trigger, len(batch))

	// 调 AI
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	prompt := buildUserPrompt(batch)
	temp := 0.1
	maxTok := 4000
	reply, err := client.Chat(ctx, []aiclient.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: prompt},
	}, &aiclient.ChatOptions{
		Temperature: &temp,
		MaxTokens:   &maxTok,
		JSONMode:    true,
	})
	if err != nil {
		log.Printf("[classifier] AI call failed: %v", err)
		return
	}

	results, err := parseAIResponse(reply)
	if err != nil {
		log.Printf("[classifier] parse AI response failed: %v\n--raw--\n%s", err, reply)
		return
	}

	// 回写
	now := time.Now()
	modelName := client.Model()
	for _, r := range results {
		asn := normalizeASN(r.ASN)
		if asn == "" {
			continue
		}
		c.db.Model(&model.IspClassification{}).
			Where("asn = ? AND manual_override = ?", asn, false).
			Updates(map[string]interface{}{
				"category":      r.Category,
				"confidence":    r.Confidence,
				"ai_reasoning":  r.Reasoning,
				"ai_model":      modelName,
				"classified_at": now,
			})
		c.cache.Invalidate(asn)
	}

	// 重置计数器(部分清,避免长期堆积)
	c.pendingCounter.Add(-int64(len(batch)))
	if c.pendingCounter.Load() < 0 {
		c.pendingCounter.Store(0)
	}
}

// === 包级单例 ===

var (
	defaultInstance *Classifier
	defaultMu       sync.RWMutex
)

func SetDefault(c *Classifier) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultInstance = c
}

func Default() *Classifier {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultInstance
}
