package geoip

import (
	"context"
	"log"
	"sync"
	"time"

	"demosite-api/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DBCache 基于 MySQL 的 L3 持久化 IP 信息缓存。
//
// 解决无 Redis 或进程重启后 L1 缓存全空的问题:
//   - 读路径: 主键点查 (~0.3ms),仅在 L1/L2 均未命中时触发,命中后回填 L1
//   - 写路径: 异步有界队列 + 批量 UPSERT,绝不阻塞跳转热路径
//   - 预热:   启动时异步加载最近活跃的未过期条目到 L1
//   - 清理:   每小时删除已过期条目,防止表无限增长
type DBCache struct {
	db  *gorm.DB
	ttl time.Duration

	ch       chan model.IpGeoCache
	stopCh   chan struct{}
	wg       sync.WaitGroup
	stopOnce sync.Once
}

const (
	dbCacheQueueSize   = 4096
	dbCacheBatchSize   = 100
	dbCacheWarmupLimit = 20000
)

func NewDBCache(db *gorm.DB, ttl time.Duration) *DBCache {
	if db == nil {
		return nil
	}
	if ttl <= 0 {
		ttl = 15 * 24 * time.Hour
	}
	c := &DBCache{
		db:     db,
		ttl:    ttl,
		ch:     make(chan model.IpGeoCache, dbCacheQueueSize),
		stopCh: make(chan struct{}),
	}
	c.wg.Add(1)
	go c.workerLoop()
	return c
}

// Stop 优雅退出写入与清理后台协程
func (c *DBCache) Stop() {
	if c == nil {
		return
	}
	c.stopOnce.Do(func() {
		close(c.stopCh)
		c.wg.Wait()
	})
}

func dbIPKey(ip string) string      { return "ip:" + ip }
func dbRepKey(prefix string) string { return "rep:" + prefix }

// Get 按完整 IP 主键点查
func (c *DBCache) Get(ctx context.Context, ip string) *IPInfo {
	if c == nil || c.db == nil || ip == "" {
		return nil
	}
	return c.getByKey(ctx, dbIPKey(ip), ip)
}

// GetRep 按网段前缀主键点查
func (c *DBCache) GetRep(ctx context.Context, prefix string) *IPInfo {
	if c == nil || c.db == nil || prefix == "" {
		return nil
	}
	return c.getByKey(ctx, dbRepKey(prefix), "")
}

func (c *DBCache) getByKey(ctx context.Context, key, ip string) *IPInfo {
	var row model.IpGeoCache
	err := c.db.WithContext(ctx).
		Where("cache_key = ? AND expires_at > ?", key, time.Now()).
		First(&row).Error
	if err != nil {
		return nil
	}
	return rowToIPInfo(&row, ip)
}

// SetAsync 非阻塞异步写入完整 IP 缓存(队列满直接丢弃,不影响跳转)
func (c *DBCache) SetAsync(ip string, info *IPInfo) {
	if c == nil || ip == "" || info == nil {
		return
	}
	c.enqueue(ipInfoToRow(dbIPKey(ip), info, time.Now().Add(c.ttl)))
}

// SetRepAsync 非阻塞异步写入 /24 或 /48 代表值缓存
func (c *DBCache) SetRepAsync(prefix string, info *IPInfo) {
	if c == nil || prefix == "" || info == nil {
		return
	}
	c.enqueue(ipInfoToRow(dbRepKey(prefix), info, time.Now().Add(c.ttl)))
}

func (c *DBCache) enqueue(row model.IpGeoCache) {
	select {
	case c.ch <- row:
	default:
	}
}

// Count 统计 L3 表中未过期的有效缓存条目数
func (c *DBCache) Count(ctx context.Context) int64 {
	if c == nil || c.db == nil {
		return 0
	}
	var cnt int64
	if err := c.db.WithContext(ctx).
		Model(&model.IpGeoCache{}).
		Where("expires_at > ?", time.Now()).
		Count(&cnt).Error; err != nil {
		return 0
	}
	return cnt
}

// WarmupL1 启动时将最近更新的未过期缓存条目预热进 L1 内存,避免重启冷启动风暴
func (c *DBCache) WarmupL1(l1 *Cache) {
	if c == nil || c.db == nil || l1 == nil {
		return
	}
	var rows []model.IpGeoCache
	err := c.db.Where("expires_at > ?", time.Now()).
		Order("updated_at DESC").
		Limit(dbCacheWarmupLimit).
		Find(&rows).Error
	if err != nil {
		log.Printf("[geoip] L3 DB cache warmup failed: %v", err)
		return
	}
	loaded := 0
	for i := range rows {
		r := &rows[i]
		switch {
		case len(r.CacheKey) > 3 && r.CacheKey[:3] == "ip:":
			ip := r.CacheKey[3:]
			l1.Set(ip, rowToIPInfo(r, ip))
			loaded++
		case len(r.CacheKey) > 4 && r.CacheKey[:4] == "rep:":
			prefix := r.CacheKey[4:]
			l1.Set(repKey(prefix), rowToIPInfo(r, ""))
			loaded++
		}
	}
	if loaded > 0 {
		log.Printf("[geoip] L3 DB cache warmed up %d entries into L1", loaded)
	}
}

func (c *DBCache) workerLoop() {
	defer c.wg.Done()
	flushTicker := time.NewTicker(1 * time.Second)
	sweepTicker := time.NewTicker(1 * time.Hour)
	defer flushTicker.Stop()
	defer sweepTicker.Stop()

	pending := make([]model.IpGeoCache, 0, dbCacheBatchSize)
	flush := func() {
		if len(pending) == 0 {
			return
		}
		// 按 cache_key 去重,保留最新一条,避免同批主键冲突
		dedup := make(map[string]model.IpGeoCache, len(pending))
		for _, r := range pending {
			dedup[r.CacheKey] = r
		}
		batch := make([]model.IpGeoCache, 0, len(dedup))
		for _, r := range dedup {
			batch = append(batch, r)
		}
		err := c.db.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "cache_key"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"country", "country_name", "region", "city",
				"isp", "asn", "org", "ip_type",
				"is_proxy", "is_vpn", "is_tor", "is_hosting", "is_mobile",
				"provider", "expires_at", "updated_at",
			}),
		}).CreateInBatches(&batch, dbCacheBatchSize).Error
		if err != nil {
			log.Printf("[geoip] L3 DB cache upsert failed: %v", err)
		}
		pending = pending[:0]
	}

	for {
		select {
		case <-c.stopCh:
			for {
				select {
				case item := <-c.ch:
					pending = append(pending, item)
					if len(pending) >= dbCacheBatchSize {
						flush()
					}
				default:
					flush()
					return
				}
			}
		case <-flushTicker.C:
			flush()
		case <-sweepTicker.C:
			res := c.db.Where("expires_at <= ?", time.Now()).Delete(&model.IpGeoCache{})
			if res.Error != nil {
				log.Printf("[geoip] L3 DB cache sweep failed: %v", res.Error)
			} else if res.RowsAffected > 0 {
				log.Printf("[geoip] L3 DB cache swept %d expired entries", res.RowsAffected)
			}
		case item := <-c.ch:
			pending = append(pending, item)
			if len(pending) >= dbCacheBatchSize {
				flush()
			}
		}
	}
}

func rowToIPInfo(r *model.IpGeoCache, ip string) *IPInfo {
	return &IPInfo{
		IP:          ip,
		Country:     r.Country,
		CountryName: r.CountryName,
		Region:      r.Region,
		City:        r.City,
		ISP:         r.ISP,
		ASN:         NormalizeASN(r.ASN),
		Org:         r.Org,
		IPType:      r.IPType,
		IsProxy:     r.IsProxy,
		IsVPN:       r.IsVPN,
		IsTor:       r.IsTor,
		IsHosting:   r.IsHosting,
		IsMobile:    r.IsMobile,
		Provider:    r.Provider,
	}
}

func ipInfoToRow(key string, info *IPInfo, expiresAt time.Time) model.IpGeoCache {
	return model.IpGeoCache{
		CacheKey:    truncStr(key, 64),
		Country:     truncStr(info.Country, 16),
		CountryName: truncStr(info.CountryName, 80),
		Region:      truncStr(info.Region, 80),
		City:        truncStr(info.City, 80),
		ISP:         truncStr(info.ISP, 160),
		ASN:         NormalizeASN(info.ASN),
		Org:         truncStr(info.Org, 160),
		IPType:      truncStr(info.IPType, 20),
		IsProxy:     info.IsProxy,
		IsVPN:       info.IsVPN,
		IsTor:       info.IsTor,
		IsHosting:   info.IsHosting,
		IsMobile:    info.IsMobile,
		Provider:    truncStr(info.Provider, 40),
		ExpiresAt:   expiresAt,
	}
}

func truncStr(s string, max int) string {
	return TruncateRunes(s, max)
}
