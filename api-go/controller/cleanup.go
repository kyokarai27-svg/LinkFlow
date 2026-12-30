package controller

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"demosite-api/database"
	"demosite-api/model"
	"demosite-api/pkg/clickbuffer"
	"demosite-api/pkg/linkcounter"
	"demosite-api/pkg/response"
	"demosite-api/pkg/stickiness"
	"demosite-api/pkg/uvtracker"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

// 孤儿短链数据判定条件(统计预览与实际清理共用唯一口径,保证所见即所删)
const (
	orphanClickLogsWhere    = "NOT EXISTS (SELECT 1 FROM links WHERE links.id = click_logs.link_id)"
	orphanRoutingRulesWhere = "NOT EXISTS (SELECT 1 FROM links WHERE links.id = routing_rules.link_id)"
	// 只清理明确归因到短链、但对应短链已不存在的转化记录;
	// 直接落地页触发的转化(link_id IS NULL 且 short_code = '')永远保留。
	orphanConversionsWhere = "(conversions.link_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM links WHERE links.id = conversions.link_id)) " +
		"OR (conversions.link_id IS NULL AND conversions.short_code != '' AND NOT EXISTS (SELECT 1 FROM links WHERE links.short_code = conversions.short_code))"
)

// CleanupController 数据清理控制器(孤儿短链数据、网站访客日志、服务运行日志)
type CleanupController struct {
	DB *gorm.DB
	// 可选依赖覆盖(为空时回退全局 database.Redis 与默认运行日志路径,便于单测注入)
	Redis         *redis.Client
	ServerLogPath func() string
}

func (ctl *CleanupController) redisClient() *redis.Client {
	if ctl.Redis != nil {
		return ctl.Redis
	}
	return database.Redis
}

// recalcPixelTasksTx 在事务内按剩余 conversions 重算受影响像素任务的 total_conversions 与 last_converted_at。
// LinkController.Delete 与 CleanupController.CleanOrphans 共用此唯一实现。
func recalcPixelTasksTx(tx *gorm.DB, taskIDs []uint) (int, error) {
	seen := make(map[uint]struct{}, len(taskIDs))
	updated := 0
	for _, taskID := range taskIDs {
		if taskID == 0 {
			continue
		}
		if _, dup := seen[taskID]; dup {
			continue
		}
		seen[taskID] = struct{}{}

		var cnt int64
		if err := tx.Model(&model.Conversion{}).
			Where("pixel_task_id = ?", taskID).
			Count(&cnt).Error; err != nil {
			return updated, fmt.Errorf("重算像素任务转化数失败(task=%d): %w", taskID, err)
		}
		var lastAt *time.Time
		if cnt > 0 {
			var latest model.Conversion
			if err := tx.Select("created_at").
				Where("pixel_task_id = ?", taskID).
				Order("created_at DESC, id DESC").
				Limit(1).
				First(&latest).Error; err != nil {
				return updated, fmt.Errorf("重算像素任务最近转化时间失败(task=%d): %w", taskID, err)
			}
			t := latest.CreatedAt
			lastAt = &t
		}
		if err := tx.Model(&model.PixelTask{}).
			Where("id = ?", taskID).
			Updates(map[string]interface{}{
				"total_conversions": cnt,
				"last_converted_at": lastAt,
			}).Error; err != nil {
			return updated, fmt.Errorf("更新像素任务汇总统计失败(task=%d): %w", taskID, err)
		}
		updated++
	}
	return updated, nil
}

// GetStats 获取各类待清理数据统计预览
// GET /api/admin/system/cleanup/stats
func (ctl *CleanupController) GetStats(c *gin.Context) {
	now := time.Now()
	var e dbErrs

	var orphanClicks, orphanRules, orphanConvs int64
	e.add("统计孤儿点击日志", ctl.DB.Model(&model.ClickLog{}).Where(orphanClickLogsWhere).Count(&orphanClicks).Error)
	e.add("统计孤儿分流规则", ctl.DB.Model(&model.RoutingRule{}).Where(orphanRoutingRulesWhere).Count(&orphanRules).Error)
	e.add("统计孤儿转化记录", ctl.DB.Model(&model.Conversion{}).Where(orphanConversionsWhere).Count(&orphanConvs).Error)

	var totalClicks, older7d, older30d, older90d int64
	e.add("统计网站日志总数", ctl.DB.Model(&model.ClickLog{}).Count(&totalClicks).Error)
	e.add("统计 7 天前网站日志", ctl.DB.Model(&model.ClickLog{}).Where("created_at < ?", now.AddDate(0, 0, -7)).Count(&older7d).Error)
	e.add("统计 30 天前网站日志", ctl.DB.Model(&model.ClickLog{}).Where("created_at < ?", now.AddDate(0, 0, -30)).Count(&older30d).Error)
	e.add("统计 90 天前网站日志", ctl.DB.Model(&model.ClickLog{}).Where("created_at < ?", now.AddDate(0, 0, -90)).Count(&older90d).Error)

	var oldestAt *time.Time
	if totalClicks > 0 {
		var oldest model.ClickLog
		if err := ctl.DB.Select("created_at").Order("created_at ASC, id ASC").Limit(1).First(&oldest).Error; err != nil && err != gorm.ErrRecordNotFound {
			e.add("查询最早网站日志时间", err)
		} else if err == nil && !oldest.CreatedAt.IsZero() {
			t := oldest.CreatedAt
			oldestAt = &t
		}
	}

	if e.fail(c) {
		return
	}

	// Redis 孤儿缓存统计(失败单独上报 redis_error,不伪装成 0)
	rdb := ctl.redisClient()
	redisEnabled := rdb != nil
	var orphanRedisKeys int64
	redisErrMsg := ""
	if rdb != nil {
		validIDs, err := ctl.loadExistingLinkIDs()
		if err != nil {
			logDB("统计 Redis 孤儿缓存时查询有效短链 ID", err)
			redisErrMsg = "读取有效短链列表失败"
		} else {
			ctx, cancel := context.WithTimeout(c.Request.Context(), 5*time.Second)
			keys, scanErr := scanOrphanRedisKeys(ctx, rdb, validIDs)
			cancel()
			if scanErr != nil {
				log.Printf("[cleanup] 扫描 Redis 孤儿缓存失败: %v", scanErr)
				redisErrMsg = "扫描 Redis 缓存失败"
			} else {
				orphanRedisKeys = int64(len(keys))
			}
		}
	}

	// 服务运行日志文件状态(demosite.log)
	srvExists, srvSize, srvUpdatedAt := ctl.inspectServerLog()

	response.Success(c, gin.H{
		"orphans": gin.H{
			"click_logs":    orphanClicks,
			"routing_rules": orphanRules,
			"conversions":   orphanConvs,
			"redis_keys":    orphanRedisKeys,
			"total":         orphanClicks + orphanRules + orphanConvs + orphanRedisKeys,
		},
		"click_logs": gin.H{
			"total":          totalClicks,
			"older_than_7d":  older7d,
			"older_than_30d": older30d,
			"older_than_90d": older90d,
			"oldest_at":      oldestAt,
		},
		"server_log": gin.H{
			"exists":     srvExists,
			"size_bytes": srvSize,
			"updated_at": srvUpdatedAt,
		},
		"redis_enabled": redisEnabled,
		"redis_error":   redisErrMsg,
	})
}

// CleanOrphans 清理所有已不存在短链接的残留数据(DB 事务原子清理 + 像素统计重算 + Redis 孤儿键清理)
// POST /api/admin/system/cleanup/orphans
func (ctl *CleanupController) CleanOrphans(c *gin.Context) {
	tx := ctl.DB.Begin()
	if tx.Error != nil {
		failDB(c, "开启清理孤儿数据事务", tx.Error)
		return
	}
	rollback := func(op string, err error) {
		tx.Rollback()
		failDB(c, op, err)
	}

	// 1. 先查受孤儿转化影响的像素任务 ID
	var affectedTaskIDs []uint
	if err := tx.Model(&model.Conversion{}).
		Where(orphanConversionsWhere).
		Distinct("pixel_task_id").
		Pluck("pixel_task_id", &affectedTaskIDs).Error; err != nil {
		rollback("查询孤儿转化关联的像素任务", err)
		return
	}

	// 2. 删除孤儿分流规则、点击日志、转化记录
	resRules := tx.Where(orphanRoutingRulesWhere).Delete(&model.RoutingRule{})
	if resRules.Error != nil {
		rollback("清理孤儿分流规则", resRules.Error)
		return
	}

	resClicks := tx.Where(orphanClickLogsWhere).Delete(&model.ClickLog{})
	if resClicks.Error != nil {
		rollback("清理孤儿点击日志", resClicks.Error)
		return
	}

	resConvs := tx.Where(orphanConversionsWhere).Delete(&model.Conversion{})
	if resConvs.Error != nil {
		rollback("清理孤儿转化记录", resConvs.Error)
		return
	}

	// 3. 重算受影响像素任务的汇总统计
	recalculated, err := recalcPixelTasksTx(tx, affectedTaskIDs)
	if err != nil {
		rollback("重算像素任务汇总统计", err)
		return
	}

	if err := tx.Commit().Error; err != nil {
		failDB(c, "提交清理孤儿数据事务", err)
		return
	}

	// 4. 清理 Redis 中已不存在短链的 sticky:* 与 uv:* 键(Fail-Closed:查询有效 ID 失败则跳过删键)
	var deletedRedisKeys int64
	redisErrMsg := ""
	if rdb := ctl.redisClient(); rdb != nil {
		validIDs, err := ctl.loadExistingLinkIDs()
		if err != nil {
			logDB("清理 Redis 孤儿缓存时查询有效短链 ID", err)
			redisErrMsg = "读取有效短链列表失败,已跳过 Redis 清理"
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			keys, scanErr := scanOrphanRedisKeys(ctx, rdb, validIDs)
			if scanErr != nil {
				log.Printf("[cleanup] 扫描 Redis 孤儿缓存失败: %v", scanErr)
				redisErrMsg = "扫描 Redis 缓存失败"
			} else if len(keys) > 0 {
				// 反向竞态闭合:扫描完成后再回查一次当前有效 link ID,
				// 剔除在扫描期间新创建短链写入的键,绝不误删新短链缓存。
				freshValidIDs, recheckErr := ctl.loadExistingLinkIDs()
				if recheckErr != nil {
					logDB("删除 Redis 孤儿缓存前复核有效短链 ID", recheckErr)
					redisErrMsg = "复核有效短链列表失败,已跳过 Redis 清理"
				} else {
					safeKeys := make([]string, 0, len(keys))
					for _, k := range keys {
						id, ok := parseLinkIDFromRedisKey(k)
						if !ok {
							continue
						}
						if _, existsNow := freshValidIDs[id]; existsNow {
							continue
						}
						safeKeys = append(safeKeys, k)
					}
					// 分批 DEL,避免单次参数过大
					const delBatch = 500
					for i := 0; i < len(safeKeys); i += delBatch {
						end := i + delBatch
						if end > len(safeKeys) {
							end = len(safeKeys)
						}
						n, delErr := rdb.Del(ctx, safeKeys[i:end]...).Result()
						if delErr != nil {
							log.Printf("[cleanup] 删除 Redis 孤儿缓存失败: %v", delErr)
							redisErrMsg = "部分 Redis 缓存清理失败"
							break
						}
						deletedRedisKeys += n
					}
				}
			}
			cancel()
		}
	}

	response.Success(c, gin.H{
		"deleted_click_logs":       resClicks.RowsAffected,
		"deleted_routing_rules":    resRules.RowsAffected,
		"deleted_conversions":      resConvs.RowsAffected,
		"recalculated_pixel_tasks": recalculated,
		"deleted_redis_keys":       deletedRedisKeys,
		"redis_error":              redisErrMsg,
	})
}

// CleanLogs 按保留策略清理网站访客日志(click_logs)
// POST /api/admin/system/cleanup/logs
// Body: { "retention": "90d" | "30d" | "7d" | "all" }
func (ctl *CleanupController) CleanLogs(c *gin.Context) {
	var req struct {
		Retention string `json:"retention"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}

	now := time.Now()
	var (
		cutoff    time.Time
		deleteAll bool
	)
	switch req.Retention {
	case "90d":
		cutoff = now.AddDate(0, 0, -90)
	case "30d":
		cutoff = now.AddDate(0, 0, -30)
	case "7d":
		cutoff = now.AddDate(0, 0, -7)
	case "all":
		cutoff = now
		deleteAll = true
	default:
		response.BadRequest(c, "不支持的清理范围,仅允许 90d / 30d / 7d / all")
		return
	}

	// 清空或按时间截断前先推进 clickbuffer 水位并等待在途 flush 结束,
	// 避免刚删除日志就被 1 秒内的异步缓冲重新写回。
	if cb := clickbuffer.Default(); cb != nil {
		cb.DiscardBefore(cutoff)
	}

	var res *gorm.DB
	if deleteAll {
		res = ctl.DB.Where("1 = 1").Delete(&model.ClickLog{})
	} else {
		res = ctl.DB.Where("created_at < ?", cutoff).Delete(&model.ClickLog{})
	}
	if failDB(c, "清理网站日志", res.Error) {
		return
	}

	response.Success(c, gin.H{
		"retention":          req.Retention,
		"deleted_click_logs": res.RowsAffected,
	})
}

// CleanServerLog 安全清空服务运行日志文件(demosite.log,原地截断为 0 字节不中断进程写入)
// POST /api/admin/system/cleanup/server-log
func (ctl *CleanupController) CleanServerLog(c *gin.Context) {
	path, info := ctl.resolveServerLog()
	if path == "" || info == nil {
		response.Success(c, gin.H{
			"exists":      false,
			"freed_bytes": int64(0),
		})
		return
	}

	freed := info.Size()
	if err := os.Truncate(path, 0); err != nil {
		log.Printf("[cleanup] 截断运行日志失败 path=%s: %v", path, err)
		response.Fail(c, 500, "清理运行日志失败")
		return
	}

	response.Success(c, gin.H{
		"exists":      true,
		"freed_bytes": freed,
	})
}

// === 单短链接数据清理 ===

// parseLinkCleanupRetention 解析单短链清理时间范围(白名单校验,绝不默认 all)
func parseLinkCleanupRetention(retention string, now time.Time) (cutoff time.Time, deleteAll bool, ok bool) {
	switch retention {
	case "1d":
		return now.AddDate(0, 0, -1), false, true
	case "3d":
		return now.AddDate(0, 0, -3), false, true
	case "7d":
		return now.AddDate(0, 0, -7), false, true
	case "15d":
		return now.AddDate(0, 0, -15), false, true
	case "30d":
		return now.AddDate(0, 0, -30), false, true
	case "90d":
		return now.AddDate(0, 0, -90), false, true
	case "all":
		return now, true, true
	default:
		return time.Time{}, false, false
	}
}

type linkBucketAgg struct {
	Total int64 `gorm:"column:total"`
	D1    int64 `gorm:"column:d1"`
	D3    int64 `gorm:"column:d3"`
	D7    int64 `gorm:"column:d7"`
	D15   int64 `gorm:"column:d15"`
	D30   int64 `gorm:"column:d30"`
	D90   int64 `gorm:"column:d90"`
}

func queryLinkBucketAgg(db *gorm.DB, modelPtr interface{}, linkID uint, shortCode string, c1, c3, c7, c15, c30, c90 time.Time) (linkBucketAgg, error) {
	var agg linkBucketAgg
	err := linkMatchScope(db.Model(modelPtr), linkID, shortCode).
		Select(
			"COUNT(*) AS total, "+
				"COALESCE(SUM(CASE WHEN created_at < ? THEN 1 ELSE 0 END), 0) AS d1, "+
				"COALESCE(SUM(CASE WHEN created_at < ? THEN 1 ELSE 0 END), 0) AS d3, "+
				"COALESCE(SUM(CASE WHEN created_at < ? THEN 1 ELSE 0 END), 0) AS d7, "+
				"COALESCE(SUM(CASE WHEN created_at < ? THEN 1 ELSE 0 END), 0) AS d15, "+
				"COALESCE(SUM(CASE WHEN created_at < ? THEN 1 ELSE 0 END), 0) AS d30, "+
				"COALESCE(SUM(CASE WHEN created_at < ? THEN 1 ELSE 0 END), 0) AS d90",
			c1, c3, c7, c15, c30, c90,
		).
		Scan(&agg).Error
	return agg, err
}

// GetLinkCleanupPreview 预览某个短链接在各时间档位下将被清理的数据量
// GET /api/admin/links/:id/cleanup/preview
func (ctl *CleanupController) GetLinkCleanupPreview(c *gin.Context) {
	id := c.Param("id")
	var link model.Link
	if err := ctl.DB.First(&link, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "链接不存在")
			return
		}
		failDB(c, "查询短链接信息", err)
		return
	}

	now := time.Now()
	c1 := now.AddDate(0, 0, -1)
	c3 := now.AddDate(0, 0, -3)
	c7 := now.AddDate(0, 0, -7)
	c15 := now.AddDate(0, 0, -15)
	c30 := now.AddDate(0, 0, -30)
	c90 := now.AddDate(0, 0, -90)

	var e dbErrs
	clickAgg, err := queryLinkBucketAgg(ctl.DB, &model.ClickLog{}, link.ID, link.ShortCode, c1, c3, c7, c15, c30, c90)
	e.add("统计短链点击日志分档数量", err)

	convAgg, err := queryLinkBucketAgg(ctl.DB, &model.Conversion{}, link.ID, link.ShortCode, c1, c3, c7, c15, c30, c90)
	e.add("统计短链转化记录分档数量", err)

	var oldestAt, newestAt *time.Time
	if clickAgg.Total > 0 {
		var oldest model.ClickLog
		if err := linkMatchScope(ctl.DB.Model(&model.ClickLog{}), link.ID, link.ShortCode).
			Select("created_at").Order("created_at ASC, id ASC").Limit(1).First(&oldest).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			e.add("查询短链最早点击日志时间", err)
		} else if err == nil && !oldest.CreatedAt.IsZero() {
			t := oldest.CreatedAt
			oldestAt = &t
		}
		var newest model.ClickLog
		if err := linkMatchScope(ctl.DB.Model(&model.ClickLog{}), link.ID, link.ShortCode).
			Select("created_at").Order("created_at DESC, id DESC").Limit(1).First(&newest).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			e.add("查询短链最新点击日志时间", err)
		} else if err == nil && !newest.CreatedAt.IsZero() {
			t := newest.CreatedAt
			newestAt = &t
		}
	}

	if e.fail(c) {
		return
	}

	response.Success(c, gin.H{
		"link": gin.H{
			"id":              link.ID,
			"short_code":      link.ShortCode,
			"title":           link.Title,
			"status":          link.Status,
			"total_clicks":    link.TotalClicks,
			"unique_visitors": link.UniqueVisitors,
			"conversions":     link.Conversions,
		},
		"buckets": gin.H{
			"1d":  gin.H{"cutoff": c1, "click_logs": clickAgg.D1, "conversions": convAgg.D1},
			"3d":  gin.H{"cutoff": c3, "click_logs": clickAgg.D3, "conversions": convAgg.D3},
			"7d":  gin.H{"cutoff": c7, "click_logs": clickAgg.D7, "conversions": convAgg.D7},
			"15d": gin.H{"cutoff": c15, "click_logs": clickAgg.D15, "conversions": convAgg.D15},
			"30d": gin.H{"cutoff": c30, "click_logs": clickAgg.D30, "conversions": convAgg.D30},
			"90d": gin.H{"cutoff": c90, "click_logs": clickAgg.D90, "conversions": convAgg.D90},
			"all": gin.H{"cutoff": now, "click_logs": clickAgg.Total, "conversions": convAgg.Total},
		},
		"click_logs_total":  clickAgg.Total,
		"conversions_total": convAgg.Total,
		"oldest_click_at":   oldestAt,
		"newest_click_at":   newestAt,
	})
}

// CleanLinkData 按时间范围清理指定短链接的数据(点击日志、可选归因转化、可选同步统计与缓存)
// POST /api/admin/links/:id/cleanup
func (ctl *CleanupController) CleanLinkData(c *gin.Context) {
	id := c.Param("id")
	var req struct {
		Retention          string `json:"retention"`
		IncludeConversions bool   `json:"include_conversions"`
		SyncStats          bool   `json:"sync_stats"`
		ClearCaches        bool   `json:"clear_caches"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数错误")
		return
	}

	now := time.Now()
	cutoff, deleteAll, ok := parseLinkCleanupRetention(req.Retention, now)
	if !ok {
		response.BadRequest(c, "不支持的清理范围,仅允许 1d / 3d / 7d / 15d / 30d / 90d / all")
		return
	}

	var link model.Link
	if err := ctl.DB.First(&link, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			response.Fail(c, 404, "链接不存在")
			return
		}
		failDB(c, "查询待清理短链接", err)
		return
	}

	// 0. 必须在开启删除与重算事务之前先推进 clickbuffer 截断水位并等待在途 flush 结束:
	// 防止正在落库的旧批写入污染事务内 DELETE 与 SyncStats 重算结果。
	if cb := clickbuffer.Default(); cb != nil {
		cb.DiscardLinkBefore(link.ID, cutoff)
	}

	tx := ctl.DB.Begin()
	if tx.Error != nil {
		failDB(c, "开启短链清理事务", tx.Error)
		return
	}
	rollback := func(op string, err error) {
		tx.Rollback()
		failDB(c, op, err)
	}

	// 1. 删除该短链符合时间范围的点击日志
	clickScope := linkMatchScope(tx, link.ID, link.ShortCode)
	if !deleteAll {
		clickScope = clickScope.Where("created_at < ?", cutoff)
	}
	resClicks := clickScope.Delete(&model.ClickLog{})
	if resClicks.Error != nil {
		rollback("清理短链点击日志", resClicks.Error)
		return
	}

	// 2. 可选:删除该短链符合时间范围的归因转化记录,并重算受影响像素任务汇总
	var (
		deletedConversions     int64
		recalculatedPixelTasks int
	)
	if req.IncludeConversions {
		convQuery := linkMatchScope(tx.Model(&model.Conversion{}), link.ID, link.ShortCode)
		if !deleteAll {
			convQuery = convQuery.Where("created_at < ?", cutoff)
		}
		var affectedTaskIDs []uint
		if err := convQuery.Distinct("pixel_task_id").Pluck("pixel_task_id", &affectedTaskIDs).Error; err != nil {
			rollback("查询受影响像素任务", err)
			return
		}

		convDel := linkMatchScope(tx, link.ID, link.ShortCode)
		if !deleteAll {
			convDel = convDel.Where("created_at < ?", cutoff)
		}
		resConvs := convDel.Delete(&model.Conversion{})
		if resConvs.Error != nil {
			rollback("清理短链转化记录", resConvs.Error)
			return
		}
		deletedConversions = resConvs.RowsAffected

		recalc, err := recalcPixelTasksTx(tx, affectedTaskIDs)
		if err != nil {
			rollback("重算像素任务汇总统计", err)
			return
		}
		recalculatedPixelTasks = recalc
	}

	// 3. 可选:同步校准该短链的点击/访客/分流规则计数以及转化数/转化率
	var ruleIDs []uint
	if req.SyncStats || req.IncludeConversions {
		nextTotalClicks := link.TotalClicks
		nextUniqueVisitors := link.UniqueVisitors
		nextConversions := link.Conversions

		if req.SyncStats {
			if err := tx.Model(&model.RoutingRule{}).
				Where("link_id = ?", link.ID).
				Pluck("id", &ruleIDs).Error; err != nil {
				rollback("查询短链分流规则 ID", err)
				return
			}
			if deleteAll {
				nextTotalClicks = 0
				nextUniqueVisitors = 0
				if err := tx.Model(&model.RoutingRule{}).
					Where("link_id = ?", link.ID).
					UpdateColumn("clicks", 0).Error; err != nil {
					rollback("重置分流规则点击数", err)
					return
				}
			} else {
				var statsAgg struct {
					Total int64 `gorm:"column:total"`
					UV    int64 `gorm:"column:uv"`
				}
				if err := linkMatchScope(tx.Model(&model.ClickLog{}), link.ID, link.ShortCode).
					Select("COUNT(*) AS total, COUNT(DISTINCT ip) AS uv").
					Scan(&statsAgg).Error; err != nil {
					rollback("重算短链点击与访客统计", err)
					return
				}
				nextTotalClicks = statsAgg.Total
				nextUniqueVisitors = statsAgg.UV

				if err := tx.Model(&model.RoutingRule{}).
					Where("link_id = ?", link.ID).
					UpdateColumn("clicks", 0).Error; err != nil {
					rollback("重置分流规则点击数", err)
					return
				}
				type ruleCnt struct {
					RuleID uint  `gorm:"column:rule_id"`
					Cnt    int64 `gorm:"column:cnt"`
				}
				var ruleCounts []ruleCnt
				if err := tx.Model(&model.ClickLog{}).
					Select("rule_id, COUNT(*) AS cnt").
					Where("link_id = ? AND rule_id IS NOT NULL", link.ID).
					Group("rule_id").
					Scan(&ruleCounts).Error; err != nil {
					rollback("重算分流规则点击数", err)
					return
				}
				for _, rc := range ruleCounts {
					if rc.RuleID == 0 {
						continue
					}
					if err := tx.Model(&model.RoutingRule{}).
						Where("id = ? AND link_id = ?", rc.RuleID, link.ID).
						UpdateColumn("clicks", rc.Cnt).Error; err != nil {
						rollback("更新分流规则点击数", err)
						return
					}
				}
			}
		}

		if req.IncludeConversions {
			if link.PixelTaskID == nil {
				nextConversions = 0
			} else {
				var convCnt int64
				if err := tx.Model(&model.Conversion{}).
					Where("link_id = ? AND pixel_task_id = ?", link.ID, *link.PixelTaskID).
					Count(&convCnt).Error; err != nil {
					rollback("重算短链转化数", err)
					return
				}
				nextConversions = convCnt
			}
		}

		nextRate := 0.0
		if nextTotalClicks > 0 && nextConversions > 0 {
			nextRate = roundTo(float64(nextConversions)/float64(nextTotalClicks)*100, 2)
			if nextRate > 999.99 {
				nextRate = 999.99
			}
		}

		linkUpdates := map[string]interface{}{
			"conversion_rate": nextRate,
		}
		if req.SyncStats {
			linkUpdates["total_clicks"] = nextTotalClicks
			linkUpdates["unique_visitors"] = nextUniqueVisitors
		}
		if req.IncludeConversions {
			linkUpdates["conversions"] = nextConversions
		}
		if err := tx.Model(&model.Link{}).
			Where("id = ?", link.ID).
			Updates(linkUpdates).Error; err != nil {
			rollback("更新短链汇总统计", err)
			return
		}
	}

	if err := tx.Commit().Error; err != nil {
		failDB(c, "提交短链清理事务", err)
		return
	}

	// 4. 事务提交后补扫一次兜底(截断水位已在事务前立好,此处防极端并发下残留漏网)
	deletedClicks := resClicks.RowsAffected
	if cb := clickbuffer.Default(); cb != nil {
		sweep := linkMatchScope(ctl.DB, link.ID, link.ShortCode)
		if deleteAll {
			sweep = sweep.Where("created_at <= ?", cutoff)
		} else {
			sweep = sweep.Where("created_at < ?", cutoff)
		}
		sweepRes := sweep.Delete(&model.ClickLog{})
		if sweepRes.Error != nil {
			logDB("短链清理后补扫点击日志", sweepRes.Error)
		} else {
			deletedClicks += sweepRes.RowsAffected
		}
	}

	// 5. 若校准了计数或转化,清理待回写内存增量并失效 linkcache
	if req.SyncStats {
		if lc := linkcounter.Default(); lc != nil {
			lc.Delete(link.ID)
		}
		if rc := ruleClickCounter(); rc != nil && len(ruleIDs) > 0 {
			rc.Delete(ruleIDs...)
		}
	}
	if req.SyncStats || req.IncludeConversions {
		invalidateLinkCache(link.ShortCode)
	}

	// 6. 可选:清理该短链在 Redis 的粘性分流与 UV 缓存(无墓碑,新流量立即正常记录)
	if req.ClearCaches {
		cacheCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		stickiness.FlushLink(cacheCtx, ctl.redisClient(), link.ID)
		if uvt := uvtracker.Default(); uvt != nil {
			uvt.FlushLink(cacheCtx, link.ID)
		}
	}

	response.Success(c, gin.H{
		"link_id":                  link.ID,
		"short_code":               link.ShortCode,
		"retention":                req.Retention,
		"deleted_click_logs":       deletedClicks,
		"deleted_conversions":      deletedConversions,
		"recalculated_pixel_tasks": recalculatedPixelTasks,
		"stats_synced":             req.SyncStats,
		"caches_cleared":           req.ClearCaches,
	})
}

// === 内部辅助 ===

func (ctl *CleanupController) loadExistingLinkIDs() (map[uint]struct{}, error) {
	var ids []uint
	if err := ctl.DB.Model(&model.Link{}).Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	valid := make(map[uint]struct{}, len(ids))
	for _, id := range ids {
		valid[id] = struct{}{}
	}
	return valid, nil
}

// parseRedisLinkID 从 "sticky:<id>:<ip>" 或 "uv:<id>:<YYYYMMDD>" 提取 linkID。
// 格式不符或 id=0 时返回 false,绝不误删未知格式的键。
func parseRedisLinkID(key, prefix string) (uint, bool) {
	if !strings.HasPrefix(key, prefix) {
		return 0, false
	}
	rest := key[len(prefix):]
	sep := strings.IndexByte(rest, ':')
	if sep <= 0 {
		return 0, false
	}
	id64, err := strconv.ParseUint(rest[:sep], 10, 64)
	if err != nil || id64 == 0 {
		return 0, false
	}
	return uint(id64), true
}

func parseLinkIDFromRedisKey(k string) (uint, bool) {
	for _, prefix := range []string{"sticky:", "uv:"} {
		if id, ok := parseRedisLinkID(k, prefix); ok {
			return id, true
		}
	}
	return 0, false
}

func scanOrphanRedisKeys(ctx context.Context, rdb *redis.Client, validIDs map[uint]struct{}) ([]string, error) {
	prefixes := []string{"sticky:", "uv:"}
	var orphans []string
	for _, prefix := range prefixes {
		var cursor uint64
		for {
			keys, next, err := rdb.Scan(ctx, cursor, prefix+"*", 500).Result()
			if err != nil {
				return nil, err
			}
			for _, k := range keys {
				id, ok := parseRedisLinkID(k, prefix)
				if !ok {
					continue
				}
				if _, exists := validIDs[id]; !exists {
					orphans = append(orphans, k)
				}
			}
			if next == 0 {
				break
			}
			cursor = next
		}
	}
	return orphans, nil
}

// resolveServerLog 查找受控的 demosite.log 普通文件(拒绝符号链接与目录)
func (ctl *CleanupController) resolveServerLog() (string, os.FileInfo) {
	candidates := make([]string, 0, 2)
	if ctl.ServerLogPath != nil {
		if p := ctl.ServerLogPath(); p != "" {
			candidates = append(candidates, p)
		}
	} else {
		if exe, err := os.Executable(); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(exe), "demosite.log"))
		}
		if cwd, err := os.Getwd(); err == nil {
			p := filepath.Join(cwd, "demosite.log")
			if len(candidates) == 0 || candidates[0] != p {
				candidates = append(candidates, p)
			}
		}
	}

	for _, p := range candidates {
		info, err := os.Lstat(p)
		if err != nil {
			continue
		}
		// 严格拒绝符号链接和目录
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			continue
		}
		return p, info
	}
	return "", nil
}

func (ctl *CleanupController) inspectServerLog() (exists bool, size int64, updatedAt *time.Time) {
	_, info := ctl.resolveServerLog()
	if info == nil {
		return false, 0, nil
	}
	t := info.ModTime()
	return true, info.Size(), &t
}
