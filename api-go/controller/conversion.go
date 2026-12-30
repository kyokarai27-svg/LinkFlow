package controller

import (
	"errors"
	"time"

	"demosite-api/model"
	"demosite-api/pkg/response"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ConversionController struct {
	DB *gorm.DB
}

// GetList 全局转化记录列表(可按 pixel_task_id / short_code / event 过滤)
func (ctl *ConversionController) GetList(c *gin.Context) {
	page, pageSize, offset := pageParams(c, 30)
	pixelID := c.Query("pixel_task_id")
	shortCode := c.Query("short_code")
	event := c.Query("event")
	rangeStr := c.Query("range") // 7d / 30d / all

	q := ctl.DB.Model(&model.Conversion{})
	if pixelID != "" {
		q = q.Where("pixel_task_id = ?", pixelID)
	}
	if shortCode != "" {
		q = q.Where("short_code = ?", shortCode)
	}
	if event != "" {
		q = q.Where("event_type = ?", event)
	}
	switch rangeStr {
	case "7d":
		q = q.Where("created_at >= ?", time.Now().AddDate(0, 0, -7))
	case "30d":
		q = q.Where("created_at >= ?", time.Now().AddDate(0, 0, -30))
	}

	var total int64
	if failDB(c, "统计转化总数", q.Count(&total).Error) {
		return
	}

	var rows []model.Conversion
	if failDB(c, "查询转化列表", q.Order("id DESC").
		Offset(offset).Limit(pageSize).Find(&rows).Error) {
		return
	}

	// 批量附带 pixel name
	ids := make([]uint, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.PixelTaskID)
	}
	nameByID := map[uint]string{}
	if len(ids) > 0 {
		var tasks []model.PixelTask
		if failDB(c, "查询像素任务名称", ctl.DB.Select("id, name").
			Where("id IN ?", ids).Find(&tasks).Error) {
			return
		}
		for _, t := range tasks {
			nameByID[t.ID] = t.Name
		}
	}

	type Row struct {
		model.Conversion
		PixelTaskName string `json:"pixel_task_name"`
	}
	list := make([]Row, 0, len(rows))
	for _, r := range rows {
		list = append(list, Row{Conversion: r, PixelTaskName: nameByID[r.PixelTaskID]})
	}

	response.Success(c, gin.H{
		"list":      list,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
	})
}

// GetStats 今日/7天/30天 汇总
func (ctl *ConversionController) GetStats(c *gin.Context) {
	now := time.Now()
	today := now.Format("2006-01-02")

	type Agg struct {
		Count int64 `json:"count"`
	}

	var todayAgg, last7Agg, last30Agg Agg
	var e dbErrs
	e.add("统计今日转化", ctl.DB.Model(&model.Conversion{}).
		Select("COUNT(*) as count").
		Where("DATE(created_at) = ?", today).Scan(&todayAgg).Error)
	e.add("统计近 7 天转化", ctl.DB.Model(&model.Conversion{}).
		Select("COUNT(*) as count").
		Where("created_at >= ?", now.AddDate(0, 0, -7)).Scan(&last7Agg).Error)
	e.add("统计近 30 天转化", ctl.DB.Model(&model.Conversion{}).
		Select("COUNT(*) as count").
		Where("created_at >= ?", now.AddDate(0, 0, -30)).Scan(&last30Agg).Error)

	type Day struct {
		Date  string `json:"date"`
		Count int64  `json:"count"`
	}
	var trend []Day
	e.add("查询转化趋势", ctl.DB.Model(&model.Conversion{}).
		Select("DATE(created_at) as date, COUNT(*) as count").
		Where("created_at >= ?", now.AddDate(0, 0, -14)).
		Group("DATE(created_at)").
		Order("date ASC").Find(&trend).Error)

	// 按事件类型
	type EventRow struct {
		EventType string `json:"event_type"`
		Count     int64  `json:"count"`
	}
	var byEvent []EventRow
	e.add("按事件类型统计转化", ctl.DB.Model(&model.Conversion{}).
		Select("event_type, COUNT(*) as count").
		Group("event_type").
		Order("count DESC").
		Limit(10).Find(&byEvent).Error)

	if e.fail(c) {
		return
	}

	response.Success(c, gin.H{
		"today":    todayAgg,
		"last7":    last7Agg,
		"last30":   last30Agg,
		"trend":    trend,
		"by_event": byEvent,
	})
}

// Delete 删除单条转化记录并在同一事务内回算关联像素任务与短链的转化汇总统计
func (ctl *ConversionController) Delete(c *gin.Context) {
	id := c.Param("id")
	var conv model.Conversion
	if err := ctl.DB.First(&conv, id).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			response.Fail(c, 404, "转化记录不存在")
			return
		}
		failDB(c, "查询转化记录", err)
		return
	}

	err := ctl.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&conv).Error; err != nil {
			return err
		}
		if conv.PixelTaskID > 0 {
			if _, err := recalcPixelTasksTx(tx, []uint{conv.PixelTaskID}); err != nil {
				return err
			}
		}
		if conv.LinkID != nil && *conv.LinkID > 0 {
			var link model.Link
			err := tx.Select("id, total_clicks, pixel_task_id").First(&link, *conv.LinkID).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			// 仅当短链仍存在且当前绑定的像素任务与被删转化一致时回算,与 pixel_collect.go 统计口径严格对齐
			if err == nil && link.PixelTaskID != nil && *link.PixelTaskID == conv.PixelTaskID {
				var convCnt int64
				if err := tx.Model(&model.Conversion{}).
					Where("link_id = ? AND pixel_task_id = ?", link.ID, *link.PixelTaskID).
					Count(&convCnt).Error; err != nil {
					return err
				}
				convRate := 0.0
				if link.TotalClicks > 0 {
					convRate = roundTo(float64(convCnt)/float64(link.TotalClicks)*100, 2)
					if convRate > 999.99 {
						convRate = 999.99
					}
				}
				if err := tx.Model(&model.Link{}).Where("id = ?", link.ID).Updates(map[string]interface{}{
					"conversions":     convCnt,
					"conversion_rate": convRate,
				}).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if failDB(c, "删除转化记录", err) {
		return
	}
	response.SuccessMsg(c, "deleted")
}
